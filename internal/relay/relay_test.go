package relay

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var sound = bytes.Repeat([]byte("0123456789"), 1000) // 10 000 bytes

// host is a podcast host: it knows ranges, like most of them.
func host(t *testing.T) (*httptest.Server, *http.Request) {
	t.Helper()
	var last http.Request
	mux := http.NewServeMux()
	mux.HandleFunc("/ep.mp3", func(w http.ResponseWriter, r *http.Request) {
		last = *r.Clone(context.Background())
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Set-Cookie", "tracking=1")
		w.Header().Set("ETag", `"v1"`)
		http.ServeContent(w, r, "ep.mp3", time.Time{}, bytes.NewReader(sound))
	})
	mux.HandleFunc("/octet", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(sound[:100])
	})
	mux.HandleFunc("/octet.m4a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(sound[:100])
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<h1>Lien expiré</h1>"))
	})
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "gone", http.StatusGone) })
	mux.HandleFunc("/track", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ep.mp3", http.StatusFound) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &last
}

func get(t *testing.T, source string, header map[string]string) (*httptest.ResponseRecorder, error) {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/episodes/1/audio", nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	return w, New("Nozcast/test").WithTransport(http.DefaultTransport).Serve(w, req, source)
}

func TestRelayRefusesLocalNetworksByDefault(t *testing.T) {
	srv, _ := host(t)
	req := httptest.NewRequest("GET", "/api/v1/episodes/1/audio", nil)
	w := httptest.NewRecorder()
	if err := New("Nozcast/test").Serve(w, req, srv.URL+"/ep.mp3"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("default Relay.Serve(loopback) = %v, want ErrUnavailable", err)
	}
}

func TestServeSendsTheWholeEpisode(t *testing.T) {
	srv, seen := host(t)
	w, err := get(t, srv.URL+"/ep.mp3", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), sound) || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("answer = %d, %d bytes, %q", w.Code, w.Body.Len(), w.Header().Get("Content-Type"))
	}
	if w.Header().Get("Content-Length") != "10000" || w.Header().Get("Accept-Ranges") != "bytes" || w.Header().Get("ETag") != `"v1"` {
		t.Errorf("headers = %v", w.Header())
	}
	if w.Header().Get("Set-Cookie") != "" {
		t.Error("the cookies of the host must not reach the browser")
	}
	if ua := seen.Header.Get("User-Agent"); ua != "Nozcast/test" {
		t.Errorf("User-Agent = %q", ua)
	}
	if seen.Header.Get("Cookie") != "" || seen.Header.Get("Authorization") != "" {
		t.Errorf("what the browser sent to this server went to the host: %v", seen.Header)
	}
}

func TestServePassesRangesOn(t *testing.T) {
	srv, seen := host(t)
	w, err := get(t, srv.URL+"/ep.mp3", map[string]string{"Range": "bytes=9000-", "Cookie": "session=secret", "Authorization": "Bearer secret"})
	if err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), sound[9000:]) || w.Header().Get("Content-Range") != "bytes 9000-9999/10000" {
		t.Errorf("answer = %d, %d bytes, %q", w.Code, w.Body.Len(), w.Header().Get("Content-Range"))
	}
	if seen.Header.Get("Range") != "bytes=9000-" {
		t.Errorf("the host got Range %q", seen.Header.Get("Range"))
	}
	if seen.Header.Get("Cookie") != "" || seen.Header.Get("Authorization") != "" {
		t.Errorf("the session of the listener went to the host: %v", seen.Header)
	}
	w, err = get(t, srv.URL+"/ep.mp3", map[string]string{"Range": "bytes=20000-"})
	if err != nil || w.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("range past the end = %d, %v, want 416", w.Code, err)
	}
}

func TestServeFollowsRedirects(t *testing.T) {
	srv, _ := host(t)
	w, err := get(t, srv.URL+"/track", nil) // the tracking addresses of the advertisers
	if err != nil || w.Code != 200 || w.Body.Len() != 10000 {
		t.Errorf("redirect = %d, %d bytes, %v", w.Code, w.Body.Len(), err)
	}
	if _, err := get(t, srv.URL+"/loop", nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("endless redirect: error = %v, want ErrUnavailable", err)
	}
}

func TestServeNamesTheTypeWhenTheHostDoesNot(t *testing.T) {
	srv, _ := host(t)
	for path, want := range map[string]string{"/octet": "audio/mpeg", "/octet.m4a": "audio/mp4"} {
		w, err := get(t, srv.URL+path, nil)
		if err != nil || w.Header().Get("Content-Type") != want {
			t.Errorf("%s: type = %q, %v, want %q", path, w.Header().Get("Content-Type"), err, want)
		}
	}
}

func TestServeRefusesWhatIsNotAudio(t *testing.T) {
	srv, _ := host(t)
	for _, path := range []string{"/page", "/gone", "/missing"} {
		w, err := get(t, srv.URL+path, nil)
		if !errors.Is(err, ErrUnavailable) || w.Body.Len() != 0 {
			t.Errorf("%s: error = %v, %d bytes written, want ErrUnavailable and nothing", path, err, w.Body.Len())
		}
	}
	for _, source := range []string{"", "ftp://host/a.mp3", "file:///etc/passwd", "/a.mp3", "http://"} {
		if _, err := get(t, source, nil); !errors.Is(err, ErrUnavailable) {
			t.Errorf("Serve(%q) error = %v, want ErrUnavailable", source, err)
		}
	}
}

func TestErrorsDoNotHoldTheAddress(t *testing.T) {
	srv, _ := host(t)
	_, err := get(t, srv.URL+"/gone?token=secret", nil) // the addresses of private feeds hold a token
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v, want no token", err)
	}
	_, err = get(t, "http://127.0.0.1:1/a.mp3?token=secret", nil)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v, want no token", err)
	}
}

func TestServeStopsWhenTheListenerLeaves(t *testing.T) {
	endless := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		for {
			if _, err := w.Write(make([]byte, 1000)); err != nil {
				close(endless)
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(time.Millisecond)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	done := make(chan error, 1)
	go func() {
		done <- New("t").WithTransport(http.DefaultTransport).Serve(httptest.NewRecorder(), req, srv.URL)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve() went on after the listener left")
	}
	select {
	case <-endless:
	case <-time.After(5 * time.Second):
		t.Error("the connection to the host stayed open")
	}
}
