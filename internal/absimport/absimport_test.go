package absimport

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

var day = time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	t       *testing.T
	source  *Source
	library string // the podcasts folder of Audiobookshelf
	db      *store.Store
	files   *downloads.Folder
	opts    Options
}

// newFixture has an Audiobookshelf with two podcasts and an empty Nozcast.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, library: filepath.Join(t.TempDir(), "podcasts")}
	path := filepath.Join(t.TempDir(), "absdatabase.sqlite")
	abs, err := sql.Open("sqlite", path)
	check(t, err)
	defer abs.Close()
	_, err = abs.Exec(`
CREATE TABLE podcasts (id, title, author, feedURL, imageURL, description, itunesPageURL, language, coverPath);
CREATE TABLE libraryItems (path, mediaId, mediaType);
CREATE TABLE podcastEpisodes (podcastId, "index", season, episode, episodeType, title, description, publishedAt, enclosureURL, enclosureType, audioFile, extraData);
INSERT INTO podcasts VALUES ('p1', 'Perdu', 'A', 'https://h/perdu.xml', '', 'd', '', 'fr', '/podcasts/Perdu/cover.jpg'),
                            ('p2', 'Autre', 'B', 'https://h/autre.xml', '', 'd', '', 'fr', NULL);
INSERT INTO libraryItems VALUES ('/podcasts/Perdu', 'p1', 'podcast'), ('/podcasts/Autre', 'p2', 'podcast');
INSERT INTO podcastEpisodes VALUES
 ('p1', 1, '', '', '', 'Un', 'notes', '2024-05-01 10:00:00.000 +00:00', 'https://h/1.mp3', 'audio/mpeg', '{"metadata":{"relPath":"Un.mp3"},"duration":61.7}', '{"guid":"g1"}'),
 ('p1', 2, '4', '3/43', NULL, 'Sans flux', NULL, NULL, NULL, NULL, '{"metadata":{"relPath":"S04/Sans flux.MP3"},"duration":10}', NULL),
 ('p1', 3, '', '', '', 'Envolé', 'x', '2024-05-03 10:00:00.000 +00:00', 'https://h/3.mp3', 'audio/mpeg', '{"metadata":{"relPath":"Envolé.mp3"}}', '{"guid":"g3"}'),
 ('p1', 4, '', '', '', 'Dehors', 'x', '2024-05-04 10:00:00.000 +00:00', 'https://h/4.mp3', 'audio/mpeg', '{"metadata":{"relPath":"../../secret.mp3"}}', '{"guid":"g4"}'),
 ('p2', 1, '2', '7', 'bonus', 'Deux', 'x', '2024-05-02 10:00:00.000 +00:00', 'https://h/2.mp3', 'audio/mpeg', '{"metadata":{"relPath":"Deux.mp3"}}', '{"guid":"g2"}')`)
	check(t, err)
	for name, body := range map[string]string{"Perdu/Un.mp3": "audio un", "Perdu/S04/Sans flux.MP3": "audio deux", "Autre/Deux.mp3": "audio trois",
		"Perdu/cover.jpg": "\xff\xd8\xff\xe0image"} {
		file := filepath.Join(f.library, name)
		check(t, os.MkdirAll(filepath.Dir(file), 0o755))
		check(t, os.WriteFile(file, []byte(body), 0o444))
	}
	f.source, err = Open(t.Context(), path, f.library)
	check(t, err)
	t.Cleanup(func() { f.source.Close() })

	f.db, err = store.Open(t.Context(), filepath.Join(t.TempDir(), "nozcast.db"))
	check(t, err)
	t.Cleanup(func() { f.db.Close() })
	f.files = downloads.New(t.TempDir())
	check(t, f.files.Mark())
	return f
}

func (f *fixture) podcast(title string) Podcast {
	f.t.Helper()
	podcasts, err := f.source.Podcasts(f.t.Context())
	check(f.t, err)
	for _, p := range podcasts {
		if p.Podcast.Title == title {
			return p
		}
	}
	f.t.Fatalf("no podcast %q in %+v", title, podcasts)
	return Podcast{}
}

func (f *fixture) copy(title string) Result {
	f.t.Helper()
	res, err := Copy(f.t.Context(), f.db, f.files, f.podcast(title), f.opts, day)
	check(f.t, err)
	return res
}

func (f *fixture) episodes() map[string]store.EpisodeView {
	f.t.Helper()
	list, _, err := f.db.ListEpisodeViews(f.t.Context(), store.EpisodeFilter{})
	check(f.t, err)
	byTitle := map[string]store.EpisodeView{}
	for _, e := range list {
		byTitle[e.Episode.Title] = e
	}
	return byTitle
}

func TestReadAudiobookshelf(t *testing.T) {
	f := newFixture(t)
	p := f.podcast("Perdu")
	if p.Podcast.FeedURL != "https://h/perdu.xml" || len(p.Episodes) != 4 || p.Size != 18 || p.Missing != 2 {
		t.Errorf("podcast = %+v", p)
	}
	e := p.Episodes[1].Episode // the one without a date comes first
	if e.Identity != "g1" || e.DurationSeconds != 61 || e.Type != "full" || !e.PublishedAt.Equal(time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("episode = %+v", e)
	}
	other := f.podcast("Autre").Episodes[0].Episode
	if other.Type != "bonus" || other.Season == nil || *other.Season != 2 || other.Number == nil || *other.Number != 7 {
		t.Errorf("episode = %+v", other)
	}
}

func TestCopyOnePodcast(t *testing.T) {
	f := newFixture(t)
	res := f.copy("Perdu")
	if res.Copied != 2 || len(res.Problems) != 2 {
		t.Fatalf("Copy() = %+v, want 2 copied and 2 problems", res)
	}
	podcasts, err := f.db.ListPodcasts(t.Context())
	check(t, err)
	if len(podcasts) != 1 || podcasts[0].Subscribed || podcasts[0].Slug != "perdu" {
		t.Fatalf("podcasts = %+v, want only the chosen one, unsubscribed", podcasts)
	}
	for title, body := range map[string]string{"Un": "audio un", "Sans flux": "audio deux"} {
		e := f.episodes()[title]
		got, err := os.ReadFile(f.files.Path(e.AudioPath))
		if err != nil || string(got) != body || e.State != store.StateDownloaded || !strings.HasSuffix(e.AudioPath, ".mp3") {
			t.Errorf("%s: %q, %v, %+v", title, got, err, e)
		}
	}
	if _, err := os.Stat(f.files.Path("perdu/cover.jpg")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(f.library, "Perdu/Un.mp3")); err != nil {
		t.Errorf("the original is gone: %v", err)
	}

	if again := f.copy("Perdu"); again.Copied != 0 || again.Known != 2 {
		t.Errorf("second Copy() = %+v, want nothing copied", again)
	}
}

func TestCopyCompletesKnownEpisodes(t *testing.T) {
	f := newFixture(t)
	published := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	// The feed gives the same episode another GUID and a better title.
	res, err := f.db.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h/perdu.xml", Title: "Perdu !"},
		[]store.Episode{{Identity: "new", GUID: "new", Title: "Un, corrigé", EnclosureURL: "https://h/1.mp3", PublishedAt: published}}, day)
	check(t, err)
	if got := f.copy("Perdu"); got.Copied != 2 {
		t.Fatalf("Copy() = %+v", got)
	}
	episodes := f.episodes()
	if e := episodes["Un, corrigé"]; e.State != store.StateDownloaded || e.Episode.Identity != "new" {
		t.Errorf("episode = %+v, want the known one downloaded", e)
	}
	if _, twice := episodes["Un"]; twice {
		t.Error("the episode is there twice")
	}
	p, err := f.db.GetPodcast(t.Context(), res.PodcastID)
	check(t, err)
	if p.Title != "Perdu !" || !p.Subscribed {
		t.Errorf("podcast = %+v, want it unchanged", p)
	}
}

func TestCopiedEpisodesAreRecognisedInTheFeed(t *testing.T) {
	f := newFixture(t)
	f.copy("Perdu")
	_, err := f.db.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h/perdu.xml", Title: "Perdu"},
		[]store.Episode{{Identity: "g1", GUID: "g1", Title: "Un", EnclosureURL: "https://h/1.mp3?new"}}, day)
	check(t, err)
	if e := f.episodes()["Un"]; e.State != store.StateDownloaded {
		t.Errorf("episode = %+v, want it still downloaded", e)
	}
}

func TestCopyStopsWhenTheDiskIsFull(t *testing.T) {
	f := newFixture(t)
	f.opts.MinFreeBytes = 1 << 60
	res, err := Copy(t.Context(), f.db, f.files, f.podcast("Perdu"), f.opts, day)
	if err == nil || res.Copied != 0 {
		t.Errorf("Copy() = %+v, %v, want an error", res, err)
	}
}

func TestOpenRefusesAnotherDatabase(t *testing.T) {
	if _, err := Open(t.Context(), filepath.Join(t.TempDir(), "absent.sqlite"), t.TempDir()); err == nil {
		t.Error("a missing database was opened")
	}
}
