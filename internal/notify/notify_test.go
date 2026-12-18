package notify

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotifyPostsTheMessageAsPlainText(t *testing.T) {
	var got struct{ method, contentType, title, agent, body string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.method, got.contentType, got.title, got.agent, got.body = r.Method, r.Header.Get("Content-Type"), r.Header.Get("Title"), r.Header.Get("User-Agent"), string(b)
	}))
	t.Cleanup(srv.Close)

	if err := New(srv.URL+"/topic", "Nozcast-test").Notify(t.Context(), "The feed no longer answers"); err != nil {
		t.Fatal(err)
	}
	if got.method != "POST" || !strings.HasPrefix(got.contentType, "text/plain") || got.title != "Nozcast" || got.agent != "Nozcast-test" || got.body != "The feed no longer answers" {
		t.Errorf("request = %+v", got)
	}
}

// The address holds the secret of the topic: it is never in an error, which ends in the logs.
func TestNotifyErrorsDoNotHoldTheAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
	secret := srv.URL + "/very-secret-topic"
	err := New(secret, "x").Notify(t.Context(), "hello")
	if err == nil || strings.Contains(err.Error(), "very-secret-topic") || !strings.Contains(err.Error(), "403") {
		t.Errorf("refused: error = %v, want the status without the address", err)
	}
	srv.Close()
	err = New(secret, "x").Notify(t.Context(), "hello")
	if err == nil || strings.Contains(err.Error(), "very-secret-topic") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("unreachable: error = %v, want no address", err)
	}
}
