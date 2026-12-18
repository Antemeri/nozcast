package store

import (
	"errors"
	"testing"
)

func TestEpisodesKeepTheAddressesOfTheirChaptersAndTranscript(t *testing.T) {
	s := openTemp(t)
	e := Episode{Identity: "g1", Title: "Un", EnclosureURL: "u1",
		ChaptersURL: "https://h.example/c.json", TranscriptURL: "https://h.example/t.vtt", TranscriptType: "text/vtt"}
	res := save(t, s, Podcast{FeedURL: feedA, Title: "T"}, day1, e)
	got := episodes(t, s, res.PodcastID)[0]
	if got.ChaptersURL != e.ChaptersURL || got.TranscriptURL != e.TranscriptURL || got.TranscriptType != e.TranscriptType {
		t.Errorf("episode = %+v", got)
	}
	// The same feed again changes nothing.
	if again := save(t, s, Podcast{FeedURL: feedA, Title: "T"}, day2, e); again.Updated != 0 || again.Added != 0 {
		t.Errorf("same feed: %+v, want no change", again)
	}
	// A feed that moves them is a change, and the new addresses are kept.
	e.ChaptersURL = "https://h.example/c2.json"
	if moved := save(t, s, Podcast{FeedURL: feedA, Title: "T"}, day2, e); moved.Updated != 1 {
		t.Errorf("moved chapters: %+v, want one episode updated", moved)
	}
	if got := episodes(t, s, res.PodcastID)[0]; got.ChaptersURL != "https://h.example/c2.json" {
		t.Errorf("chapters = %q after the feed moved them", got.ChaptersURL)
	}
	// An episode that loses them in the feed shows none.
	e.ChaptersURL, e.TranscriptURL, e.TranscriptType = "", "", ""
	save(t, s, Podcast{FeedURL: feedA, Title: "T"}, day2, e)
	if got := episodes(t, s, res.PodcastID)[0]; got.ChaptersURL != "" || got.TranscriptURL != "" || got.TranscriptType != "" {
		t.Errorf("episode = %+v, want it without chapters nor transcript", got)
	}
}

func TestFetchedChaptersAndTranscriptsAreKeptWithTheirAddress(t *testing.T) {
	s, _, ids := library(t)
	ctx := t.Context()
	if _, err := s.Chapters(ctx, ids[1]); !errors.Is(err, ErrNotFetched) {
		t.Fatalf("Chapters before any fetch: error = %v, want ErrNotFetched", err)
	}
	check(t, s.SaveChapters(ctx, ids[1], Fetched{URL: "https://h.example/c.json", Body: `{"chapters":[]}`, At: day1}))
	got, err := s.Chapters(ctx, ids[1])
	if err != nil || got.URL != "https://h.example/c.json" || got.Body != `{"chapters":[]}` || !got.At.Equal(day1) {
		t.Errorf("Chapters = %+v, %v", got, err)
	}
	// Saving again replaces.
	check(t, s.SaveChapters(ctx, ids[1], Fetched{URL: "https://h.example/c2.json", Body: "{}", At: day2}))
	if got, _ := s.Chapters(ctx, ids[1]); got.URL != "https://h.example/c2.json" || !got.At.Equal(day2) {
		t.Errorf("Chapters after a new save = %+v", got)
	}

	check(t, s.SaveTranscript(ctx, ids[1], Fetched{URL: "https://h.example/t.vtt", Type: "text/vtt", Body: "WEBVTT", At: day1}))
	tr, err := s.Transcript(ctx, ids[1])
	if err != nil || tr.Type != "text/vtt" || tr.Body != "WEBVTT" {
		t.Errorf("Transcript = %+v, %v", tr, err)
	}
	if _, err := s.Transcript(ctx, ids[2]); !errors.Is(err, ErrNotFetched) {
		t.Errorf("another episode: error = %v, want ErrNotFetched", err)
	}
	if err := s.SaveChapters(ctx, 999, Fetched{URL: "u", Body: "b", At: day1}); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}
