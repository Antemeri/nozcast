package store

import (
	"errors"
	"testing"
	"time"
)

// openedAt saves a preview of a feed, opened at the time, with one episode.
func openedAt(t *testing.T, s *Store, feed string, at time.Time) (podcastID, episodeID int64) {
	t.Helper()
	res := save(t, s, Podcast{FeedURL: feed, Title: "Aperçu " + feed, Discovery: true}, at,
		Episode{Identity: "e", Title: "Épisode", PublishedAt: at, EnclosureURL: feed + "/e.mp3"})
	return res.PodcastID, episodes(t, s, res.PodcastID)[0].ID
}

func TestAbandonedPreviewsAreTheOnesNobodyListenedTo(t *testing.T) {
	s, _, _ := library(t) // a podcast of the library, and its downloads
	_, ctx := newUser(t, s, "alice", true)
	old := day1
	cutoff := old.AddDate(0, 0, 1) // previews opened before it are old enough

	idle, _ := openedAt(t, s, "https://idle.example", old)
	recent, _ := openedAt(t, s, "https://recent.example", old.AddDate(0, 0, 3))
	heard, heardEp := openedAt(t, s, "https://heard.example", old)
	queued, queuedEp := openedAt(t, s, "https://queued.example", old)
	loaded, loadedEp := openedAt(t, s, "https://loaded.example", old)
	_, err := s.SaveListening(ctx, Listening{EpisodeID: heardEp, Position: 1, Duration: 100, UpdatedAt: old})
	check(t, err)
	check(t, s.Enqueue(ctx, queuedEp, false))
	check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: loadedEp}, Status: DownloadDone, AudioPath: "x.mp3", Size: 1}))

	subscribed, _ := openedAt(t, s, "https://followed.example", old)
	check(t, s.Subscribe(t.Context(), subscribed))

	got, err := s.AbandonedPreviews(t.Context(), cutoff)
	check(t, err)
	if len(got) != 1 || got[0].ID != idle {
		var ids []int64
		for _, p := range got {
			ids = append(ids, p.ID)
		}
		t.Errorf("abandoned = %v, want only %d (not %d recent, %d heard, %d queued, %d downloaded, %d subscribed)", ids, idle, recent, heard, queued, loaded, subscribed)
	}
}

func TestDeletePreviewRemovesThePodcastAndItsEpisodes(t *testing.T) {
	s, kept, _ := library(t)
	id, epID := openedAt(t, s, "https://idle.example", day1)
	check(t, s.SaveChapters(t.Context(), epID, Fetched{URL: "https://idle.example/c.json", Body: "{}", At: day1}))
	check(t, s.SaveTranscript(t.Context(), epID, Fetched{URL: "https://idle.example/t.vtt", Type: "text/vtt", Body: "WEBVTT", At: day1}))
	slug, err := s.EnsureSlug(t.Context(), id, "idle")
	check(t, err)

	got, err := s.DeletePreview(t.Context(), id, day1.AddDate(0, 0, 1))
	check(t, err)
	if got.Slug != slug {
		t.Errorf("slug = %q, want the one of the podcast, to remove its folder", got.Slug)
	}
	if _, err := s.GetPodcast(t.Context(), id); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("the podcast is still there: %v", err)
	}
	var left int
	check(t, s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM episodes WHERE podcast_id = ?", id).Scan(&left))
	if left != 0 {
		t.Errorf("episodes left = %d, want none", left)
	}
	if eps := episodes(t, s, kept); len(eps) != 4 {
		t.Errorf("the episodes of the library = %d, want 4", len(eps))
	}
}

// Whatever happened since the list was made, a preview that is not one any more is not deleted.
func TestDeletePreviewRefusesWhatIsNotAnAbandonedPreview(t *testing.T) {
	s, kept, keptEps := library(t)
	_, ctx := newUser(t, s, "alice", true)
	cutoff := day1.AddDate(0, 0, 1)

	followed, _ := openedAt(t, s, "https://followed.example", day1)
	check(t, s.Subscribe(t.Context(), followed))
	heard, heardEp := openedAt(t, s, "https://heard.example", day1)
	_, err := s.SaveListening(ctx, Listening{EpisodeID: heardEp, Position: 5, Duration: 100, UpdatedAt: day1})
	check(t, err)
	loaded, loadedEp := openedAt(t, s, "https://loaded.example", day1)
	check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: loadedEp}, Status: DownloadDone, AudioPath: "x.mp3", Size: 1}))
	young, _ := openedAt(t, s, "https://young.example", day1.AddDate(0, 0, 3))

	for name, id := range map[string]int64{"followed": followed, "heard": heard, "downloaded": loaded, "young": young, "library": kept} {
		if _, err := s.DeletePreview(t.Context(), id, cutoff); !errors.Is(err, ErrNotAbandoned) {
			t.Errorf("%s: DeletePreview() error = %v, want ErrNotAbandoned", name, err)
		}
		if _, err := s.GetPodcast(t.Context(), id); err != nil {
			t.Errorf("%s: the podcast is gone: %v", name, err)
		}
	}
	if eps := episodes(t, s, kept); len(eps) != 4 || keptEps[4] == 0 {
		t.Errorf("episodes of the library = %d", len(eps))
	}
}
