package store

import (
	"slices"
	"testing"
	"time"
)

func seasonOf(n int) *int { return &n }

// seasonsFixture saves a podcast whose feed numbers some of its episodes, and one without numbers.
func seasonsFixture(t *testing.T, s *Store) (numbered, plain int64) {
	t.Helper()
	feed := []Episode{
		{Identity: "a", Title: "A", EnclosureURL: "x", Season: seasonOf(1), Number: seasonOf(1)},
		{Identity: "b", Title: "B", EnclosureURL: "x", Season: seasonOf(2), Number: seasonOf(1)},
		{Identity: "c", Title: "C", EnclosureURL: "x", Season: seasonOf(2), Number: seasonOf(2)},
		{Identity: "d", Title: "D", EnclosureURL: "x", Season: seasonOf(0)}, // a feed's zero is not a season
		{Identity: "e", Title: "E", EnclosureURL: "x"},                      // the feed says nothing
	}
	res, err := s.SavePodcast(t.Context(), Podcast{FeedURL: "https://numbered.example/rss", Title: "Numbered"}, feed, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	res2, err := s.SavePodcast(t.Context(), Podcast{FeedURL: "https://plain.example/rss", Title: "Plain"},
		[]Episode{{Identity: "p", Title: "P", EnclosureURL: "x"}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return res.PodcastID, res2.PodcastID
}

func titles(views []EpisodeView) []string {
	var got []string
	for _, v := range views {
		got = append(got, v.Episode.Title)
	}
	slices.Sort(got)
	return got
}

func TestSeasonsAreTheFeedsAndNothingElse(t *testing.T) {
	s := openTemp(t)
	numbered, plain := seasonsFixture(t, s)

	got, err := s.Seasons(t.Context(), numbered)
	if err != nil {
		t.Fatal(err)
	}
	want := []SeasonCount{{Season: 1, Episodes: 1}, {Season: 2, Episodes: 2}}
	if !slices.Equal(got, want) {
		t.Errorf("Seasons() = %v, want %v (a zero or a missing season is not listed)", got, want)
	}
	if got, err := s.Seasons(t.Context(), plain); err != nil || len(got) != 0 {
		t.Errorf("Seasons() of a feed without seasons = %v, %v, want none", got, err)
	}
}

func TestEpisodesFilterBySeason(t *testing.T) {
	s := openTemp(t)
	numbered, _ := seasonsFixture(t, s)

	views, total, err := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: numbered, Season: 2})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"B", "C"}; !slices.Equal(titles(views), want) || total != 2 {
		t.Errorf("season 2 = %v (%d), want %v", titles(views), total, want)
	}
	views, _, err = s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: numbered})
	if err != nil || len(views) != 5 {
		t.Errorf("no season asked: %d episodes, %v, want all 5", len(views), err)
	}
}

func TestEpisodesOfFollowedPodcastsOnly(t *testing.T) {
	s := openTemp(t)
	numbered, plain := seasonsFixture(t, s)
	if err := s.Unsubscribe(t.Context(), plain); err != nil {
		t.Fatal(err)
	}

	all, _, err := s.ListEpisodeViews(t.Context(), EpisodeFilter{})
	if err != nil || len(all) != 6 {
		t.Fatalf("no filter: %d episodes, %v, want the 6 of both podcasts", len(all), err)
	}
	views, total, err := s.ListEpisodeViews(t.Context(), EpisodeFilter{Subscribed: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 5 || total != 5 {
		t.Errorf("followed only = %d episodes (%d), want the 5 of podcast %d", len(views), total, numbered)
	}
	for _, v := range views {
		if v.Episode.PodcastID != numbered {
			t.Errorf("episode %q belongs to an unfollowed podcast", v.Episode.Title)
		}
	}
}
