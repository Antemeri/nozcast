package extras

import (
	"bytes"
	"encoding/binary"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"unicode/utf16"
)

const (
	maxID3TagBytes    = 16 << 20 // 16 MiB: covers ID3 tags with embedded artwork
	maxMoovBytes      = 16 << 20 // 16 MiB: MP4 metadata container limit
	maxChapterSamples = 2000     // sanity bound on QuickTime chapter entries
	maxChapterSample  = 4096     // bytes per QuickTime chapter text sample
)

// ReadEmbeddedChapters extracts chapters embedded in a local MP3 (ID3v2 CHAP)
// or MP4/M4A/M4B (Nero chpl or QuickTime chapter track) file. It returns nil
// and a nil error when the file has no embedded chapters or uses another format.
func ReadEmbeddedChapters(path string) ([]Chapter, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return ParseEmbeddedChapters(f, info.Size()), nil
}

// ParseEmbeddedChapters reads chapters embedded in an MP3 or MP4/M4A audio stream.
// Unrecognised or damaged metadata yields nil rather than failing playback. The file comes from
// a host nobody controls: whatever it holds, a fault of the parser must not stop the server.
func ParseEmbeddedChapters(r io.ReaderAt, size int64) (chapters []Chapter) {
	defer func() {
		if fault := recover(); fault != nil {
			slog.Error("chapters of an audio file not read", "fault", fault)
			chapters = nil
		}
	}()
	return parseEmbeddedChapters(r, size)
}

func parseEmbeddedChapters(r io.ReaderAt, size int64) []Chapter {
	if size < 12 {
		return nil
	}
	var head [12]byte
	if _, err := r.ReadAt(head[:], 0); err != nil {
		return nil
	}
	switch {
	case string(head[0:3]) == "ID3":
		return parseID3Chapters(r, size, head[:10])
	case string(head[4:8]) == "ftyp":
		return parseMP4Chapters(r, size)
	}
	return nil
}

// --- MP3 ID3v2.3 / ID3v2.4 CHAP / CTOC ---

func parseID3Chapters(r io.ReaderAt, fileSize int64, head []byte) []Chapter {
	major := head[3]
	if major != 3 && major != 4 {
		return nil
	}
	flags := head[5]
	tagSize, ok := readSyncsafe32(head[6:10])
	if !ok || tagSize == 0 {
		return nil
	}
	available := fileSize - 10
	if int64(tagSize) > available {
		tagSize = uint32(min(available, maxID3TagBytes))
	}
	if tagSize > maxID3TagBytes {
		tagSize = maxID3TagBytes
	}
	data := make([]byte, tagSize)
	if _, err := r.ReadAt(data, 10); err != nil && err != io.EOF {
		return nil
	}
	// ID3v2.3 applies unsynchronisation to the whole tag body.
	if major == 3 && flags&0x80 != 0 {
		data = undoUnsync(data)
	}
	pos := 0
	// Skip optional extended header.
	if flags&0x40 != 0 && len(data) >= 4 {
		if major == 3 {
			extSize := int(binary.BigEndian.Uint32(data[:4]))
			pos = 4 + extSize
		} else if extSize, ok := readSyncsafe32(data[:4]); ok {
			pos = int(extSize)
		}
		if pos < 0 || pos > len(data) {
			return nil
		}
	}

	byID := map[string]Chapter{}
	var order []string
	var tocOrder []string

	for pos+10 <= len(data) {
		if data[pos] == 0 {
			break // padding
		}
		id := string(data[pos : pos+4])
		var frameSize uint32
		if major == 4 {
			var ok bool
			frameSize, ok = readSyncsafe32(data[pos+4 : pos+8])
			if !ok {
				break
			}
		} else {
			frameSize = binary.BigEndian.Uint32(data[pos+4 : pos+8])
		}
		frameFlags := binary.BigEndian.Uint16(data[pos+8 : pos+10])
		pos += 10
		if frameSize == 0 || uint64(pos)+uint64(frameSize) > uint64(len(data)) {
			break
		}
		body := data[pos : pos+int(frameSize)]
		pos += int(frameSize)

		if major == 4 {
			if frameFlags&0x0002 != 0 { // frame-level unsynchronisation
				body = undoUnsync(body)
			}
			if frameFlags&0x0001 != 0 { // data length indicator (4 bytes)
				if len(body) < 4 {
					continue
				}
				body = body[4:]
			}
		}

		switch id {
		case "CHAP":
			if elemID, ch, ok := parseCHAPFrame(body, major); ok {
				if _, dup := byID[elemID]; !dup {
					order = append(order, elemID)
				}
				byID[elemID] = ch
			}
		case "CTOC":
			if len(tocOrder) == 0 {
				if children, top := parseCTOCFrame(body); top && len(children) > 0 {
					tocOrder = children
				}
			}
		}
	}

	var chapters []Chapter
	if len(tocOrder) > 0 {
		for _, elemID := range tocOrder {
			if ch, ok := byID[elemID]; ok {
				chapters = append(chapters, ch)
			}
		}
	}
	if len(chapters) == 0 {
		for _, elemID := range order {
			chapters = append(chapters, byID[elemID])
		}
	}
	sortChapters(chapters)
	return chapters
}

func parseCHAPFrame(body []byte, major byte) (elemID string, ch Chapter, ok bool) {
	nul := bytes.IndexByte(body, 0)
	if nul < 0 || nul+1+16 > len(body) {
		return "", Chapter{}, false
	}
	elemID = string(body[:nul])
	rest := body[nul+1:]
	startMS := binary.BigEndian.Uint32(rest[0:4])
	sub := rest[16:] // skip startTime, endTime, startOffset, endOffset

	var title, link string
	pos := 0
	for pos+10 <= len(sub) {
		if sub[pos] == 0 {
			break
		}
		fid := string(sub[pos : pos+4])
		var fsize uint32
		if major == 4 {
			var valid bool
			fsize, valid = readSyncsafe32(sub[pos+4 : pos+8])
			if !valid {
				break
			}
		} else {
			fsize = binary.BigEndian.Uint32(sub[pos+4 : pos+8])
		}
		fflags := binary.BigEndian.Uint16(sub[pos+8 : pos+10])
		pos += 10
		if fsize == 0 || uint64(pos)+uint64(fsize) > uint64(len(sub)) {
			break
		}
		fbody := sub[pos : pos+int(fsize)]
		pos += int(fsize)
		if major == 4 {
			if fflags&0x0002 != 0 {
				fbody = undoUnsync(fbody)
			}
			if fflags&0x0001 != 0 {
				if len(fbody) < 4 {
					continue
				}
				fbody = fbody[4:]
			}
		}
		switch fid {
		case "TIT2":
			if title == "" {
				title = strings.TrimSpace(decodeID3Text(fbody))
			}
		case "WXXX":
			if link == "" {
				link = webAddress(decodeWXXX(fbody))
			}
		case "WOAF", "WOAR", "WOAS", "WCOM", "WPUB":
			if link == "" {
				link = webAddress(strings.TrimRight(string(fbody), "\x00"))
			}
		}
	}
	if title == "" {
		return "", Chapter{}, false
	}
	return elemID, Chapter{Start: float64(startMS) / 1000, Title: title, URL: link}, true
}

func parseCTOCFrame(body []byte) (children []string, topLevel bool) {
	nul := bytes.IndexByte(body, 0)
	if nul < 0 || nul+3 > len(body) {
		return nil, false
	}
	flags := body[nul+1]
	topLevel = flags&0x02 != 0
	count := int(body[nul+2])
	rest := body[nul+3:]
	for range count {
		i := bytes.IndexByte(rest, 0)
		if i < 0 {
			break
		}
		children = append(children, string(rest[:i]))
		rest = rest[i+1:]
	}
	return children, topLevel
}

func decodeID3Text(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	enc, payload := b[0], b[1:]
	switch enc {
	case 0: // ISO-8859-1
		return decodeLatin1(trimNull1(payload))
	case 1: // UTF-16 with BOM
		return decodeUTF16BOM(trimNull2(payload))
	case 2: // UTF-16BE without BOM
		return decodeUTF16(trimNull2(payload), binary.BigEndian)
	case 3: // UTF-8
		return string(trimNull1(payload))
	}
	return ""
}

func decodeWXXX(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	enc, payload := b[0], b[1:]
	var afterDesc []byte
	if enc == 1 || enc == 2 {
		for i := 0; i+1 < len(payload); i += 2 {
			if payload[i] == 0 && payload[i+1] == 0 {
				afterDesc = payload[i+2:]
				break
			}
		}
	} else {
		if i := bytes.IndexByte(payload, 0); i >= 0 {
			afterDesc = payload[i+1:]
		}
	}
	return strings.TrimRight(string(afterDesc), "\x00")
}

func trimNull1(b []byte) []byte {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return b[:i]
	}
	return b
}

func trimNull2(b []byte) []byte {
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 && b[i+1] == 0 {
			return b[:i]
		}
	}
	return b
}

func decodeLatin1(b []byte) string {
	runes := make([]rune, len(b))
	for i, c := range b {
		runes[i] = rune(c)
	}
	return string(runes)
}

func decodeUTF16BOM(b []byte) string {
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFE && b[1] == 0xFF:
			return decodeUTF16(b[2:], binary.BigEndian)
		case b[0] == 0xFF && b[1] == 0xFE:
			return decodeUTF16(b[2:], binary.LittleEndian)
		}
	}
	return decodeUTF16(b, binary.BigEndian)
}

func decodeUTF16(b []byte, order binary.ByteOrder) string {
	n := len(b) / 2
	u := make([]uint16, n)
	for i := range n {
		u[i] = order.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u))
}

func readSyncsafe32(b []byte) (uint32, bool) {
	if len(b) < 4 || (b[0]|b[1]|b[2]|b[3])&0x80 != 0 {
		return 0, false
	}
	return uint32(b[0])<<21 | uint32(b[1])<<14 | uint32(b[2])<<7 | uint32(b[3]), true
}

func undoUnsync(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xFF && i+1 < len(b) && b[i+1] == 0x00 {
			i++
		}
	}
	return out
}

// --- MP4 / M4A / M4B (Nero chpl & QuickTime chapter track) ---

type mp4Box struct {
	kind   string
	offset int64 // start of box payload
	size   int64 // length of box payload
}

func parseMP4Chapters(r io.ReaderAt, fileSize int64) []Chapter {
	moov, ok := findBoxAt(r, 0, fileSize, "moov")
	if !ok || moov.size <= 0 || moov.size > maxMoovBytes {
		return nil
	}
	buf := make([]byte, moov.size)
	if _, err := r.ReadAt(buf, moov.offset); err != nil {
		return nil
	}

	if qt := parseQuickTimeChapters(r, fileSize, buf); len(qt) > 0 {
		sortChapters(qt)
		return qt
	}
	if nero := parseNeroChapters(buf); len(nero) > 0 {
		sortChapters(nero)
		return nero
	}
	return nil
}

func findBoxAt(r io.ReaderAt, start, end int64, want string) (mp4Box, bool) {
	var hdr [16]byte
	for pos := start; pos+8 <= end; {
		n, err := r.ReadAt(hdr[:8], pos)
		if n < 8 || (err != nil && err != io.EOF) {
			return mp4Box{}, false
		}
		boxSize := int64(binary.BigEndian.Uint32(hdr[0:4]))
		kind := string(hdr[4:8])
		headerLen := int64(8)
		switch boxSize {
		case 0:
			boxSize = end - pos
		case 1:
			if pos+16 > end {
				return mp4Box{}, false
			}
			if _, err := r.ReadAt(hdr[8:16], pos+8); err != nil {
				return mp4Box{}, false
			}
			boxSize = int64(binary.BigEndian.Uint64(hdr[8:16]))
			headerLen = 16
		}
		if boxSize < headerLen || boxSize > end-pos { // pos+boxSize could overflow
			return mp4Box{}, false
		}
		if kind == want {
			return mp4Box{kind: kind, offset: pos + headerLen, size: boxSize - headerLen}, true
		}
		pos += boxSize
	}
	return mp4Box{}, false
}

func walkBoxes(data []byte, fn func(kind string, payload []byte)) {
	for pos := 0; pos+8 <= len(data); {
		boxSize := int64(binary.BigEndian.Uint32(data[pos : pos+4]))
		kind := string(data[pos+4 : pos+8])
		headerLen := int64(8)
		switch boxSize {
		case 0:
			boxSize = int64(len(data) - pos)
		case 1:
			if pos+16 > len(data) {
				return
			}
			boxSize = int64(binary.BigEndian.Uint64(data[pos+8 : pos+16]))
			headerLen = 16
		}
		if boxSize < headerLen || boxSize > int64(len(data)-pos) { // pos+boxSize could overflow
			return
		}
		fn(kind, data[pos+int(headerLen):pos+int(boxSize)])
		pos += int(boxSize)
	}
}

func findSubBox(data []byte, path ...string) ([]byte, bool) {
	cur := data
	for _, want := range path {
		var found []byte
		ok := false
		walkBoxes(cur, func(kind string, payload []byte) {
			if !ok && kind == want {
				found, ok = payload, true
			}
		})
		if !ok {
			return nil, false
		}
		cur = found
	}
	return cur, true
}

// parseNeroChapters reads moov/udta/chpl (timestamps in 100 ns units).
func parseNeroChapters(moov []byte) []Chapter {
	chpl, ok := findSubBox(moov, "udta", "chpl")
	if !ok || len(chpl) < 5 {
		return nil
	}
	version := chpl[0]
	pos := 4 // version + 3 flags bytes
	var count int
	if version == 1 {
		if len(chpl) < 9 {
			return nil
		}
		pos += 4 // reserved
		count = int(chpl[pos])
		pos++
	} else {
		count = int(chpl[pos])
		pos++
	}
	var chapters []Chapter
	for range count {
		if pos+9 > len(chpl) {
			break
		}
		ticks := binary.BigEndian.Uint64(chpl[pos : pos+8])
		titleLen := int(chpl[pos+8])
		pos += 9
		if pos+titleLen > len(chpl) {
			break
		}
		title := strings.TrimSpace(string(chpl[pos : pos+titleLen]))
		pos += titleLen
		if title != "" {
			chapters = append(chapters, Chapter{Start: float64(ticks) / 1e7, Title: title})
		}
	}
	return chapters
}

// parseQuickTimeChapters follows tref/chap references in moov to locate the
// QuickTime text chapter track and reads each chapter sample from r.
func parseQuickTimeChapters(r io.ReaderAt, fileSize int64, moov []byte) []Chapter {
	chapTrackIDs := map[uint32]bool{}
	tracks := map[uint32][]byte{}

	walkBoxes(moov, func(kind string, payload []byte) {
		if kind != "trak" {
			return
		}
		if id, ok := parseTrackID(payload); ok {
			tracks[id] = payload
		}
		if chap, ok := findSubBox(payload, "tref", "chap"); ok {
			for i := 0; i+4 <= len(chap); i += 4 {
				chapTrackIDs[binary.BigEndian.Uint32(chap[i:i+4])] = true
			}
		}
	})

	for id := range chapTrackIDs {
		trak, ok := tracks[id]
		if !ok {
			continue
		}
		if chapters := readTextChapterTrack(r, fileSize, trak); len(chapters) > 0 {
			return chapters
		}
	}
	return nil
}

func parseTrackID(trak []byte) (uint32, bool) {
	tkhd, ok := findSubBox(trak, "tkhd")
	if !ok || len(tkhd) < 20 {
		return 0, false
	}
	if tkhd[0] == 1 { // version 1: 64-bit times
		if len(tkhd) < 28 {
			return 0, false
		}
		return binary.BigEndian.Uint32(tkhd[20:24]), true
	}
	return binary.BigEndian.Uint32(tkhd[12:16]), true
}

func readTextChapterTrack(r io.ReaderAt, fileSize int64, trak []byte) []Chapter {
	mdia, ok := findSubBox(trak, "mdia")
	if !ok {
		return nil
	}
	// Only read text/sbtl chapter tracks (skip image tracks also listed in tref/chap).
	if hdlr, ok := findSubBox(mdia, "hdlr"); ok && len(hdlr) >= 12 {
		handler := string(hdlr[8:12])
		if handler != "text" && handler != "sbtl" {
			return nil
		}
	}
	timescale := parseTimescale(mdia)
	if timescale == 0 {
		return nil
	}
	stbl, ok := findSubBox(mdia, "minf", "stbl")
	if !ok {
		return nil
	}
	starts := parseSTTS(stbl, timescale)
	sizes := parseSTSZ(stbl)
	offsets := parseChunkOffsets(stbl)
	stsc := parseSTSC(stbl)
	if len(starts) == 0 || len(sizes) == 0 || len(offsets) == 0 || len(stsc) == 0 {
		return nil
	}
	sampleOffsets := computeSampleOffsets(offsets, stsc, sizes)
	n := min(len(starts), len(sizes), len(sampleOffsets), maxChapterSamples)

	var chapters []Chapter
	for i := range n {
		sz := int64(sizes[i])
		off := sampleOffsets[i]
		if sz < 2 || sz > maxChapterSample || off < 0 || off+sz > fileSize {
			continue
		}
		buf := make([]byte, sz)
		if _, err := r.ReadAt(buf, off); err != nil {
			continue
		}
		textLen := int(binary.BigEndian.Uint16(buf[0:2]))
		if 2+textLen > len(buf) {
			continue
		}
		rawTitle := buf[2 : 2+textLen]
		var title string
		if len(rawTitle) >= 2 && ((rawTitle[0] == 0xFE && rawTitle[1] == 0xFF) || (rawTitle[0] == 0xFF && rawTitle[1] == 0xFE)) {
			title = strings.TrimSpace(decodeUTF16BOM(rawTitle))
		} else {
			title = strings.TrimSpace(string(rawTitle))
		}
		if title == "" {
			continue
		}
		link := parseQuickTimeHREF(buf[2+textLen:])
		chapters = append(chapters, Chapter{Start: starts[i], Title: title, URL: link})
	}
	return chapters
}

func parseTimescale(mdia []byte) uint32 {
	mdhd, ok := findSubBox(mdia, "mdhd")
	if !ok || len(mdhd) < 16 {
		return 0
	}
	if mdhd[0] == 1 {
		if len(mdhd) < 24 {
			return 0
		}
		return binary.BigEndian.Uint32(mdhd[20:24])
	}
	return binary.BigEndian.Uint32(mdhd[12:16])
}

func parseSTTS(stbl []byte, timescale uint32) []float64 {
	stts, ok := findSubBox(stbl, "stts")
	if !ok || len(stts) < 8 {
		return nil
	}
	count := int(binary.BigEndian.Uint32(stts[4:8]))
	var starts []float64
	var cur uint64
	for i := 0; i < count && 8+i*8+8 <= len(stts); i++ {
		samples := int(binary.BigEndian.Uint32(stts[8+i*8 : 12+i*8]))
		delta := uint64(binary.BigEndian.Uint32(stts[12+i*8 : 16+i*8]))
		for range samples {
			if len(starts) >= maxChapterSamples {
				return starts
			}
			starts = append(starts, float64(cur)/float64(timescale))
			cur += delta
		}
	}
	return starts
}

func parseSTSZ(stbl []byte) []uint32 {
	stsz, ok := findSubBox(stbl, "stsz")
	if !ok || len(stsz) < 12 {
		return nil
	}
	fixed := binary.BigEndian.Uint32(stsz[4:8])
	count := int(min(binary.BigEndian.Uint32(stsz[8:12]), maxChapterSamples))
	sizes := make([]uint32, 0, count)
	if fixed > 0 {
		for range count {
			sizes = append(sizes, fixed)
		}
		return sizes
	}
	for i := 0; i < count && 12+i*4+4 <= len(stsz); i++ {
		sizes = append(sizes, binary.BigEndian.Uint32(stsz[12+i*4:16+i*4]))
	}
	return sizes
}

func parseChunkOffsets(stbl []byte) []int64 {
	if stco, ok := findSubBox(stbl, "stco"); ok && len(stco) >= 8 {
		count := int(min(binary.BigEndian.Uint32(stco[4:8]), maxChapterSamples))
		out := make([]int64, 0, count)
		for i := 0; i < count && 8+i*4+4 <= len(stco); i++ {
			out = append(out, int64(binary.BigEndian.Uint32(stco[8+i*4:12+i*4])))
		}
		return out
	}
	if co64, ok := findSubBox(stbl, "co64"); ok && len(co64) >= 8 {
		count := int(min(binary.BigEndian.Uint32(co64[4:8]), maxChapterSamples))
		out := make([]int64, 0, count)
		for i := 0; i < count && 8+i*8+8 <= len(co64); i++ {
			out = append(out, int64(binary.BigEndian.Uint64(co64[8+i*8:16+i*8])))
		}
		return out
	}
	return nil
}

type stscEntry struct {
	firstChunk      int
	samplesPerChunk int
}

func parseSTSC(stbl []byte) []stscEntry {
	stsc, ok := findSubBox(stbl, "stsc")
	if !ok || len(stsc) < 8 {
		return nil
	}
	count := int(min(binary.BigEndian.Uint32(stsc[4:8]), maxChapterSamples))
	out := make([]stscEntry, 0, count)
	for i := 0; i < count && 8+i*12+12 <= len(stsc); i++ {
		out = append(out, stscEntry{
			firstChunk:      int(binary.BigEndian.Uint32(stsc[8+i*12 : 12+i*12])),
			samplesPerChunk: int(binary.BigEndian.Uint32(stsc[12+i*12 : 16+i*12])),
		})
	}
	return out
}

func computeSampleOffsets(chunkOffsets []int64, stsc []stscEntry, sizes []uint32) []int64 {
	out := make([]int64, 0, len(sizes))
	sampleIdx := 0
	for chunkIdx := range chunkOffsets {
		chunkNum := chunkIdx + 1 // 1-based in MP4
		spc := 0
		for _, e := range stsc {
			if e.firstChunk <= chunkNum {
				spc = e.samplesPerChunk
			}
		}
		off := chunkOffsets[chunkIdx]
		for range spc {
			if sampleIdx >= len(sizes) {
				return out
			}
			out = append(out, off)
			off += int64(sizes[sampleIdx])
			sampleIdx++
		}
	}
	return out
}

// parseQuickTimeHREF extracts a chapter link from trailing QuickTime modifier atoms.
func parseQuickTimeHREF(extra []byte) string {
	var link string
	walkBoxes(extra, func(kind string, payload []byte) {
		if kind != "href" || link != "" || len(payload) < 7 {
			return
		}
		// QuickTime href atom: 6 header bytes, 1-byte URL length, then URL bytes.
		n := int(payload[6])
		if 7+n <= len(payload) {
			link = webAddress(string(payload[7 : 7+n]))
		}
	})
	return link
}

func sortChapters(chapters []Chapter) {
	slices.SortStableFunc(chapters, func(a, b Chapter) int {
		switch {
		case a.Start < b.Start:
			return -1
		case a.Start > b.Start:
			return 1
		}
		return 0
	})
}
