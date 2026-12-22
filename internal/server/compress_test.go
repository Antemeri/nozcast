package server

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var page = strings.Repeat("<li>L'Heure du Phare, une nuit sans lune</li>\n", 400)

// ask sends a request to h behind compress, and returns the answer as it travels, with its body.
func ask(t *testing.T, h http.HandlerFunc, method string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	srv := httptest.NewServer(compress(h))
	defer srv.Close()
	r, err := http.NewRequest(method, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}} // or else it hides the compression
	defer client.CloseIdleConnections()
	resp, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

func expand(t *testing.T, body []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("the answer is not compressed: %v", err)
	}
	text, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// file answers as http.ServeContent does, with a type and an ETag.
func file(kind, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", kind)
		w.Header().Set("ETag", `"abc"`)
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(body))
	}
}

func TestTextsAreSentCompressed(t *testing.T) {
	for _, kind := range []string{"text/html; charset=utf-8", "text/css; charset=utf-8", "text/javascript; charset=utf-8", "application/json", "application/rss+xml; charset=utf-8", "application/manifest+json", "application/yaml", "image/svg+xml"} {
		for _, accepted := range []string{"gzip", "gzip, deflate, br, zstd", "br;q=1.0, GZIP;q=0.5"} {
			resp, body := ask(t, file(kind, page), "GET", map[string]string{"Accept-Encoding": accepted})
			h := resp.Header
			if h.Get("Content-Encoding") != "gzip" || h.Get("Vary") != "Accept-Encoding" || h.Get("Content-Type") != kind || h.Get("Accept-Ranges") != "" {
				t.Errorf("%s, %q: headers = %v", kind, accepted, h)
				continue
			}
			if h.Get("ETag") != `W/"abc"` { // the same bytes are not always sent any more
				t.Errorf("%s: ETag = %s, want a weak one", kind, h.Get("ETag"))
			}
			if text := expand(t, body); text != page {
				t.Errorf("%s: the text has changed, %d bytes instead of %d", kind, len(text), len(page))
			}
			if len(body)*5 > len(page) {
				t.Errorf("%s: %d bytes for %d of text", kind, len(body), len(page))
			}
		}
	}
}

func TestWhatDoesNotGainFromItIsNotCompressed(t *testing.T) {
	small := `{"status":"ok"}`
	for name, c := range map[string]struct {
		h       http.HandlerFunc
		method  string
		headers map[string]string
		status  int
		body    string
	}{
		"client that does not know gzip": {file("text/html", page), "GET", nil, 200, page},
		"client that refuses gzip":       {file("text/html", page), "GET", map[string]string{"Accept-Encoding": "br, gzip;q=0"}, 200, page},
		"short text":                     {file("application/json", small), "GET", map[string]string{"Accept-Encoding": "gzip"}, 200, small},
		"audio":                          {file("audio/mpeg", page), "GET", map[string]string{"Accept-Encoding": "gzip"}, 200, page},
		"picture":                        {file("image/jpeg", page), "GET", map[string]string{"Accept-Encoding": "gzip"}, 200, page},
		"part of a file":                 {file("text/vtt", page), "GET", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=10-19"}, 206, page[10:20]},
		"headers only":                   {file("text/html", page), "HEAD", map[string]string{"Accept-Encoding": "gzip"}, 200, ""},
		"known page":                     {file("text/html", page), "GET", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": `W/"abc"`}, 304, ""},
		"already compressed": {func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "br")
			io.WriteString(w, page)
		}, "GET", map[string]string{"Accept-Encoding": "gzip"}, 200, page},
	} {
		resp, body := ask(t, c.h, c.method, c.headers)
		if encoding := resp.Header.Get("Content-Encoding"); encoding == "gzip" || resp.StatusCode != c.status || string(body) != c.body {
			t.Errorf("%s = %d, encoding %q, %d bytes; want %d and %d bytes as they are", name, resp.StatusCode, encoding, len(body), c.status, len(c.body))
		}
		if etag := resp.Header.Get("ETag"); etag != "" && etag != `"abc"` {
			t.Errorf("%s: ETag = %s, want it as it is", name, etag)
		}
		if resp.StatusCode == 200 && name != "already compressed" && resp.ContentLength != int64(len(page)) && resp.ContentLength != int64(len(small)) {
			t.Errorf("%s: length = %d", name, resp.ContentLength)
		}
	}
}

func TestAnErrorKeepsItsStatusWhateverItsLength(t *testing.T) {
	for _, text := range []string{"not found", page} {
		resp, body := ask(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			for line := range strings.Lines(text) { // a page is written piece by piece
				io.WriteString(w, line)
			}
		}, "GET", map[string]string{"Accept-Encoding": "gzip"})
		got := string(body)
		if resp.Header.Get("Content-Encoding") == "gzip" {
			got = expand(t, body)
		}
		if resp.StatusCode != http.StatusNotFound || got != text {
			t.Errorf("answer = %d with %d bytes, want 404 with %d", resp.StatusCode, len(got), len(text))
		}
	}
}

func TestAnswersDoNotMix(t *testing.T) {
	srv := httptest.NewServer(compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, strings.Repeat(r.URL.Path+"\n", 1000))
	})))
	defer srv.Close()
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			path := fmt.Sprint("/", i)
			resp, err := srv.Client().Get(srv.URL + path)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if body, err := io.ReadAll(resp.Body); err != nil || string(body) != strings.Repeat(path+"\n", 1000) {
				t.Errorf("%s: %d bytes, %v", path, len(body), err)
			}
		})
	}
	wg.Wait()
}

// direct is an answer that can take a file by itself, like that of net/http.
type direct struct {
	*httptest.ResponseRecorder
	used bool
}

func (d *direct) ReadFrom(src io.Reader) (int64, error) {
	d.used = true
	return io.Copy(d.ResponseRecorder, src)
}

func TestTheSystemStillSendsTheAudioByItself(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := &direct{ResponseRecorder: httptest.NewRecorder()}
	compress(file("audio/mpeg", page)).ServeHTTP(w, r)
	if !w.used || w.Body.String() != page {
		t.Errorf("the file was given to the system: %v, %d bytes", w.used, w.Body.Len())
	}
}

func TestOnlyTheFirstStatusCounts(t *testing.T) {
	resp, body := ask(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "not found")
	}, "GET", map[string]string{"Accept-Encoding": "gzip"})
	if resp.StatusCode != http.StatusNotFound || string(body) != "not found" {
		t.Errorf("answer = %d %q", resp.StatusCode, body)
	}
}

func TestTheServerCompresses(t *testing.T) {
	h, err := NewHandler("1.2.3", "https://noz.example", Routes{LocalRSS: http.NotFoundHandler(), API: file("application/json", page), Web: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/v1/episodes", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Header().Get("Content-Encoding") != "gzip" || expand(t, rec.Body.Bytes()) != page {
		t.Errorf("headers = %v", rec.Header())
	}
}
