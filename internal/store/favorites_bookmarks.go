package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxBookmarkNote is the longest note a bookmark can carry, in Unicode characters.
const MaxBookmarkNote = 280

var (
	// ErrBookmarkNotFound is returned when a bookmark does not exist or belongs to another account.
	ErrBookmarkNotFound = errors.New("no such bookmark")
	// ErrInvalidBookmark is returned for an impossible position or an overly long note.
	ErrInvalidBookmark = errors.New("invalid bookmark position or note")
)

// Bookmark is a timestamped note saved by a user inside an episode.
type Bookmark struct {
	ID           int64
	EpisodeID    int64
	PodcastID    int64
	EpisodeTitle string
	PodcastTitle string
	Position     float64
	Note         string
	CreatedAt    time.Time
}

// SetFavorite adds or removes podcastID from the signed-in user's favorite podcasts.
func (s *Store) SetFavorite(ctx context.Context, podcastID int64, favorite bool, now time.Time) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	if !favorite {
		_, err := s.db.ExecContext(ctx, "DELETE FROM user_favorites WHERE user_id = ? AND podcast_id = ?", user, podcastID)
		return err
	}
	var exists int64
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM podcasts WHERE id = ?", podcastID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrPodcastNotFound
	} else if err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO user_favorites (user_id, podcast_id, created_at) VALUES (?, ?, ?)
ON CONFLICT (user_id, podcast_id) DO NOTHING`, user, podcastID, formatTime(now))
	return err
}

// FavoritePodcastIDs returns the set of podcast IDs favorited by the signed-in user.
func (s *Store) FavoritePodcastIDs(ctx context.Context) (map[int64]bool, error) {
	user := UserID(ctx)
	favs := map[int64]bool{}
	if user == 0 {
		return favs, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT podcast_id FROM user_favorites WHERE user_id = ?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		favs[id] = true
	}
	return favs, rows.Err()
}

// AddBookmark saves a timestamped note on episodeID for the signed-in user.
func (s *Store) AddBookmark(ctx context.Context, episodeID int64, position float64, note string, now time.Time) (Bookmark, error) {
	user := UserID(ctx)
	if user == 0 {
		return Bookmark{}, ErrNoUser
	}
	if math.IsNaN(position) || math.IsInf(position, 0) || position < 0 || position > 1e7 {
		return Bookmark{}, ErrInvalidBookmark
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxBookmarkNote {
		return Bookmark{}, ErrInvalidBookmark
	}
	var b Bookmark
	err := s.db.QueryRowContext(ctx, `
SELECT e.id, e.podcast_id, e.title, coalesce(nullif(p.custom_title, ''), p.title)
FROM episodes e JOIN podcasts p ON p.id = e.podcast_id
WHERE e.id = ?`, episodeID).Scan(&b.EpisodeID, &b.PodcastID, &b.EpisodeTitle, &b.PodcastTitle)
	if errors.Is(err, sql.ErrNoRows) {
		return Bookmark{}, ErrEpisodeNotFound
	}
	if err != nil {
		return Bookmark{}, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	b.Position, b.Note, b.CreatedAt = position, note, now.UTC().Truncate(time.Second)
	err = s.db.QueryRowContext(ctx, `
INSERT INTO bookmarks (user_id, episode_id, position_seconds, note, created_at)
VALUES (?, ?, ?, ?, ?) RETURNING id`,
		user, episodeID, b.Position, b.Note, formatTime(b.CreatedAt)).Scan(&b.ID)
	return b, err
}

// ListBookmarks returns bookmarks of the signed-in user: for one episode (in chronological
// position order) when episodeID > 0, or all bookmarks (newest first) when episodeID == 0.
func (s *Store) ListBookmarks(ctx context.Context, episodeID int64) ([]Bookmark, error) {
	user := UserID(ctx)
	if user == 0 {
		return nil, ErrNoUser
	}
	order := "ORDER BY b.created_at DESC, b.id DESC"
	if episodeID > 0 {
		order = "ORDER BY b.position_seconds ASC, b.id ASC"
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT b.id, b.episode_id, e.podcast_id, e.title, coalesce(nullif(p.custom_title, ''), p.title),
       b.position_seconds, b.note, b.created_at
FROM bookmarks b
JOIN episodes e ON e.id = b.episode_id
JOIN podcasts p ON p.id = e.podcast_id
WHERE b.user_id = ?1 AND (?2 = 0 OR b.episode_id = ?2)
`+order, user, episodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Bookmark
	for rows.Next() {
		var b Bookmark
		if err := rows.Scan(&b.ID, &b.EpisodeID, &b.PodcastID, &b.EpisodeTitle, &b.PodcastTitle,
			&b.Position, &b.Note, (*dbTime)(&b.CreatedAt)); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

// DeleteBookmark removes a bookmark owned by the signed-in user.
func (s *Store) DeleteBookmark(ctx context.Context, id int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	res, err := s.db.ExecContext(ctx, "DELETE FROM bookmarks WHERE id = ? AND user_id = ?", id, user)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrBookmarkNotFound
	}
	return nil
}
