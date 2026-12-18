package localrss

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

const audio, public = "ID3 0123456789", "https://noz.example"

var day = time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)

// fixture is a downloads folder with podcast "Pod" (episodes 1 and 2 downloaded, 3 not) and podcast "Autre" (episode 4).
type fixture struct {
	t              *testing.T
	db             *store.Store
	root           string
	h              http.Handler
	log            bytes.Buffer
	token, another string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, root: t.TempDir()}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	f.check(err)
	t.Cleanup(func() { db.Close() })
	f.db = db
	log := slog.New(slog.NewTextHandler(&f.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.h = NewHandler(db, downloads.New(f.root), log, public)

	season := 2
	f.token = f.podcast(store.Podcast{FeedURL: "u1", Title: "Pod & <co>", Description: "<p>Desc</p>", Author: "A", Language: "fr", Link: "https://pod.example"}, "pod",
		store.Episode{Identity: "guid-1", Title: "Un « é » & <b>", Description: "<p>Notes</p>", PublishedAt: day, DurationSeconds: 3725, Type: "full", Season: &season,
			Link: "https://pod.example/1", EnclosureURL: "https://host.example/secret/1.mp3", EnclosureLength: 999, ImageURL: "https://host.example/1.jpg"},
		store.Episode{Identity: "guid-2", Title: "Deux", PublishedAt: day.AddDate(0, 0, 1), Type: "full", EnclosureURL: "https://host.example/2.mp3"},
		store.Episode{Identity: "guid-3", Title: "Pas archivé", PublishedAt: day, Type: "full", EnclosureURL: "https://host.example/3.mp3"})
	f.another = f.podcast(store.Podcast{FeedURL: "u2", Title: "Autre"}, "autre",
		store.Episode{Identity: "guid-1", Title: "Ailleurs", PublishedAt: day, Type: "full", EnclosureURL: "https://host.example/4.mp3"})
	f.write("pod/cover.jpg", "cover")
	f.write("pod/2026/1.jpg", "image 1")
	return f
}

func (f *fixture) check(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	path := filepath.Join(f.root, rel)
	f.check(os.MkdirAll(filepath.Dir(path), 0o755))
	f.check(os.WriteFile(path, []byte(content), 0o644))
}

// podcast saves a podcast whose episodes are downloaded, unless their title says otherwise.
func (f *fixture) podcast(p store.Podcast, slug string, eps ...store.Episode) (token string) {
	f.t.Helper()
	res, err := f.db.SavePodcast(f.t.Context(), p, eps, day)
	f.check(err)
	_, err = f.db.EnsureSlug(f.t.Context(), res.PodcastID, slug)
	f.check(err)
	saved, err := f.db.ListEpisodes(f.t.Context(), res.PodcastID)
	f.check(err)
	for _, e := range saved {
		if e.Title == "Pas archivé" {
			continue
		}
		base := slug + "/2026/" + strings.TrimPrefix(e.Identity, "guid-")
		f.write(base+".mp3", audio)
		f.check(f.db.SaveDownload(f.t.Context(), store.Download{Episode: e, Status: store.DownloadDone,
			BasePath: base, AudioPath: base + ".mp3", Size: int64(len(audio)), SHA256: "abc" + slug}))
	}
	token, err = f.db.FeedToken(f.t.Context(), res.PodcastID, false)
	f.check(err)
	return token
}

func (f *fixture) get(path string, header ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

func TestFeedCanBeReadBack(t *testing.T) {
	f := newFixture(t)
	w := f.get(FeedPath(f.token))
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/rss+xml") {
		t.Fatalf("status %d, type %q, want an RSS feed", w.Code, w.Header().Get("Content-Type"))
	}
	if strings.Contains(w.Body.String(), "host.example") {
		t.Error("the feed still points to the original host")
	}

	// Our own reader tells what a podcast app understands.
	feed, err := feeds.Parse(w.Body.Bytes())
	if err != nil {
		t.Fatalf("invalid feed: %v\n%s", err, w.Body)
	}
	base := public + "/rss/" + f.token
	p := feed.Podcast
	if p.Title != "Pod & <co>" || p.Description != "<p>Desc</p>" || p.Author != "A" || p.Language != "fr" || p.Link != "https://pod.example" || p.ImageURL != base+"/cover.jpg" {
		t.Errorf("podcast = %+v", p)
	}
	if len(feed.Episodes) != 2 {
		t.Fatalf("%d episodes, want the 2 downloaded ones", len(feed.Episodes))
	}
	e := feed.Episodes[0] // Parse sorts by date
	if e.GUID != "guid-1" || e.Title != "Un « é » & <b>" || e.Description != "<p>Notes</p>" || !e.PublishedAt.Equal(day) ||
		e.DurationSeconds != 3725 || e.Season == nil || *e.Season != 2 || e.Number != nil || e.Link != "https://pod.example/1" ||
		e.EnclosureType != "audio/mpeg" || e.EnclosureLength != int64(len(audio)) {
		t.Errorf("episode = %+v", e)
	}
	if e.EnclosureURL != base+"/1/audio.mp3" || e.ImageURL != base+"/1/image.jpg" {
		t.Errorf("audio at %q, image at %q", e.EnclosureURL, e.ImageURL)
	}
	if img := feed.Episodes[1].ImageURL; img != "" {
		t.Errorf("episode without image: image at %q, want none", img)
	}

	for url, want := range map[string]string{e.EnclosureURL: audio, e.ImageURL: "image 1", p.ImageURL: "cover"} {
		if w := f.get(strings.TrimPrefix(url, public)); w.Code != 200 || w.Body.String() != want {
			t.Errorf("GET %s = %d %q, want %q", url, w.Code, w.Body, want)
		}
	}
}

func TestFeedIsNotSentAgainWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	etag := f.get(FeedPath(f.token)).Header().Get("ETag")
	if w := f.get(FeedPath(f.token), "If-None-Match", etag); etag == "" || w.Code != http.StatusNotModified {
		t.Errorf("ETag %q gives status %d, want 304", etag, w.Code)
	}
}

func TestAudioSupportsRanges(t *testing.T) {
	f := newFixture(t)
	path := "/rss/" + f.token + "/1/audio.mp3"
	full := f.get(path)
	etag := full.Header().Get("ETag")
	if full.Header().Get("Accept-Ranges") != "bytes" || full.Header().Get("Content-Type") != "audio/mpeg" || etag == "" {
		t.Errorf("headers = %v", full.Header())
	}
	for _, tt := range []struct {
		rang, ifRange string
		code          int
		body          string
	}{
		{"bytes=4-7", "", 206, "0123"},
		{"bytes=10-", etag, 206, "6789"},
		{"bytes=-2", "", 206, "89"},
		{"bytes=4-7", `"other"`, 200, audio}, // the file changed since
		{"bytes=100-", "", 416, ""},
	} {
		w := f.get(path, "Range", tt.rang, "If-Range", tt.ifRange)
		if w.Code != tt.code || (tt.body != "" && w.Body.String() != tt.body) {
			t.Errorf("%s: %d %q, want %d %q", tt.rang, w.Code, w.Body, tt.code, tt.body)
		}
	}
}

func TestRefusesEverythingElse(t *testing.T) {
	f := newFixture(t)
	tok := "/rss/" + f.token
	for _, path := range []string{
		"/rss/", "/rss/feed.xml", "/rss/wrong/feed.xml", "/rss/wrong/1/audio.mp3", "/rss/wrong/cover.jpg",
		strings.ToLower(tok) + "/feed.xml",
		tok, tok + "/", tok + "/podcast.json", tok + "/cover.png", tok + "/cover.jpg.bak",
		tok + "/3/audio.mp3", // not downloaded
		tok + "/4/audio.mp3", // of the other podcast
		tok + "/99/audio.mp3", tok + "/x/audio.mp3", tok + "/1/audio.ogg", tok + "/1/1.json", tok + "/2/image.jpg",
		tok + "/..%2f..%2fpodcast.json", tok + "/1/..%2f1.json", tok + "/2026/1.mp3",
		"/rss/" + f.another + "/cover.jpg", // it has none
	} {
		if w := f.get(path); w.Code != 404 || strings.Contains(w.Body.String(), "{") {
			t.Errorf("GET %s = %d %q, want 404", path, w.Code, w.Body)
		}
	}
	req := httptest.NewRequest("POST", tok+"/feed.xml", nil)
	w := httptest.NewRecorder()
	if f.h.ServeHTTP(w, req); w.Code != 405 {
		t.Errorf("POST = %d, want 405", w.Code)
	}
}

func TestMissingFileIsNotAMissingEpisode(t *testing.T) {
	f := newFixture(t)
	f.check(os.Remove(filepath.Join(f.root, "pod/2026/1.mp3")))
	// 503 and not 404: the disk may be back later, and apps must not forget the episode.
	if w := f.get("/rss/" + f.token + "/1/audio.mp3"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", w.Code)
	}
	if !strings.Contains(f.log.String(), "level=ERROR") {
		t.Errorf("log = %s, want an error", f.log.String())
	}
}

func TestLogsNeverHoldTheToken(t *testing.T) {
	f := newFixture(t)
	f.get(FeedPath(f.token))
	f.get("/rss/"+f.token+"/1/audio.mp3", "Range", "bytes=4-")
	if log := f.log.String(); strings.Contains(log, f.token) || !strings.Contains(log, "bytes=4-") {
		t.Errorf("log = %s, want the range without the token", log)
	}
}
