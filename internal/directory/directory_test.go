package directory

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const found = `{"resultCount":4,"results":[
{"kind":"podcast","collectionName":"L'Heure du Phare","artistName":"Radio Phare","feedUrl":"https://feeds.example/hdp","artworkUrl100":"https://is1-ssl.mzstatic.com/a/100x100bb.jpg","primaryGenreName":"Actus du jour","trackCount":1403,"releaseDate":"2026-12-17T03:00:00Z","collectionViewUrl":"https://podcasts.apple.com/fr/podcast/x/id1"},
{"kind":"podcast","collectionName":"Sans flux","artistName":"Personne","trackCount":3},
{"kind":"podcast","collectionName":"Flux étrange","artistName":"X","feedUrl":"ftp://feeds.example/odd"},
{"kind":"podcast","collectionName":"","artistName":"Sans titre","feedUrl":"https://feeds.example/untitled"}]}`

// serve starts a fake directory that answers body, and counts its requests.
func serve(t *testing.T, status int, body string) (*Client, *atomic.Int32, *http.Request) {
	t.Helper()
	var hits atomic.Int32
	var last http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		last = *r.Clone(context.Background())
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewAt("Nozcast/test", srv.URL), &hits, &last
}

func TestSearchKeepsPodcastsThatCanBeSubscribedTo(t *testing.T) {
	c, _, req := serve(t, 200, found)
	got, err := c.Search(t.Context(), "  heure du phare ")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Search() = %+v, want only the podcast with a web feed and a title", got)
	}
	p := got[0]
	if p.Title != "L'Heure du Phare" || p.Author != "Radio Phare" || p.FeedURL != "https://feeds.example/hdp" || p.Genre != "Actus du jour" ||
		p.Episodes != 1403 || p.ImageURL != "https://is1-ssl.mzstatic.com/a/100x100bb.jpg" || p.Latest.Year() != 2026 {
		t.Errorf("Search()[0] = %+v", p)
	}
	q := req.URL.Query()
	if q.Get("term") != "heure du phare" || q.Get("media") != "podcast" || q.Get("entity") != "podcast" || q.Get("country") != "FR" || q.Get("limit") == "" {
		t.Errorf("query sent = %v", q)
	}
	if ua := req.Header.Get("User-Agent"); ua != "Nozcast/test" {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestSearchRemembersATermForAWhile(t *testing.T) {
	c, hits, _ := serve(t, 200, found)
	for _, term := range []string{"Heure du Phare", "heure du phare ", "HEURE DU PHARE"} {
		if _, err := c.Search(t.Context(), term); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("requests = %d, want 1: the directory is not asked again for the same words", hits.Load())
	}
	now := time.Now().Add(time.Hour)
	c.now = func() time.Time { return now }
	if _, err := c.Search(t.Context(), "heure du phare"); err != nil || hits.Load() != 2 {
		t.Errorf("after an hour: requests = %d, %v, want 2", hits.Load(), err)
	}
}

func TestSearchDoesNotAskForTooLittle(t *testing.T) {
	c, hits, _ := serve(t, 200, found)
	for _, term := range []string{"", " ", "a"} {
		got, err := c.Search(t.Context(), term)
		if err != nil || len(got) != 0 {
			t.Errorf("Search(%q) = %v, %v, want nothing", term, got, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("requests = %d, want 0", hits.Load())
	}
}

func TestSearchCutsLongTerms(t *testing.T) {
	c, _, req := serve(t, 200, found)
	if _, err := c.Search(t.Context(), strings.Repeat("é", 500)); err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(req.URL.Query().Get("term"))); n != maxTerm {
		t.Errorf("term sent has %d characters, want %d", n, maxTerm)
	}
}

func TestSearchReportsAnUnavailableDirectory(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"server error": {500, "oops"},
		"not json":     {200, "<html>"},
		"throttled":    {429, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c, _, _ := serve(t, tc.status, tc.body)
			if _, err := c.Search(t.Context(), "histoire"); !errors.Is(err, ErrUnavailable) {
				t.Errorf("Search() error = %v, want ErrUnavailable", err)
			}
		})
	}
}

func TestSearchDoesNotRememberAFailure(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte(found))
	}))
	defer srv.Close()
	c := NewAt("Nozcast/test", srv.URL)
	if _, err := c.Search(t.Context(), "histoire"); err == nil {
		t.Fatal("first search: error = nil")
	}
	fail.Store(false)
	if got, err := c.Search(t.Context(), "histoire"); err != nil || len(got) != 1 {
		t.Errorf("second search = %v, %v, want the podcast", got, err)
	}
}

func TestSearchGivesUpWhenTheDirectoryIsSlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	c := NewAt("Nozcast/test", srv.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Search(ctx, "histoire"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Search() error = %v, want ErrUnavailable", err)
	}
}

func TestImageComesOnlyFromTheDirectoryCDN(t *testing.T) {
	c, _, _ := serve(t, 200, "PNG")
	for _, bad := range []string{
		"https://evil.example/a.jpg",
		"http://is1-ssl.mzstatic.com/a.jpg",       // not https
		"https://mzstatic.com.evil.example/a.jpg", // look-alike
		"https://127.0.0.1/a.jpg",                 // the server's own network
		"https://user@is1-ssl.mzstatic.com@evil.example/a.jpg",
		"file:///etc/passwd", "", "//evil.example/a.jpg",
	} {
		if _, _, err := c.Image(t.Context(), bad); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("Image(%q) error = %v, want ErrNotAllowed", bad, err)
		}
	}
}

func TestImageIsPassedOn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("JPEGDATA"))
		case "/page.html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<script>"))
		case "/big.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(make([]byte, maxImage+1))
		case "/redirect.jpg":
			http.Redirect(w, r, "https://evil.example/x.jpg", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewAt("Nozcast/test", srv.URL)
	data, kind, err := c.Image(t.Context(), srv.URL+"/ok.jpg")
	if err != nil || string(data) != "JPEGDATA" || kind != "image/jpeg" {
		t.Errorf("Image(ok) = %q, %q, %v", data, kind, err)
	}
	for _, path := range []string{"/page.html", "/big.jpg", "/redirect.jpg", "/missing.jpg"} {
		if _, _, err := c.Image(t.Context(), srv.URL+path); err == nil {
			t.Errorf("Image(%s) error = nil, want an error", path)
		}
	}
}

// ServeImage is what the web page and the API both use to give a picture.
func TestServeImageAnswersOrWritesNothing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ok.png" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("PNGDATA"))
	}))
	defer srv.Close()
	c := NewAt("Nozcast/test", srv.URL)

	w := httptest.NewRecorder()
	if err := c.ServeImage(w, httptest.NewRequest("GET", "/", nil), srv.URL+"/ok.png"); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || w.Body.String() != "PNGDATA" || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("ServeImage = %d %q %v", w.Code, w.Body, w.Header())
	}

	for address, want := range map[string]error{"https://evil.example/a.png": ErrNotAllowed, srv.URL + "/missing.png": ErrUnavailable} {
		w := httptest.NewRecorder()
		if err := c.ServeImage(w, httptest.NewRequest("GET", "/", nil), address); !errors.Is(err, want) {
			t.Errorf("ServeImage(%s) error = %v, want %v", address, err, want)
		}
		if w.Body.Len() != 0 || len(w.Header()) != 0 {
			t.Errorf("ServeImage(%s) wrote %q %v before failing", address, w.Body, w.Header())
		}
	}
}
