package store

import (
	"testing"
	"time"
)

func TestFullTextSearchFindsTitleDescriptionAndTranscript(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	res, err := s.SavePodcast(ctx, Podcast{FeedURL: "https://example.org/fts.xml", Title: "L'Heure du Phare"}, []Episode{
		{Identity: "1", Title: "La tempête de jeudi", Description: "<p>Discussion sur les <b>courants marins</b>.</p>", PublishedAt: now, EnclosureURL: "https://example.org/1.mp3"},
		{Identity: "2", Title: "Calme plat", Description: "<p>Rien de particulier.</p>", PublishedAt: now.Add(-time.Hour), EnclosureURL: "https://example.org/2.mp3"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	eps, err := s.ListEpisodes(ctx, res.PodcastID)
	if err != nil {
		t.Fatal(err)
	}
	ep1, ep2 := eps[0].ID, eps[1].ID

	// Add a timed SRT transcript on episode 2 containing "météorologie".
	srt := "1\n00:00:05,000 --> 00:00:09,000\nIntroduction.\n\n2\n00:02:15,500 --> 00:02:20,000\nParlons de météorologie bretonne.\n"
	if err := s.SaveTranscript(ctx, ep2, Fetched{URL: "https://example.org/2.srt", Type: "application/srt", Body: srt, At: now}); err != nil {
		t.Fatal(err)
	}

	// Search by description word (accent & HTML stripped).
	got, total, err := s.ListEpisodeViews(ctx, EpisodeFilter{Search: "courants"})
	if err != nil || total != 1 || got[0].Episode.ID != ep1 {
		t.Fatalf("description search = %d (%+v), err = %v, want ep1", total, got, err)
	}
	matches, err := s.SearchMatches(ctx, "courants", []int64{ep1})
	if err != nil || matches[ep1].Where != "description" || matches[ep1].TranscriptAt != -1 {
		t.Fatalf("description match = %+v, err = %v", matches, err)
	}

	// Search by transcript word without accents: must find ep2 and its exact timecode (135.5 s).
	got, total, err = s.ListEpisodeViews(ctx, EpisodeFilter{Search: "meteorologie"})
	if err != nil || total != 1 || got[0].Episode.ID != ep2 {
		t.Fatalf("transcript search = %d (%+v), err = %v, want ep2", total, got, err)
	}
	matches, err = s.SearchMatches(ctx, "meteorologie", []int64{ep2})
	if err != nil || matches[ep2].Where != "transcript" || matches[ep2].TranscriptAt != 135.5 {
		t.Fatalf("transcript match = %+v, err = %v, want transcript at 135.5", matches, err)
	}

	// Special FTS5 syntax characters must never fail the query.
	if _, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Search: `"phare" OR (tempete)* - :`}); err != nil {
		t.Fatalf("special syntax search failed: %v", err)
	}
}

func TestEpisodesAddedFromElsewhereAreFoundByTheSearch(t *testing.T) {
	s := openTemp(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	_, ctx := newUser(t, s, "alice", true)
	_, err := s.AddUnsubscribed(ctx, Podcast{FeedURL: "https://e.org/f", Title: "Gone"}, now)
	check(t, err)
	p, err := s.PodcastByFeedURL(ctx, "https://e.org/f")
	check(t, err)
	_, err = s.AddEpisodes(ctx, p.ID, []Episode{{Identity: "a", Title: "Zanzibar", PublishedAt: now, EnclosureURL: "https://e.org/a.mp3"}}, now)
	check(t, err)
	if _, total, err := s.ListEpisodeViews(ctx, EpisodeFilter{Search: "zanzibar"}); err != nil || total != 1 {
		t.Errorf("found %d episodes (%v), want 1", total, err)
	}
}

// The brackets of a text are not those of a match, and stay in what is shown.
func TestTheBracketsOfADescriptionAreNotAMatch(t *testing.T) {
	s := openTemp(t)
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	res := save(t, s, Podcast{FeedURL: "https://example.org/b.xml", Title: "Pod"}, now,
		Episode{Identity: "1", Title: "Le phare", Description: "Avec [Anna] au micro.", PublishedAt: now, EnclosureURL: "u1"})
	id := res.AddedIDs[0]
	got, err := s.SearchMatches(t.Context(), "phare", []int64{id})
	check(t, err)
	if m, found := got[id]; found {
		t.Errorf("match = %+v, want none: only the title has the word", m)
	}
	got, err = s.SearchMatches(t.Context(), "micro", []int64{id})
	check(t, err)
	if got[id].Excerpt != "Avec [Anna] au micro." {
		t.Errorf("excerpt = %q, want the text as it is", got[id].Excerpt)
	}
}
