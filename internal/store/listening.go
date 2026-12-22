package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Listening is where the listener is in an episode.
type Listening struct {
	EpisodeID    int64
	Position     float64 // seconds
	Duration     float64 // seconds, measured by the player, 0 when unknown
	Played       bool
	Marked       bool      // set by hand ("mark as played"), not by listening: it counts in no statistics
	UpdatedAt    time.Time // when it was listened to
	Revision     int64     // grows with every change, see ListeningSince
	Source       string    // optional: "web" or "api", stored in listening_sessions
	PlaybackRate float64   // optional: playback speed, stored in listening_sessions
}

// heardExpr tells the episodes that were listened to, at least in part, from those only marked as
// played by hand. l is the row of listening.
const heardExpr = `(NOT l.marked OR EXISTS (SELECT 1 FROM listening_sessions ls
    WHERE ls.user_id = l.user_id AND ls.episode_id = l.episode_id AND ls.listened_seconds > 0))`

const listeningColumns = "episode_id, position_seconds, duration_seconds, played, updated_at, revision"

func (l *Listening) fields() []any {
	return []any{&l.EpisodeID, &l.Position, &l.Duration, &l.Played, (*dbTime)(&l.UpdatedAt), &l.Revision}
}

// SaveListening records a position unless a later one is already known, and
// returns the one that is kept. An app may thus send what happened offline.
func (s *Store) SaveListening(ctx context.Context, l Listening) (Listening, error) {
	user := UserID(ctx)
	if user == 0 {
		return Listening{}, ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Listening{}, err
	}
	defer tx.Rollback()

	var podcastID int64
	if err := tx.QueryRowContext(ctx, "SELECT podcast_id FROM episodes WHERE id = ?", l.EpisodeID).Scan(&podcastID); errors.Is(err, sql.ErrNoRows) {
		return Listening{}, ErrEpisodeNotFound
	} else if err != nil {
		return Listening{}, err
	}

	var prevPos float64
	var prevPlayed bool
	var prevAt dbTime
	hadPrev := true
	if err := tx.QueryRowContext(ctx, "SELECT position_seconds, played, updated_at FROM listening WHERE user_id = ? AND episode_id = ?", user, l.EpisodeID).
		Scan(&prevPos, &prevPlayed, &prevAt); errors.Is(err, sql.ErrNoRows) {
		hadPrev = false
	} else if err != nil {
		return Listening{}, err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO listening (user_id, `+listeningColumns+`, marked)
VALUES (?6, ?1, ?2, ?3, ?4, ?5, (SELECT coalesce(max(revision), 0) + 1 FROM listening), ?7)
ON CONFLICT (user_id, episode_id) DO UPDATE SET
    marked = CASE WHEN excluded.marked AND excluded.played AND played THEN marked ELSE excluded.marked END,
    position_seconds = excluded.position_seconds, played = excluded.played, updated_at = excluded.updated_at,
    duration_seconds = CASE WHEN excluded.duration_seconds > 0 THEN excluded.duration_seconds ELSE duration_seconds END,
    revision = excluded.revision
WHERE excluded.updated_at >= updated_at`, l.EpisodeID, l.Position, l.Duration, l.Played, formatTime(l.UpdatedAt), user, l.Marked)
	if err != nil {
		return Listening{}, fmt.Errorf("save listening: %w", err)
	}
	if !l.Marked && (!hadPrev || !l.UpdatedAt.Before(time.Time(prevAt))) {
		if err := recordListeningSession(ctx, tx, user, podcastID, l, hadPrev, prevPos, prevPlayed, time.Time(prevAt)); err != nil {
			return Listening{}, fmt.Errorf("save listening session: %w", err)
		}
	}
	if l.Position > 0 || l.Played {
		if _, err := tx.ExecContext(ctx, "DELETE FROM dismissed_episodes WHERE user_id = ? AND episode_id = ?", user, l.EpisodeID); err != nil {
			return Listening{}, err
		}
	}
	err = tx.QueryRowContext(ctx, "SELECT "+listeningColumns+" FROM listening WHERE user_id = ? AND episode_id = ?", user, l.EpisodeID).Scan(l.fields()...)
	if err != nil {
		return Listening{}, err
	}
	return l, tx.Commit()
}

// ListeningSince returns the changes of the user after a revision, oldest
// first, so that an app only asks for what it has not seen.
func (s *Store) ListeningSince(ctx context.Context, revision int64) ([]Listening, error) {
	user := UserID(ctx)
	if user == 0 {
		return nil, ErrNoUser
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+listeningColumns+" FROM listening WHERE user_id = ? AND revision > ? ORDER BY revision", user, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []Listening
	for rows.Next() {
		var l Listening
		if err := rows.Scan(l.fields()...); err != nil {
			return nil, err
		}
		all = append(all, l)
	}
	return all, rows.Err()
}

// Enqueue adds an episode at the end of the play queue of the user, or at its
// start. An episode already there moves.
func (s *Store) Enqueue(ctx context.Context, episodeID int64, first bool) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO play_queue (user_id, episode_id, place)
SELECT ?3, id, CASE WHEN ?2 THEN (SELECT coalesce(min(place), 0) - 1 FROM play_queue WHERE user_id = ?3)
                    ELSE (SELECT coalesce(max(place), 0) + 1 FROM play_queue WHERE user_id = ?3) END
FROM episodes WHERE id = ?1
ON CONFLICT (user_id, episode_id) DO UPDATE SET place = excluded.place`, episodeID, first, user)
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
	_, err = s.db.ExecContext(ctx, "DELETE FROM dismissed_episodes WHERE user_id = ? AND episode_id = ?", user, episodeID)
	return err
}

// Dequeue removes an episode from the play queue of the user.
func (s *Store) Dequeue(ctx context.Context, episodeID int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ? AND episode_id = ?", user, episodeID)
	return err
}

// MoveInQueue puts an episode of the play queue of the user just before another one, or at the end
// when before is 0. If one of the two has left the queue meanwhile, the order does not change.
func (s *Store) MoveInQueue(ctx context.Context, episodeID, before int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := moveInList(ctx, tx, "play_queue", "user_id", user, episodeID, before); err != nil {
		return err
	}
	return tx.Commit()
}

// moveInList moves an episode of an ordered list, the rows of a table whose column owner is ownerID.
func moveInList(ctx context.Context, tx *sql.Tx, table, owner string, ownerID, episodeID, before int64) error {
	rows, err := tx.QueryContext(ctx, "SELECT episode_id FROM "+table+" WHERE "+owner+" = ? ORDER BY place", ownerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	from := slices.Index(ids, episodeID)
	if from < 0 || episodeID == before {
		return nil
	}
	ids = slices.Delete(ids, from, from+1)
	to := len(ids)
	if before != 0 {
		if to = slices.Index(ids, before); to < 0 {
			return nil
		}
	}
	for i, id := range slices.Insert(ids, to, episodeID) {
		if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET place = ? WHERE "+owner+" = ? AND episode_id = ?", i+1, ownerID, id); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceQueue sets the whole play queue of the user.
func (s *Store) ReplaceQueue(ctx context.Context, episodeIDs []int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM play_queue WHERE user_id = ?", user); err != nil {
		return err
	}
	for place, id := range episodeIDs {
		var known int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM episodes WHERE id = ?", id).Scan(&known)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEpisodeNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO play_queue (user_id, episode_id, place) VALUES (?, ?, ?)", user, id, place); err != nil {
			return err
		}
	}
	return tx.Commit()
}
