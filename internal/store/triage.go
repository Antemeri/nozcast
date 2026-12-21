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
