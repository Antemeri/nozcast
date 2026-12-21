package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// SetDismissed marks or unmarks episodeID as dismissed ("ignored") for the signed-in user.
// Dismissing removes the episode from the user's play queue, but never touches listening
// history, listening_sessions, or downloaded audio files.
func (s *Store) SetDismissed(ctx context.Context, episodeID int64, dismissed bool, now time.Time) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	var exists int64
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM episodes WHERE id = ?", episodeID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrEpisodeNotFound
	} else if err != nil {
		return err
	}
	if !dismissed {
		_, err := s.db.ExecContext(ctx, "DELETE FROM dismissed_episodes WHERE user_id = ? AND episode_id = ?", user, episodeID)
		return err
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO dismissed_episodes (user_id, episode_id, dismissed_at)
VALUES (?, ?, ?)
ON CONFLICT (user_id, episode_id) DO UPDATE SET dismissed_at = excluded.dismissed_at`,
		user, episodeID, formatTime(now)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ? AND episode_id = ?", user, episodeID); err != nil {
		return err
	}
	return tx.Commit()
}

// DismissAllInbox marks every episode currently in the signed-in user's inbox
// (unplayed, non-queued, non-dismissed episodes from subscribed podcasts) as dismissed.
// When since is non-zero, only episodes published at or after since are dismissed.
// Never touches listening history, listening_sessions, play_queue, or downloaded files.
func (s *Store) DismissAllInbox(ctx context.Context, now, since time.Time) (int, error) {
	user := UserID(ctx)
	if user == 0 {
		return 0, ErrNoUser
	}
	if now.IsZero() {
		now = time.Now()
	}
	query := `
INSERT OR IGNORE INTO dismissed_episodes (user_id, episode_id, dismissed_at)
SELECT ?1, e.id, ?2
FROM episodes e
JOIN podcasts p ON p.id = e.podcast_id
LEFT JOIN listening l ON l.episode_id = e.id AND l.user_id = ?1
LEFT JOIN play_queue pq ON pq.episode_id = e.id AND pq.user_id = ?1
LEFT JOIN dismissed_episodes dm ON dm.episode_id = e.id AND dm.user_id = ?1
WHERE p.subscribed = 1
  AND (l.episode_id IS NULL OR (NOT l.played AND l.position_seconds <= 0))
  AND pq.episode_id IS NULL
  AND dm.episode_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM playlist_items pi JOIN playlists pl ON pl.id = pi.playlist_id WHERE pl.user_id = ?1 AND pi.episode_id = e.id)`
	args := []any{user, formatTime(now)}
	if !since.IsZero() {
		query += "\n  AND e.published_at >= ?3"
		args = append(args, formatTime(since))
	}
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
