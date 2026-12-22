package feeds

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestFetchReturnsBodyAndIntroducesItself(t *testing.T) {
	var agent string
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		io.WriteString(w, "<rss/>")
	})

	body, err := NewClient("Nozcast/test").Fetch(t.Context(), url)
	if err != nil || string(body) != "<rss/>" {
		t.Errorf("Fetch() = %q, %v, want <rss/>", body, err)
	}
	if agent != "Nozcast/test" {
		t.Errorf("User-Agent = %q, want Nozcast/test", agent)
	}
}

func TestFetchFollowsRedirects(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/new" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		io.WriteString(w, "moved")
	})
	if body, err := NewClient("t").Fetch(t.Context(), url); err != nil || string(body) != "moved" {
		t.Errorf("Fetch() = %q, %v, want moved", body, err)
	}
}

func TestFetchReportsHTTPStatus(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	if _, err := NewClient("t").Fetch(t.Context(), url); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("error = %v, want it to mention 404", err)
	}
}

func TestFetchRejectsOversizedBody(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, strings.Repeat("x", 11)) })
	c := NewClient("t")

	c.maxBytes = 10
	if _, err := c.Fetch(t.Context(), url); err == nil {
		t.Error("11 bytes with a limit of 10: error = nil, want an error")
	}
	c.maxBytes = 11
	if _, err := c.Fetch(t.Context(), url); err != nil {
		t.Errorf("11 bytes with a limit of 11: error = %v, want nil", err)
	}
}

func TestFetchRejectsBadURL(t *testing.T) {
	for _, u := range []string{"", "example.org/feed", "ftp://example.org/feed", "file:///etc/passwd"} {
		if _, err := NewClient("t").Fetch(t.Context(), u); err == nil {
			t.Errorf("Fetch(%q) error = nil, want an error", u)
		}
	}
}

func TestFetchErrorHidesURL(t *testing.T) {
	// Private feeds carry a token in their URL, and errors end up in the logs.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewClient("t").Fetch(ctx, "http://127.0.0.1:1/feed?token=s3cret")
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error = %v, want an error without the token", err)
	}
}

func TestFetchIfChanged(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `W/"v1"` && r.Header.Get("If-Modified-Since") == "yesterday" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `W/"v1"`)
		w.Header().Set("Last-Modified", "yesterday")
		io.WriteString(w, "feed")
	})
	c := NewClient("t")

	first, err := c.FetchIfChanged(t.Context(), url, Validators{})
	if err != nil || string(first.Body) != "feed" || first.NotModified || first.MovedTo != "" {
		t.Fatalf("first answer = %+v, %v, want the feed", first, err)
	}
	if want := (Validators{`W/"v1"`, "yesterday"}); first.Validators != want {
		t.Fatalf("validators = %+v, want %+v", first.Validators, want)
	}
	second, err := c.FetchIfChanged(t.Context(), url, first.Validators)
	if err != nil || !second.NotModified || second.Body != nil {
		t.Errorf("second answer = %+v, %v, want not modified", second, err)
	}
}

func TestFetchIfChangedReportsPermanentMoves(t *testing.T) {
	redirects := map[string]struct {
		to   string
		code int
	}{
		"/moved":       {"/new", 301},
		"/moved-twice": {"/moved", 308},
		"/temporary":   {"/new", 302},
		"/then-temp":   {"/temporary", 301}, // only the first step is for good
		"/temp-then":   {"/moved", 307},
	}
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if redirect, ok := redirects[r.URL.Path]; ok {
			http.Redirect(w, r, redirect.to, redirect.code)
			return
		}
		io.WriteString(w, "feed")
	})
	for path, want := range map[string]string{
		"/new": "", "/moved": "/new", "/moved-twice": "/new", "/temporary": "", "/then-temp": "/temporary", "/temp-then": "",
	} {
		if want != "" {
			want = base + want
		}
		resp, err := NewClient("t").FetchIfChanged(t.Context(), base+path, Validators{})
		if resp.Address != base+"/new" { // where the redirects end, for good or not
			t.Errorf("%s: Address = %q, want the one that answered", path, resp.Address)
		}
		if err != nil || resp.MovedTo != want || string(resp.Body) != "feed" {
			t.Errorf("%s: MovedTo = %q, body %q, %v, want %q", path, resp.MovedTo, resp.Body, err, want)
		}
	}
}

func TestFetchStopsRedirectLoops(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusMovedPermanently)
	})
	if _, err := NewClient("t").FetchIfChanged(t.Context(), url, Validators{}); err == nil {
		t.Error("error = nil, want an error")
	}
}

func TestPublicOnlyClientRefusesTheAddressesOfTheLocalNetwork(t *testing.T) {
	hits := 0
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		io.WriteString(w, "secret")
	})
	// The test server listens on 127.0.0.1, which is exactly what must be refused.
	body, err := NewClient("Nozcast/test").PublicOnly().Fetch(t.Context(), url)
	if err == nil || len(body) != 0 || hits != 0 {
		t.Errorf("PublicOnly().Fetch(loopback) = %q, %v with %d hits, want a refusal before any request", body, err, hits)
	}
	if err != nil && strings.Contains(err.Error(), url) {
		t.Errorf("the error %q holds the address", err)
	}
	// Every way to write an address of the local network is refused, before the connection is made.
	for _, a := range []string{"http://127.0.0.1:1/", "http://[::1]:1/", "http://10.0.0.1/", "http://192.168.1.1/", "http://169.254.169.254/", "http://[::ffff:127.0.0.1]:1/", "http://0.0.0.0:1/"} {
		if _, err := NewClient("Nozcast/test").PublicOnly().Fetch(t.Context(), a); err == nil {
			t.Errorf("Fetch(%s) worked", a)
		}
	}
}
