package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// MaxSkipSeconds is the maximum per-podcast intro or outro skip (10 minutes).
const MaxSkipSeconds = 600

// MaxBatchSize is the maximum number of episodes in a single batch operation.
const MaxBatchSize = 200

// ErrInvalidSkip is returned when intro or outro skip seconds are negative or exceed MaxSkipSeconds.
var ErrInvalidSkip = errors.New("skip seconds must be between 0 and 600")

// ErrInvalidBatch is returned when a batch request has an unknown action or too many episodes.
var ErrInvalidBatch = errors.New("invalid batch request")

// PodcastPrefs holds per-account playback preferences for a podcast.
type PodcastPrefs struct {
	SkipIntro int // seconds to skip at the start of unplayed episodes
	SkipOutro int // seconds before the end at which an episode finishes automatically
}

// SetPodcastPrefs saves intro/outro skip preferences for the signed-in user on podcastID.
func (s *Store) SetPodcastPrefs(ctx context.Context, podcastID int64, p PodcastPrefs, now time.Time) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	if p.SkipIntro < 0 || p.SkipIntro > MaxSkipSeconds || p.SkipOutro < 0 || p.SkipOutro > MaxSkipSeconds {
		return ErrInvalidSkip
	}
	var exists int64
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM podcasts WHERE id = ?", podcastID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrPodcastNotFound
	} else if err != nil {
		return err
	}
	if p.SkipIntro == 0 && p.SkipOutro == 0 {
		_, err := s.db.ExecContext(ctx, "DELETE FROM user_podcast_prefs WHERE user_id = ? AND podcast_id = ?", user, podcastID)
		return err
	}
	if now.IsZero() {
		now = time.Now()
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO user_podcast_prefs (user_id, podcast_id, skip_intro_seconds, skip_outro_seconds, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (user_id, podcast_id) DO UPDATE SET
    skip_intro_seconds = excluded.skip_intro_seconds,
    skip_outro_seconds = excluded.skip_outro_seconds,
    updated_at = excluded.updated_at`,
		user, podcastID, p.SkipIntro, p.SkipOutro, formatTime(now))
	return err
}

// UserPodcastPrefs returns all per-podcast preferences of the signed-in user.
func (s *Store) UserPodcastPrefs(ctx context.Context) (map[int64]PodcastPrefs, error) {
	user := UserID(ctx)
	prefs := map[int64]PodcastPrefs{}
	if user == 0 {
		return prefs, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT podcast_id, skip_intro_seconds, skip_outro_seconds FROM user_podcast_prefs WHERE user_id = ?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var p PodcastPrefs
		if err := rows.Scan(&id, &p.SkipIntro, &p.SkipOutro); err != nil {
			return nil, err
		}
		prefs[id] = p
	}
	return prefs, rows.Err()
}

// MarkOlderPlayed marks every episode of podcastID strictly older than episodeID
// as played for the signed-in user, removing them from the play queue, without
// creating synthetic listening_sessions time. Returns the count of newly marked episodes.
func (s *Store) MarkOlderPlayed(ctx context.Context, podcastID, episodeID int64, now time.Time) (int, error) {
	user := UserID(ctx)
	if user == 0 {
		return 0, ErrNoUser
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var targetPub sql.NullString
	err = tx.QueryRowContext(ctx, "SELECT published_at FROM episodes WHERE id = ? AND podcast_id = ?", episodeID, podcastID).Scan(&targetPub)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrEpisodeNotFound
	}
	if err != nil {
		return 0, err
	}

	var rows *sql.Rows
	if targetPub.Valid && targetPub.String != "" {
		rows, err = tx.QueryContext(ctx, `
SELECT e.id, e.duration_seconds
FROM episodes e
LEFT JOIN listening l ON l.episode_id = e.id AND l.user_id = ?1
WHERE e.podcast_id = ?2
  AND (e.published_at IS NULL OR e.published_at = '' OR e.published_at < ?3 OR (e.published_at = ?3 AND e.id < ?4))
  AND NOT coalesce(l.played, 0)`,
			user, podcastID, targetPub.String, episodeID)
	} else {
		rows, err = tx.QueryContext(ctx, `
SELECT e.id, e.duration_seconds
FROM episodes e
LEFT JOIN listening l ON l.episode_id = e.id AND l.user_id = ?1
WHERE e.podcast_id = ?2
  AND (e.published_at IS NULL OR e.published_at = '') AND e.id < ?3
  AND NOT coalesce(l.played, 0)`,
			user, podcastID, episodeID)
	}
	if err != nil {
		return 0, err
	}
	type target struct {
		id  int64
		dur int
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.dur); err != nil {
			rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	stamp := formatTime(now)
	for _, t := range targets {
		dur := float64(max(t.dur, 0))
		if _, err := tx.ExecContext(ctx, `
INSERT INTO listening (user_id, episode_id, position_seconds, duration_seconds, played, updated_at, revision, marked)
VALUES (?1, ?2, ?3, ?3, 1, ?4, (SELECT coalesce(max(revision), 0) + 1 FROM listening), 1)
ON CONFLICT (user_id, episode_id) DO UPDATE SET
    marked = CASE WHEN played THEN marked ELSE 1 END,
    played = 1,
    position_seconds = CASE WHEN duration_seconds > 0 THEN duration_seconds ELSE excluded.position_seconds END,
    updated_at = excluded.updated_at,
    revision = excluded.revision`,
			user, t.id, dur, stamp); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ? AND episode_id = ?", user, t.id); err != nil {
			return 0, err
		}
	}
	return len(targets), tx.Commit()
}

// BatchEpisodes applies an action ("mark_played", "mark_unplayed", "enqueue", "dequeue")
// to up to MaxBatchSize episode IDs for the signed-in user in a single transaction.
// Unknown episode IDs are ignored; returns the number of episodes affected.
func (s *Store) BatchEpisodes(ctx context.Context, ids []int64, action string, now time.Time) (int, error) {
	user := UserID(ctx)
	if user == 0 {
		return 0, ErrNoUser
	}
	switch action {
	case "mark_played", "mark_unplayed", "enqueue", "dequeue", "dismiss", "undismiss":
	default:
		return 0, ErrInvalidBatch
	}
	if len(ids) == 0 || len(ids) > MaxBatchSize {
		return 0, ErrInvalidBatch
	}
	seen := make(map[int64]bool, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return 0, ErrInvalidBatch
	}
	if now.IsZero() {
		now = time.Now()
	}
	stamp := formatTime(now)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	updated := 0
	for _, id := range unique {
		var dur int
		err := tx.QueryRowContext(ctx, "SELECT duration_seconds FROM episodes WHERE id = ?", id).Scan(&dur)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		switch action {
		case "mark_played":
			d := float64(max(dur, 0))
			if _, err := tx.ExecContext(ctx, `
INSERT INTO listening (user_id, episode_id, position_seconds, duration_seconds, played, updated_at, revision, marked)
VALUES (?1, ?2, ?3, ?3, 1, ?4, (SELECT coalesce(max(revision), 0) + 1 FROM listening), 1)
ON CONFLICT (user_id, episode_id) DO UPDATE SET
    marked = CASE WHEN played THEN marked ELSE 1 END,
    played = 1,
    position_seconds = CASE WHEN duration_seconds > 0 THEN duration_seconds ELSE excluded.position_seconds END,
    updated_at = excluded.updated_at,
    revision = excluded.revision`,
				user, id, d, stamp); err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ? AND episode_id = ?", user, id); err != nil {
				return 0, err
			}
			updated++
		case "mark_unplayed":
			if _, err := tx.ExecContext(ctx, `
INSERT INTO listening (user_id, episode_id, position_seconds, duration_seconds, played, updated_at, revision)
VALUES (?1, ?2, 0, ?3, 0, ?4, (SELECT coalesce(max(revision), 0) + 1 FROM listening))
ON CONFLICT (user_id, episode_id) DO UPDATE SET
    played = 0,
    position_seconds = 0,
    updated_at = excluded.updated_at,
    revision = excluded.revision`,
				user, id, float64(max(dur, 0)), stamp); err != nil {
				return 0, err
			}
			updated++
		case "enqueue":
			if _, err := tx.ExecContext(ctx, `
INSERT INTO play_queue (user_id, episode_id, place)
VALUES (?1, ?2, (SELECT coalesce(max(place), 0) + 1 FROM play_queue WHERE user_id = ?1))
ON CONFLICT (user_id, episode_id) DO NOTHING`, user, id); err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM dismissed_episodes WHERE user_id = ? AND episode_id = ?", user, id); err != nil {
				return 0, err
			}
			updated++
		case "dequeue":
			res, err := tx.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ? AND episode_id = ?", user, id)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				updated++
			}
		case "dismiss":
			if _, err := tx.ExecContext(ctx, `
INSERT INTO dismissed_episodes (user_id, episode_id, dismissed_at)
VALUES (?, ?, ?)
ON CONFLICT (user_id, episode_id) DO UPDATE SET dismissed_at = excluded.dismissed_at`, user, id, stamp); err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ? AND episode_id = ?", user, id); err != nil {
				return 0, err
			}
			updated++
		case "undismiss":
			res, err := tx.ExecContext(ctx, "DELETE FROM dismissed_episodes WHERE user_id = ? AND episode_id = ?", user, id)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				updated++
			}
		}
	}
	return updated, tx.Commit()
}

// ListBookmarksFiltered returns all bookmarks of the signed-in user matching query
// across note, episode title, and podcast title (case and accent insensitive).
func (s *Store) ListBookmarksFiltered(ctx context.Context, query string) ([]Bookmark, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return s.ListBookmarks(ctx, 0)
	}
	user := UserID(ctx)
	if user == 0 {
		return nil, ErrNoUser
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT b.id, b.episode_id, e.podcast_id, e.title, coalesce(nullif(p.custom_title, ''), p.title),
       b.position_seconds, b.note, b.created_at
FROM bookmarks b
JOIN episodes e ON e.id = b.episode_id
JOIN podcasts p ON p.id = e.podcast_id
WHERE b.user_id = ?1
  AND (instr(fold(b.note), fold(?2)) > 0
       OR instr(fold(e.title), fold(?2)) > 0
       OR instr(fold(coalesce(nullif(p.custom_title, ''), p.title)), fold(?2)) > 0)
ORDER BY b.created_at DESC, b.id DESC`, user, q)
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
