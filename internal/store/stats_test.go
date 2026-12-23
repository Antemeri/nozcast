package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestListeningSessionsTrackRealTimeCoalesceAndRejectManualSeeks(t *testing.T) {
	s := openTemp(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	u, err := s.CreateFirstAdmin(t.Context(), "alice", "hash", now)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithUser(t.Context(), u.ID)

	res, err := s.SavePodcast(ctx, Podcast{FeedURL: "https://example.org/s.xml", Title: "L'Heure du Phare"}, []Episode{
		{Identity: "e1", Title: "Épisode 1", PublishedAt: now, EnclosureURL: "https://example.org/1.mp3"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	epID := episodes(t, s, res.PodcastID)[0].ID

	// Day 1: two contiguous pings 30s apart -> merged into 1 session of 60s.
	t0 := now.Add(-24 * time.Hour)
	if _, err := s.SaveListening(ctx, Listening{EpisodeID: epID, Position: 30, Duration: 3600, Source: "web", PlaybackRate: 1.5, UpdatedAt: t0}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveListening(ctx, Listening{EpisodeID: epID, Position: 60, Duration: 3600, Source: "web", PlaybackRate: 1.5, UpdatedAt: t0.Add(25 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	// Sudden manual seek +2000s in 2 seconds -> must NOT be added to listened seconds.
	if _, err := s.SaveListening(ctx, Listening{EpisodeID: epID, Position: 2060, Duration: 3600, Source: "web", PlaybackRate: 1.5, UpdatedAt: t0.Add(27 * time.Second)}); err != nil {
		t.Fatal(err)
	}

	// Day 2 (today): offline sync after 10 min listening on API, finishing the episode -> 2nd session.
	if _, err := s.SaveListening(ctx, Listening{EpisodeID: epID, Position: 2660, Duration: 3600, Played: true, Source: "api", PlaybackRate: 1.0, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}

	got, err := s.ListeningStats(ctx, "7d", now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sessions != 2 {
		t.Errorf("sessions = %d, want 2", got.Sessions)
	}
	if got.ListenedSeconds != 660 { // 30 + 30 (day 1) + 600 (day 2), manual 2000s seek ignored
		t.Errorf("listened_seconds = %v, want 660", got.ListenedSeconds)
	}
	if got.EpisodesFinished != 1 || got.AllTimeFinished != 1 {
		t.Errorf("finished = (%d, %d), want (1, 1)", got.EpisodesFinished, got.AllTimeFinished)
	}
	if got.CurrentStreak != 2 || got.LongestStreak != 2 {
		t.Errorf("streaks = (%d, %d), want (2, 2)", got.CurrentStreak, got.LongestStreak)
	}
	if got.WebSeconds != 60 || got.APISeconds != 600 {
		t.Errorf("sources = (web=%v, api=%v), want (60, 600)", got.WebSeconds, got.APISeconds)
	}
	if len(got.TopPodcasts) != 1 || got.TopPodcasts[0].Title != "L'Heure du Phare" {
		t.Errorf("top podcasts = %+v", got.TopPodcasts)
	}
}

func TestActivityLogFiltersAndOrdersNewestFirst(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	base := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	for i, a := range []Activity{
		{At: base, Category: ActivityFeed, Level: LevelWarn, Event: "feed.failed", Summary: "timeout"},
		{At: base.Add(time.Minute), Category: ActivitySystem, Level: LevelInfo, Event: "backup.daily", Summary: "nozcast-2026-12-20.db"},
		{At: base.Add(2 * time.Minute), Category: ActivityDownload, Level: LevelError, Event: "download.failed", Summary: "502"},
	} {
		if err := s.LogActivity(ctx, a); err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
	}
	all, err := s.ListActivity(ctx, "", "", 10)
	if err != nil || len(all) != 3 || all[0].Event != "download.failed" || all[2].Event != "feed.failed" {
		t.Fatalf("all = %+v, err = %v", all, err)
	}
	onlySys, err := s.ListActivity(ctx, ActivitySystem, "", 10)
	if err != nil || len(onlySys) != 1 || onlySys[0].Event != "backup.daily" {
		t.Fatalf("system = %+v, err = %v", onlySys, err)
	}
}

func TestActivityComesWithTheTitleOfWhatItIsAbout(t *testing.T) {
	s, ctx, podcastID, ids, now := heardAndMarked(t)
	for i, a := range []Activity{
		{Event: "feed.failed", PodcastID: podcastID},
		{Event: "download.failed", PodcastID: podcastID, EpisodeID: ids[2]},
		{Event: "backup.daily"},
	} {
		a.At, a.Category, a.Level = now.Add(-time.Duration(i)*time.Minute), ActivitySystem, LevelInfo
		check(t, s.LogActivity(ctx, a))
	}
	all, err := s.ListActivity(ctx, "", "", 10)
	check(t, err)
	if len(all) != 3 || all[0].Title != "P" || all[1].Title != "E2" || all[2].Title != "" {
		t.Errorf("activity = %+v, want the titles P, E2 and none", all)
	}
}

// heardAndMarked is a podcast of 6 episodes of an hour, the newest first, for one account.
func heardAndMarked(t *testing.T) (s *Store, ctx context.Context, podcastID int64, ids []int64, now time.Time) {
	t.Helper()
	s = openTemp(t)
	now = time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	_, ctx = newUser(t, s, "alice", true)
	var eps []Episode
	for i := range 6 {
		n := strconv.Itoa(i)
		eps = append(eps, Episode{Identity: n, Title: "E" + n, PublishedAt: now.AddDate(0, 0, -i), EnclosureURL: "https://e.org/" + n + ".mp3", DurationSeconds: 3600})
	}
	podcastID = save(t, s, Podcast{FeedURL: "https://e.org/f", Title: "P"}, now, eps...).PodcastID
	for _, e := range episodes(t, s, podcastID) {
		ids = append(ids, e.ID)
	}
	return s, ctx, podcastID, ids, now
}

func history(t *testing.T, s *Store, ctx context.Context) []int64 {
	t.Helper()
	views, total, err := s.ListEpisodeViews(ctx, EpisodeFilter{Listening: Played, ByListening: true})
	check(t, err)
	if total != len(views) {
		t.Errorf("total = %d for %d episodes", total, len(views))
	}
	return ids(views)
}

func TestMarkingAsPlayedIsNotListening(t *testing.T) {
	s, ctx, _, ids, now := heardAndMarked(t)
	for i := range 20 { // 5 minutes heard, 15 s at a time
		at := time.Duration(15*(i+1)) * time.Second
		_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[0], Position: at.Seconds(), Duration: 3600, Source: "api", UpdatedAt: now.Add(at)})
		check(t, err)
	}
	next := now.Add(24 * time.Hour)
	_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[0], Position: 3600, Duration: 3600, Played: true, Marked: true, Source: "api", UpdatedAt: next})
	check(t, err)
	for i := range 3 { // never started, marked and unmarked three times
		at := next.Add(time.Duration(i+1) * time.Hour)
		_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[1], Played: i%2 == 0, Marked: true, Source: "web", UpdatedAt: at})
		check(t, err)
	}
	got, err := s.ListeningStats(ctx, "all", next.Add(5*time.Hour))
	check(t, err)
	if got.ListenedSeconds != 300 || got.Sessions != 1 || got.ActiveDays != 1 || got.EpisodesFinished != 0 {
		t.Errorf("listened %v s in %d sessions on %d days, %d finished; want 300 s, 1, 1, 0", got.ListenedSeconds, got.Sessions, got.ActiveDays, got.EpisodesFinished)
	}
	if kept, err := s.EpisodeView(ctx, ids[0]); err != nil || !kept.Played || kept.Position != 3600 {
		t.Errorf("the mark itself is lost: %+v, %v", kept, err)
	}
}

func TestEpisodesMarkedInABatchStayOutOfTheHistory(t *testing.T) {
	s, ctx, podcast, ids, now := heardAndMarked(t)
	_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[0], Position: 3600, Duration: 3600, Played: true, Source: "api", UpdatedAt: now.Add(-24 * time.Hour)})
	check(t, err)
	_, err = s.SaveListening(ctx, Listening{EpisodeID: ids[4], Position: 100, Duration: 3600, Source: "api", UpdatedAt: now.Add(-48 * time.Hour)})
	check(t, err)
	if n, err := s.MarkOlderPlayed(ctx, podcast, ids[1], now); err != nil || n != 4 {
		t.Fatalf("MarkOlderPlayed() = %d, %v", n, err)
	}
	if n, err := s.BatchEpisodes(ctx, []int64{ids[1]}, "mark_played", now); err != nil || n != 1 {
		t.Fatalf("BatchEpisodes() = %d, %v", n, err)
	}
	// ids[4] was started for real before being marked: it is part of what was listened to.
	if got, want := history(t, s, ctx), []int64{ids[4], ids[0]}; !slices.Equal(got, want) {
		t.Errorf("history = %v, want %v", got, want)
	}
	stats, err := s.ListeningStats(ctx, "all", now)
	check(t, err)
	if stats.AllTimeFinished != 2 {
		t.Errorf("finished = %d, want 2", stats.AllTimeFinished)
	}
	if views, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{PodcastID: podcast, Listening: Played}); err != nil || len(views) != 6 {
		t.Errorf("%d episodes of the podcast are played (%v), want all 6", len(views), err)
	}
	// Listening to one of them for real puts it back.
	_, err = s.SaveListening(ctx, Listening{EpisodeID: ids[2], Position: 3600, Duration: 3600, Played: true, Source: "api", UpdatedAt: now.Add(time.Hour)})
	check(t, err)
	if got, want := history(t, s, ctx), []int64{ids[2], ids[4], ids[0]}; !slices.Equal(got, want) {
		t.Errorf("history after listening = %v, want %v", got, want)
	}
}

// Before 0025, nothing told the episodes marked in a batch from those that were heard, and the episodes that came
// from elsewhere than a feed were not in the search.
func TestMigrationFindsTheBatchesAndTheMissingEpisodesOfTheSearch(t *testing.T) {
	all, err := fs.Sub(migrationFiles, "migrations")
	check(t, err)
	names, err := fs.Glob(all, "*.sql")
	check(t, err)
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := openDB(path)
	check(t, err)
	check(t, migrate(t.Context(), db, mapOf(t, all, names[:24])))
	const day = "2026-12-01T06:00:00Z"
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		check(t, err)
	}
	exec(`INSERT INTO users (id, name, password_hash, is_admin, created_at) VALUES (1, 'alice', 'x', 1, ?)`, day)
	exec(`INSERT INTO podcasts (id, feed_url, title, description, author, link, language, image_url, created_at, updated_at, last_fetched_at)
VALUES (1, 'https://a.example', 'T', '', '', '', '', '', ?1, ?1, ?1)`, day)
	for id := 1; id <= 6; id++ {
		at := "2026-12-02T06:00:00Z" // 1, 2 and 3 were marked together
		if id > 3 {
			at = "2026-12-03T06:00:0" + strconv.Itoa(id/6) + "Z" // 4 and 5 finished in the same second, 6 after
		}
		exec(`INSERT INTO episodes (id, podcast_id, identity, guid, title, description, link, duration_seconds, episode_type, image_url,
enclosure_url, enclosure_type, enclosure_length, created_at, updated_at)
VALUES (?1, 1, ?1, '', 'Title' || ?1, '', '', 0, '', '', 'https://a.example/' || ?1, '', 0, ?2, ?2)`, id, day)
		exec(`INSERT INTO listening (user_id, episode_id, position_seconds, duration_seconds, played, updated_at, revision) VALUES (1, ?1, 9, 9, 1, ?2, ?1)`, id, at)
	}
	exec(`INSERT INTO episodes_fts (rowid, title, description, transcript) VALUES (1, 'Title1', '', '')`)
	check(t, db.Close())

	s, err := Open(t.Context(), path)
	check(t, err)
	defer s.Close()
	ctx := WithUser(t.Context(), 1)
	if got, want := history(t, s, ctx), []int64{6, 5, 4}; !slices.Equal(got, want) {
		t.Errorf("history = %v, want %v", got, want)
	}
	for _, title := range []string{"Title1", "Title5"} {
		if _, total, err := s.ListEpisodeViews(ctx, EpisodeFilter{Search: title}); err != nil || total != 1 {
			t.Errorf("%s: found %d (%v), want 1", title, total, err)
		}
	}
}

// Anyone on the internet can fail to log in: it must not push the rest out of the log.
func TestRefusedLoginsLeaveRoomInTheLog(t *testing.T) {
	s := openTemp(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	check(t, s.LogActivity(t.Context(), Activity{At: now, Category: ActivitySystem, Level: LevelWarn, Event: "check.done", Summary: "3 problems"}))
	for i := range maxActivityRows + 10 {
		check(t, s.LogActivity(t.Context(), Activity{At: now.Add(time.Duration(i) * time.Second), Category: ActivityAuth, Level: LevelWarn, Event: LoginFailed, Summary: strconv.Itoa(i)}))
	}
	system, err := s.ListActivity(t.Context(), ActivitySystem, "", 10)
	check(t, err)
	if len(system) != 1 {
		t.Error("the refused logins erased the result of the check")
	}
	logins, err := s.ListActivity(t.Context(), ActivityAuth, "", maxActivityRows)
	check(t, err)
	if len(logins) != maxLoginRows || logins[0].Summary != strconv.Itoa(maxActivityRows+9) {
		t.Errorf("%d refused logins, the last being %q, want the last %d", len(logins), logins[0].Summary, maxLoginRows)
	}
}
