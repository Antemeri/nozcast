package web

import (
	"fmt"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func TestSearchAndPodcastFilterRenderFTSExcerpts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	res, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{
		FeedURL: "https://feeds.example/fts",
		Title:   "Science Radio",
	}, []store.Episode{
		{
			Identity:     "fts-desc",
			Title:        "Premier numéro",
			Description:  "<p>Discussion avec Mickaël sur l'astrophysique moderne.</p>",
			EnclosureURL: "https://cdn.example/1.mp3",
			PublishedAt:  now,
		},
		{
			Identity:     "fts-tr",
			Title:        "Deuxième numéro",
			Description:  "Un autre sujet",
			EnclosureURL: "https://cdn.example/2.mp3",
			PublishedAt:  now.Add(-time.Hour),
		},
	}, now)
	v.check(err)

	eps, err := v.lib.DB.ListEpisodes(t.Context(), res.PodcastID)
	v.check(err)
	var trEpID int64
	for _, e := range eps {
		if e.Identity == "fts-tr" {
			trEpID = e.ID
		}
	}
	v.check(v.lib.DB.SaveTranscript(t.Context(), trEpID, store.Fetched{
		URL:  "https://cdn.example/2.vtt",
		Type: "text/vtt",
		Body: "WEBVTT\n\n00:02:15.000 --> 00:02:25.000\nMickaël explique les exoplanètes.\n",
		At:   now,
	}))

	// Global search matching description (TranscriptAt == -1) and timed transcript (TranscriptAt == 135).
	page := v.get("/chercher?q=mickael", 200)
	has(t, page,
		"Premier numéro",
		`class="match-excerpt"`,
		"astrophysique moderne",
		"Deuxième numéro",
		`class="match-tag"`,
		"Transcription",
		`class="stamp-inline"`,
		`data-at="135"`,
		">2:15</button>",
	)

	// Per-podcast filter matching description must also render cleanly.
	podPage := v.get(fmt.Sprintf("/podcasts/%d?q=mickael", res.PodcastID), 200)
	has(t, podPage, "Premier numéro", `class="match-excerpt"`, "astrophysique moderne", "Deuxième numéro", ">2:15</button>")
}
