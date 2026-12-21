package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNotFetched is returned when the chapters or the transcript of an episode
// were never asked for.
var ErrNotFetched = errors.New("not fetched yet")

// Fetched is a file of an episode asked for to its host, as it was sent.
type Fetched struct {
	URL  string
	Type string // MIME type; only transcripts have one
	Body string
	At   time.Time // when it was asked for
}

// SaveChapters keeps the chapters file of an episode, replacing an older one.
func (s *Store) SaveChapters(ctx context.Context, episodeID int64, f Fetched) error {
	return s.saveFetched(ctx, episodeID, f, `
INSERT INTO episode_chapters (episode_id, url, body, fetched_at) SELECT id, ?2, ?3, ?4 FROM episodes WHERE id = ?1
ON CONFLICT (episode_id) DO UPDATE SET url = excluded.url, body = excluded.body, fetched_at = excluded.fetched_at`)
}

// SaveTranscript keeps the transcript of an episode, replacing an older one,
// and updates the full-text search index for that episode.
func (s *Store) SaveTranscript(ctx context.Context, episodeID int64, f Fetched) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
INSERT INTO episode_transcripts (episode_id, url, type, body, fetched_at) SELECT id, ?2, ?5, ?3, ?4 FROM episodes WHERE id = ?1
ON CONFLICT (episode_id) DO UPDATE SET url = excluded.url, type = excluded.type, body = excluded.body, fetched_at = excluded.fetched_at`,
		episodeID, f.URL, f.Body, formatTime(f.At), f.Type)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEpisodeNotFound
	}
	var title, desc string
	if err := tx.QueryRowContext(ctx, "SELECT title, description FROM episodes WHERE id = ?", episodeID).Scan(&title, &desc); err != nil {
		return err
	}
	if err := replaceEpisodeFTS(ctx, tx, episodeID, title, plainIndexText(desc), plainTranscriptText(f.Body, f.Type)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) saveFetched(ctx context.Context, episodeID int64, f Fetched, query string) error {
	res, err := s.db.ExecContext(ctx, query, episodeID, f.URL, f.Body, formatTime(f.At), f.Type)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEpisodeNotFound
	}
	return nil
}

// Chapters returns the chapters file kept for an episode, or ErrNotFetched.
func (s *Store) Chapters(ctx context.Context, episodeID int64) (Fetched, error) {
	var f Fetched
	err := s.db.QueryRowContext(ctx, "SELECT url, body, fetched_at FROM episode_chapters WHERE episode_id = ?", episodeID).
		Scan(&f.URL, &f.Body, (*dbTime)(&f.At))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFetched
	}
	return f, err
}

// Transcript returns the transcript kept for an episode, or ErrNotFetched.
func (s *Store) Transcript(ctx context.Context, episodeID int64) (Fetched, error) {
	var f Fetched
	err := s.db.QueryRowContext(ctx, "SELECT url, type, body, fetched_at FROM episode_transcripts WHERE episode_id = ?", episodeID).
		Scan(&f.URL, &f.Type, &f.Body, (*dbTime)(&f.At))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFetched
	}
	return f, err
}
