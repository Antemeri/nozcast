package api

import (
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Antemeri/nozcast/internal/updates"
)

// The Android app is known by what its HTTP library says of itself. A script or a browser is not the app,
// and neither is a request without a valid token.
func TestTheAndroidAppIsNotedForTheStatistics(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	f.lib.Updates = updates.New("1.2.3", "test", dir, slog.New(slog.DiscardHandler))
	noted := func(agent string) bool {
		r := httptest.NewRequest("GET", "/api/v1/me", nil)
		r.Header.Set("User-Agent", agent)
		f.h.ServeHTTP(httptest.NewRecorder(), r)
		kept, _ := os.ReadFile(filepath.Join(dir, "update-check.json"))
		return strings.Contains(string(kept), "android")
	}
	for _, agent := range []string{"curl/8.5.0", "Mozilla/5.0 (Linux; Android 16; Pixel 9)", ""} {
		if noted(agent) {
			t.Errorf("%q passes for the app", agent)
		}
	}
	f.deny = true
	if noted("okhttp/5.5.1") {
		t.Error("a refused request was noted")
	}
	f.deny = false
	if !noted("okhttp/5.5.1") {
		t.Error("the app was not noted")
	}
}
