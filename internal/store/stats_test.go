package store

import (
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
