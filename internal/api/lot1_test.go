package api

import (
	"testing"
)

func TestMeSettingsAutoCompleteAndSubscribedFilter(t *testing.T) {
	f := newFixture(t)

	// Default auto_complete_percent is 95.
	me := f.call("GET", "/me", "", 200)
	if me["auto_complete_percent"] != float64(95) {
		t.Fatalf("GET /me auto_complete_percent = %v, want 95", me["auto_complete_percent"])
	}

	// Invalid value returns 400.
	f.call("PATCH", "/me/settings", `{"auto_complete_percent":50}`, 400)

	// Valid update returns updated Me.
	me = f.call("PATCH", "/me/settings", `{"auto_complete_percent":90}`, 200)
	if me["auto_complete_percent"] != float64(90) {
		t.Fatalf("PATCH /me/settings auto_complete_percent = %v, want 90", me["auto_complete_percent"])
	}

	// subscribed=true query parameter works on GET /episodes.
	eps := f.call("GET", "/episodes?subscribed=true", "", 200)
	if eps["total"].(float64) == 0 {
		t.Fatalf("GET /episodes?subscribed=true total = 0, want > 0")
	}
	f.call("GET", "/episodes?subscribed=maybe", "", 400)
}
