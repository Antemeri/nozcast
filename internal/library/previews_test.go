package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// preview saves a preview of a feed opened at day, with the files that the server writes for it.
func preview(t *testing.T, l *Library, feed, slug string) int64 {
	t.Helper()
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: feed, Title: slug, Discovery: true},
		[]store.Episode{{Identity: "e", Title: "E", PublishedAt: day, EnclosureURL: feed + "/e.mp3"}}, day)
	check(t, err)
	_, err = l.DB.EnsureSlug(t.Context(), res.PodcastID, slug)
	check(t, err)
	write(t, l, slug+"/podcast.json", []byte("{}"))
	write(t, l, slug+"/feed-snapshots/2026-12-16T05-00-00Z.xml.gz", []byte("x"))
	return res.PodcastID
}

func TestCleanPreviewsRemovesTheOnesNobodyWentOnWith(t *testing.T) {
	l, _, _ := newLibrary(t) // the library is two days later than day: too soon for previews of day
	idle := preview(t, l, "https://idle.example", "idle")
	l.now = func() time.Time { return day.AddDate(0, 0, 10) }

	if n, err := l.AbandonedPreviews(t.Context()); err != nil || n != 1 {
		t.Fatalf("AbandonedPreviews() = %d, %v, want 1", n, err)
	}
	res, err := l.CleanPreviews(t.Context())
	if err != nil || res.Podcasts != 1 || res.Folders != 1 {
		t.Fatalf("CleanPreviews() = %+v, %v, want 1 podcast and its folder", res, err)
	}
	if _, err := l.DB.GetPodcast(t.Context(), idle); err == nil {
		t.Error("the preview is still there")
	}
	if _, err := os.Stat(l.Files.Path("idle")); !os.IsNotExist(err) {
		t.Errorf("the folder of the preview is still there: %v", err)
	}
	if _, err := os.Stat(l.Files.Path("pod/2.mp3")); err != nil {
		t.Errorf("a downloaded episode of the library is gone: %v", err)
	}
	if eps, err := l.DB.ListEpisodes(t.Context(), 1); err != nil || len(eps) != 2 {
		t.Errorf("the episodes of the library = %d, %v, want 2", len(eps), err)
	}
}

// If an audio file is in the folder of a preview, the database goes but the file does not.
func TestCleanPreviewsNeverRemovesAnAudioFile(t *testing.T) {
	l, _, _ := newLibrary(t)
	preview(t, l, "https://odd.example", "odd")
	write(t, l, "odd/2026/2026-12-16 - E.mp3", []byte("audio"))
	l.now = func() time.Time { return day.AddDate(0, 0, 10) }

	res, err := l.CleanPreviews(t.Context())
	if err != nil || res.Podcasts != 1 || res.Folders != 0 {
		t.Fatalf("CleanPreviews() = %+v, %v, want the podcast removed and its folder kept", res, err)
	}
	if _, err := os.Stat(filepath.Join(l.Files.Path("odd"), "2026", "2026-12-16 - E.mp3")); err != nil {
		t.Errorf("the audio file is gone: %v", err)
	}
}

func TestCleanPreviewsLeavesTheRecentOnes(t *testing.T) {
	l, _, _ := newLibrary(t)
	preview(t, l, "https://fresh.example", "fresh") // opened at day, two days ago
	if res, err := l.CleanPreviews(t.Context()); err != nil || res.Podcasts != 0 {
		t.Errorf("CleanPreviews() = %+v, %v, want nothing yet", res, err)
	}
}
