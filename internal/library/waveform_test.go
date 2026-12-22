package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/waveform"
)

// loudMP3 is an MP3 of 13 seconds, calm then loud. The frames say how loud they are, and hold nothing else.
func loudMP3() []byte {
	frame := func(gain uint64) []byte {
		f := make([]byte, 417)
		copy(f, []byte{0xff, 0xfb, 0x90, 0xc0}) // MPEG 1, layer III, 128 kb/s, 44.1 kHz, mono
		// After 18 bits: the size of the sound (12 bits), the pairs of values (9), the gain (8), 5 bits left at zero, a table (5).
		sound := uint64(900)<<27 | 120<<18 | gain<<10 | 13
		binary.BigEndian.PutUint64(f[4:], sound<<(64-18-39))
		return f
	}
	return slices.Concat(bytes.Repeat(frame(150), 250), bytes.Repeat(frame(190), 250))
}

func waveformOf(t *testing.T, l *Library, id int64) (*httptest.ResponseRecorder, []int, error) {
	t.Helper()
	w, err := get(t, func(w http.ResponseWriter, r *http.Request) error { return l.ServeWaveform(w, r, id) })
	if err != nil {
		if len(w.Header()) > 0 || w.Body.Len() > 0 {
			t.Errorf("something was sent with the error: %v %q", w.Header(), w.Body)
		}
		return w, nil, err
	}
	var got struct{ Levels []int }
	check(t, json.Unmarshal(w.Body.Bytes(), &got))
	return w, got.Levels, nil
}

// kept lists the files of the folder of the shapes.
func kept(t *testing.T, l *Library) []string {
	t.Helper()
	entries, err := os.ReadDir(l.WaveformDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// spoil replaces what an audio file holds, but neither its date nor its size: from then on, reading it is an error.
func spoil(t *testing.T, audio string) {
	t.Helper()
	info, err := os.Stat(audio)
	check(t, err)
	check(t, os.WriteFile(audio, make([]byte, info.Size()), 0o644))
	check(t, os.Chtimes(audio, info.ModTime(), info.ModTime()))
}

func TestTheShapeOfTheSoundIsWorkedOutOnceThenKept(t *testing.T) {
	l, downloaded, _ := newLibrary(t)
	audio := l.Files.Path("pod/2.mp3")
	write(t, l, "pod/2.mp3", loudMP3())
	w, levels, err := waveformOf(t, l, downloaded)
	check(t, err)
	if len(levels) != waveform.Count || levels[10] != 0 || levels[200] != 100 {
		t.Fatalf("levels = %v, want %d of them, calm then loud", levels, waveform.Count)
	}
	if h := w.Header(); w.Code != http.StatusOK || h.Get("Content-Type") != "application/json" || h.Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("answer = %d %v", w.Code, h)
	}
	if files := kept(t, l); len(files) != 1 {
		t.Fatalf("files kept = %v, want one and nothing temporary", files)
	}

	spoil(t, audio)
	if _, again, err := waveformOf(t, l, downloaded); err != nil || !slices.Equal(again, levels) {
		t.Errorf("second request = %v, %v, want what was kept", again, err)
	}

	// A file that changed is read again.
	check(t, os.Chtimes(audio, day, day))
	if _, _, err := waveformOf(t, l, downloaded); !errors.Is(err, ErrNoWaveform) {
		t.Errorf("the audio changed: error = %v, want ErrNoWaveform", err)
	}
}

func TestOnlyADownloadedMP3HasAShape(t *testing.T) {
	l, downloaded, pending := newLibrary(t) // its audio is five letters
	for name, id := range map[string]int64{"another format": downloaded, "not downloaded": pending} {
		if _, _, err := waveformOf(t, l, id); !errors.Is(err, ErrNoWaveform) {
			t.Errorf("%s: error = %v, want ErrNoWaveform", name, err)
		}
	}
	if files := kept(t, l); len(files) != 0 {
		t.Errorf("files kept = %v, want none", files)
	}
	// A file that should be there and is not is a problem of the disk: the answer may be better later.
	check(t, os.Remove(l.Files.Path("pod/2.mp3")))
	if _, _, err := waveformOf(t, l, downloaded); !errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrNoWaveform) {
		t.Errorf("no file: error = %v, want the one of the disk", err)
	}
}

func TestARequestThatWaitedForAnotherDoesNotReadTheFileAgain(t *testing.T) {
	l, downloaded, _ := newLibrary(t)
	write(t, l, "pod/2.mp3", loudMP3())
	_, levels, err := waveformOf(t, l, downloaded)
	check(t, err)
	file := filepath.Join(l.WaveformDir, kept(t, l)[0])
	shape, err := os.ReadFile(file)
	check(t, err)
	check(t, os.Remove(file))
	spoil(t, l.Files.Path("pod/2.mp3"))

	l.drawing <- struct{}{} // somebody is reading an episode
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, got, err := waveformOf(t, l, downloaded); err != nil || !slices.Equal(got, levels) {
				t.Errorf("a request that waited = %v, %v", got, err)
			}
		})
	}
	time.Sleep(50 * time.Millisecond) // the three of them find nothing kept, and wait
	if files := kept(t, l); len(files) != 0 {
		t.Fatalf("files kept = %v while another episode is being read", files)
	}
	check(t, os.WriteFile(file, shape, 0o644)) // it was the same one, which now has its shape
	<-l.drawing
	wg.Wait()
}

func TestNobodyWaitsForAShapeAfterLeaving(t *testing.T) {
	l, downloaded, _ := newLibrary(t)
	write(t, l, "pod/2.mp3", loudMP3())
	l.drawing <- struct{}{} // somebody is reading an episode, for a long time
	ctx, leave := context.WithCancel(t.Context())
	left := make(chan error, 1)
	go func() {
		left <- l.ServeWaveform(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil).WithContext(ctx), downloaded)
	}()
	time.Sleep(50 * time.Millisecond) // it finds nothing kept, and waits
	leave()
	select {
	case err := <-left:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the request still waits for somebody who left")
	}
	<-l.drawing
	if files := kept(t, l); len(files) != 0 {
		t.Errorf("files kept = %v for somebody who left", files)
	}
}
