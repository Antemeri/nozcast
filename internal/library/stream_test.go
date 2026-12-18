package library

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/relay"
	"github.com/Antemeri/nozcast/internal/store"
)

// podcastHost is a host of podcasts: audio and pictures, with a count of what it is asked.
type podcastHost struct {
	srv  *httptest.Server
	mu   sync.Mutex
	hits map[string]int
}

func newPodcastHost(t *testing.T) *podcastHost {
	t.Helper()
	h := &podcastHost{hits: map[string]int{}}
	big := picture(t, 1000)
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.hits[r.URL.Path]++
		h.mu.Unlock()
		switch r.URL.Path {
		case "/ep.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			http.ServeContent(w, r, "ep.mp3", time.Time{}, bytes.NewReader([]byte("0123456789")))
		case "/own.jpg", "/cover.jpg":
			time.Sleep(20 * time.Millisecond) // long enough for several requests to meet
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(big)
		case "/odd.webp":
			w.Header().Set("Content-Type", "image/webp")
			_, _ = w.Write([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "))
		case "/page.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("<html>not a picture</html>"))
		case "/vector.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *podcastHost) asked(path string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hits[path]
}

// withHost makes episode "Un" of the library's podcast a streamed one, and gives pictures to the podcast and the episode.
func withHost(t *testing.T, l *Library, h *podcastHost, podcastImage, episodeImage string) (pending int64) {
	t.Helper()
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u", Title: "Pod", ImageURL: podcastImage}, []store.Episode{
		{Identity: "1", Title: "Un", PublishedAt: day, EnclosureURL: h.srv.URL + "/ep.mp3", ImageURL: episodeImage},
		{Identity: "2", Title: "Deux", PublishedAt: day.AddDate(0, 0, 1), EnclosureURL: "2"},
	}, day)
	check(t, err)
	eps, err := l.DB.ListEpisodes(t.Context(), res.PodcastID)
	check(t, err)
	return eps[1].ID
}

func TestServeAudioStreamsWhatWasNotDownloaded(t *testing.T) {
	l, _, pending := newLibrary(t)
	host := newPodcastHost(t)
	withHost(t, l, host, "", "")
	audio := func(id int64, rng string) (*httptest.ResponseRecorder, error) {
		r := httptest.NewRequest("GET", "/", nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		return w, l.ServeAudio(w, r, id)
	}
	w, err := audio(pending, "")
	if err != nil || w.Body.String() != "0123456789" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("streamed audio = %q, %q, %v", w.Body, w.Header().Get("Content-Type"), err)
	}
	if w, err = audio(pending, "bytes=5-"); err != nil || w.Code != http.StatusPartialContent || w.Body.String() != "56789" {
		t.Errorf("streamed range = %d %q, %v", w.Code, w.Body, err)
	}
}

func TestServeAudioWithoutAnyWayToGetIt(t *testing.T) {
	l, downloaded, pending := newLibrary(t) // the pending episode has no web address
	audio := func(id int64) error {
		return l.ServeAudio(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), id)
	}
	if err := audio(pending); !errors.Is(err, ErrNoFile) {
		t.Errorf("no address: error = %v, want ErrNoFile", err)
	}
	if err := audio(downloaded); err != nil {
		t.Errorf("downloaded: %v", err)
	}
}

func TestServeAudioWhenTheHostDoesNotGiveIt(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "v", Title: "Autre"}, []store.Episode{
		{Identity: "x", Title: "Perdu", PublishedAt: day, EnclosureURL: host.srv.URL + "/gone.mp3"},
	}, day)
	check(t, err)
	eps, err := l.DB.ListEpisodes(t.Context(), res.PodcastID)
	check(t, err)
	w := httptest.NewRecorder()
	if err := l.ServeAudio(w, httptest.NewRequest("GET", "/", nil), eps[0].ID); !errors.Is(err, relay.ErrUnavailable) || w.Body.Len() != 0 {
		t.Errorf("error = %v, %d bytes written, want ErrUnavailable and nothing", err, w.Body.Len())
	}
}

func episodeImage(t *testing.T, l *Library, id int64) (*httptest.ResponseRecorder, error) {
	t.Helper()
	w := httptest.NewRecorder()
	return w, l.ServeImage(w, httptest.NewRequest("GET", "/", nil), id, true)
}

// episodes returns the ID of the episodes of podcast 1 by title.
func episodes(t *testing.T, l *Library) map[string]int64 {
	t.Helper()
	list, err := l.DB.ListEpisodes(t.Context(), 1)
	check(t, err)
	ids := map[string]int64{}
	for _, e := range list {
		ids[e.Title] = e.ID
	}
	return ids
}

func TestEpisodeImageComesFromItsHost(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	own := withHost(t, l, host, host.srv.URL+"/cover.jpg", host.srv.URL+"/own.jpg")
	w, err := episodeImage(t, l, own)
	check(t, err)
	img, err := jpeg.Decode(w.Body)
	check(t, err)
	if img.Bounds().Dx() != thumbSize || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("image: %v %q %q", img.Bounds(), w.Header().Get("Content-Type"), w.Header().Get("Cache-Control"))
	}
	if _, err := episodeImage(t, l, own); err != nil {
		t.Fatal(err)
	}
	if host.asked("/own.jpg") != 1 || host.asked("/cover.jpg") != 0 {
		t.Errorf("host asked for own.jpg %d times and cover.jpg %d times, want 1 and 0: pictures are kept", host.asked("/own.jpg"), host.asked("/cover.jpg"))
	}
}

func TestEpisodeWithoutImageShowsTheCoverOfItsPodcast(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	withHost(t, l, host, host.srv.URL+"/cover.jpg", "")
	for title, id := range episodes(t, l) { // one is downloaded, the other not: neither has a picture of its own
		if w, err := episodeImage(t, l, id); err != nil || w.Body.Len() == 0 {
			t.Errorf("image of %q: %v", title, err)
		}
	}
	if host.asked("/cover.jpg") != 1 {
		t.Errorf("cover asked %d times, want 1 for all the episodes", host.asked("/cover.jpg"))
	}
	// A feed that repeats the cover on its episodes gives them no picture of their own.
	own := withHost(t, l, host, host.srv.URL+"/cover.jpg", host.srv.URL+"/cover.jpg")
	if _, err := episodeImage(t, l, own); err != nil || host.asked("/cover.jpg") != 1 {
		t.Errorf("repeated cover: error %v, asked %d times, want 1", err, host.asked("/cover.jpg"))
	}
}

func TestAPictureOnTheDiskComesBeforeTheOneOfTheFeed(t *testing.T) {
	l, downloaded, _ := newLibrary(t)
	host := newPodcastHost(t)
	withHost(t, l, host, host.srv.URL+"/cover.jpg", host.srv.URL+"/own.jpg")
	write(t, l, "pod/cover.jpg", picture(t, 600))
	write(t, l, "pod/2.jpg", []byte("saved with the episode"))
	if w, err := episodeImage(t, l, downloaded); err != nil || w.Body.String() != "saved with the episode" {
		t.Errorf("image of the downloaded episode = %q, %v", w.Body, err)
	}
	w := httptest.NewRecorder()
	check(t, l.ServeCover(w, httptest.NewRequest("GET", "/", nil), 1, false))
	if w.Body.Len() != len(picture(t, 600)) || host.asked("/cover.jpg") != 0 {
		t.Errorf("cover: %d bytes, host asked %d times, want the file on the disk and 0", w.Body.Len(), host.asked("/cover.jpg"))
	}
}

func TestCoverOfAPodcastNothingWasDownloadedFrom(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "w", Title: "Neuf", ImageURL: host.srv.URL + "/cover.jpg"}, nil, day)
	check(t, err) // no slug: it has no folder yet
	w := httptest.NewRecorder()
	if err := l.ServeCover(w, httptest.NewRequest("GET", "/", nil), res.PodcastID, true); err != nil || w.Body.Len() == 0 {
		t.Errorf("cover: %d bytes, %v", w.Body.Len(), err)
	}
	res, err = l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "x", Title: "Sans image"}, nil, day)
	check(t, err)
	if err := l.ServeCover(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), res.PodcastID, true); !errors.Is(err, ErrNoFile) {
		t.Errorf("no picture anywhere: error = %v, want ErrNoFile", err)
	}
}

func TestSeveralRequestsForOnePictureAskTheHostOnce(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	withHost(t, l, host, host.srv.URL+"/cover.jpg", "")
	id := episodes(t, l)["Un"]
	var wg sync.WaitGroup
	var failed atomic.Int32
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w, err := episodeImage(t, l, id); err != nil || w.Body.Len() == 0 {
				failed.Add(1)
			}
		}()
	}
	wg.Wait()
	if failed.Load() != 0 || host.asked("/cover.jpg") != 1 {
		t.Errorf("%d requests failed, host asked %d times, want 0 and 1", failed.Load(), host.asked("/cover.jpg"))
	}
}

func TestAHostThatDoesNotGiveAPictureIsLeftAloneForAWhile(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	withHost(t, l, host, host.srv.URL+"/absent.jpg", "")
	id := episodes(t, l)["Un"]
	for range 3 {
		if _, err := episodeImage(t, l, id); !errors.Is(err, ErrNoFile) {
			t.Errorf("error = %v, want ErrNoFile", err)
		}
	}
	if host.asked("/absent.jpg") != 1 {
		t.Errorf("host asked %d times, want 1", host.asked("/absent.jpg"))
	}
	later := time.Now().Add(2 * time.Hour)
	l.remote.now = func() time.Time { return later }
	_, _ = episodeImage(t, l, id)
	if host.asked("/absent.jpg") != 2 {
		t.Errorf("host asked %d times two hours later, want 2", host.asked("/absent.jpg"))
	}
}

func TestAKeptPictureIsAskedAgainWhenOldAndKeptIfTheHostFails(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	withHost(t, l, host, host.srv.URL+"/cover.jpg", "")
	id := episodes(t, l)["Un"]
	_, err := episodeImage(t, l, id)
	check(t, err)
	l.remote.now = func() time.Time { return time.Now().Add(30 * 24 * time.Hour) }
	if _, err := episodeImage(t, l, id); err != nil || host.asked("/cover.jpg") != 2 {
		t.Errorf("old picture: error %v, host asked %d times, want 2", err, host.asked("/cover.jpg"))
	}
	host.srv.Close() // the host is gone: the old picture still does the job
	l.remote.now = func() time.Time { return time.Now().Add(60 * 24 * time.Hour) }
	if w, err := episodeImage(t, l, id); err != nil || w.Body.Len() == 0 {
		t.Errorf("host gone: %d bytes, %v", w.Body.Len(), err)
	}
}

func TestOnlyPicturesAreKept(t *testing.T) {
	l, _, _ := newLibrary(t)
	host := newPodcastHost(t)
	for path, ok := range map[string]bool{"/odd.webp": true, "/page.jpg": false, "/vector.svg": false} {
		withHost(t, l, host, host.srv.URL+path, "")
		w, err := episodeImage(t, l, episodes(t, l)["Un"])
		switch {
		case ok && (err != nil || w.Header().Get("Content-Type") != "image/webp" || w.Body.Len() == 0):
			t.Errorf("%s: %q as %q, %v", path, w.Body, w.Header().Get("Content-Type"), err)
		case !ok && (!errors.Is(err, ErrNoFile) || w.Body.Len() != 0):
			t.Errorf("%s: error = %v, %d bytes sent, want ErrNoFile and nothing", path, err, w.Body.Len())
		}
	}
}

func TestKeptPicturesStayUnderALimit(t *testing.T) {
	r := newRemoteImages(t.TempDir(), "test")
	data := picture(t, 40)
	r.limit = int64(len(data)) * 5
	start := time.Now().Add(-time.Hour)
	var names []string
	for i := range 10 { // from the oldest to the newest
		file, err := r.files.WriteImage(fmt.Sprintf("%032x", i), data)
		check(t, err)
		check(t, os.Chtimes(r.files.Path(file), start.Add(time.Duration(i)*time.Minute), start.Add(time.Duration(i)*time.Minute)))
		names = append(names, file)
	}
	check(t, os.WriteFile(r.files.Path("notes.txt"), []byte("not a kept picture"), 0o644))
	check(t, os.WriteFile(r.files.Path(fmt.Sprintf("%032x.mp3", 99)), []byte("audio"), 0o644)) // nothing but pictures is ever removed

	r.trim()

	var left []string
	for _, name := range names {
		if _, err := os.Stat(r.files.Path(name)); err == nil {
			left = append(left, name)
		}
	}
	if len(left) == 0 || int64(len(left))*int64(len(data)) > r.limit {
		t.Fatalf("%d pictures left of 10, %d bytes each, limit %d", len(left), len(data), r.limit)
	}
	if left[len(left)-1] != names[9] || slicesContains(left, names[0]) {
		t.Errorf("left = %v: the oldest must go first and the newest stay", left)
	}
	for _, name := range []string{"notes.txt", fmt.Sprintf("%032x.mp3", 99)} {
		if _, err := os.Stat(r.files.Path(name)); err != nil {
			t.Errorf("%s was removed", name)
		}
	}
}

func slicesContains(list []string, name string) bool {
	for _, s := range list {
		if s == name {
			return true
		}
	}
	return false
}
