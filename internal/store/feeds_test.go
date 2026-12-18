package store

import (
	"errors"
	"testing"
	"time"
)

const feedA, feedB = "https://a.example/feed", "https://b.example/feed"

func byURL(t *testing.T, s *Store, feedURL string) Podcast {
	t.Helper()
	p, err := s.PodcastByFeedURL(t.Context(), feedURL)
	if err != nil {
		t.Fatalf("PodcastByFeedURL(%q) error = %v", feedURL, err)
	}
	return p
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMoveFeedKeepsTheFormerAddress(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "P"}, day1).PodcastID
	if _, err := s.PodcastByFeedURL(t.Context(), feedB); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("unknown address: error = %v, want ErrPodcastNotFound", err)
	}

	check(t, s.MoveFeed(t.Context(), id, feedB, day2))
	for _, u := range []string{feedA, feedB} {
		if p := byURL(t, s, u); p.ID != id || p.FeedURL != feedB {
			t.Errorf("%s gives podcast %d at %q, want %d at %q", u, p.ID, p.FeedURL, id, feedB)
		}
	}
	// Saving under the former address updates the podcast and leaves its address alone.
	if res := save(t, s, Podcast{FeedURL: feedA, Title: "Q"}, day2); res.PodcastID != id {
		t.Errorf("saved as podcast %d, want %d", res.PodcastID, id)
	}
	if p := byURL(t, s, feedB); p.Title != "Q" || p.FeedURL != feedB {
		t.Errorf("podcast = %q at %q, want Q at %q", p.Title, p.FeedURL, feedB)
	}

	check(t, s.MoveFeed(t.Context(), id, feedA, day2)) // and back
	if p := byURL(t, s, feedB); p.ID != id || p.FeedURL != feedA {
		t.Errorf("after moving back: podcast %d at %q, want %d at %q", p.ID, p.FeedURL, id, feedA)
	}
}

func TestMoveFeedRefusesTheAddressOfAnotherPodcast(t *testing.T) {
	s := openTemp(t)
	a := save(t, s, Podcast{FeedURL: feedA}, day1).PodcastID
	b := save(t, s, Podcast{FeedURL: feedB}, day1).PodcastID
	if err := s.MoveFeed(t.Context(), a, feedB, day2); err == nil {
		t.Error("error = nil, want an error")
	}
	if byURL(t, s, feedA).ID != a || byURL(t, s, feedB).ID != b {
		t.Error("the addresses changed, want them untouched")
	}
}

func TestRememberFeedURL(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA}, day1).PodcastID
	for _, u := range []string{feedB, feedB, feedA} { // twice, and the current one, are harmless
		check(t, s.RememberFeedURL(t.Context(), id, u, day1))
	}
	if p := byURL(t, s, feedB); p.ID != id || p.FeedURL != feedA {
		t.Errorf("podcast %d at %q, want %d at %q", p.ID, p.FeedURL, id, feedA)
	}
}

func TestDuePodcasts(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA}, day1).PodcastID
	due := func(now time.Time) bool {
		t.Helper()
		ps, err := s.DuePodcasts(t.Context(), now, time.Hour)
		check(t, err)
		return len(ps) == 1
	}
	if due(day1.Add(59*time.Minute)) || !due(day1.Add(time.Hour)) {
		t.Error("want the podcast due one hour after its last check, not before")
	}

	check(t, s.MarkFetchFailed(t.Context(), id, "boom", day1.Add(3*time.Hour), day1))
	check(t, s.MarkFetchFailed(t.Context(), id, "boom again", day1.Add(4*time.Hour), day1))
	if due(day1.Add(3*time.Hour)) || !due(day1.Add(4*time.Hour)) {
		t.Error("after a failure, want the podcast due at the planned time, not before")
	}
	p := byURL(t, s, feedA)
	if p.FetchFailures != 2 || p.LastError != "boom again" || !p.NextFetchAt.Equal(day1.Add(4*time.Hour)) || !p.LastFetchedAt.Equal(day1) {
		t.Errorf("after two failures: %+v", p)
	}

	check(t, s.MarkFetched(t.Context(), id, `"v2"`, "yesterday", day2))
	p = byURL(t, s, feedA)
	if p.FetchFailures != 0 || p.LastError != "" || !p.NextFetchAt.IsZero() || !p.LastFetchedAt.Equal(day2) || p.ETag != `"v2"` || p.LastModified != "yesterday" {
		t.Errorf("after a success: %+v", p)
	}
}

func ep(identity, title string, at time.Time, url string) Episode {
	return Episode{Identity: identity, Title: title, PublishedAt: at, EnclosureURL: url}
}

func TestSavePodcastRecognisesEpisodesUnderNewIdentities(t *testing.T) {
	noDate := time.Time{}
	tests := map[string]struct {
		before, after []Episode
		want          int // episodes in the end
	}{
		"same title, same second": {
			[]Episode{ep("old", "T", day1, "u1")}, []Episode{ep("new", "T", day1, "u2")}, 1},
		"republished the same day with other audio": {
			[]Episode{ep("old", "T", day1, "u1")}, []Episode{ep("new", "T", day1.Add(time.Hour), "u2")}, 2},
		"other title": {
			[]Episode{ep("old", "T", day1, "u1")}, []Episode{ep("new", "U", day1, "u2")}, 2},
		"both still in the feed": {
			[]Episode{ep("old", "T", day1, "u1")}, []Episode{ep("old", "T", day1, "u1"), ep("new", "T", day1, "u2")}, 2},
		"ambiguous": {
			[]Episode{ep("old1", "T", day1, "u1"), ep("old2", "T", day1, "u2")}, []Episode{ep("new", "T", day1, "u3")}, 3},
		"ambiguous in the feed": {
			[]Episode{ep("old", "T", day1, "u1")}, []Episode{ep("new1", "T", day1, "u2"), ep("new2", "T", day1, "u3")}, 3},
		"no date": {
			[]Episode{ep("old", "T", noDate, "u1")}, []Episode{ep("new", "T", noDate, "u2")}, 2},
		"no title": {
			[]Episode{ep("old", "", day1, "u1")}, []Episode{ep("new", "", day1, "u2")}, 2},
		"GUID reused by another episode": {
			[]Episode{ep("same", "T", day1, "u1")}, []Episode{ep("same", "U", day2, "u2")}, 2},
		"corrected title": {
			[]Episode{ep("same", "T", day1, "u1")}, []Episode{ep("same", "U", day1, "u2")}, 1},
		"corrected date and audio": {
			[]Episode{ep("same", "T", day1, "u1")}, []Episode{ep("same", "T", day2, "u2")}, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := openTemp(t)
			id := save(t, s, Podcast{FeedURL: feedA}, day1, tt.before...).PodcastID
			first := episodes(t, s, id)
			for range 2 { // the second time must change nothing
				save(t, s, Podcast{FeedURL: feedA}, day2, tt.after...)
				if got := episodes(t, s, id); len(got) != tt.want {
					t.Fatalf("got %d episodes, want %d: %+v", len(got), tt.want, got)
				}
			}
			if tt.want == 1 {
				got := episodes(t, s, id)[0]
				if want := tt.after[0]; got.ID != first[0].ID || got.Identity != want.Identity || got.EnclosureURL != want.EnclosureURL {
					t.Errorf("episode = %+v, want number %d updated with %+v", got, first[0].ID, want)
				}
			}
		})
	}
}

func TestSharesEpisodes(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA}, day1, ep("a", "T", day1, "u1")).PodcastID
	for name, tt := range map[string]struct {
		eps  []Episode
		want bool
	}{
		"same identity":   {[]Episode{ep("z", "Z", day2, "u9"), ep("a", "X", day2, "u2")}, true},
		"title and date":  {[]Episode{ep("b", "T", day1, "u2")}, true},
		"nothing related": {[]Episode{ep("b", "U", day1, "u2")}, false},
		"empty":           {nil, false},
	} {
		if got, err := s.SharesEpisodes(t.Context(), id, tt.eps); err != nil || got != tt.want {
			t.Errorf("%s: SharesEpisodes() = %v, %v, want %v", name, got, err, tt.want)
		}
	}
}

func TestUnsubscribedPodcast(t *testing.T) {
	s := openTemp(t)
	p := Podcast{FeedURL: feedA, Title: "P", Description: "D"}
	for i, want := range []bool{true, false} { // the second time, it is already known
		if added, err := s.AddUnsubscribed(t.Context(), p, day1); err != nil || added != want {
			t.Fatalf("AddUnsubscribed() number %d = %v, %v, want %v", i+1, added, err, want)
		}
	}
	got := byURL(t, s, feedA)
	if got.Subscribed || got.Title != "P" || got.Description != "D" || got.EpisodeCount != 0 {
		t.Errorf("podcast = %+v, want it unsubscribed, without episodes", got)
	}
	count := func() (due, queued int) {
		t.Helper()
		ps, err := s.DuePodcasts(t.Context(), day2.Add(24*time.Hour), time.Hour)
		check(t, err)
		ds, err := s.DueDownloads(t.Context(), 100, day2)
		check(t, err)
		return len(ps), len(ds)
	}
	res := save(t, s, p, day1, ep("a", "T", day1, "u1"))
	check(t, s.QueueDownloads(t.Context(), res.AddedIDs...))
	if due, queued := count(); due != 0 || queued != 0 {
		t.Errorf("unsubscribed: %d feeds to check, %d downloads, want none", due, queued)
	}
	check(t, s.Subscribe(t.Context(), got.ID))
	if due, queued := count(); due != 1 || queued != 1 || !byURL(t, s, feedA).Subscribed {
		t.Errorf("subscribed: %d feeds to check, %d downloads, want one of each", due, queued)
	}
}

func TestAddUnsubscribedLeavesASubscribedPodcastAlone(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "P"}, day1).PodcastID
	check(t, s.MoveFeed(t.Context(), id, feedB, day1))
	for _, u := range []string{feedA, feedB} {
		if added, err := s.AddUnsubscribed(t.Context(), Podcast{FeedURL: u, Title: "Q"}, day2); err != nil || added {
			t.Errorf("AddUnsubscribed(%s) = %v, %v, want false", u, added, err)
		}
	}
	if p := byURL(t, s, feedA); !p.Subscribed || p.Title != "P" {
		t.Errorf("podcast = %+v, want it untouched", p)
	}
}

func TestListPodcastsPutsUnsubscribedOnesLast(t *testing.T) {
	s := openTemp(t)
	if _, err := s.AddUnsubscribed(t.Context(), Podcast{FeedURL: feedA, Title: "A"}, day1); err != nil {
		t.Fatal(err)
	}
	save(t, s, Podcast{FeedURL: feedB, Title: "B"}, day1)
	if ps, err := s.ListPodcasts(t.Context()); err != nil || len(ps) != 2 || ps[0].Title != "B" {
		t.Errorf("podcasts = %+v, %v, want B first", ps, err)
	}
}
