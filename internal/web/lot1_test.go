package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

func TestAutoCompleteSettingAndBehavior(t *testing.T) {
	// Unit checks on the threshold + 2-minute cap rule.
	if store.ShouldAutoComplete(6840, 7200, 95) { // 2h episode at 95% still has 6 min left
		t.Error("2h episode with 6 min left must not auto-complete")
	}
	if !store.ShouldAutoComplete(7090, 7200, 95) { // 2h episode with 110 s left
		t.Error("2h episode with 110 s left must auto-complete")
	}
	if !store.ShouldAutoComplete(1140, 1200, 95) { // 20 min episode at 95% (60 s left)
		t.Error("20m episode at 95% must auto-complete")
	}
	if store.ShouldAutoComplete(1190, 1200, 0) { // disabled
		t.Error("auto-complete off must never auto-complete")
	}

	v := newVisitor(t)
	v.signUp()
	// SaveProgress with default 95% threshold auto-marks played and removes from queue.
	admin, err := v.people.UserByName(t.Context(), "alice")
	v.check(err)
	ctx := store.WithUser(t.Context(), admin.ID)
	epID := v.ids["Archivé"]
	v.check(v.lib.DB.Enqueue(ctx, epID, false))
	kept, err := v.lib.SaveProgress(ctx, store.Listening{EpisodeID: epID, Position: 580, Duration: 600, UpdatedAt: time.Now()})
	v.check(err)
	if !kept.Played {
		t.Fatalf("SaveProgress(580/600) played = false, want true")
	}
	// Turning auto-complete off via Settings form prevents auto-completion.
	v.post("/reglages/lecture", url.Values{"fin_auto": {"0"}}, "/")
	ep2 := v.ids["Absent"]
	kept2, err := v.lib.SaveProgress(ctx, store.Listening{EpisodeID: ep2, Position: 590, Duration: 600, UpdatedAt: time.Now()})
	v.check(err)
	if kept2.Played {
		t.Fatalf("SaveProgress(590/600) with auto-complete off: played = true, want false")
	}
}

func TestHistoryPageShowsInProgressAndPlayed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	admin, err := v.people.UserByName(t.Context(), "alice")
	v.check(err)
	ctx := store.WithUser(t.Context(), admin.ID)

	_, err = v.lib.SaveProgress(ctx, store.Listening{EpisodeID: v.ids["Archivé"], Position: 120, Duration: 600, UpdatedAt: time.Now()})
	v.check(err)
	_, err = v.lib.SaveProgress(ctx, store.Listening{EpisodeID: v.ids["Absent"], Position: 600, Duration: 600, Played: true, UpdatedAt: time.Now()})
	v.check(err)

	inProg := v.get("/historique", 200)
	has(t, inProg, "Historique", "En cours (1)", "Terminés (1)", "Archivé")
	hasNot(t, inProg, "Absent")

	played := v.get("/historique?onglet=termines", 200)
	// Slice out the episodes list (the persistent bottom player still shows the in-progress episode "Archivé").
	_, listPart, ok := strings.Cut(played, `<ul class="rows" id="episodes">`)
	if !ok {
		t.Fatal("missing #episodes list on /historique?onglet=termines")
	}
	listPart, _, _ = strings.Cut(listPart, `</ul>`)
	has(t, listPart, "Absent")
	hasNot(t, listPart, "Archivé")
}

func TestExportOPMLOriginalAndLocal(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	// Original feeds OPML.
	body := v.get("/reglages/opml", 200)
	subs, err := feeds.ParseOPML([]byte(body))
	v.check(err)
	if len(subs) != 2 {
		t.Fatalf("original OPML count = %d, want 2", len(subs))
	}

	// Local RSS feeds OPML.
	localBody := v.get("/reglages/opml?type=local", 200)
	localSubs, err := feeds.ParseOPML([]byte(localBody))
	v.check(err)
	if len(localSubs) != 2 {
		t.Fatalf("local OPML count = %d, want 2", len(localSubs))
	}
	for _, s := range localSubs {
		if !strings.HasPrefix(s.FeedURL, "https://noz.example/rss/") || !strings.HasSuffix(s.FeedURL, "/feed.xml") {
			t.Errorf("local OPML feed URL = %q, want https://noz.example/rss/.../feed.xml", s.FeedURL)
		}
	}

	// Members cannot export OPML (feeds/local tokens are admin-only).
	v.addMember("bob")
	v.logInAs("bob")
	r := httptest.NewRequest("GET", "/reglages/opml", nil)
	for _, c := range v.cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("member GET /reglages/opml = %d, want 403", w.Code)
	}
}
