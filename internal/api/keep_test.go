package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// moreCopies gives podcast 1 five more episodes with a copy each, all older than the first.
func moreCopies(f *fixture) {
	f.t.Helper()
	day := time.Date(2026, 6, 1, 5, 0, 0, 0, time.UTC)
	var eps []store.Episode
	for i := range 5 {
		eps = append(eps, store.Episode{Identity: fmt.Sprint("old", i), Title: fmt.Sprint("Copie ", i), PublishedAt: day.AddDate(0, 0, i), EnclosureURL: "x"})
	}
	if _, err := f.lib.DB.SavePodcast(f.t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, eps, day); err != nil {
		f.t.Fatal(err)
	}
	list, err := f.lib.DB.ListEpisodes(f.t.Context(), 1)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, e := range list {
		if e.Identity[0] == 'o' {
			err := f.lib.DB.SaveDownload(f.t.Context(), store.Download{Episode: e, Status: store.DownloadDone, BasePath: "pod/" + e.Identity, AudioPath: "pod/" + e.Identity + ".mp3", Size: 1000, CompletedAt: day})
			if err != nil {
				f.t.Fatal(err)
			}
		}
	}
}

func TestTheRuleThatLimitsCopiesIsASetting(t *testing.T) {
	f := newFixture(t)
	path := f.path("/podcasts/%d/settings", 1)
	if got := f.call("GET", "/podcasts/1", "", 200); got["keep_last"] != 0.0 || got["delete_played_only"] != false {
		t.Errorf("podcast = %v, want to keep everything by default", got)
	}
	// One copy only: nothing is beyond ten, so nothing goes.
	got := f.call("PATCH", path, `{"keep_last":10,"delete_played_only":true}`, 200)
	if got["keep_last"] != 10.0 || got["delete_played_only"] != true {
		t.Errorf("settings = %v", got)
	}
	// What is not sent is not changed.
	got = f.call("PATCH", path, `{"max_new_per_check":4}`, 200)
	if got["keep_last"] != 10.0 || got["delete_played_only"] != true || got["max_new_per_check"] != 4.0 {
		t.Errorf("after a partial change = %v, want the rule kept", got)
	}
	for name, body := range map[string]string{"not a choice": `{"keep_last":7}`, "negative": `{"keep_last":-1}`, "too many": `{"keep_last":1000}`} {
		if got := f.call("PATCH", path, body, 400); got["error"] == "" {
			t.Errorf("%s: no reason given", name)
		}
	}
	// Outside the automatic mode there is no rule.
	f.call("PATCH", path, `{"download_mode":"manual","keep_last":10}`, 400)
	if got := f.call("PATCH", path, `{"download_mode":"manual"}`, 200); got["keep_last"] != 0.0 || got["delete_played_only"] != false {
		t.Errorf("settings = %v, want the rule cleared with the automatic mode", got)
	}
	f.call("PATCH", path, `{"keep_last":10}`, 400)
}

func TestARuleThatDeletesFilesIsSavedAtOnce(t *testing.T) {
	f := newFixture(t)
	moreCopies(f)
	path := f.path("/podcasts/%d/settings", 1)
	if got := f.call("PATCH", path, `{"keep_last":3}`, 200); got["keep_last"] != 3.0 {
		t.Errorf("settings = %v, want the rule saved", got)
	}
	// The apps made for the former servers still send their agreement.
	if got := f.call("PATCH", path, `{"keep_last":5,"confirm_deletion":true}`, 200); got["keep_last"] != 5.0 {
		t.Errorf("settings = %v, want the rule saved", got)
	}
}

// The apps made for the former servers say that the rule is not applied when this is false.
func TestTheStatusSaysThatTheRulesAreApplied(t *testing.T) {
	f := newFixture(t)
	if got := f.call("GET", "/status", "", 200); got["auto_delete"] != true {
		t.Errorf("status = %v, want auto_delete true", got)
	}
}
