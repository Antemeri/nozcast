package store

import (
	"strings"
	"testing"
)

// preview saves a podcast that is only being looked at, with two episodes.
func preview(t *testing.T, s *Store) (podcastID int64, ids []int64) {
	t.Helper()
	res := save(t, s, Podcast{FeedURL: "https://preview.example/feed", Title: "Aperçu", Discovery: true}, day1,
		Episode{Identity: "p1", Title: "Premier", PublishedAt: day1, EnclosureURL: "https://preview.example/1.mp3"},
		Episode{Identity: "p2", Title: "Second", PublishedAt: day1.AddDate(0, 0, 1), EnclosureURL: "https://preview.example/2.mp3"})
	ids = make([]int64, 2)
	for _, e := range episodes(t, s, res.PodcastID) {
		ids[map[string]int{"Premier": 0, "Second": 1}[e.Title]] = e.ID
	}
	return res.PodcastID, ids
}

func TestAPodcastSeenInPreviewIsNotInTheLibraryNorSubscribed(t *testing.T) {
	s, _, _ := library(t) // a podcast of the library, which is subscribed
	id, _ := preview(t, s)
	p, err := s.GetPodcast(t.Context(), id)
	check(t, err)
	if !p.Discovery || p.Subscribed {
		t.Errorf("podcast = %+v, want a discovery that is not subscribed", p)
	}
	lib, err := s.ListLibraryPodcasts(t.Context())
	check(t, err)
	if len(lib) != 1 || lib[0].Title != "Été" {
		t.Errorf("library = %+v, want the podcast of the library only", lib)
	}
	all, err := s.ListPodcasts(t.Context())
	check(t, err)
	if len(all) != 2 {
		t.Errorf("all podcasts = %d, want 2: the tools that rebuild or check everything must see the previews", len(all))
	}
	due, err := s.DuePodcasts(t.Context(), day1.AddDate(1, 0, 0), 1)
	check(t, err)
	for _, d := range due {
		if d.ID == id {
			t.Error("a preview is checked by the scheduler")
		}
	}
}

func TestEpisodesOfAPreviewAreNotInTheListsOfTheLibraryUnlessStarted(t *testing.T) {
	s, _, _ := library(t)
	podcast, ids := preview(t, s)
	_, ctx := newUser(t, s, "alice", true)
	titles := func(f EpisodeFilter) string {
		t.Helper()
		views, _, err := s.ListEpisodeViews(ctx, f)
		check(t, err)
		var out string
		for _, v := range views {
			out += v.Episode.Title + ";"
		}
		return out
	}
	if got := titles(EpisodeFilter{}); strings.Contains(got, "Premier") || strings.Contains(got, "Second") {
		t.Errorf("library list = %q: it shows a preview", got)
	}
	if got := titles(EpisodeFilter{Search: "premier"}); got != "" {
		t.Errorf("search = %q", got)
	}
	// The page of the podcast itself lists them all.
	if got := titles(EpisodeFilter{PodcastID: podcast}); !strings.Contains(got, "Premier") || !strings.Contains(got, "Second") {
		t.Errorf("podcast list = %q, want both episodes", got)
	}
	if got := titles(EpisodeFilter{EpisodeID: ids[0]}); !strings.Contains(got, "Premier") {
		t.Errorf("one episode = %q", got)
	}
	// Once started, an episode is offered again to resume, and one in the queue is in the queue.
	_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[0], Position: 30, Duration: 100, UpdatedAt: day1})
	check(t, err)
	check(t, s.Enqueue(ctx, ids[1], false))
	got := titles(EpisodeFilter{Listening: InProgress})
	if !strings.Contains(got, "Premier") {
		t.Errorf("episodes in progress = %q, want the one started in a preview", got)
	}
	if got := titles(EpisodeFilter{Queued: true}); !strings.Contains(got, "Second") {
		t.Errorf("queue = %q, want the episode queued from a preview", got)
	}
	if got := titles(EpisodeFilter{}); !strings.Contains(got, "Premier") || !strings.Contains(got, "Second") {
		t.Errorf("list = %q: what was started or queued is not hidden", got)
	}
}

func TestSubscribingKeepsAPreviewInTheLibrary(t *testing.T) {
	s, _, _ := library(t)
	id, _ := preview(t, s)
	check(t, s.Subscribe(t.Context(), id))
	p, err := s.GetPodcast(t.Context(), id)
	check(t, err)
	if p.Discovery || !p.Subscribed {
		t.Errorf("after subscribing: %+v", p)
	}
	lib, _ := s.ListLibraryPodcasts(t.Context())
	if len(lib) != 2 {
		t.Errorf("library = %d podcasts, want 2", len(lib))
	}
}

func TestSavingAgainDoesNotMakeAPodcastAPreviewAgain(t *testing.T) {
	s, _, _ := library(t)
	// The podcast of the library is saved again by the feed, as a preview of the same feed would be.
	save(t, s, Podcast{FeedURL: feedA, Title: "Été", Discovery: true}, day2)
	lib, _ := s.ListLibraryPodcasts(t.Context())
	if len(lib) != 1 {
		t.Fatalf("library = %+v", lib)
	}
	// And a preview that is saved again stays one.
	id, _ := preview(t, s)
	save(t, s, Podcast{FeedURL: "https://preview.example/feed", Title: "Aperçu"}, day2)
	if p, _ := s.GetPodcast(t.Context(), id); !p.Discovery {
		t.Error("an update by the feed took the podcast into the library")
	}
}
