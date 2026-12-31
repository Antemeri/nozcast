package downloader

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

var (
	start = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	jpeg  = []byte("\xff\xd8\xff\xe0 jpeg")
	// audio starts like an MP3 file; every byte differs from its neighbours, so that a bad resume shows.
	audio = append([]byte("ID3\x03\x00\x00\x00\x00\x00\x00"), pattern(200_000, 1)...)
)

func pattern(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7) + byte(i/256) + seed
	}
	return b
}

// host is a fake podcast host. Audio handlers can be replaced per path.
type host struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	handlers map[string]http.HandlerFunc
}

func newHost(t *testing.T) *host {
	h := &host{handlers: map[string]http.HandlerFunc{}}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.requests = append(h.requests, r)
		handler := h.handlers[r.URL.Path]
		h.mu.Unlock()
		switch {
		case handler != nil:
			handler(w, r)
		case strings.HasSuffix(r.URL.Path, ".jpg"):
			w.Write(jpeg)
		default:
			serveAudio(w, r, audio, `"v1"`)
		}
	}))
	t.Cleanup(h.Close)
	return h
}

func (h *host) handle(path string, f http.HandlerFunc) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.handlers[path] = f
}

// seen returns the requests received for a path.
func (h *host) seen(path string) (rs []*http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.requests {
		if r.URL.Path == path {
			rs = append(rs, r)
		}
	}
	return rs
}

// serveAudio handles Range and If-Range like a real host.
func serveAudio(w http.ResponseWriter, r *http.Request, content []byte, etag string) {
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("ETag", etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

// cutAfter promises the whole content but closes the connection after n bytes.
func cutAfter(n int, etag string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Length", fmt.Sprint(len(audio)))
		w.Write(audio[:n])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
}

type fixture struct {
	t     *testing.T
	host  *host
	db    *store.Store
	root  string
	files *downloads.Folder
	d     *Downloader
	now   time.Time

	podcastID  int64
	episodeIDs []int64 // newest first
}

// newFixture has one podcast with n episodes, /n.mp3 being the newest, all asked for.
func newFixture(t *testing.T, n int) *fixture {
	t.Helper()
	f := newUnqueuedFixture(t, n)
	f.queue(f.episodeIDs...)
	return f
}

func (f *fixture) queue(ids ...int64) {
	f.t.Helper()
	if err := f.db.QueueDownloads(f.t.Context(), ids...); err != nil {
		f.t.Fatal(err)
	}
}

// newUnqueuedFixture is the same, with nothing asked for yet.
func newUnqueuedFixture(t *testing.T, n int) *fixture {
	t.Helper()
	f := &fixture{t: t, host: newHost(t), root: t.TempDir(), now: start}
	var err error
	if f.db, err = store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Close() })

	var eps []store.Episode
	for i := 1; i <= n; i++ {
		eps = append(eps, store.Episode{
			Identity: fmt.Sprint("id", i), Title: fmt.Sprint("Episode ", i), PublishedAt: start.Add(time.Duration(i-n) * time.Hour),
			EnclosureURL: fmt.Sprintf("%s/%d.mp3", f.host.URL, i), EnclosureType: "audio/mpeg",
			EnclosureLength: 42, // hosts often announce a wrong length
			ImageURL:        fmt.Sprintf("%s/%d.jpg", f.host.URL, i),
		})
	}
	saved, err := f.db.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://x.example/feed", Title: "Pod", ImageURL: f.host.URL + "/cover.jpg"}, eps, start)
	if err != nil {
		t.Fatal(err)
	}
	f.podcastID, f.episodeIDs = saved.PodcastID, saved.AddedIDs // newest first
	f.files = downloads.New(f.root)
	if err := f.files.Mark(); err != nil {
		t.Fatal(err)
	}
	f.d = New(f.db, f.files, slog.New(slog.DiscardHandler), Options{UserAgent: "Nozcast/test", MinFreeBytes: 1000})
	// Local test server runs on 127.0.0.1, which the production client refuses.
	f.d.audio = &http.Client{CheckRedirect: checkAudioRedirect}
	f.d.images = feeds.NewClient("Nozcast/test")
	f.d.now = func() time.Time { return f.now }
	f.d.freeBytes = func() (int64, error) { return 1 << 40, nil }
	return f
}

func (f *fixture) runOnce() {
	f.t.Helper()
	if _, err := f.d.RunOnce(f.t.Context()); err != nil {
		f.t.Fatalf("RunOnce() error = %v", err)
	}
}

// newest returns the download of the newest episode.
func (f *fixture) newest() store.Download {
	f.t.Helper()
	ds, err := f.db.ListDownloads(context.Background())
	if err != nil || len(ds) == 0 {
		f.t.Fatalf("ListDownloads() = %v, %v", ds, err)
	}
	return ds[0]
}

// downloaded returns the names of the files whose name ends with suffix.
func (f *fixture) downloaded(suffix string) (names []string) {
	f.t.Helper()
	filepath.WalkDir(f.root, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.HasSuffix(path, suffix) {
			rel, _ := filepath.Rel(f.root, path)
			names = append(names, rel)
		}
		return nil
	})
	return names
}

func (f *fixture) wantAudio(want []byte) {
	f.t.Helper()
	d := f.newest()
	if d.Status != store.DownloadDone {
		f.t.Fatalf("status = %s (%s), want done", d.Status, d.LastError)
	}
	got, err := os.ReadFile(f.files.Path(d.AudioPath))
	if err != nil {
		f.t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		f.t.Errorf("audio differs: %d bytes, want %d", len(got), len(want))
	}
	sum := sha256.Sum256(want)
	if d.Size != int64(len(want)) || d.SHA256 != hex.EncodeToString(sum[:]) {
		f.t.Errorf("size = %d, sha256 = %s, want those of the content", d.Size, d.SHA256)
	}
	if left := f.downloaded(downloads.PartSuffix); len(left) != 0 {
		f.t.Errorf("unfinished files left: %v", left)
	}
	if left := f.downloaded(downloads.ValidatorSuffix); len(left) != 0 {
		f.t.Errorf("validators left: %v", left)
	}
}

func TestDownloadWritesEverything(t *testing.T) {
	f := newFixture(t, 1)
	f.runOnce()
	f.wantAudio(audio)

	d := f.newest()
	if d.AudioPath != "pod/2026/2026-12-16 - Episode 1.mp3" || !d.CompletedAt.Equal(start) || d.LastError != "" {
		t.Errorf("download = %+v", d)
	}
	for _, name := range []string{"pod/podcast.json", "pod/cover.jpg", "pod/2026/2026-12-16 - Episode 1.jpg"} {
		if _, err := os.Stat(f.files.Path(name)); err != nil {
			t.Error(err)
		}
	}
	b, err := os.ReadFile(f.files.Path("pod/2026/2026-12-16 - Episode 1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		ImageFile string              `json:"image_file"`
		Audio     downloads.AudioFile `json:"audio"`
	}
	if err := json.Unmarshal(b, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Audio.File != "2026-12-16 - Episode 1.mp3" || meta.Audio.SHA256 != d.SHA256 || meta.ImageFile != "2026-12-16 - Episode 1.jpg" {
		t.Errorf("metadata = %+v", meta)
	}
	if got := f.host.seen("/1.mp3")[0].UserAgent(); got != "Nozcast/test" {
		t.Errorf("User-Agent = %q", got)
	}
	if n, err := f.d.RunOnce(t.Context()); n != 0 || err != nil {
		t.Errorf("second RunOnce() = %d, %v, want nothing to do", n, err)
	}
}

func TestOnlyTheQueuedEpisodesAreRequested(t *testing.T) {
	f := newUnqueuedFixture(t, 8)
	f.queue(f.episodeIDs[:5]...) // the five newest: nothing downloads what nobody asked for
	f.runOnce()
	f.runOnce()

	if got := len(f.downloaded(".mp3")); got != 5 {
		t.Errorf("%d audio files, want 5", got)
	}
	for i := 1; i <= 8; i++ {
		want := 1
		if i <= 3 {
			want = 0
		}
		if got := len(f.host.seen(fmt.Sprintf("/%d.mp3", i))); got != want {
			t.Errorf("episode %d requested %d times, want %d", i, got, want)
		}
	}
}

func TestInterruptedDownloadResumes(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.mp3", cutAfter(150_000, `"v1"`))
	f.runOnce()
	d := f.newest()
	if d.Status != store.DownloadPending || d.Attempts != 1 || !d.NextAttemptAt.Equal(start.Add(time.Minute)) || d.LastError == "" {
		t.Fatalf("after the cut: %+v, want a retry in one minute", d)
	}
	if got := f.downloaded(".mp3"); len(got) != 0 {
		t.Fatalf("incomplete audio downloaded: %v", got)
	}

	f.host.handle("/1.mp3", nil)
	f.now = start.Add(time.Minute)
	f.runOnce()
	f.wantAudio(audio)
	last := f.host.seen("/1.mp3")[1]
	if last.Header.Get("Range") == "" || last.Header.Get("Range") == "bytes=0-" || last.Header.Get("If-Range") != `"v1"` {
		t.Errorf("Range = %q, If-Range = %q, want a conditional resume", last.Header.Get("Range"), last.Header.Get("If-Range"))
	}
}

func TestFileChangedSinceTheInterruptionStartsOver(t *testing.T) {
	changed := append(bytes.Clone(audio[:10]), pattern(180_000, 99)...)
	hosts := map[string]http.HandlerFunc{
		"host honours If-Range": func(w http.ResponseWriter, r *http.Request) { serveAudio(w, r, changed, `"v2"`) },
		"host ignores If-Range": func(w http.ResponseWriter, r *http.Request) {
			r.Header.Del("If-Range")
			serveAudio(w, r, changed, `"v2"`)
		},
	}
	for name, handler := range hosts {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 1)
			f.host.handle("/1.mp3", cutAfter(150_000, `"v1"`))
			f.runOnce()
			f.host.handle("/1.mp3", handler)
			f.now = start.Add(time.Minute)
			f.runOnce()
			f.wantAudio(changed)
		})
	}
}

func TestNoResumeWithoutValidator(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.mp3", cutAfter(150_000, `W/"weak"`))
	f.runOnce()
	f.host.handle("/1.mp3", nil)
	f.now = start.Add(time.Minute)
	f.runOnce()
	f.wantAudio(audio)
	if got := f.host.seen("/1.mp3")[1].Header.Get("Range"); got != "" {
		t.Errorf("Range = %q, want none", got)
	}
}

func TestCompletePartFileFromACrash(t *testing.T) {
	// The server stopped between the last byte and the rename: the host answers 416 to the resume.
	f := newFixture(t, 1)
	d := f.newest()
	base, err := f.files.Reserve("pod", d.Episode)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f.files.Path(base+downloads.PartSuffix), audio, 0o644)
	os.WriteFile(f.files.Path(base+downloads.ValidatorSuffix), []byte(`"v1"`), 0o644)
	f.runOnce()
	f.wantAudio(audio)
}

func TestRejectsWebPageInsteadOfAudio(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg") // the header lies
		io.WriteString(w, "<!DOCTYPE html><html>Please log in</html>")
	})
	f.runOnce()
	if d := f.newest(); d.Status != store.DownloadPending || d.Attempts != 1 || !strings.Contains(d.LastError, "text/html") {
		t.Errorf("download = %+v, want a failed attempt naming text/html", d)
	}
	if got := append(f.downloaded(".mp3"), f.downloaded(downloads.PartSuffix)...); len(got) != 0 {
		t.Errorf("files kept: %v", got)
	}
}

func TestGivesUpAfterTheLastRetry(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.mp3", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	for i, delay := range []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour} {
		f.runOnce()
		d := f.newest()
		if d.Status != store.DownloadPending || d.Attempts != i+1 || !d.NextAttemptAt.Equal(f.now.Add(delay)) {
			t.Fatalf("attempt %d: %+v, want a retry after %v", i+1, d, delay)
		}
		f.now = d.NextAttemptAt
	}
	f.runOnce()
	if d := f.newest(); d.Status != store.DownloadFailed || !strings.Contains(d.LastError, "404") {
		t.Errorf("after the last retry: %+v, want failed with 404", d)
	}
}

func TestLowDiskSpacePausesDownloads(t *testing.T) {
	for name, free := range map[string]int64{"already low": 999, "too low for this file": 1000 + int64(len(audio)) - 1} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 1)
			f.d.freeBytes = func() (int64, error) { return free, nil }
			if _, err := f.d.RunOnce(t.Context()); err == nil || !strings.Contains(err.Error(), "free space") {
				t.Errorf("error = %v, want it to mention free space", err)
			}
			if d := f.newest(); d.Attempts != 0 || d.Status != store.DownloadPending {
				t.Errorf("download = %+v, want it untouched", d)
			}
			if got := f.downloaded(".mp3"); len(got) != 0 {
				t.Errorf("audio downloaded: %v", got)
			}
		})
	}
}

func TestMissingDownloadsFolderStopsDownloads(t *testing.T) {
	f := newFixture(t, 1)
	f.files = downloads.New(t.TempDir())
	f.d = New(f.db, f.files, slog.New(slog.DiscardHandler), Options{})
	if _, err := f.d.RunOnce(t.Context()); err == nil {
		t.Error("RunOnce() error = nil, want an error")
	}
	if got := len(f.host.seen("/1.mp3")); got != 0 {
		t.Errorf("%d audio requests, want none", got)
	}
}

func TestDownloadedAudioIsNotDownloadedAgain(t *testing.T) {
	f := newFixture(t, 1)
	f.runOnce()
	if err := f.db.RetryDownload(t.Context(), f.newest().Episode.ID); err != nil {
		t.Fatal(err)
	}
	f.runOnce()
	f.wantAudio(audio)
	if got := len(f.host.seen("/1.mp3")); got != 1 {
		t.Errorf("%d audio requests, want 1", got)
	}
}

func TestMissingImageDoesNotBlockTheAudio(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.jpg", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	f.runOnce()
	f.wantAudio(audio)
	if d := f.newest(); !strings.Contains(d.LastError, "image") {
		t.Errorf("last error = %q, want it to mention the image", d.LastError)
	}

	f.host.handle("/1.jpg", nil)
	if err := f.db.RetryDownload(t.Context(), f.newest().Episode.ID); err != nil {
		t.Fatal(err)
	}
	f.runOnce()
	if d := f.newest(); d.LastError != "" || len(f.downloaded("Episode 1.jpg")) != 1 {
		t.Errorf("after a retry: %+v, want the image", d)
	}
}

func TestStalledDownloadFails(t *testing.T) {
	f := newFixture(t, 1)
	f.d.idleTimeout = 50 * time.Millisecond
	f.host.handle("/1.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(audio)))
		w.Write(audio[:1000])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	f.runOnce()
	if d := f.newest(); d.Attempts != 1 || !strings.Contains(d.LastError, "no data") {
		t.Errorf("download = %+v, want a failed attempt for lack of data", d)
	}
}

func TestRunStopsWithoutCountingAFailure(t *testing.T) {
	f := newFixture(t, 1)
	started := make(chan struct{})
	f.host.handle("/1.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(audio)))
		w.Write(audio[:1000])
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	})
	ctx, stop := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() { f.d.Run(ctx); close(finished) }()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no download started")
	}
	stop()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not stop")
	}
	if d := f.newest(); d.Attempts != 0 || d.Status != store.DownloadPending {
		t.Errorf("download = %+v, want it untouched", d)
	}
}

func TestAudioExtension(t *testing.T) {
	tests := []struct {
		url   string
		types []string
		want  string
	}{
		{"https://x.example/a.M4A?token=1", []string{"audio/mpeg"}, ".m4a"},
		{"https://x.example/download", []string{"", "audio/x-m4a; charset=binary"}, ".m4a"},
		{"https://x.example/play.php", []string{"application/octet-stream", "audio/mpeg"}, ".mp3"},
		{"https://x.example/a", []string{"audio/ogg"}, ".ogg"},
		{"https://x.example/a", nil, ".mp3"},
	}
	for _, tt := range tests {
		if got := audioExtension(tt.url, tt.types...); got != tt.want {
			t.Errorf("audioExtension(%q, %q) = %q, want %q", tt.url, tt.types, got, tt.want)
		}
	}
}

func TestAFolderThatCannotBeWrittenDoesNotStopTheOtherPodcasts(t *testing.T) {
	f := newFixture(t, 1)
	saved, err := f.db.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://x.example/bad", Title: "Bad"},
		[]store.Episode{{Identity: "b", Title: "B", PublishedAt: start, EnclosureURL: f.host.URL + "/1.mp3", EnclosureType: "audio/mpeg"}}, start)
	if err != nil {
		t.Fatal(err)
	}
	// Stands for a folder owned by somebody else: the tests may run as root, who ignores permissions.
	if err := os.WriteFile(filepath.Join(f.root, "bad"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.queue(saved.AddedIDs...)
	if n, err := f.d.RunOnce(t.Context()); n != 2 || err != nil {
		t.Errorf("RunOnce() = %d, %v, want the two downloads handled", n, err)
	}
	ds, err := f.db.ListDownloads(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		want := store.Download{Status: store.DownloadDone}
		if d.Episode.PodcastID == saved.PodcastID {
			want = store.Download{Status: store.DownloadPending, Attempts: 1}
		}
		if d.Status != want.Status || d.Attempts != want.Attempts || (d.LastError == "") != (want.Attempts == 0) {
			t.Errorf("%s: %s after %d failures (%q), want %s after %d", d.Episode.Title, d.Status, d.Attempts, d.LastError, want.Status, want.Attempts)
		}
	}
}

// A host may answer a resume with less than what is left, and say so: the file is not complete yet.
func TestAResumeShorterThanAskedIsNotComplete(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.mp3", cutAfter(50_000, `"v1"`))
	f.runOnce()
	f.host.handle("/1.mp3", func(w http.ResponseWriter, r *http.Request) {
		var from int
		fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, from+9_999, len(audio)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(audio[from : from+10_000])
	})
	f.now = start.Add(time.Minute)
	f.runOnce()
	if d := f.newest(); d.Status != store.DownloadPending || d.LastError == "" {
		t.Fatalf("after a short resume: %+v, want another try", d)
	}
	if got := f.downloaded(".mp3"); len(got) != 0 {
		t.Fatalf("incomplete audio downloaded: %v", got)
	}

	f.host.handle("/1.mp3", nil)
	f.now = start.Add(24 * time.Hour)
	f.runOnce()
	f.wantAudio(audio)
	if got := f.host.seen("/1.mp3")[2].Header.Get("Range"); got != "bytes=60000-" {
		t.Errorf("Range = %q, want to go on from what was received", got)
	}
}

// Without the size of the whole file, nothing tells that a resume reached the end of it.
func TestAResumeThatDoesNotTellTheWholeSizeStartsOver(t *testing.T) {
	f := newFixture(t, 1)
	f.host.handle("/1.mp3", cutAfter(50_000, `"v1"`))
	f.runOnce()
	f.host.handle("/1.mp3", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "" {
			serveAudio(w, r, audio, `"v1"`)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Range", "bytes 50000-59999/*")
		w.WriteHeader(http.StatusPartialContent)
		w.Write(audio[50_000:60_000])
	})
	f.now = start.Add(time.Minute)
	f.runOnce()
	f.wantAudio(audio)
}
