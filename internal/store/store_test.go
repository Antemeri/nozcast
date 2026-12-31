package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
	"time"
)

var (
	day1 = time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	day2 = time.Date(2026, 12, 2, 6, 0, 0, 0, time.UTC)
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	// The space and the question mark check that the path is escaped in the SQLite URI.
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "noz cast?.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func save(t *testing.T, s *Store, p Podcast, now time.Time, eps ...Episode) SaveResult {
	t.Helper()
	res, err := s.SavePodcast(t.Context(), p, eps, now)
	if err != nil {
		t.Fatalf("SavePodcast() error = %v", err)
	}
	return res
}

func episodes(t *testing.T, s *Store, podcastID int64) []Episode {
	t.Helper()
	eps, err := s.ListEpisodes(t.Context(), podcastID)
	if err != nil {
		t.Fatalf("ListEpisodes() error = %v", err)
	}
	return eps
}

func TestSavePodcastRoundTripsEveryField(t *testing.T) {
	s := openTemp(t)
	season, number := 2, 0 // an "episode 0" is not an unknown number
	p := Podcast{
		FeedURL: "https://example.org/feed", Title: "Le podcast", Description: "Desc", Author: "Auteur",
		Link: "https://example.org", Language: "fr", ImageURL: "https://example.org/cover.jpg",
	}
	e := Episode{
		Identity: "id-1", GUID: "id-1", Title: "Épisode", Description: "<p>Desc</p>", Link: "https://example.org/1",
		PublishedAt: day1, DurationSeconds: 1434, Type: "full", Season: &season, Number: &number,
		ImageURL: "https://example.org/1.jpg", EnclosureURL: "https://example.org/1.mp3",
		EnclosureType: "audio/mpeg", EnclosureLength: 57375125,
	}

	res := save(t, s, p, day2, e)
	if res.Added != 1 || res.Updated != 0 {
		t.Errorf("SaveResult = %+v, want 1 added, 0 updated", res)
	}

	podcasts, err := s.ListPodcasts(t.Context())
	if err != nil || len(podcasts) != 1 {
		t.Fatalf("ListPodcasts() = %v, %v, want one podcast", podcasts, err)
	}
	p.ID, p.CreatedAt, p.UpdatedAt, p.LastFetchedAt, p.EpisodeCount = res.PodcastID, day2, day2, day2, 1
	p.Subscribed, p.DownloadMode, p.MaxNewPerCheck = true, ModeAuto, DefaultMaxNewPerCheck // what a new podcast gets
	p.Feed = Details{p.Title, p.Description, p.Author}
	if !reflect.DeepEqual(podcasts[0], p) {
		t.Errorf("podcast = %+v\nwant %+v", podcasts[0], p)
	}

	eps := episodes(t, s, res.PodcastID)
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	e.ID, e.PodcastID, e.CreatedAt, e.UpdatedAt = eps[0].ID, res.PodcastID, day2, day2
	if !reflect.DeepEqual(eps[0], e) {
		t.Errorf("episode = %+v\nwant %+v", eps[0], e)
	}
}

func TestSavePodcastTwiceUpdatesWithoutDuplicates(t *testing.T) {
	s := openTemp(t)
	p := Podcast{FeedURL: "https://example.org/feed", Title: "Avant"}
	first := save(t, s, p, day1, Episode{Identity: "a", Title: "A"}, Episode{Identity: "b", Title: "B"})

	p.Title = "Après"
	second := save(t, s, p, day2, Episode{Identity: "a", Title: "A"}, Episode{Identity: "b", Title: "B corrigé"}, Episode{Identity: "c", Title: "C"})

	want := SaveResult{PodcastID: first.PodcastID, Added: 1, Updated: 1, AddedIDs: second.AddedIDs}
	if len(second.AddedIDs) != 1 || !reflect.DeepEqual(second, want) {
		t.Errorf("SaveResult = %+v, want %+v", second, want)
	}
	podcasts, err := s.ListPodcasts(t.Context())
	if err != nil || len(podcasts) != 1 {
		t.Fatalf("ListPodcasts() = %v, %v, want one podcast", podcasts, err)
	}
	got := podcasts[0]
	if got.Title != "Après" || got.EpisodeCount != 3 || !got.CreatedAt.Equal(day1) || !got.UpdatedAt.Equal(day2) {
		t.Errorf("podcast = %+v, want new title, 3 episodes, created day1, updated day2", got)
	}
	for _, e := range episodes(t, s, first.PodcastID) {
		wantUpdated := day2
		if e.Identity == "a" {
			wantUpdated = day1 // unchanged
		}
		if !e.UpdatedAt.Equal(wantUpdated) {
			t.Errorf("episode %s updated at %v, want %v", e.Identity, e.UpdatedAt, wantUpdated)
		}
	}
}

func TestUnchangedPodcastKeepsUpdatedAt(t *testing.T) {
	s := openTemp(t)
	p := Podcast{FeedURL: "https://example.org/feed", Title: "T"}
	save(t, s, p, day1)
	save(t, s, p, day2)

	podcasts, err := s.ListPodcasts(t.Context())
	if err != nil || len(podcasts) != 1 {
		t.Fatalf("ListPodcasts() = %v, %v, want one podcast", podcasts, err)
	}
	if got := podcasts[0]; !got.UpdatedAt.Equal(day1) || !got.LastFetchedAt.Equal(day2) {
		t.Errorf("updated %v, fetched %v, want day1 and day2", got.UpdatedAt, got.LastFetchedAt)
	}
}

func TestEpisodeRemovedFromFeedStaysInStore(t *testing.T) {
	s := openTemp(t)
	p := Podcast{FeedURL: "https://example.org/feed"}
	res := save(t, s, p, day1, Episode{Identity: "old"}, Episode{Identity: "new"})
	save(t, s, p, day2, Episode{Identity: "new"})

	if got := len(episodes(t, s, res.PodcastID)); got != 2 {
		t.Errorf("got %d episodes, want 2", got)
	}
}

func TestSameIdentityInTwoPodcasts(t *testing.T) {
	s := openTemp(t)
	a := save(t, s, Podcast{FeedURL: "https://a.example"}, day1, Episode{Identity: "1", Title: "A"})
	b := save(t, s, Podcast{FeedURL: "https://b.example"}, day1, Episode{Identity: "1", Title: "B"})

	epsA, epsB := episodes(t, s, a.PodcastID), episodes(t, s, b.PodcastID)
	if len(epsA) != 1 || len(epsB) != 1 || epsA[0].Title != "A" || epsB[0].Title != "B" {
		t.Errorf("episodes = %+v and %+v, want A and B", epsA, epsB)
	}
}

func TestListEpisodesNewestFirstUndatedLast(t *testing.T) {
	s := openTemp(t)
	res := save(t, s, Podcast{FeedURL: "https://example.org/feed"}, day2,
		Episode{Identity: "undated"}, Episode{Identity: "old", PublishedAt: day1}, Episode{Identity: "new", PublishedAt: day2})

	var got []string
	for _, e := range episodes(t, s, res.PodcastID) {
		got = append(got, e.Identity)
	}
	if want := []string{"new", "old", "undated"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestListEpisodesOfUnknownPodcast(t *testing.T) {
	if _, err := openTemp(t).ListEpisodes(t.Context(), 42); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("error = %v, want ErrPodcastNotFound", err)
	}
}

func TestReopenKeepsDataAndUsesWAL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nozcast.db")
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	save(t, s, Podcast{FeedURL: "https://example.org/feed"}, day1)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(t.Context(), path)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer s.Close()
	podcasts, err := s.ListPodcasts(t.Context())
	if err != nil || len(podcasts) != 1 {
		t.Errorf("ListPodcasts() = %v, %v, want one podcast", podcasts, err)
	}
	var mode string
	if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v, want wal", mode, err)
	}
}

func TestMigrate(t *testing.T) {
	file := func(sql string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(sql)} }
	v1 := fstest.MapFS{"migrations/0001_a.sql": file("CREATE TABLE a (x INTEGER); INSERT INTO a VALUES (1);")}
	v2 := fstest.MapFS{"migrations/0001_a.sql": v1["migrations/0001_a.sql"], "migrations/0002_b.sql": file("INSERT INTO a VALUES (2);")}
	broken := fstest.MapFS{"migrations/0001_a.sql": v1["migrations/0001_a.sql"], "migrations/0002_b.sql": file("INSERT INTO a VALUES (2); INSERT INTO missing VALUES (1);")}

	db, err := openDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := func() (n int) {
		t.Helper()
		if err := db.QueryRow("SELECT count(*) FROM a").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	for range 2 { // the second run must do nothing
		if err := migrate(t.Context(), db, v1); err != nil {
			t.Fatalf("migrate(v1) error = %v", err)
		}
	}
	if got := rows(); got != 1 {
		t.Fatalf("after v1 twice: %d rows, want 1", got)
	}
	if err := migrate(t.Context(), db, broken); err == nil {
		t.Error("migrate(broken) error = nil, want an error")
	}
	if got := rows(); got != 1 {
		t.Errorf("after a failed migration: %d rows, want 1 (rolled back)", got)
	}
	if err := migrate(t.Context(), db, v2); err != nil {
		t.Fatalf("migrate(v2) error = %v", err)
	}
	if got := rows(); got != 2 {
		t.Errorf("after v2: %d rows, want 2", got)
	}
	if err := migrate(t.Context(), db, v1); err == nil {
		t.Error("migrate() of a database newer than the binary: error = nil, want an error")
	}
}

func TestBackup(t *testing.T) {
	s := openTemp(t)
	save(t, s, Podcast{FeedURL: feedA, Title: "A"}, day1, Episode{Identity: "1", EnclosureURL: "u"})
	path := filepath.Join(t.TempDir(), "copy.db")
	check(t, s.Backup(t.Context(), path))
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("backup file: %v, %v, want it private", info, err)
	}
	if err := s.Backup(t.Context(), path); err == nil {
		t.Error("a backup replaced another file")
	}
	copied, err := Open(t.Context(), path)
	check(t, err)
	defer copied.Close()
	if podcasts, err := copied.ListPodcasts(t.Context()); err != nil || len(podcasts) != 1 || podcasts[0].EpisodeCount != 1 {
		t.Errorf("podcasts of the backup = %+v, %v", podcasts, err)
	}
}

// A backup only gets its name once it is whole: one cut short by a crash is not taken for a backup.
func TestABackupIsWrittenUnderAnotherNameFirst(t *testing.T) {
	s := openTemp(t)
	path := filepath.Join(t.TempDir(), "copy.db")
	check(t, os.WriteFile(path+".part", []byte("cut short"), 0o600)) // left by a crash
	check(t, s.Backup(t.Context(), path))
	if _, err := os.Stat(path + ".part"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(.part) = %v, want it gone", err)
	}
	copied, err := Open(t.Context(), path)
	check(t, err)
	check(t, copied.Close())
}
