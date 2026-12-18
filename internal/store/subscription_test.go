package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
	"time"
)

// mapOf gathers some migrations under the name that migrate expects.
func mapOf(t *testing.T, dir fs.FS, names []string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(dir, name)
		check(t, err)
		out["migrations/"+name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestNewPodcastIsSubscribedInAutomaticMode(t *testing.T) {
	s := openTemp(t)
	save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day1)
	p := byURL(t, s, feedA)
	if !p.Subscribed || p.DownloadMode != ModeAuto || p.MaxNewPerCheck != 3 || p.CheckEvery != 0 {
		t.Errorf("new podcast = %+v, want subscribed, automatic, 3 per check, default interval", p)
	}
}

func TestUnsubscribeAndSubscribe(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day1, ep("a", "T", day1, "u1")).PodcastID
	check(t, s.RetryDownload(t.Context(), episodes(t, s, id)[0].ID))

	check(t, s.Unsubscribe(t.Context(), id))
	if p := byURL(t, s, feedA); p.Subscribed {
		t.Error("after Unsubscribe(): still subscribed")
	}
	if ps, err := s.DuePodcasts(t.Context(), day2.Add(100*time.Hour), time.Hour); err != nil || len(ps) != 0 {
		t.Errorf("unsubscribed: DuePodcasts() = %d podcasts, %v, want none", len(ps), err)
	}
	if got := due(t, s, day2); len(got) != 0 {
		t.Errorf("unsubscribed: due downloads = %v, want none", got)
	}

	check(t, s.Subscribe(t.Context(), id))
	if got := due(t, s, day2); len(got) != 1 {
		t.Errorf("subscribed again: due downloads = %v, want the one asked for", got)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day1).PodcastID

	good := Settings{Mode: ModeManual, MaxNewPerCheck: 10, CheckEvery: 6 * time.Hour}
	check(t, s.UpdateSettings(t.Context(), id, good))
	p := byURL(t, s, feedA)
	if p.DownloadMode != ModeManual || p.MaxNewPerCheck != 10 || p.CheckEvery != 6*time.Hour {
		t.Errorf("after UpdateSettings(): %+v", p)
	}

	for name, bad := range map[string]Settings{
		"unknown mode":     {Mode: "sometimes", MaxNewPerCheck: 3},
		"no new episodes":  {Mode: ModeAuto, MaxNewPerCheck: 0},
		"too many":         {Mode: ModeAuto, MaxNewPerCheck: 1000},
		"odd interval":     {Mode: ModeAuto, MaxNewPerCheck: 3, CheckEvery: 7 * time.Minute},
		"negative":         {Mode: ModeAuto, MaxNewPerCheck: 3, CheckEvery: -time.Hour},
		"a day and a half": {Mode: ModeAuto, MaxNewPerCheck: 3, CheckEvery: 36 * time.Hour},
	} {
		if err := s.UpdateSettings(t.Context(), id, bad); !errors.Is(err, ErrInvalidSettings) {
			t.Errorf("%s: error = %v, want ErrInvalidSettings", name, err)
		}
	}
	if got := byURL(t, s, feedA); got.DownloadMode != ModeManual || got.MaxNewPerCheck != 10 {
		t.Errorf("a refused change altered the podcast: %+v", got)
	}
	if err := s.UpdateSettings(t.Context(), 999, good); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("unknown podcast: error = %v, want ErrPodcastNotFound", err)
	}
}

func TestDuePodcastsUsesTheIntervalOfEachPodcast(t *testing.T) {
	s := openTemp(t)
	fast := save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day1).PodcastID
	slow := save(t, s, Podcast{FeedURL: feedB, Title: "B"}, day1).PodcastID
	check(t, s.UpdateSettings(t.Context(), fast, Settings{Mode: ModeAuto, MaxNewPerCheck: 3, CheckEvery: 30 * time.Minute}))
	check(t, s.UpdateSettings(t.Context(), slow, Settings{Mode: ModeAuto, MaxNewPerCheck: 3, CheckEvery: 24 * time.Hour}))

	ids := func(now time.Time) (got []int64) {
		t.Helper()
		ps, err := s.DuePodcasts(t.Context(), now, time.Hour) // the default is one hour
		check(t, err)
		for _, p := range ps {
			got = append(got, p.ID)
		}
		return got
	}
	if got := ids(day1.Add(29 * time.Minute)); len(got) != 0 {
		t.Errorf("after 29 minutes: due = %v, want none", got)
	}
	if got := ids(day1.Add(30 * time.Minute)); !reflect.DeepEqual(got, []int64{fast}) {
		t.Errorf("after 30 minutes: due = %v, want only %d", got, fast)
	}
	if got := ids(day1.Add(24 * time.Hour)); len(got) != 2 {
		t.Errorf("after a day: due = %v, want both", got)
	}

	check(t, s.UpdateSettings(t.Context(), slow, Settings{Mode: ModeAuto, MaxNewPerCheck: 3})) // default interval again
	if got := ids(day1.Add(time.Hour)); len(got) != 2 {
		t.Errorf("default interval, after an hour: due = %v, want both", got)
	}
}

func TestSavePodcastTellsWhichEpisodesAreNew(t *testing.T) {
	s := openTemp(t)
	first := save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day1, ep("a", "A", day1, "u1"))
	if len(first.AddedIDs) != 1 {
		t.Fatalf("first save: AddedIDs = %v, want 1", first.AddedIDs)
	}
	second := save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day2,
		ep("a", "A", day1, "u1"), ep("b", "B", day2, "u2"), ep("c", "C", day2.Add(time.Hour), "u3"))
	want := map[string]bool{"b": true, "c": true}
	got := map[string]bool{}
	for _, e := range episodes(t, s, second.PodcastID) {
		for _, id := range second.AddedIDs {
			if e.ID == id {
				got[e.Identity] = true
			}
		}
	}
	if !reflect.DeepEqual(got, want) || second.Added != 2 {
		t.Errorf("second save: new = %v (Added %d), want b and c", got, second.Added)
	}
}

func TestQueueDownloadsAsksForTheGivenEpisodesOnly(t *testing.T) {
	s := openTemp(t)
	podcastID, ids := threeEpisodes(t, s, feedA)
	if got := due(t, s, day2); len(got) != 0 {
		t.Fatalf("nothing asked: due = %v, want none (no automatic download of old episodes)", got)
	}
	check(t, s.QueueDownloads(t.Context(), ids["e1"], ids["e3"]))
	if got := due(t, s, day2); !reflect.DeepEqual(got, []string{"e3", "e1"}) {
		t.Errorf("due = %v, want e3 then e1", got)
	}

	// A finished download is not started again.
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e3"]}, Status: DownloadDone, AudioPath: "a/e3.mp3", Size: 3})
	check(t, s.QueueDownloads(t.Context(), ids["e3"]))
	d, err := s.EpisodeView(t.Context(), ids["e3"])
	if err != nil || d.State != StateDownloaded {
		t.Errorf("e3 after a second request: %+v, %v, want it still downloaded", d.State, err)
	}

	// A failed one is not retried by a mere request: only RetryDownload does.
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e2"]}, Status: DownloadFailed, LastError: "boom"})
	check(t, s.QueueDownloads(t.Context(), ids["e2"]))
	if v, _ := s.EpisodeView(t.Context(), ids["e2"]); v.State != StateFailed {
		t.Errorf("e2 = %s, want failed", v.State)
	}
	_ = podcastID
}

func TestManualAndStreamingModesDownloadNothingOnTheirOwn(t *testing.T) {
	s := openTemp(t)
	podcastID, ids := threeEpisodes(t, s, feedA)
	check(t, s.QueueDownloads(t.Context(), ids["e1"]))

	check(t, s.UpdateSettings(t.Context(), podcastID, Settings{Mode: ModeStream, MaxNewPerCheck: 3}))
	if got := due(t, s, day2); len(got) != 0 {
		t.Errorf("streaming only: due = %v, want none", got)
	}
	if v, _ := s.EpisodeView(t.Context(), ids["e1"]); v.State != StateMissing {
		t.Errorf("streaming only: e1 = %s, want missing", v.State)
	}

	check(t, s.UpdateSettings(t.Context(), podcastID, Settings{Mode: ModeManual, MaxNewPerCheck: 3}))
	if got := due(t, s, day2); !reflect.DeepEqual(got, []string{"e1"}) {
		t.Errorf("manual: due = %v, want what was asked for by hand", got)
	}
}

func TestEpisodeStatesWithoutALimit(t *testing.T) {
	s := openTemp(t)
	podcastID, ids := threeEpisodes(t, s, feedA)
	views, _, err := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: podcastID})
	check(t, err)
	for _, v := range views {
		if v.State != StateMissing {
			t.Errorf("%s = %s, want missing until it is asked for", v.Episode.Identity, v.State)
		}
	}
	check(t, s.QueueDownloads(t.Context(), ids["e2"]))
	stats, err := s.PodcastStats(t.Context())
	check(t, err)
	if want := (Stats{Episodes: 3, Pending: 1, Missing: 2}); stats[podcastID] != want {
		t.Errorf("stats = %+v, want %+v", stats[podcastID], want)
	}
}

func TestCustomDetailsSurviveTheFeed(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "Feed title", Description: "Feed description", Author: "Feed author"}, day1).PodcastID

	check(t, s.UpdateDetails(t.Context(), id, Details{Title: "Mine", Description: "My words", Author: "Me"}))
	p := byURL(t, s, feedA)
	if p.Title != "Mine" || p.Description != "My words" || p.Author != "Me" {
		t.Errorf("after UpdateDetails(): %q, %q, %q", p.Title, p.Description, p.Author)
	}
	save(t, s, Podcast{FeedURL: feedA, Title: "Feed title 2", Description: "Feed description 2", Author: "Feed author 2"}, day2)
	p = byURL(t, s, feedA)
	if p.Title != "Mine" || p.Description != "My words" || p.Author != "Me" {
		t.Errorf("after a refresh: %q, %q, %q, want my details kept", p.Title, p.Description, p.Author)
	}
	if p.Feed != (Details{"Feed title 2", "Feed description 2", "Feed author 2"}) {
		t.Errorf("Feed = %+v, want what the feed says now", p.Feed)
	}

	check(t, s.UpdateDetails(t.Context(), id, Details{})) // empty: back to what the feed says
	if p := byURL(t, s, feedA); p.Title != "Feed title 2" || p.Author != "Feed author 2" {
		t.Errorf("after clearing: %q, %q, want the feed's", p.Title, p.Author)
	}
	if err := s.UpdateDetails(t.Context(), 999, Details{Title: "x"}); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("unknown podcast: error = %v", err)
	}
}

// What was paused before the migration is unsubscribed after it; nothing is lost.
func TestMigrationKeepsPausedPodcastsAsUnsubscribed(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "old.db"))
	check(t, err)
	defer db.Close()
	all, err := fs.Sub(migrationFiles, "migrations")
	check(t, err)
	names, err := fs.Glob(all, "*.sql")
	check(t, err)
	if len(names) < 8 {
		t.Fatalf("%d migrations, want at least 8", len(names))
	}
	// The migrations before the subscription model (0008), then two podcasts of that time.
	before := mapOf(t, all, names[:7])
	check(t, migrate(t.Context(), db, before))
	for _, row := range []struct {
		url    string
		paused int
	}{{"https://a.example", 0}, {"https://b.example", 1}} {
		_, err := db.Exec(`INSERT INTO podcasts (feed_url, title, description, author, link, language, image_url,
created_at, updated_at, last_fetched_at, paused) VALUES (?1, 'T', '', '', '', '', '', ?2, ?2, ?2, ?3)`,
			row.url, "2026-12-01T06:00:00Z", row.paused)
		check(t, err)
	}
	check(t, migrate(t.Context(), db, mapOf(t, all, names)))

	got := map[string]bool{}
	rows, err := db.Query("SELECT feed_url, subscribed FROM podcasts")
	check(t, err)
	defer rows.Close()
	for rows.Next() {
		var u string
		var on bool
		check(t, rows.Scan(&u, &on))
		got[u] = on
	}
	if want := map[string]bool{"https://a.example": true, "https://b.example": false}; !reflect.DeepEqual(got, want) {
		t.Errorf("subscribed after the migration = %v, want %v", got, want)
	}
}

func TestEpisodesTellWhetherTheyCanBeDownloaded(t *testing.T) {
	s := openTemp(t)
	podcastID, ids := threeEpisodes(t, s, feedA)
	can := func() bool {
		t.Helper()
		v, err := s.EpisodeView(t.Context(), ids["e1"])
		check(t, err)
		return v.CanDownload
	}
	if !can() {
		t.Error("subscribed, automatic: CanDownload = false")
	}
	check(t, s.UpdateSettings(t.Context(), podcastID, Settings{Mode: ModeManual, MaxNewPerCheck: 3}))
	if !can() {
		t.Error("subscribed, manual: CanDownload = false")
	}
	check(t, s.UpdateSettings(t.Context(), podcastID, Settings{Mode: ModeStream, MaxNewPerCheck: 3}))
	if can() {
		t.Error("streaming only: CanDownload = true")
	}
	check(t, s.UpdateSettings(t.Context(), podcastID, Settings{Mode: ModeAuto, MaxNewPerCheck: 3}))
	check(t, s.Unsubscribe(t.Context(), podcastID))
	if can() {
		t.Error("unsubscribed: CanDownload = true")
	}
}
