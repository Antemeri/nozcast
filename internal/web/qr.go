package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strings"
)

// qrVersionSpec holds ISO/IEC 18004 Table 9 parameters for Error Correction Level M.
type qrVersionSpec struct {
	totalCodewords int
	ecPerBlock     int
	blocks         int
	align          []int
}

// Version 1..15 at Error Correction Level M (covers up to 412 bytes in Byte mode).
var qrSpecsM = [...]qrVersionSpec{
	{}, // 1-indexed
	{26, 10, 1, nil},
	{44, 16, 1, []int{6, 18}},
	{70, 26, 1, []int{6, 22}},
	{100, 18, 2, []int{6, 26}},
	{134, 24, 2, []int{6, 30}},
	{172, 16, 4, []int{6, 34}},
	{196, 18, 4, []int{6, 22, 38}},
	{242, 22, 4, []int{6, 24, 42}},
	{292, 22, 5, []int{6, 26, 46}},
	{346, 26, 5, []int{6, 28, 50}},
	{404, 30, 5, []int{6, 30, 54}},
	{466, 22, 8, []int{6, 32, 58}},
	{532, 22, 9, []int{6, 34, 62}},
	{581, 24, 9, []int{6, 26, 46, 66}},
	{655, 24, 10, []int{6, 26, 48, 70}},
}

// connectionQRURI builds the URI scanned by the Android app to configure server + API token.
func connectionQRURI(serverURL, token string) string {
	return "nozcast://connect?url=" + url.QueryEscape(strings.TrimRight(serverURL, "/")) +
		"&token=" + url.QueryEscape(token)
}

// qrSVG renders text as an inline SVG QR code (ISO/IEC 18004, Byte mode, EC Level M).
func qrSVG(text, label string) (template.HTML, error) {
	m, err := encodeQR(text)
	if err != nil {
		return "", err
	}
	const quiet = 4
	n := len(m)
	total := n + quiet*2
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="token-qr" viewBox="0 0 %d %d" role="img" aria-label="%s" shape-rendering="crispEdges">`,
		total, total, template.HTMLEscapeString(label))
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/>`, total, total)
	b.WriteString(`<path fill="#111111" d="`)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if m[r][c] {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", c+quiet, r+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String()), nil
}

// encodeQR produces the size×size boolean module matrix (true = dark) for text.
func encodeQR(text string) ([][]bool, error) {
	data := []byte(text)
	ver := 0
	for v := 1; v < len(qrSpecsM); v++ {
		spec := qrSpecsM[v]
		dataCap := spec.totalCodewords - spec.ecPerBlock*spec.blocks
		countBits := 8
		if v >= 10 {
			countBits = 16
		}
		neededBits := 4 + countBits + len(data)*8
		if neededBits <= dataCap*8 {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("qr payload too large")
	}

	spec := qrSpecsM[ver]
	dataCap := spec.totalCodewords - spec.ecPerBlock*spec.blocks

	// Build bit stream: 0100 (Byte mode) + count + bytes + terminator + pad bytes.
	bits := make([]byte, 0, dataCap*8)
	appendBits := func(val, length int) {
		for i := length - 1; i >= 0; i-- {
			bits = append(bits, byte((val>>i)&1))
		}
	}
	appendBits(0b0100, 4)
	if ver < 10 {
		appendBits(len(data), 8)
	} else {
		appendBits(len(data), 16)
	}
	for _, by := range data {
		appendBits(int(by), 8)
	}
	// Up to 4 terminator zero bits.
	for i := 0; i < 4 && len(bits) < dataCap*8; i++ {
		bits = append(bits, 0)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}
	codewords := make([]byte, 0, dataCap)
	for i := 0; i < len(bits); i += 8 {
		var cw byte
		for j := 0; j < 8; j++ {
			cw = (cw << 1) | bits[i+j]
		}
		codewords = append(codewords, cw)
	}
	pad := [2]byte{0xEC, 0x11}
	for i := 0; len(codewords) < dataCap; i++ {
		codewords = append(codewords, pad[i&1])
	}

	// Split into RS blocks and compute EC codewords.
	shortLen := dataCap / spec.blocks
	numLong := dataCap % spec.blocks
	numShort := spec.blocks - numLong
	dataBlocks := make([][]byte, spec.blocks)
	ecBlocks := make([][]byte, spec.blocks)
	gen := rsGenerator(spec.ecPerBlock)
	pos := 0
	for i := 0; i < spec.blocks; i++ {
		blen := shortLen
		if i >= numShort {
			blen++
		}
		blk := codewords[pos : pos+blen]
		pos += blen
		dataBlocks[i] = blk
		ecBlocks[i] = rsRemainder(blk, gen)
	}

	// Interleave data codewords, then EC codewords.
	all := make([]byte, 0, spec.totalCodewords)
	maxDataLen := shortLen
	if numLong > 0 {
		maxDataLen++
	}
	for col := 0; col < maxDataLen; col++ {
		for b := 0; b < spec.blocks; b++ {
			if col < len(dataBlocks[b]) {
				all = append(all, dataBlocks[b][col])
			}
		}
	}
	for col := 0; col < spec.ecPerBlock; col++ {
		for b := 0; b < spec.blocks; b++ {
			all = append(all, ecBlocks[b][col])
		}
	}

	size := ver*4 + 17
	base := makeMatrix(size)
	fn := makeMatrix(size) // true where function patterns live
	drawFunctions(ver, base, fn)
	placeData(base, fn, all)

	// Pick mask 0..7 with lowest ISO 18004 penalty score.
	var best [][]bool
	bestScore := int(^uint(0) >> 1)
	for mask := 0; mask < 8; mask++ {
		cand := cloneMatrix(base)
		applyMask(cand, fn, mask)
		drawFormat(cand, mask)
		if ver >= 7 {
			drawVersion(cand, ver)
		}
		if s := penaltyScore(cand); s < bestScore {
			bestScore = s
			best = cand
		}
	}
	return best, nil
}

func makeMatrix(size int) [][]bool {
	m := make([][]bool, size)
	for i := range m {
		m[i] = make([]bool, size)
	}
	return m
}

func cloneMatrix(src [][]bool) [][]bool {
	out := make([][]bool, len(src))
	for i := range src {
		out[i] = make([]bool, len(src[i]))
		copy(out[i], src[i])
	}
	return out
}

func drawFunctions(ver int, m, fn [][]bool) {
	size := len(m)
	set := func(r, c int, dark bool) {
		if r >= 0 && r < size && c >= 0 && c < size {
			m[r][c] = dark
			fn[r][c] = true
		}
	}

	// Timing patterns.
	for i := 0; i < size; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}

	// Three 7×7 finder patterns + 1-module white separator.
	drawFinder := func(r0, c0 int) {
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				dark := dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6 &&
					(dr == 0 || dr == 6 || dc == 0 || dc == 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4))
				set(r0+dr, c0+dc, dark)
			}
		}
	}
	drawFinder(0, 0)
	drawFinder(0, size-7)
	drawFinder(size-7, 0)

	// Alignment patterns (5×5).
	centers := qrSpecsM[ver].align
	for i, cr := range centers {
		for j, cc := range centers {
			// Skip the three corners occupied by finder patterns.
			if (i == 0 && j == 0) || (i == 0 && j == len(centers)-1) || (i == len(centers)-1 && j == 0) {
				continue
			}
			for dr := -2; dr <= 2; dr++ {
				for dc := -2; dc <= 2; dc++ {
					dark := dr == -2 || dr == 2 || dc == -2 || dc == 2 || (dr == 0 && dc == 0)
					set(cr+dr, cc+dc, dark)
				}
			}
		}
	}

	// Reserve format info strips + fixed dark module.
	for i := 0; i <= 8; i++ {
		if i != 6 {
			set(8, i, false)
			set(i, 8, false)
		}
	}
	for i := 0; i < 8; i++ {
		set(8, size-1-i, false)
		set(size-1-i, 8, false)
	}
	set(size-8, 8, true) // fixed dark module

	// Reserve version info areas for version >= 7.
	if ver >= 7 {
		for i := 0; i < 6; i++ {
			for j := 0; j < 3; j++ {
				set(size-11+j, i, false)
				set(i, size-11+j, false)
			}
		}
	}
}

func placeData(m, fn [][]bool, codewords []byte) {
	size := len(m)
	bitIdx := 0
	totalBits := len(codewords) * 8
	upward := true
	for col := size - 1; col >= 1; col -= 2 {
		if col == 6 {
			col = 5 // skip vertical timing column
		}
		for step := 0; step < size; step++ {
			row := step
			if upward {
				row = size - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				c := col - dx
				if fn[row][c] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					dark = ((codewords[bitIdx>>3] >> (7 - (bitIdx & 7))) & 1) != 0
					bitIdx++
				}
				m[row][c] = dark
			}
		}
		upward = !upward
	}
}

func applyMask(m, fn [][]bool, mask int) {
	size := len(m)
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if fn[r][c] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (r+c)%2 == 0
			case 1:
				invert = r%2 == 0
			case 2:
				invert = c%3 == 0
			case 3:
				invert = (r+c)%3 == 0
			case 4:
				invert = ((r/2)+(c/3))%2 == 0
			case 5:
				invert = (r*c)%2+(r*c)%3 == 0
			case 6:
				invert = ((r*c)%2+(r*c)%3)%2 == 0
			case 7:
				invert = ((r+c)%2+(r*c)%3)%2 == 0
			}
			if invert {
				m[r][c] = !m[r][c]
			}
		}
	}
}

// drawFormat writes the 15-bit BCH(15,5) format string for EC Level M (00) and mask.
func drawFormat(m [][]bool, mask int) {
	const ecLevelM = 0b00
	data := (ecLevelM << 3) | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412
	size := len(m)
	bit := func(i int) bool { return ((bits >> i) & 1) != 0 }

	// Copy 1: around top-left finder (bit 0 at (0,8) .. bit 14 at (8,0)).
	for i := 0; i <= 5; i++ {
		m[8][i] = bit(14 - i)
	}
	m[8][7] = bit(8)
	m[8][8] = bit(7)
	m[7][8] = bit(6)
	for i := 0; i <= 5; i++ {
		m[5-i][8] = bit(5 - i)
	}

	// Copy 2: bottom-left (bits 14..8) and top-right (bits 7..0).
	for i := 0; i < 7; i++ {
		m[size-1-i][8] = bit(14 - i)
	}
	for i := 0; i < 8; i++ {
		m[8][size-8+i] = bit(7 - i)
	}
}

// drawVersion writes the 18-bit BCH(18,6) version info for versions 7..15.
func drawVersion(m [][]bool, ver int) {
	rem := ver
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (ver << 12) | rem
	size := len(m)
	for i := 0; i < 18; i++ {
		dark := ((bits >> i) & 1) != 0
		a := size - 11 + i%3
		b := i / 3
		m[a][b] = dark
		m[b][a] = dark
	}
}

func penaltyScore(m [][]bool) int {
	size := len(m)
	score := 0

	// Rule 1: consecutive modules in rows and columns.
	for r := 0; r < size; r++ {
		runRow, runCol := 1, 1
		for c := 1; c < size; c++ {
			if m[r][c] == m[r][c-1] {
				runRow++
			} else {
				if runRow >= 5 {
					score += runRow - 2
				}
				runRow = 1
			}
			if m[c][r] == m[c-1][r] {
				runCol++
			} else {
				if runCol >= 5 {
					score += runCol - 2
				}
				runCol = 1
			}
		}
		if runRow >= 5 {
			score += runRow - 2
		}
		if runCol >= 5 {
			score += runCol - 2
		}
	}

	// Rule 2: 2×2 blocks of same color.
	for r := 0; r < size-1; r++ {
		for c := 0; c < size-1; c++ {
			v := m[r][c]
			if m[r][c+1] == v && m[r+1][c] == v && m[r+1][c+1] == v {
				score += 3
			}
		}
	}

	// Rule 4: balance of dark vs light modules.
	dark := 0
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if m[r][c] {
				dark++
			}
		}
	}
	total := size * size
	k := (dark*20 - total*10)
	if k < 0 {
		k = -k
	}
	score += (k / total) * 10
	return score
}

func gfMul(x, y byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		msb := z & 0x80
		z <<= 1
		if msb != 0 {
			z ^= 0x1d
		}
		if (y>>i)&1 != 0 {
			z ^= x
		}
	}
	return z
}

func rsGenerator(degree int) []byte {
	poly := make([]byte, degree)
	poly[degree-1] = 1
	var root byte = 1
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			poly[j] = gfMul(poly[j], root)
			if j+1 < degree {
				poly[j] ^= poly[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return poly
}

func rsRemainder(data, gen []byte) []byte {
	rem := make([]byte, len(gen))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		for i, g := range gen {
			rem[i] ^= gfMul(g, factor)
		}
	}
	return rem
}
