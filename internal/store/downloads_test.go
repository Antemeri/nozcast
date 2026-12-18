package store

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// threeEpisodes saves a podcast with episodes e1 (oldest) to e3 (newest) and returns their IDs by identity.
func threeEpisodes(t *testing.T, s *Store, feedURL string) (podcastID int64, ids map[string]int64) {
	t.Helper()
	var eps []Episode
	for i := 1; i <= 3; i++ {
		eps = append(eps, Episode{Identity: fmt.Sprintf("e%d", i), PublishedAt: day1.Add(time.Duration(i) * time.Hour)})
	}
	res := save(t, s, Podcast{FeedURL: feedURL}, day1, eps...)
	ids = map[string]int64{}
	for _, e := range episodes(t, s, res.PodcastID) {
		ids[e.Identity] = e.ID
	}
	return res.PodcastID, ids
}

func due(t *testing.T, s *Store, now time.Time) []string {
	t.Helper()
	ds, err := s.DueDownloads(t.Context(), 100, now)
	if err != nil {
		t.Fatalf("DueDownloads() error = %v", err)
	}
	var got []string
	for _, d := range ds {
		got = append(got, d.Episode.Identity)
	}
	return got
}

func saveDownload(t *testing.T, s *Store, d Download) {
	t.Helper()
	if err := s.SaveDownload(t.Context(), d); err != nil {
		t.Fatalf("SaveDownload() error = %v", err)
	}
}

func TestDueDownloadsWaitsForNextAttemptAndSkipsFailed(t *testing.T) {
	s := openTemp(t)
	_, ids := threeEpisodes(t, s, "https://a.example")
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e3"]}, Status: DownloadPending, Attempts: 1, NextAttemptAt: day2})
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e2"]}, Status: DownloadFailed, Attempts: 6})
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e1"]}, Status: DownloadPending})

	if got, want := due(t, s, day2.Add(-time.Second)), []string{"e1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("before the next attempt: due = %v, want %v", got, want)
	}
	if got, want := due(t, s, day2), []string{"e3", "e1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("at the next attempt: due = %v, want %v", got, want)
	}
}

func TestSaveDownloadRoundTrip(t *testing.T) {
	s := openTemp(t)
	_, ids := threeEpisodes(t, s, "https://a.example")
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e3"]}, Status: DownloadPending, Attempts: 1, NextAttemptAt: day2, LastError: "boom"})
	want := Download{
		Episode: Episode{ID: ids["e3"]}, Status: DownloadDone, Attempts: 1, LastError: "image: 404",
		BasePath: "a/2026/x", AudioPath: "a/2026/x.mp3", Size: 12, SHA256: "abc", CompletedAt: day2,
	}
	saveDownload(t, s, want)

	saveDownload(t, s, Download{Episode: Episode{ID: ids["e2"]}, Status: DownloadPending})
	all, err := s.ListDownloads(t.Context())
	if err != nil || len(all) != 2 {
		t.Fatalf("ListDownloads() = %d downloads, %v, want 2", len(all), err)
	}
	got := all[0]
	if got.Episode.Identity != "e3" {
		t.Errorf("first download is %q, want e3", got.Episode.Identity)
	}
	got.Episode = want.Episode
	if !reflect.DeepEqual(got, want) {
		t.Errorf("download = %+v\nwant %+v", got, want)
	}
	if all[1].Status != DownloadPending || all[1].Episode.Identity != "e2" {
		t.Errorf("second download = %+v, want e2 pending", all[1])
	}
}

func TestRetryDownload(t *testing.T) {
	s := openTemp(t)
	_, ids := threeEpisodes(t, s, "https://a.example")
	saveDownload(t, s, Download{Episode: Episode{ID: ids["e3"]}, Status: DownloadFailed, Attempts: 6, LastError: "boom", BasePath: "a/x"})

	for _, identity := range []string{"e3", "e1"} { // e1 was never tried: asking for it is enough
		if err := s.RetryDownload(t.Context(), ids[identity]); err != nil {
			t.Fatalf("RetryDownload(%s) error = %v", identity, err)
		}
	}
	if got, want := due(t, s, day2), []string{"e3", "e1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("due = %v, want %v", got, want)
	}
	all, err := s.ListDownloads(t.Context())
	if err != nil || len(all) == 0 {
		t.Fatalf("ListDownloads() = %v, %v", all, err)
	}
	if d := all[0]; d.Attempts != 0 || d.LastError != "" || d.BasePath != "a/x" {
		t.Errorf("retried download = %+v, want attempts reset and base path kept", d)
	}
	if err := s.RetryDownload(t.Context(), 999); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestEnsureSlugIsUniqueAndStable(t *testing.T) {
	s := openTemp(t)
	a := save(t, s, Podcast{FeedURL: "https://a.example"}, day1).PodcastID
	b := save(t, s, Podcast{FeedURL: "https://b.example"}, day1).PodcastID

	for _, step := range []struct {
		id           int64
		wanted, want string
	}{{a, "news", "news"}, {b, "news", "news-2"}, {a, "renamed", "news"}, {b, "renamed", "news-2"}} {
		got, err := s.EnsureSlug(t.Context(), step.id, step.wanted)
		if err != nil || got != step.want {
			t.Errorf("EnsureSlug(%d, %q) = %q, %v, want %q", step.id, step.wanted, got, err, step.want)
		}
	}
	if _, err := s.EnsureSlug(t.Context(), 999, "x"); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("unknown podcast: error = %v, want ErrPodcastNotFound", err)
	}
}

func TestGetPodcast(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: "https://a.example", Title: "A"}, day1).PodcastID
	if p, err := s.GetPodcast(t.Context(), id); err != nil || p.ID != id || p.Title != "A" {
		t.Errorf("GetPodcast() = %+v, %v, want podcast A", p, err)
	}
	if _, err := s.GetPodcast(t.Context(), 999); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("unknown podcast: error = %v, want ErrPodcastNotFound", err)
	}
}

func TestDownloadsUsed(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: "https://a.example"}, day1).PodcastID
	if used, err := s.DownloadsUsed(t.Context()); used || err != nil {
		t.Errorf("before any folder: DownloadsUsed() = %v, %v, want false", used, err)
	}
	if _, err := s.EnsureSlug(t.Context(), id, "a"); err != nil {
		t.Fatal(err)
	}
	if used, err := s.DownloadsUsed(t.Context()); !used || err != nil {
		t.Errorf("after the first folder: DownloadsUsed() = %v, %v, want true", used, err)
	}
}
