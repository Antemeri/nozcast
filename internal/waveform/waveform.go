// Package waveform works out the shape of the sound of an MP3 file, to draw it along a
// seek bar: which passages are calm, which ones are loud. Nothing is decoded: every frame
// starts with what a decoder needs to give its values their true size, and that tells how
// loud it is well enough for a picture. One hour of sound is read in a fraction of a second.
package waveform

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"slices"
)

const (
	// Count is the number of equal parts a file is cut into.
	Count = 240
	// Version goes up when the calculation changes: the results kept until then are worked out again.
	Version = 1

	maxFrame  = 1441      // bytes of the largest frame: 320 kb/s at 32 kHz
	maxSearch = 128 << 10 // bytes without a frame after which there is no more sound, or none at all
)

// maxFrames is 30 hours of sound: a longer file would take too much memory. Lowered by the tests.
var maxFrames = 4 << 20

// ErrNoShape is returned for a file that is not an MP3, or whose length is out of the
// ordinary: a few seconds, or days.
var ErrNoShape = errors.New("not an MP3 file, or its length is out of the ordinary")

// Levels returns the loudness of each part of an MP3 file, in order, from 0 for the calmest
// to 100 for the loudest. The file is read once, as it comes, and is never held in memory.
func Levels(ctx context.Context, file io.Reader) ([]int, error) {
	frames, err := readFrames(bufio.NewReaderSize(reader{ctx, file}, 64<<10))
	if err != nil {
		return nil, err
	}
	if len(frames) < Count || len(frames) > maxFrames {
		return nil, ErrNoShape
	}
	return scale(frames), nil
}

// reader is a file whose reading stops once nobody waits for the result.
type reader struct {
	ctx  context.Context
	file io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.file.Read(p)
}

// readFrames returns the loudness of each frame. Files come damaged, cut short, or with
// other things than sound: whatever is not a frame is passed over.
func readFrames(in *bufio.Reader) ([]float32, error) {
	var frames []float32
	follows := false // a frame ended right here
	for passed := 0; passed < maxSearch && len(frames) <= maxFrames; {
		b, err := in.Peek(maxFrame + 4)
		if err != nil && err != io.EOF {
			return nil, err
		}
		if len(b) < 4 {
			break
		}
		if size := tagSize(b); size > 0 {
			in.Discard(size) // should it fail, the next Peek does too
			continue
		}
		// Four bytes that look like a frame can be found in anything. They are one when they
		// come right after another, or when another comes right after.
		h, ok := readHeader(b)
		if ok && len(b) >= h.size && (follows || alike(b, b[h.size:])) {
			frames = append(frames, h.loudness(b))
			in.Discard(h.size)
			follows, passed = true, 0
			continue
		}
		follows = false
		next := bytes.IndexByte(b[1:], 0xff) + 1 // where a frame may start
		if next == 0 {
			next = len(b)
		}
		in.Discard(next)
		passed += next
	}
	return frames, nil
}

// tagSize returns the size of the ID3v2 tag at the start of b, zero without one. Tags hold
// covers, sometimes of several megabytes, where anything could be taken for a frame.
func tagSize(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" || max(b[6], b[7], b[8], b[9]) > 127 {
		return 0
	}
	return 10 + int(b[6])<<21 + int(b[7])<<14 + int(b[8])<<7 + int(b[9])
}

// header is what the first bytes of a frame tell.
type header struct {
	size   int // bytes, this header included
	blocks int // parts of the frame that have their own loudness: one or two for each channel
	at     int // bit where the description of the first one starts
	mpeg1  bool
}

var bitrates = [2][15]int{
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},     // MPEG 2, and 2.5 for the lowest rates
	{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}, // MPEG 1
}

// readHeader reads the header of a layer III frame. A bitrate of zero, which leaves the size to be
// guessed, is allowed by the standard but found nowhere: it is refused, like what is not a frame.
func readHeader(b []byte) (h header, ok bool) {
	version, layer, bitrate, rate := b[1]>>3&3, b[1]>>1&3, b[2]>>4, b[2]>>2&3
	if b[0] != 0xff || b[1] < 0xe0 || version == 1 || layer != 1 || bitrate == 0 || bitrate == 15 || rate == 3 {
		return h, false
	}
	hertz := [3]int{44100, 48000, 32000}[rate]
	channels := 2 - int(b[3]>>6/3) // 3 is mono
	h.at = 32
	if b[1]&1 == 0 {
		h.at += 16 // a checksum
	}
	if h.mpeg1 = version == 3; h.mpeg1 {
		h.size = 144 * 1000 * bitrates[1][bitrate] / hertz
		h.blocks = 2 * channels
		h.at += 16 + 2*channels
	} else {
		if hertz /= 2; version == 0 {
			hertz /= 2
		}
		h.size = 72 * 1000 * bitrates[0][bitrate] / hertz
		h.blocks = channels
		h.at += 8 + channels
	}
	h.size += int(b[2] >> 1 & 1) // some frames have one byte more, to keep the bitrate right
	return h, true
}

// alike tells whether next starts with the header of a frame of the same kind as b.
func alike(b, next []byte) bool {
	if len(next) < 4 {
		return false
	}
	_, ok := readHeader(next)
	return ok && (b[1]^next[1])&0xfe == 0 && (b[2]^next[2])&0x0c == 0
}

// loudness estimates how loud the frame b is. It returns the square root of the amplitude,
// whose mean gives a passage the loudness of most of it, not the one of its peaks.
func (h header) loudness(b []byte) float32 {
	size := 63 // bits
	if h.mpeg1 {
		size = 59
	}
	sum := 0.0
	for i := range h.blocks {
		sum += energy(b, h.at+i*size, h.mpeg1)
	}
	return float32(math.Sqrt(math.Sqrt(min(1, sum/float64(h.blocks))))) // a damaged frame can announce anything
}

// energy estimates the energy of a block, 1 for the loudest sound there is, from the
// description that starts at the given bit.
//
// A value v of a block stands for v^(4/3) × 2^(gain/4), less what the scale factor of its band
// takes away. The values and the factors are further on, and reading them is most of the work
// of a decoder. But an encoder spares its bits: it codes the values with the smallest table that
// holds them, and gives the factors no more room than they need. The choice of the tables
// and that room tell how large they are.
//
// The gain alone would be simpler, but for many encoders it does not follow the loudness.
func energy(b []byte, at int, mpeg1 bool) float64 {
	if bits(b, at, 12) == 0 {
		return 0 // nothing is coded: silence
	}
	pairs, gain := bits(b, at+12, 9), bits(b, at+21, 8)
	at += 29
	var room int // bits of a scale factor in the low bands, where the voices are
	if mpeg1 {
		room = [16]int{0, 0, 0, 0, 3, 1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4}[bits(b, at, 4)]
		at += 4
	} else {
		switch c := bits(b, at, 9); {
		case c < 400:
			room = c / 80
		case c < 500:
			room = (c - 400) / 20
		default:
			room = (c - 500) / 3
		}
		at += 9
	}
	var values float64
	if bits(b, at, 1) == 1 { // short blocks, for the sudden sounds, have two tables and not three
		values = worth[bits(b, at+4, 5)] + worth[bits(b, at+9, 5)]
	} else {
		values = worth[bits(b, at+1, 5)] + worth[bits(b, at+6, 5)] + worth[bits(b, at+11, 5)]
	}
	at += 23
	if mpeg1 {
		at++
	}
	taken := 0.2 * float64(int(1)<<room-1) // most factors are well under the largest one that fits
	if bits(b, at, 1) == 1 {
		taken *= 2
	}
	// 88 brings the estimate to the true loudness, as measured on decoded episodes.
	return float64(pairs) * values * math.Exp2(float64(gain-210)/2-taken) / 88
}

// worth holds the energy of the values that each table codes, from the largest one it holds.
var worth = func() (w [32]float64) {
	for i, largest := range [32]float64{
		0, 1, 2, 2, 0, 3, 3, 5, 5, 5, 7, 7, 7, 15, 0, 15,
		16, 18, 22, 30, 78, 270, 1038, 8206, 30, 46, 78, 142, 270, 526, 2062, 8206,
	} {
		usual := largest / 2
		if largest > 15 { // these tables are only chosen for a value over 15
			usual = 15 + (largest-15)*0.7
		}
		w[i] = math.Pow(usual, 8.0/3)
	}
	return w
}()

// bits reads the n bits of b that start at the given one.
func bits(b []byte, at, n int) (v int) {
	for i := at; i < at+n; i++ {
		v = v<<1 | int(b[i/8]>>(7-i%8)&1)
	}
	return v
}

// scale brings the loudness of the frames to the levels of the parts.
func scale(frames []float32) []int {
	heard := make([]float64, Count)
	for i := range heard {
		part := frames[i*len(frames)/Count : (i+1)*len(frames)/Count]
		sum := 0.0
		for _, v := range part {
			sum += float64(v)
		}
		mean := sum / float64(len(part))
		heard[i] = math.Log2(1 + mean*mean*4096) // twice the amplitude is one more step, as for the ear
	}
	sorted := slices.Sorted(slices.Values(heard))
	low, high := sorted[Count/50], sorted[Count-2] // one odd passage must not flatten the others
	low = min(low, high-1)                         // nor an even sound get a relief that nobody hears
	levels := make([]int, Count)
	for i, v := range heard {
		levels[i] = int(math.Round(100 * min(1, max(0, (v-low)/(high-low)))))
	}
	return levels
}
