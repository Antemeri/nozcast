//go:build !race

package store

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// TestPerformanceAtScale seeds 60 podcasts x 250 episodes (15,000 episodes) and measures
// the hot queries to verify they stay fast at full-library scale.
func TestPerformanceAtScale(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 15k-episode scale test in -short mode")
	}
	s := openTemp(t)
	_, ctx := newUser(t, s, "alice", true)

	const numPodcasts = 60
	const epsPerPodcast = 250
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	seedStart := time.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	check(t, err)
	podStmt, err := tx.PrepareContext(ctx, `
INSERT INTO podcasts (title, description, author, link, language, image_url,
                      created_at, updated_at, last_fetched_at, feed_url, subscribed, discovery, keep_last)
VALUES (?, '', 'Author', '', 'fr', '', ?, ?, ?, ?, 1, 0, ?)`)
	check(t, err)
	epStmt, err := tx.PrepareContext(ctx, `
INSERT INTO episodes (podcast_id, identity, guid, title, description, link, published_at,
                      duration_seconds, episode_type, season, number, image_url,
                      enclosure_url, enclosure_type, enclosure_length, chapters_url, transcript_url, transcript_type, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, '', ?, 1800, 'full', ?, ?, '', 'https://example.com/a.mp3', 'audio/mpeg', 1000000, '', '', '', ?, ?)`)
	check(t, err)
	dlStmt, err := tx.PrepareContext(ctx, `
INSERT INTO downloads (episode_id, status, attempts, last_error, base_path, audio_path, size, sha256, completed_at)
VALUES (?, 'done', 0, '', ?, ?, 1000000, 'abc', ?)`)
	check(t, err)
	listenStmt, err := tx.PrepareContext(ctx, `
INSERT INTO listening (user_id, episode_id, position_seconds, duration_seconds, played, updated_at, revision)
VALUES (1, ?, ?, 1800, ?, ?, ?)`)
	check(t, err)

	var epID int64
	var rev int64
	for p := 1; p <= numPodcasts; p++ {
		keepLast := 0
		if p%10 == 0 {
			keepLast = 10
		}
		nowStr := formatTime(baseTime)
		res, err := podStmt.ExecContext(ctx, fmt.Sprintf("Podcast %02d", p), nowStr, nowStr, nowStr, fmt.Sprintf("https://example.com/feed/%d.xml", p), keepLast)
		check(t, err)
		pid, _ := res.LastInsertId()
		for e := 1; e <= epsPerPodcast; e++ {
			epID++
			pub := baseTime.Add(time.Duration(p*3+e*24) * time.Hour)
			pubStr := formatTime(pub)
			title := fmt.Sprintf("Épisode %d du podcast %d", e, p)
			desc := "Chronique hebdomadaire autour de la mer et des navigateurs."
			if e%50 == 0 {
				title = fmt.Sprintf("Spécial phare #%d", e)
				desc = "Entretien exclusif sur le grand phare breton."
			}
			_, err := epStmt.ExecContext(ctx, pid, fmt.Sprintf("id-%d-%d", p, e), fmt.Sprintf("id-%d-%d", p, e),
				title, desc, pubStr, (e/50)+1, e, nowStr, nowStr)
			check(t, err)
			if e > 150 { // 100 downloaded per podcast = 6,000 downloaded
				_, err = dlStmt.ExecContext(ctx, epID, fmt.Sprintf("p%d/%d", p, e), fmt.Sprintf("p%d/%d.mp3", p, e), formatTime(pub))
				check(t, err)
			}
			if e%12 == 0 { // ~1,200 listening entries
				rev++
				played := 1
				pos := 1800.0
				if p <= 5 && e == 240 { // 5 in-progress
					played = 0
					pos = 600.0
				}
				_, err = listenStmt.ExecContext(ctx, epID, pos, played, formatTime(pub.Add(time.Hour)), rev)
				check(t, err)
			}
		}
	}
	podStmt.Close()
	epStmt.Close()
	dlStmt.Close()
	listenStmt.Close()
	// Populate FTS index in bulk.
	_, err = tx.ExecContext(ctx, `INSERT INTO episodes_fts (rowid, title, description, transcript) SELECT id, title, description, '' FROM episodes`)
	check(t, err)
	check(t, tx.Commit())

	for p := int64(1); p <= 5; p++ {
		check(t, s.SetFavorite(ctx, p, true, baseTime))
	}
	t.Logf("seeded %d episodes in %v", epID, time.Since(seedStart).Round(time.Millisecond))

	measure := func(name string, budget time.Duration, fn func() error) {
		t.Helper()
		// The fastest of 5 runs: the others also measure what else the computer was doing.
		best := time.Duration(math.MaxInt64)
		for range 5 {
			start := time.Now()
			check(t, fn())
			best = min(best, time.Since(start))
		}
		t.Logf("%-28s best=%v (budget=%v)", name, best.Round(time.Microsecond), budget)
		if best > budget {
			t.Errorf("%s too slow: best=%v > budget=%v", name, best, budget)
		}
	}

	measure("PodcastStats (60 pods)", 250*time.Millisecond, func() error {
		stats, err := s.PodcastStats(ctx)
		if err == nil && len(stats) != numPodcasts {
			return fmt.Errorf("got %d stats", len(stats))
		}
		return err
	})
	measure("Home downloaded (limit 20)", 250*time.Millisecond, func() error {
		_, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Listening: Unplayed, State: StateDownloaded, Limit: 20})
		return err
	})
	measure("Home favorites (limit 20)", 250*time.Millisecond, func() error {
		_, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Listening: Unplayed, Favorite: true, Limit: 20})
		return err
	})
	measure("Podcast page (limit 40)", 100*time.Millisecond, func() error {
		_, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{PodcastID: 1, Limit: 40})
		return err
	})
	measure("History played (limit 40)", 200*time.Millisecond, func() error {
		_, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Listening: Played, ByListening: true, Limit: 40})
		return err
	})
	measure("History in_progress", 200*time.Millisecond, func() error {
		_, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Listening: InProgress, ByListening: true, Limit: 20})
		return err
	})
	measure("FTS5 search 'phare'", 250*time.Millisecond, func() error {
		_, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Search: "phare", Limit: 40})
		return err
	})
	measure("RemovableAudio (keep_last)", 200*time.Millisecond, func() error {
		_, err := s.RemovableAudio(ctx, baseTime.AddDate(2, 0, 0), 7*24*time.Hour)
		return err
	})
}
