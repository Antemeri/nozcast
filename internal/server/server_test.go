package server

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newHandler has routes that answer with their name.
func newHandler(t *testing.T) http.Handler {
	t.Helper()
	named := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, name) })
	}
	h, err := NewHandler("1.2.3", "https://noz.example/base", Routes{LocalRSS: named("rss"), API: named("api"), Web: named("web")})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHealthzReportsStatusAndVersion(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body, err)
	}
	if body["status"] != "ok" || body["version"] != "1.2.3" {
		t.Errorf("body = %v, want status ok and version 1.2.3", body)
	}
}

func TestRoutes(t *testing.T) {
	for path, want := range map[string]string{"/rss/x/feed.xml": "rss", "/api/v1/podcasts": "api", "/": "web", "/podcasts/1": "web"} {
		rec := httptest.NewRecorder()
		newHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Body.String() != want {
			t.Errorf("%s = %q, want %q", path, rec.Body, want)
		}
	}
}

func TestFormsOfOtherSitesAreRefused(t *testing.T) {
	for origin, want := range map[string]int{
		"":                         200, // an app
		"http://192.0.2.10":        200, // the address in use
		"https://noz.example":      200, // the public address, behind the proxy
		"https://evil.example":     403,
		"https://noz.example.evil": 403,
	} {
		r := httptest.NewRequest(http.MethodPost, "http://192.0.2.10/file", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		newHandler(t).ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("POST from %q = %d, want %d", origin, rec.Code, want)
		}
	}
}

func TestServeFinishesRunningRequestOnShutdown(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		io.WriteString(w, "complete")
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, ln, h) }()

	type result struct {
		body string
		err  error
	}
	got := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			got <- result{err: err}
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		got <- result{string(b), err}
	}()

	select {
	case <-started:
	case r := <-got:
		t.Fatalf("request ended before reaching the handler: %+v", r)
	case <-time.After(5 * time.Second):
		t.Fatal("request never reached the handler")
	}
	stop()
	select {
	case err := <-served:
		t.Fatalf("Serve returned while a request was running: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	if r := <-got; r.err != nil || r.body != "complete" {
		t.Errorf("response = %+v, want complete body", r)
	}
	if err := <-served; err != nil {
		t.Errorf("Serve() error = %v, want nil after a clean shutdown", err)
	}
}
