package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func TestPodcastSkipPreferencesAndIsolation(t *testing.T) {
	f := newFixture(t)

	// Default skip values are 0.
	p := f.call("GET", "/podcasts/1", "", 200)
	if p["skip_intro_seconds"] != float64(0) || p["skip_outro_seconds"] != float64(0) {
		t.Fatalf("default skip = (%v, %v), want (0, 0)", p["skip_intro_seconds"], p["skip_outro_seconds"])
	}

	// Out-of-bounds values fail with 400.
	f.call("PATCH", "/podcasts/1/preferences", `{"skip_intro_seconds":-1}`, 400)
	f.call("PATCH", "/podcasts/1/preferences", `{"skip_outro_seconds":601}`, 400)

	// Partial updates merge cleanly.
	p = f.call("PATCH", "/podcasts/1/preferences", `{"skip_intro_seconds":45}`, 200)
	if p["skip_intro_seconds"] != float64(45) || p["skip_outro_seconds"] != float64(0) {
		t.Fatalf("after intro set = (%v, %v), want (45, 0)", p["skip_intro_seconds"], p["skip_outro_seconds"])
	}
	p = f.call("PATCH", "/podcasts/1/preferences", `{"skip_outro_seconds":30}`, 200)
	if p["skip_intro_seconds"] != float64(45) || p["skip_outro_seconds"] != float64(30) {
		t.Fatalf("after outro set = (%v, %v), want (45, 30)", p["skip_intro_seconds"], p["skip_outro_seconds"])
	}

	// Propagates to Episode JSON.
	ep := f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if ep["skip_intro_seconds"] != float64(45) || ep["skip_outro_seconds"] != float64(30) {
		t.Fatalf("episode skip = (%v, %v), want (45, 30)", ep["skip_intro_seconds"], ep["skip_outro_seconds"])
	}

	// Non-admin member has independent preferences and is allowed to PATCH /podcasts/{id}/preferences.
	f.user = f.member
	pBob := f.call("GET", "/podcasts/1", "", 200)
	if pBob["skip_intro_seconds"] != float64(0) || pBob["skip_outro_seconds"] != float64(0) {
		t.Fatalf("bob default skip = (%v, %v), want (0, 0)", pBob["skip_intro_seconds"], pBob["skip_outro_seconds"])
	}
	pBob = f.call("PATCH", "/podcasts/1/preferences", `{"skip_intro_seconds":15,"skip_outro_seconds":20}`, 200)
	if pBob["skip_intro_seconds"] != float64(15) || pBob["skip_outro_seconds"] != float64(20) {
		t.Fatalf("bob updated skip = (%v, %v), want (15, 20)", pBob["skip_intro_seconds"], pBob["skip_outro_seconds"])
	}

	// Alice's preferences are unchanged.
	f.user = f.admin
	p = f.call("GET", "/podcasts/1", "", 200)
	if p["skip_intro_seconds"] != float64(45) || p["skip_outro_seconds"] != float64(30) {
		t.Fatalf("alice skip changed to (%v, %v)", p["skip_intro_seconds"], p["skip_outro_seconds"])
	}
}

func TestMarkOlderPlayedBatchAndBookmarkSearch(t *testing.T) {
	f := newFixture(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	// Save 3 dated episodes on podcast 1: old, mid, newest.
	_, err := f.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, []store.Episode{
		{Identity: "lot1-old", Title: "Épisode ancien", PublishedAt: now.Add(-72 * time.Hour), DurationSeconds: 600, EnclosureURL: "https://example.org/old.mp3"},
		{Identity: "lot1-mid", Title: "Épisode milieu", PublishedAt: now.Add(-24 * time.Hour), DurationSeconds: 600, EnclosureURL: "https://example.org/mid.mp3"},
		{Identity: "lot1-new", Title: "Épisode récent", PublishedAt: now, DurationSeconds: 600, EnclosureURL: "https://example.org/new.mp3"},
	}, now)
	if err != nil {
		t.Fatalf("SavePodcast: %v", err)
	}
	allEps, err := f.lib.DB.ListEpisodes(t.Context(), 1)
	if err != nil {
		t.Fatalf("ListEpisodes: %v", err)
	}
	byTitle := map[string]int64{}
	for _, e := range allEps {
		byTitle[e.Title] = e.ID
	}
	epOld, epMid, epNew := byTitle["Épisode ancien"], byTitle["Épisode milieu"], byTitle["Épisode récent"]

	// Queue epOld so we verify MarkOlderPlayed dequeues it.
	f.call("POST", "/queue", fmt.Sprintf(`{"episode_id":%d}`, epOld), 204)

	// Mark older than epMid as played.
	res := f.call("POST", "/podcasts/1/mark-older-played", fmt.Sprintf(`{"episode_id":%d}`, epMid), 200)
	if res["marked"].(float64) < 1 {
		t.Fatalf("mark-older-played marked = %v, want >= 1", res["marked"])
	}

	gotOld := f.call("GET", f.path("/episodes/%d", epOld), "", 200)
	gotMid := f.call("GET", f.path("/episodes/%d", epMid), "", 200)
	gotNew := f.call("GET", f.path("/episodes/%d", epNew), "", 200)
	if gotOld["listening"] != "played" || gotOld["queued"] != false {
		t.Fatalf("epOld = listening=%v queued=%v, want played & not queued", gotOld["listening"], gotOld["queued"])
	}
	if gotMid["listening"] != "unplayed" || gotNew["listening"] != "unplayed" {
		t.Fatalf("epMid/epNew unexpectedly marked: mid=%v new=%v", gotMid["listening"], gotNew["listening"])
	}

	// MarkOlderPlayed must NOT create synthetic listening time in stats.
	stats := f.call("GET", "/stats?period=all", "", 200)
	if stats["listened_seconds"] != float64(0) {
		t.Fatalf("mark-older-played inflated listened_seconds = %v, want 0", stats["listened_seconds"])
	}

	// Batch actions: enqueue, dequeue, mark_played, mark_unplayed + validation.
	f.call("POST", "/episodes/batch", `{"episode_ids":[],"action":"mark_played"}`, 400)
	f.call("POST", "/episodes/batch", fmt.Sprintf(`{"episode_ids":[%d],"action":"delete"}`, epMid), 400)

	b := f.call("POST", "/episodes/batch", fmt.Sprintf(`{"episode_ids":[%d,%d],"action":"enqueue"}`, epMid, epNew), 200)
	if b["updated"] != float64(2) {
		t.Fatalf("batch enqueue updated = %v, want 2", b["updated"])
	}
	b = f.call("POST", "/episodes/batch", fmt.Sprintf(`{"episode_ids":[%d,%d],"action":"mark_played"}`, epMid, epNew), 200)
	if b["updated"] != float64(2) {
		t.Fatalf("batch mark_played updated = %v, want 2", b["updated"])
	}
	gotMid = f.call("GET", f.path("/episodes/%d", epMid), "", 200)
	if gotMid["listening"] != "played" || gotMid["queued"] != false {
		t.Fatalf("after batch mark_played: %+v", gotMid)
	}
	b = f.call("POST", "/episodes/batch", fmt.Sprintf(`{"episode_ids":[%d],"action":"mark_unplayed"}`, epMid), 200)
	if b["updated"] != float64(1) {
		t.Fatalf("batch mark_unplayed updated = %v, want 1", b["updated"])
	}
	gotMid = f.call("GET", f.path("/episodes/%d", epMid), "", 200)
	if gotMid["listening"] != "unplayed" {
		t.Fatalf("after batch mark_unplayed: listening=%v", gotMid["listening"])
	}

	// Bookmarks search via GET /bookmarks?q= (accent & case insensitive).
	f.call("POST", f.path("/episodes/%d/bookmarks", epMid), `{"position_seconds":65,"note":"Idée géniale sur le phare"}`, 201)
	f.call("POST", f.path("/episodes/%d/bookmarks", epNew), `{"position_seconds":120,"note":"Autre citation"}`, 201)

	found := f.call("GET", "/bookmarks?q=idee+geniale", "", 200)
	if len(found["bookmarks"].([]any)) != 1 {
		t.Fatalf("GET /bookmarks?q=idee+geniale count = %d, want 1", len(found["bookmarks"].([]any)))
	}
	found = f.call("GET", "/bookmarks?q=introuvable", "", 200)
	if len(found["bookmarks"].([]any)) != 0 {
		t.Fatalf("GET /bookmarks?q=introuvable count = %d, want 0", len(found["bookmarks"].([]any)))
	}
}
