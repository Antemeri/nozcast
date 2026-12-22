package waveform

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
)

// format is a kind of MP3 file. The size of its frames is written by hand, from the standard.
type format struct {
	version, bitrate, rate byte // as the header writes them: version 3 is MPEG 1, 2 is MPEG 2, 0 is MPEG 2.5
	mono, crc, padded      bool
	size                   int
}

var usual = format{version: 3, bitrate: 9, size: 417} // MPEG 1, 128 kb/s, 44.1 kHz, stereo: what nearly every podcast is

// sound is what a frame announces about its loudness. Without a gain, the frame is silent.
type sound struct {
	gain, table, factors int
	doubled, short       bool // scale factors that count twice, short blocks
}

// bitWriter writes the fields of a frame, which do not stop at the bytes.
type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(value, bits int) {
	for i := bits - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.n/8] |= byte(value>>i&1) << (7 - w.n%8)
		w.n++
	}
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

// frame builds a frame that announces a sound. The sound itself is made of zeros.
func (f format) frame(s sound) []byte {
	var w bitWriter
	w.put(0x7ff, 11)
	w.put(int(f.version), 2)
	w.put(1, 2) // layer III
	w.put(bit(!f.crc), 1)
	w.put(int(f.bitrate), 4)
	w.put(int(f.rate), 2)
	w.put(bit(f.padded), 1)
	w.put(0, 1)
	w.put(bit(f.mono)*3, 2)
	w.put(0, 6)
	if f.crc {
		w.put(0xabcd, 16)
	}
	mpeg1, channels, granules := f.version == 3, 2-bit(f.mono), 1
	if mpeg1 {
		granules = 2
		w.put(0, 9+3+2*bit(f.mono)+4*channels)
	} else {
		w.put(0, 8+channels)
	}
	for range granules * channels {
		if s.gain == 0 {
			w.put(0, 63-4*bit(mpeg1))
			continue
		}
		w.put(900, 12) // bits that code the values
		w.put(120, 9)  // pairs of values
		w.put(s.gain, 8)
		w.put(s.factors, 9-5*bit(mpeg1))
		w.put(bit(s.short), 1)
		if s.short {
			w.put(2<<1, 3)
			w.put(s.table<<5|s.table, 10)
			w.put(0, 9)
		} else {
			w.put(s.table<<10|s.table<<5|s.table, 15)
			w.put(0, 7)
		}
		if mpeg1 {
			w.put(0, 1)
		}
		w.put(bit(s.doubled), 1)
		w.put(0, 1)
	}
	if len(w.b) > f.size {
		panic("the frame does not hold its own header")
	}
	return append(w.b, make([]byte, f.size-len(w.b))...)
}

// mp3 builds a file where each gain lasts as long as the others; zero is silence.
func mp3(f format, gains ...int) []byte {
	var out []byte
	for _, gain := range gains {
		out = append(out, bytes.Repeat(f.frame(sound{gain: gain, table: 13}), 960/len(gains))...)
	}
	return out
}

// tag builds an ID3v2 tag.
func tag(body []byte) []byte {
	n := len(body)
	return append([]byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 127), byte(n >> 14 & 127), byte(n >> 7 & 127), byte(n & 127)}, body...)
}

func noise(size int) []byte {
	r := rand.New(rand.NewPCG(1, 2))
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

func levels(t *testing.T, file []byte) []int {
	t.Helper()
	got, err := Levels(t.Context(), bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != Count || slices.Min(got) < 0 || slices.Max(got) > 100 {
		t.Fatalf("levels = %v, want %d numbers from 0 to 100", got, Count)
	}
	return got
}

// parts returns the level in the middle of each of the n equal parts of a file.
func parts(t *testing.T, file []byte, n int) []int {
	t.Helper()
	all := levels(t, file)
	out := make([]int, n)
	for i := range out {
		out[i] = all[(2*i+1)*Count/(2*n)]
	}
	return out
}

func near(a, b []int, by int) bool {
	return slices.EqualFunc(a, b, func(x, y int) bool { return max(x-y, y-x) <= by })
}

func TestTheLevelsFollowTheSound(t *testing.T) {
	got := parts(t, mp3(usual, 168, 184, 0, 176), 4)
	if got[2] != 0 || got[1] != 100 || got[0] <= 0 || got[0] >= got[3] || got[3] >= 100 {
		t.Errorf("levels = %v, want the silence at 0, the loudest at 100 and the others in between, in order", got)
	}
	// Four steps of gain double the amplitude: the ear hears the same distance each time.
	if got := parts(t, mp3(usual, 168, 176, 184), 3); !near(got, []int{0, 50, 100}, 1) {
		t.Errorf("levels = %v, want equal distances", got)
	}
}

func TestEveryKindOfFrameIsRead(t *testing.T) {
	want := parts(t, mp3(usual, 168, 184, 0, 176), 4)
	for name, f := range map[string]format{
		"MPEG 1, padded":                     {version: 3, bitrate: 9, padded: true, size: 418},
		"MPEG 1, with a checksum":            {version: 3, bitrate: 9, crc: true, size: 417},
		"MPEG 1, mono, 64 kb/s, 48 kHz":      {version: 3, bitrate: 5, rate: 1, mono: true, size: 192},
		"MPEG 1, 320 kb/s, 32 kHz":           {version: 3, bitrate: 14, rate: 2, size: 1440},
		"MPEG 2, mono, 24 kb/s, 22 kHz":      {version: 2, bitrate: 3, mono: true, size: 78},
		"MPEG 2, 8 kb/s, 24 kHz":             {version: 2, bitrate: 1, rate: 1, size: 24},
		"MPEG 2, with a checksum":            {version: 2, bitrate: 8, crc: true, size: 208},
		"MPEG 2.5, mono, 16 kb/s, 11 kHz":    {version: 0, bitrate: 2, mono: true, size: 104},
		"MPEG 2.5, padded, 160 kb/s, 8 kHz":  {version: 0, bitrate: 14, rate: 2, padded: true, size: 1441},
		"MPEG 2.5, mono, padded, 8 kb/s":     {version: 0, bitrate: 1, rate: 1, mono: true, padded: true, size: 49},
		"MPEG 1, mono, 32 kb/s, 44 kHz, CRC": {version: 3, bitrate: 1, mono: true, crc: true, size: 104},
	} {
		t.Run(name, func(t *testing.T) {
			if got := parts(t, mp3(f, 168, 184, 0, 176), 4); !near(got, want, 1) {
				t.Errorf("levels = %v, want %v", got, want)
			}
		})
	}
}

// The gain alone does not tell the loudness: an encoder also plays on the size of the values and on the scale factors.
func TestAllThatMakesAFrameLouderCounts(t *testing.T) {
	mpeg2 := format{version: 2, bitrate: 8, size: 208}
	for name, c := range map[string]struct {
		f            format
		calm, louder sound
	}{
		"a higher gain":                 {usual, sound{gain: 180, table: 7}, sound{gain: 190, table: 7}},
		"larger values":                 {usual, sound{gain: 180, table: 7}, sound{gain: 180, table: 15}},
		"values over 15":                {usual, sound{gain: 180, table: 15}, sound{gain: 180, table: 20}},
		"larger values in short blocks": {usual, sound{gain: 180, table: 7, short: true}, sound{gain: 180, table: 24, short: true}},
		"smaller factors":               {usual, sound{gain: 180, table: 7, factors: 14}, sound{gain: 180, table: 7, factors: 5}},
		"factors that count once":       {usual, sound{gain: 180, table: 7, factors: 14, doubled: true}, sound{gain: 180, table: 7, factors: 14}},
		"smaller factors (MPEG 2)":      {mpeg2, sound{gain: 180, table: 7, factors: 399}, sound{gain: 180, table: 7, factors: 79}},
		"smaller factors (MPEG 2, 2nd)": {mpeg2, sound{gain: 180, table: 7, factors: 499}, sound{gain: 180, table: 7, factors: 419}},
		"smaller factors (MPEG 2, 3rd)": {mpeg2, sound{gain: 180, table: 7, factors: 511}, sound{gain: 180, table: 7, factors: 502}},
	} {
		t.Run(name, func(t *testing.T) {
			file := append(bytes.Repeat(c.f.frame(c.calm), 480), bytes.Repeat(c.f.frame(c.louder), 480)...)
			if got := parts(t, file, 2); got[0] >= got[1] {
				t.Errorf("levels = %v, want the second half louder", got)
			}
		})
	}
}

func TestWhatIsNotSoundIsLeftOut(t *testing.T) {
	plain := mp3(usual, 168, 184, 0, 176)
	half := len(plain) / 2
	hidden := mp3(usual, 190, 160, 190, 160) // looks like sound, inside a tag: it must not be heard
	index := usual.frame(sound{})            // the first frame of a file with a variable bitrate
	copy(index[36:], "Xing\x00\x00\x00\x0f")
	picture := bytes.Repeat(hidden, 5<<20/len(hidden))
	want := parts(t, plain, 4)
	for name, file := range map[string][]byte{
		"a picture in front":    slices.Concat(tag(picture), plain),
		"two tags in front":     slices.Concat(tag(hidden), tag([]byte("TIT2")), plain),
		"an empty tag":          slices.Concat(tag(nil), plain),
		"filling in front":      slices.Concat(tag(hidden), make([]byte, 5000), plain),
		"a tag in the middle":   slices.Concat(plain[:half], tag(hidden), plain[half:]), // two files put end to end
		"an index in front":     slices.Concat(index, plain),
		"an old tag at the end": slices.Concat(plain, []byte("TAG"), bytes.Repeat([]byte("Titre"), 25)),
		"an APE tag at the end": slices.Concat(plain, []byte("APETAGEX\xd0\x07\x00\x00"), bytes.Repeat([]byte{0xff, 0xfb, 0x90, 1, 2}, 4000)),
		"a picture at the end":  slices.Concat(plain, []byte("APETAGEX\xd0\x07\x00\x00"), noise(1<<20)),
	} {
		t.Run(name, func(t *testing.T) {
			if got := parts(t, file, 4); !near(got, want, 1) {
				t.Errorf("levels = %v, want %v", got, want)
			}
		})
	}
}

func TestTheBitrateMayChangeAtEachFrame(t *testing.T) {
	var file []byte
	for i := range 960 {
		f := format{version: 3, bitrate: 9, size: 417}
		if i%3 == 1 {
			f = format{version: 3, bitrate: 14, padded: true, size: 1045}
		} else if i%3 == 2 {
			f = format{version: 3, bitrate: 1, size: 104}
		}
		file = append(file, f.frame(sound{gain: 168 + i/320*8, table: 13})...)
	}
	if got := parts(t, file, 3); !near(got, []int{0, 50, 100}, 1) {
		t.Errorf("levels = %v, want three steps", got)
	}
}

func TestADamagedFileKeepsItsShape(t *testing.T) {
	plain := mp3(usual, 168, 184, 0, 176)
	want := parts(t, plain, 4)
	third := len(plain) / 3
	mad := slices.Clone(plain)
	for _, i := range []int{10, 50, 200} { // all in the calm part
		copy(mad[i*417:], usual.frame(sound{gain: 255, table: 31}))
	}
	for name, file := range map[string][]byte{
		"cut in a frame":       plain[:len(plain)-200],
		"cut in the last head": plain[:len(plain)-415],
		"bytes are missing":    slices.Concat(plain[:third], plain[third+90:]),
		"bytes too many":       slices.Concat(plain[:third], noise(300), plain[third:]),
		"bytes written over":   slices.Concat(plain[:third], noise(4000), plain[third+4000:]),
		"mad frames":           mad,
	} {
		t.Run(name, func(t *testing.T) {
			if got := parts(t, file, 4); !near(got, want, 2) {
				t.Errorf("levels = %v, want %v", got, want)
			}
		})
	}
}

// The levels are relative, but a passage barely louder than another must not look like a shout after a silence.
func TestAnEvenSoundStaysFlat(t *testing.T) {
	if got := levels(t, mp3(usual, 180)); slices.Min(got) != 100 {
		t.Errorf("levels of an even sound = %v, want a flat line", got)
	}
	if got := levels(t, mp3(usual, 0)); slices.Min(got) != slices.Max(got) {
		t.Errorf("levels of a silent file = %v, want a flat line", got)
	}
	if got := parts(t, mp3(usual, 180, 181), 2); got[0] < 50 || got[1] != 100 {
		t.Errorf("levels = %v for two passages that sound the same", got)
	}
}

func TestOneOddPassageDoesNotFlattenTheOthers(t *testing.T) {
	file := mp3(usual, 160, 168, 176)
	shout := bytes.Repeat(usual.frame(sound{gain: 190, table: 13}), 4) // as long as one level: 960 frames make 240 of them
	copy(file[40*417:], shout)
	if got := parts(t, file, 3); !near(got, []int{0, 50, 100}, 2) {
		t.Errorf("levels = %v, want three steps in spite of a shout", got)
	}
}

// counter tells how much of a file was read.
type counter struct {
	r    io.Reader
	read int
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += n
	return n, err
}

func TestAnotherFormatIsRefusedAtOnce(t *testing.T) {
	const size = 8 << 20
	layer2 := bytes.Repeat(append([]byte{0xff, 0xfd, 0x90, 0}, make([]byte, 413)...), size/417)
	alone := noise(size) // heads of frames with nothing true behind them
	for i := 0; i < size-4; i += 1000 {
		copy(alone[i:], []byte{0xff, 0xfb, 0x90, 0})
	}
	for name, file := range map[string][]byte{
		"zeros": make([]byte, size), "noise": noise(size), "only 0xff": bytes.Repeat([]byte{0xff}, size),
		"layer II": layer2, "heads alone": alone, "an MP4": append([]byte("\x00\x00\x00\x18ftypM4A "), noise(size)...),
		"noise behind a tag": append(tag([]byte("TIT2")), noise(size)...),
	} {
		t.Run(name, func(t *testing.T) {
			c := &counter{r: bytes.NewReader(file)}
			if got, err := Levels(t.Context(), c); !errors.Is(err, ErrNoShape) {
				t.Errorf("levels = %v, error = %v, want ErrNoShape", got, err)
			}
			if c.read > 256<<10 {
				t.Errorf("%d bytes were read before giving up", c.read)
			}
		})
	}
	for name, file := range map[string][]byte{
		"empty": nil, "three bytes": {0xff, 0xfb, 0x90}, "a tag cut short": tag(make([]byte, 5000))[:300],
		"two seconds": mp3(usual, 168, 184)[:417*80],
	} {
		if got, err := Levels(t.Context(), bytes.NewReader(file)); !errors.Is(err, ErrNoShape) {
			t.Errorf("%s: levels = %v, error = %v, want ErrNoShape", name, got, err)
		}
	}
}

// endless repeats the same bytes until left bytes were read.
type endless struct {
	b        []byte
	at, left int
	during   func(left int) error
}

func (e *endless) Read(p []byte) (int, error) {
	if e.during != nil {
		if err := e.during(e.left); err != nil {
			return 0, err
		}
	}
	if e.left <= 0 {
		return 0, io.EOF
	}
	n := copy(p[:min(len(p), e.left)], e.b[e.at:])
	e.at, e.left = (e.at+n)%len(e.b), e.left-n
	return n, nil
}

func TestTheReadingStopsWhenNobodyWaits(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	const size = 1 << 30
	file := &endless{b: mp3(usual, 168, 184), left: size, during: func(left int) error {
		if left < size-1<<20 {
			cancel()
		}
		return nil
	}}
	if _, err := Levels(ctx, file); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if read := size - file.left; read > 2<<20 {
		t.Errorf("%d bytes were read", read)
	}
}

func TestADiskThatFailsIsNotAnotherFormat(t *testing.T) {
	broken := errors.New("input/output error")
	for _, after := range []int{0, 1 << 20} {
		file := &endless{b: mp3(usual, 168, 184), left: 4 << 20, during: func(left int) error {
			if left <= 4<<20-after {
				return broken
			}
			return nil
		}}
		if _, err := Levels(t.Context(), file); !errors.Is(err, broken) {
			t.Errorf("error = %v after %d bytes, want the one of the disk", err, after)
		}
	}
}

func TestALongFileIsNotHeldInMemory(t *testing.T) {
	const frames = 3 * 3600 * 44100 / 1152 // three hours
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := Levels(t.Context(), &endless{b: mp3(usual, 168, 184), left: frames * 417}); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 12<<20 {
		t.Errorf("%d bytes of memory for a file of %d bytes", used, frames*417)
	}
}

func TestAFileThatNeverEndsIsRefused(t *testing.T) {
	defer func(n int) { maxFrames = n }(maxFrames)
	maxFrames = 1000
	file := &endless{b: mp3(usual, 168, 184), left: 1 << 30}
	if _, err := Levels(t.Context(), file); !errors.Is(err, ErrNoShape) {
		t.Errorf("error = %v, want ErrNoShape", err)
	}
	if read := 1<<30 - file.left; read > 1<<20 {
		t.Errorf("%d bytes were read", read)
	}
}

// The files come from hosts that nobody controls.
func FuzzLevels(f *testing.F) {
	smallest := format{version: 2, bitrate: 1, rate: 1, mono: true, size: 24}
	small := mp3(smallest, 168, 184, 0)[:300*24]
	f.Add(small)
	f.Add(slices.Concat(tag([]byte("TIT2")), small, tag(nil), small))
	f.Add(slices.Concat(small[:1000], noise(500), small[1000:]))
	f.Add(mp3(format{version: 3, bitrate: 1, mono: true, crc: true, size: 104}, 168, 184)[:250*104])
	f.Add([]byte("ID3\x03\x00\x10\x7f\x7f\x7f\x7f"))
	f.Add([]byte{0xff, 0xfb, 0x90, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := Levels(t.Context(), bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, ErrNoShape) || got != nil {
				t.Fatalf("levels = %v, error = %v", got, err)
			}
			return
		}
		if len(got) != Count || slices.Min(got) < 0 || slices.Max(got) > 100 {
			t.Fatalf("levels = %v", got)
		}
	})
}
