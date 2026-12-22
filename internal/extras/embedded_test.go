package extras

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

func TestParseEmbeddedID3v23Chapters(t *testing.T) {
	chap1 := id3Frame(3, "CHAP", id3CHAP("ch1", 0, 60_000,
		id3Frame(3, "TIT2", append([]byte{0x00}, []byte("Introduction")...)),
	))
	chap2 := id3Frame(3, "CHAP", id3CHAP("ch2", 125_500, 300_000,
		id3Frame(3, "TIT2", append([]byte{0x01, 0xFF, 0xFE}, encodeUTF16LE("Le phare")...)),
		id3Frame(3, "WXXX", append([]byte{0x00, 0x00}, []byte("https://example.org/phare")...)),
	))
	chapHidden := id3Frame(3, "CHAP", id3CHAP("ch3", 60_000, 125_500,
		id3Frame(3, "TIT2", append([]byte{0x00}, []byte("Masqué")...)),
		id3Frame(3, "WXXX", append([]byte{0x00, 0x00}, []byte("javascript:alert(1)")...)),
	))
	ctoc := id3Frame(3, "CTOC", id3CTOC("toc", true, "ch2", "ch1"))

	tag := id3Tag(3, 0, slicesConcat(ctoc, chap2, chapHidden, chap1))
	got := ParseEmbeddedChapters(bytes.NewReader(tag), int64(len(tag)))
	want := []Chapter{
		{Start: 0, Title: "Introduction"},
		{Start: 125.5, Title: "Le phare", URL: "https://example.org/phare"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ID3v2.3 chapters = %+v\nwant %+v", got, want)
	}
}

func TestParseEmbeddedID3v24ChaptersUTF8(t *testing.T) {
	chap := id3Frame(4, "CHAP", id3CHAP("c0", 90_000, 180_000,
		id3Frame(4, "TIT2", append([]byte{0x03}, []byte("Épisode été")...)),
		id3Frame(4, "WXXX", append([]byte{0x03, 0x00}, []byte("https://example.org/ete")...)),
	))
	tag := id3Tag(4, 0, chap)
	got := ParseEmbeddedChapters(bytes.NewReader(tag), int64(len(tag)))
	want := []Chapter{{Start: 90, Title: "Épisode été", URL: "https://example.org/ete"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ID3v2.4 chapters = %+v\nwant %+v", got, want)
	}
}

func TestParseEmbeddedMP4NeroChapters(t *testing.T) {
	var chpl bytes.Buffer
	chpl.Write([]byte{1, 0, 0, 0})    // version 1, flags 0
	chpl.Write([]byte{0, 0, 0, 0, 2}) // reserved(4) + count(2)
	writeNeroEntry(&chpl, 0, "Ouverture")
	writeNeroEntry(&chpl, 95_500_000_0, "Débat principal") // 95.5 s in 100 ns ticks

	file := slicesConcat(
		mp4BoxBytes("ftyp", []byte("M4A \x00\x00\x00\x00M4A ")),
		mp4BoxBytes("moov", mp4BoxBytes("udta", mp4BoxBytes("chpl", chpl.Bytes()))),
	)
	got := ParseEmbeddedChapters(bytes.NewReader(file), int64(len(file)))
	want := []Chapter{
		{Start: 0, Title: "Ouverture"},
		{Start: 95.5, Title: "Débat principal"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MP4 Nero chapters = %+v\nwant %+v", got, want)
	}
}

func TestParseEmbeddedMP4QuickTimeChapterTrack(t *testing.T) {
	ftyp := mp4BoxBytes("ftyp", []byte("M4A \x00\x00\x00\x00M4A "))
	s1 := qtTextSample("Intro", "")
	s2 := qtTextSample("Suite", "https://example.org/suite")
	mdatHeaderOffset := int64(len(ftyp) + 8)
	mdat := mp4BoxBytes("mdat", slicesConcat(s1, s2))

	audioTrack := mp4BoxBytes("trak", slicesConcat(
		tkhdBox(1),
		mp4BoxBytes("tref", mp4BoxBytes("chap", binary.BigEndian.AppendUint32(nil, 2))),
	))
	stbl := mp4BoxBytes("stbl", slicesConcat(
		sttsBox([][2]uint32{{1, 60_000}, {1, 120_000}}),
		stscBox(1, 2),
		stszBox(uint32(len(s1)), uint32(len(s2))),
		stcoBox(uint32(mdatHeaderOffset)),
	))
	chapTrack := mp4BoxBytes("trak", slicesConcat(
		tkhdBox(2),
		mp4BoxBytes("mdia", slicesConcat(
			mdhdBox(1000),
			hdlrBox("text"),
			mp4BoxBytes("minf", stbl),
		)),
	))
	file := slicesConcat(ftyp, mdat, mp4BoxBytes("moov", slicesConcat(audioTrack, chapTrack)))

	got := ParseEmbeddedChapters(bytes.NewReader(file), int64(len(file)))
	want := []Chapter{
		{Start: 0, Title: "Intro"},
		{Start: 60, Title: "Suite", URL: "https://example.org/suite"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("QuickTime chapters = %+v\nwant %+v", got, want)
	}
}

func TestMarshalAndParseChaptersRoundTrip(t *testing.T) {
	in := []Chapter{{Start: 0, Title: "Un"}, {Start: 42.5, Title: "Deux", URL: "https://example.org/2"}}
	raw, err := MarshalChapters(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseChapters(raw)
	if err != nil || !reflect.DeepEqual(got, in) {
		t.Fatalf("roundtrip = %+v, %v, want %+v", got, err, in)
	}
	empty, err := MarshalChapters(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ParseChapters(empty); err != nil || len(got) != 0 {
		t.Fatalf("empty roundtrip = %+v, %v", got, err)
	}
}

func TestParseEmbeddedChaptersIgnoresGarbageAndTruncatedInput(t *testing.T) {
	for _, sample := range [][]byte{
		nil,
		[]byte("short"),
		[]byte("OggS\x00\x02not-id3-or-mp4"),
		[]byte("ID3\x03\x00\x00\x00\x00\x00\x7fCHAP\x00\x00\x00\x10broken"),
		[]byte("\x00\x00\x00\x08ftyp\x00\x00\x00\x01moov\xff\xff"),
	} {
		if got := ParseEmbeddedChapters(bytes.NewReader(sample), int64(len(sample))); len(got) != 0 {
			t.Errorf("sample %q produced chapters %+v", sample, got)
		}
	}
}

// --- test builders ---

func slicesConcat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func writeSyncsafe32(n uint32) []byte {
	return []byte{byte((n >> 21) & 0x7F), byte((n >> 14) & 0x7F), byte((n >> 7) & 0x7F), byte(n & 0x7F)}
}

func id3Tag(major, flags byte, body []byte) []byte {
	var out bytes.Buffer
	out.WriteString("ID3")
	out.Write([]byte{major, 0, flags})
	out.Write(writeSyncsafe32(uint32(len(body))))
	out.Write(body)
	return out.Bytes()
}

func id3Frame(major byte, id string, body []byte) []byte {
	var out bytes.Buffer
	out.WriteString(id)
	if major == 4 {
		out.Write(writeSyncsafe32(uint32(len(body))))
	} else {
		var sz [4]byte
		binary.BigEndian.PutUint32(sz[:], uint32(len(body)))
		out.Write(sz[:])
	}
	out.Write([]byte{0, 0})
	out.Write(body)
	return out.Bytes()
}

func id3CHAP(elemID string, startMS, endMS uint32, subframes ...[]byte) []byte {
	var out bytes.Buffer
	out.WriteString(elemID)
	out.WriteByte(0)
	var times [16]byte
	binary.BigEndian.PutUint32(times[0:4], startMS)
	binary.BigEndian.PutUint32(times[4:8], endMS)
	binary.BigEndian.PutUint32(times[8:12], 0xFFFFFFFF)
	binary.BigEndian.PutUint32(times[12:16], 0xFFFFFFFF)
	out.Write(times[:])
	for _, sf := range subframes {
		out.Write(sf)
	}
	return out.Bytes()
}

func id3CTOC(elemID string, top bool, children ...string) []byte {
	var out bytes.Buffer
	out.WriteString(elemID)
	out.WriteByte(0)
	flags := byte(0x01)
	if top {
		flags |= 0x02
	}
	out.WriteByte(flags)
	out.WriteByte(byte(len(children)))
	for _, c := range children {
		out.WriteString(c)
		out.WriteByte(0)
	}
	return out.Bytes()
}

func encodeUTF16LE(s string) []byte {
	var out []byte
	for _, r := range s {
		out = binary.LittleEndian.AppendUint16(out, uint16(r))
	}
	return out
}

func mp4BoxBytes(kind string, payload []byte) []byte {
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[0:4], uint32(8+len(payload)))
	copy(hdr[4:8], kind)
	return append(hdr[:], payload...)
}

func writeNeroEntry(b *bytes.Buffer, ticks uint64, title string) {
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], ticks)
	b.Write(ts[:])
	b.WriteByte(byte(len(title)))
	b.WriteString(title)
}

func tkhdBox(trackID uint32) []byte {
	body := make([]byte, 84)
	binary.BigEndian.PutUint32(body[12:16], trackID)
	return mp4BoxBytes("tkhd", body)
}

func mdhdBox(timescale uint32) []byte {
	body := make([]byte, 24)
	binary.BigEndian.PutUint32(body[12:16], timescale)
	return mp4BoxBytes("mdhd", body)
}

func hdlrBox(handler string) []byte {
	body := make([]byte, 24)
	copy(body[8:12], handler)
	return mp4BoxBytes("hdlr", body)
}

func sttsBox(entries [][2]uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte{0, 0, 0, 0})
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(entries))))
	for _, e := range entries {
		out.Write(binary.BigEndian.AppendUint32(nil, e[0]))
		out.Write(binary.BigEndian.AppendUint32(nil, e[1]))
	}
	return mp4BoxBytes("stts", out.Bytes())
}

func stscBox(firstChunk, samplesPerChunk uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte{0, 0, 0, 0})
	out.Write(binary.BigEndian.AppendUint32(nil, 1))
	out.Write(binary.BigEndian.AppendUint32(nil, firstChunk))
	out.Write(binary.BigEndian.AppendUint32(nil, samplesPerChunk))
	out.Write(binary.BigEndian.AppendUint32(nil, 1))
	return mp4BoxBytes("stsc", out.Bytes())
}

func stszBox(sizes ...uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte{0, 0, 0, 0})
	out.Write(binary.BigEndian.AppendUint32(nil, 0))
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(sizes))))
	for _, s := range sizes {
		out.Write(binary.BigEndian.AppendUint32(nil, s))
	}
	return mp4BoxBytes("stsz", out.Bytes())
}

func stcoBox(offsets ...uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte{0, 0, 0, 0})
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(offsets))))
	for _, o := range offsets {
		out.Write(binary.BigEndian.AppendUint32(nil, o))
	}
	return mp4BoxBytes("stco", out.Bytes())
}

func qtTextSample(title, link string) []byte {
	var out bytes.Buffer
	out.Write(binary.BigEndian.AppendUint16(nil, uint16(len(title))))
	out.WriteString(title)
	if link != "" {
		href := make([]byte, 7+len(link))
		href[6] = byte(len(link))
		copy(href[7:], link)
		out.Write(mp4BoxBytes("href", href))
	}
	return out.Bytes()
}

// hugeBox is an MP4 box whose 64-bit size is close to the largest number there is.
func hugeBox(kind string) []byte {
	b := make([]byte, 16)
	binary.BigEndian.PutUint32(b[0:4], 1)
	copy(b[4:8], kind)
	binary.BigEndian.PutUint64(b[8:16], 1<<63-1)
	return b
}

func TestAnMP4BoxLargerThanTheFileIsIgnored(t *testing.T) {
	ftyp := mp4BoxBytes("ftyp", []byte("M4A \x00\x00\x00\x00"))
	for name, file := range map[string][]byte{
		"inside moov": append(bytes.Clone(ftyp), mp4BoxBytes("moov", append(mp4BoxBytes("free", nil), hugeBox("udta")...))...),
		"at the root": append(bytes.Clone(ftyp), hugeBox("moov")...),
	} {
		t.Run(name, func(t *testing.T) {
			if got := ParseEmbeddedChapters(bytes.NewReader(file), int64(len(file))); got != nil {
				t.Errorf("chapters = %+v, want none", got)
			}
		})
	}
}

// panickingReader stands for any fault of the parser on a file nobody thought of.
type panickingReader struct{}

func (panickingReader) ReadAt([]byte, int64) (int, error) { panic("index out of range") }

func TestAFaultOfTheParserDoesNotStopTheServer(t *testing.T) {
	if got := ParseEmbeddedChapters(panickingReader{}, 100); got != nil {
		t.Errorf("chapters = %+v, want none", got)
	}
}

// FuzzParseEmbeddedChapters looks for a file that makes the parser fail: the files come from the hosts of the
// podcasts. It reaches the parser below ParseEmbeddedChapters, which hides its faults.
func FuzzParseEmbeddedChapters(f *testing.F) {
	ftyp := mp4BoxBytes("ftyp", []byte("M4A \x00\x00\x00\x00"))
	chpl := mp4BoxBytes("chpl", append([]byte{1, 0, 0, 0, 0, 0, 0, 0, 1}, append(make([]byte, 8), 3, 'a', 'b', 'c')...))
	f.Add(append(bytes.Clone(ftyp), mp4BoxBytes("moov", mp4BoxBytes("udta", chpl))...))
	f.Add(append(bytes.Clone(ftyp), mp4BoxBytes("moov", append(mp4BoxBytes("free", nil), hugeBox("udta")...))...))
	chap := append([]byte("CHAP\x00\x00\x00\x20\x00\x00ch1\x00"), make([]byte, 92)...)
	f.Add(append([]byte("ID3\x03\x00\x00\x00\x00\x00\x40"), chap...))
	f.Add(append([]byte("ID3\x04\x00\x00\x00\x00\x00\x40"), chap...))
	f.Fuzz(func(t *testing.T, data []byte) { parseEmbeddedChapters(bytes.NewReader(data), int64(len(data))) })
}
