package store

import (
	"errors"
	"testing"
)

func TestFeedToken(t *testing.T) {
	s := openTemp(t)
	a := save(t, s, Podcast{FeedURL: feedA}, day1).PodcastID
	b := save(t, s, Podcast{FeedURL: feedB}, day1).PodcastID
	token := func(id int64, renew bool) string {
		t.Helper()
		tok, err := s.FeedToken(t.Context(), id, renew)
		if err != nil || len(tok) < 22 { // 22 characters hold 128 bits at best
			t.Fatalf("FeedToken() = %q, %v, want a long token", tok, err)
		}
		return tok
	}
	first := token(a, false)
	if again := token(a, false); again != first {
		t.Errorf("second call = %q, want the same token %q", again, first)
	}
	if token(b, false) == first {
		t.Error("two podcasts share a token")
	}
	if p, err := s.PodcastByFeedToken(t.Context(), first); err != nil || p.ID != a {
		t.Errorf("PodcastByFeedToken() = %d, %v, want %d", p.ID, err, a)
	}

	renewed := token(a, true)
	if renewed == first {
		t.Error("the token did not change")
	}
	for _, tok := range []string{first, "", "x"} {
		if _, err := s.PodcastByFeedToken(t.Context(), tok); !errors.Is(err, ErrPodcastNotFound) {
			t.Errorf("token %q: error = %v, want ErrPodcastNotFound", tok, err)
		}
	}
	if _, err := s.FeedToken(t.Context(), 42, false); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("unknown podcast: error = %v, want ErrPodcastNotFound", err)
	}
}

func TestDownloadedEpisodes(t *testing.T) {
	s := openTemp(t)
	a := save(t, s, Podcast{FeedURL: feedA}, day1,
		ep("old", "Old", day1, "u1"), ep("new", "New", day2, "u2"), ep("todo", "To do", day2, "u3")).PodcastID
	b := save(t, s, Podcast{FeedURL: feedB}, day1, ep("other", "Other", day1, "u4")).PodcastID
	ids := map[string]int64{}
	for _, podcast := range []int64{a, b} {
		for _, e := range episodes(t, s, podcast) {
			ids[e.Title] = e.ID
			if e.Title != "To do" {
				check(t, s.SaveDownload(t.Context(), Download{Episode: e, Status: DownloadDone, AudioPath: e.Title + ".mp3", Size: 5}))
			}
		}
	}
	check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: ids["To do"]}, Status: DownloadPending, Attempts: 1}))
	check(t, s.RetryDownload(t.Context(), ids["Old"])) // its file stays there meanwhile

	got, err := s.DownloadedEpisodes(t.Context(), a)
	if err != nil || len(got) != 2 || got[0].Episode.Title != "New" || got[1].Episode.Title != "Old" || got[0].AudioPath != "New.mp3" || got[0].Size != 5 {
		t.Errorf("DownloadedEpisodes() = %+v, %v, want New then Old", got, err)
	}
	if d, err := s.DownloadedEpisode(t.Context(), a, ids["New"]); err != nil || d.AudioPath != "New.mp3" {
		t.Errorf("DownloadedEpisode() = %+v, %v, want New", d, err)
	}
	for _, title := range []string{"To do", "Other"} { // not downloaded, and of another podcast
		if _, err := s.DownloadedEpisode(t.Context(), a, ids[title]); !errors.Is(err, ErrEpisodeNotFound) {
			t.Errorf("%s: error = %v, want ErrEpisodeNotFound", title, err)
		}
	}
}
