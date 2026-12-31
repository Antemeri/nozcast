// Package store keeps podcasts and episodes in a SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver for database/sql
)

// ErrPodcastNotFound is returned when no podcast has the requested ID.
var ErrPodcastNotFound = errors.New("podcast not found")

// Podcast is a subscribed feed.
type Podcast struct {
	ID            int64
	FeedURL       string
	Title         string
	Description   string
	Author        string
	Link          string
	Language      string
	ImageURL      string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	LastFetchedAt time.Time // last successful check of the feed
	EpisodeCount  int       // set when read from the database
	Subscribed    bool      // followed: its feed is checked and its episodes can be downloaded
	FailingSince  time.Time // the first failed check of a feed that was not checked well since; zero when all is well
	Discovery     bool      // only looked at, from the charts: not in the library until it is subscribed to
	GroupsEnabled bool      // its episodes are sorted in groups, see Group
	Slug          string    // folder in the downloads folder, empty until EnsureSlug

	// Feed holds what the feed says, when Title, Description and Author show what the owner wrote over it.
	Feed Details

	// How the podcast is followed, see Settings.
	DownloadMode   DownloadMode
	MaxNewPerCheck int
	CheckEvery     time.Duration // 0 for the interval of the server
	// KeepLast and DeletePlayedOnly are the rule that limits the copies, see Settings.
	KeepLast         int
	DeletePlayedOnly bool

	// ETag and LastModified come from the host, see MarkFetched.
	ETag, LastModified string
	// After a failed check, see MarkFetchFailed.
	FetchFailures int
	LastError     string
	NextFetchAt   time.Time
}

// Episode is one entry of a feed.
type Episode struct {
	ID              int64
	PodcastID       int64
	Identity        string // unique within the podcast, see package feeds
	GUID            string
	Title           string
	Description     string
	Link            string
	PublishedAt     time.Time // zero when unknown
	DurationSeconds int       // 0 when unknown
	Type            string    // full, trailer or bonus
	Season          *int
	Number          *int
	ImageURL        string
	EnclosureURL    string
	EnclosureType   string
	EnclosureLength int64  // 0 when unknown
	ChaptersURL     string // Podcasting 2.0: where the chapters are, "" when the feed gives none
	TranscriptURL   string // Podcasting 2.0: where the transcript is, "" when the feed gives none
	TranscriptType  string // MIME type of the transcript: text/vtt, application/srt, application/json, text/plain or text/html
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SaveResult tells what SavePodcast changed.
type SaveResult struct {
	PodcastID int64
	Added     int
	Updated   int
	AddedIDs  []int64 // the new episodes, newest first
}

// Store gives access to the database. It is safe for concurrent use, and
// several processes may open the same database.
type Store struct{ db *sql.DB }

// Open opens the database at path, creating and migrating it as needed.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	// Enable WAL once on open rather than via DSN _pragma on every pooled connection.
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return &Store{db}, nil
}

// openDB prepares the connections without touching the schema.
func openDB(path string) (*sql.DB, error) {
	options := url.Values{
		"_pragma": {
			"busy_timeout(15000)", // wait for another writer instead of failing at once
			"foreign_keys(1)",     // off by default in SQLite
			"synchronous(NORMAL)", // safe and faster with WAL
			"cache_size(-16000)",  // 16 MiB page cache for large libraries
			"temp_store(MEMORY)",  // keep temp sort/CTE tables in RAM
		},
		"_txlock": {"immediate"}, // take the write lock when the transaction starts
	}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+options.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	return db, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

const insertPodcast = `
INSERT INTO podcasts (title, description, author, link, language, image_url,
                      created_at, updated_at, last_fetched_at, feed_url, subscribed, discovery)
VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?7, ?7, ?8, 1 - ?9, ?9)
RETURNING id`

const updatePodcast = `
UPDATE podcasts SET
    title = ?1, description = ?2, author = ?3, link = ?4, language = ?5, image_url = ?6, last_fetched_at = ?7,
    updated_at = CASE WHEN (title, description, author, link, language, image_url) IS (?1, ?2, ?3, ?4, ?5, ?6)
                      THEN updated_at ELSE ?7 END
WHERE id = ?8
RETURNING id`

// The WHERE clause leaves unchanged episodes alone, so that updated_at and the
// number of affected rows only reflect real changes.
const upsertEpisode = `
INSERT INTO episodes (podcast_id, identity, guid, title, description, link, published_at,
                      duration_seconds, episode_type, season, number, image_url,
                      enclosure_url, enclosure_type, enclosure_length, chapters_url, transcript_url, transcript_type, created_at, updated_at)
VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?17, ?18, ?19, ?16, ?16)
ON CONFLICT (podcast_id, identity) DO UPDATE SET
    guid = excluded.guid, title = excluded.title, description = excluded.description,
    link = excluded.link, published_at = excluded.published_at,
    duration_seconds = excluded.duration_seconds, episode_type = excluded.episode_type,
    season = excluded.season, number = excluded.number, image_url = excluded.image_url,
    enclosure_url = excluded.enclosure_url, enclosure_type = excluded.enclosure_type,
    enclosure_length = excluded.enclosure_length, chapters_url = excluded.chapters_url,
    transcript_url = excluded.transcript_url, transcript_type = excluded.transcript_type, updated_at = excluded.updated_at
WHERE (guid, title, description, link, published_at, duration_seconds, episode_type, season, number,
       image_url, enclosure_url, enclosure_type, enclosure_length, chapters_url, transcript_url, transcript_type)
      IS NOT (excluded.guid, excluded.title, excluded.description, excluded.link, excluded.published_at,
              excluded.duration_seconds, excluded.episode_type, excluded.season, excluded.number,
              excluded.image_url, excluded.enclosure_url, excluded.enclosure_type, excluded.enclosure_length,
              excluded.chapters_url, excluded.transcript_url, excluded.transcript_type)`

// SavePodcast inserts the podcast and its episodes, or updates them when they
// are already known by feed URL (current or former) and identity. Either
// everything is saved or nothing is. Episodes missing from the list are kept: a
// feed may drop them, the downloads folder does not.
func (s *Store) SavePodcast(ctx context.Context, p Podcast, episodes []Episode, now time.Time) (SaveResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SaveResult{}, err
	}
	defer tx.Rollback()

	stamp := formatTime(now)
	var key any
	query := updatePodcast
	key, err = podcastIDByFeedURL(ctx, tx, p.FeedURL)
	args := []any{p.Title, p.Description, p.Author, p.Link, p.Language, p.ImageURL, stamp}
	if errors.Is(err, ErrPodcastNotFound) {
		// Only a new podcast can be a discovery: saving a known one again never changes whether it is in the library.
		query, key = insertPodcast, p.FeedURL
		args = append(args, key, p.Discovery)
	} else if err != nil {
		return SaveResult{}, err
	} else {
		args = append(args, key)
	}
	var res SaveResult
	err = tx.QueryRowContext(ctx, query, args...).Scan(&res.PodcastID)
	if err != nil {
		return SaveResult{}, fmt.Errorf("save podcast: %w", err)
	}

	known, err := knownEpisodes(ctx, tx, res.PodcastID)
	if err != nil {
		return SaveResult{}, err
	}
	episodes, renamed := reconcile(known, episodes)
	for id, identity := range renamed {
		if _, err := tx.ExecContext(ctx, "UPDATE episodes SET identity = ? WHERE id = ?", identity, id); err != nil {
			return SaveResult{}, fmt.Errorf("rename episode %d: %w", id, err)
		}
	}
	stmt, err := tx.PrepareContext(ctx, upsertEpisode)
	if err != nil {
		return SaveResult{}, err
	}
	defer stmt.Close()
	var changed int64
	for _, e := range episodes {
		r, err := stmt.ExecContext(ctx, res.PodcastID, e.Identity, e.GUID, e.Title, e.Description, e.Link,
			nullTime(e.PublishedAt), e.DurationSeconds, e.Type, e.Season, e.Number, e.ImageURL,
			e.EnclosureURL, e.EnclosureType, e.EnclosureLength, stamp, e.ChaptersURL, e.TranscriptURL, e.TranscriptType)
		if err != nil {
			return SaveResult{}, fmt.Errorf("save episode %q: %w", e.Title, err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			return SaveResult{}, err
		}
		changed += n
	}
	after, err := countEpisodes(ctx, tx, res.PodcastID)
	if err != nil {
		return SaveResult{}, err
	}
	if err := assignGroups(ctx, tx, res.PodcastID); err != nil {
		return SaveResult{}, err
	}
	if err := syncPodcastFTS(ctx, tx, res.PodcastID, stamp); err != nil {
		return SaveResult{}, err
	}
	res.Added = after - len(known)
	res.Updated = int(changed) - res.Added
	if res.AddedIDs, err = newEpisodeIDs(ctx, tx, res.PodcastID, known); err != nil {
		return SaveResult{}, err
	}
	return res, tx.Commit()
}

// newEpisodeIDs returns the episodes of a podcast that are not among known, newest first.
func newEpisodeIDs(ctx context.Context, tx *sql.Tx, podcastID int64, known []Episode) ([]int64, error) {
	before := make(map[int64]bool, len(known))
	for _, k := range known {
		before[k.ID] = true
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM episodes WHERE podcast_id = ? ORDER BY published_at DESC NULLS LAST, id DESC", podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if !before[id] {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func countEpisodes(ctx context.Context, tx *sql.Tx, podcastID int64) (n int, err error) {
	err = tx.QueryRowContext(ctx, "SELECT count(*) FROM episodes WHERE podcast_id = ?", podcastID).Scan(&n)
	return n, err
}

// The title, description and author are those the owner wrote, else the feed's.
const podcastColumns = `id, feed_url, coalesce(nullif(custom_title, ''), title),
       coalesce(nullif(custom_description, ''), description), coalesce(nullif(custom_author, ''), author),
       link, language, image_url, created_at, updated_at, last_fetched_at,
       (SELECT count(*) FROM episodes WHERE podcast_id = podcasts.id),
       etag, last_modified, fetch_failures, last_error, next_fetch_at, subscribed, coalesce(slug, ''),
       download_mode, max_new_per_check, check_every_minutes, keep_last, delete_played_only, title, description, author, groups_enabled, discovery, failing_since`

// fields returns the targets to scan podcastColumns into.
func (p *Podcast) fields() []any {
	return []any{&p.ID, &p.FeedURL, &p.Title, &p.Description, &p.Author, &p.Link, &p.Language, &p.ImageURL,
		(*dbTime)(&p.CreatedAt), (*dbTime)(&p.UpdatedAt), (*dbTime)(&p.LastFetchedAt), &p.EpisodeCount,
		&p.ETag, &p.LastModified, &p.FetchFailures, &p.LastError, (*dbTime)(&p.NextFetchAt), &p.Subscribed, &p.Slug,
		&p.DownloadMode, &p.MaxNewPerCheck, (*minutes)(&p.CheckEvery), &p.KeepLast, &p.DeletePlayedOnly, &p.Feed.Title, &p.Feed.Description, &p.Feed.Author, &p.GroupsEnabled, &p.Discovery, (*dbTime)(&p.FailingSince)}
}

// minutes reads a number of minutes of the database as a duration.
type minutes time.Duration

func (m *minutes) Scan(value any) error {
	n, ok := value.(int64)
	if !ok {
		return fmt.Errorf("unexpected type %T for minutes", value)
	}
	*m = minutes(time.Duration(n) * time.Minute)
	return nil
}

// ListPodcasts returns all podcasts by title, the unsubscribed ones last. The
// discoveries are there too: this is for what must see everything.
func (s *Store) ListPodcasts(ctx context.Context) ([]Podcast, error) {
	return s.queryPodcasts(ctx, "ORDER BY NOT subscribed, coalesce(nullif(custom_title, ''), title) COLLATE NOCASE, id")
}

// ListLibraryPodcasts is ListPodcasts without the discoveries: the podcasts of the library.
func (s *Store) ListLibraryPodcasts(ctx context.Context) ([]Podcast, error) {
	return s.queryPodcasts(ctx, "WHERE NOT discovery ORDER BY NOT subscribed, coalesce(nullif(custom_title, ''), title) COLLATE NOCASE, id")
}

// queryPodcasts runs the end of a query on podcasts.
func (s *Store) queryPodcasts(ctx context.Context, clauses string, args ...any) ([]Podcast, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+podcastColumns+" FROM podcasts "+clauses, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var podcasts []Podcast
	for rows.Next() {
		var p Podcast
		if err := rows.Scan(p.fields()...); err != nil {
			return nil, err
		}
		podcasts = append(podcasts, p)
	}
	return podcasts, rows.Err()
}

// GetPodcast returns one podcast.
func (s *Store) GetPodcast(ctx context.Context, id int64) (Podcast, error) {
	var p Podcast
	err := s.db.QueryRowContext(ctx, "SELECT "+podcastColumns+" FROM podcasts WHERE id = ?", id).Scan(p.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return Podcast{}, ErrPodcastNotFound
	}
	return p, err
}

// EnsureSlug returns the downloads folder name of a podcast. The first call
// chooses wanted, or wanted-2, wanted-3... when it is taken; later calls return
// the same name whatever wanted is, because the folder must never move.
func (s *Store) EnsureSlug(ctx context.Context, podcastID int64, wanted string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var current sql.NullString
	err = tx.QueryRowContext(ctx, "SELECT slug FROM podcasts WHERE id = ?", podcastID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrPodcastNotFound
	}
	if err != nil || current.Valid {
		return current.String, err
	}
	slug := wanted
	for n := 2; ; n++ {
		var taken bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM podcasts WHERE slug = ?)", slug).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			break
		}
		slug = fmt.Sprintf("%s-%d", wanted, n)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE podcasts SET slug = ? WHERE id = ?", slug, podcastID); err != nil {
		return "", err
	}
	return slug, tx.Commit()
}

const episodeColumns = `id, podcast_id, identity, guid, title, description, link, published_at,
       duration_seconds, episode_type, season, number, image_url,
       enclosure_url, enclosure_type, enclosure_length, chapters_url, transcript_url, transcript_type, created_at, updated_at`

// fields returns the targets to scan episodeColumns into.
func (e *Episode) fields() []any {
	return []any{&e.ID, &e.PodcastID, &e.Identity, &e.GUID, &e.Title, &e.Description, &e.Link, (*dbTime)(&e.PublishedAt),
		&e.DurationSeconds, &e.Type, &e.Season, &e.Number, &e.ImageURL,
		&e.EnclosureURL, &e.EnclosureType, &e.EnclosureLength, &e.ChaptersURL, &e.TranscriptURL, &e.TranscriptType, (*dbTime)(&e.CreatedAt), (*dbTime)(&e.UpdatedAt)}
}

// ListEpisodes returns the episodes of a podcast, newest first and undated last.
func (s *Store) ListEpisodes(ctx context.Context, podcastID int64) ([]Episode, error) {
	if _, err := s.GetPodcast(ctx, podcastID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+episodeColumns+`
FROM episodes WHERE podcast_id = ? ORDER BY published_at DESC NULLS LAST, id DESC`, podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var episodes []Episode
	for rows.Next() {
		var e Episode
		if err := rows.Scan(e.fields()...); err != nil {
			return nil, err
		}
		episodes = append(episodes, e)
	}
	return episodes, rows.Err()
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return formatTime(t)
}

// dbTime reads the text dates of the database; NULL gives the zero time.
type dbTime time.Time

func (d *dbTime) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*d = dbTime{}
		return nil
	case string:
		t, err := time.Parse(time.RFC3339, v)
		*d = dbTime(t)
		return err
	default:
		return fmt.Errorf("unexpected type %T for a date", value)
	}
}

// Backup writes a copy of the database to a new file, which is consistent even
// while the server works. It is written under another name and renamed, so that a
// crash never leaves a half-written file that looks like a backup.
func (s *Store) Backup(ctx context.Context, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("backup: %s: %w", path, os.ErrExist)
	}
	part := path + ".part"
	if err := os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) { // left by an earlier crash
		return err
	}
	// Created first, so that nobody else can read what it holds.
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", part); err != nil {
		return errors.Join(fmt.Errorf("backup: %w", err), os.Remove(part))
	}
	if err := os.Rename(part, path); err != nil {
		return errors.Join(fmt.Errorf("backup: %w", err), os.Remove(part))
	}
	return nil
}

// FeedGone tells whether the last check was refused because the feed does not exist any more.
func (p Podcast) FeedGone() bool {
	return strings.Contains(p.LastError, "HTTP status 404") || strings.Contains(p.LastError, "HTTP status 410")
}
