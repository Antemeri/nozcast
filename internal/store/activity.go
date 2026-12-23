package store

import (
	"context"
	"time"
)

const (
	maxActivityRows = 500
	maxLoginRows    = 100 // of them, the refused logins: anyone can cause those
)

// Activity categories and levels stored in activity_log.
const (
	ActivityFeed     = "feed"
	ActivityDownload = "download"
	ActivitySystem   = "system"
	ActivityAuth     = "auth"

	LoginFailed = "auth.login_failed" // an event

	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Activity is one notable server event shown in the admin activity log.
type Activity struct {
	ID        int64
	At        time.Time
	Category  string // feed, download, system, auth
	Level     string // info, warn, error
	Event     string // short machine name, e.g. "download.done"
	Summary   string // human-readable detail without secrets
	PodcastID int64  // 0 when unrelated
	EpisodeID int64  // 0 when unrelated
	Title     string // of the episode or else of the podcast, as it is now; only read, never stored
}

// LogActivity appends an entry to activity_log and trims old rows beyond maxActivityRows.
func (s *Store) LogActivity(ctx context.Context, a Activity) error {
	if a.At.IsZero() {
		a.At = time.Now()
	}
	var pid, eid any
	if a.PodcastID > 0 {
		pid = a.PodcastID
	}
	if a.EpisodeID > 0 {
		eid = a.EpisodeID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO activity_log (at, category, level, event, summary, podcast_id, episode_id)
VALUES (?, ?, ?, ?, ?, ?, ?)`, formatTime(a.At), a.Category, a.Level, a.Event, a.Summary, pid, eid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
DELETE FROM activity_log WHERE id NOT IN (SELECT id FROM activity_log ORDER BY at DESC, id DESC LIMIT ?)`, maxActivityRows); err != nil {
		return err
	}
	if a.Event == LoginFailed {
		if _, err := tx.ExecContext(ctx, `
DELETE FROM activity_log WHERE event = ?1 AND id NOT IN (
    SELECT id FROM activity_log WHERE event = ?1 ORDER BY at DESC, id DESC LIMIT ?2)`, LoginFailed, maxLoginRows); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListActivity returns recent server events, newest first, optionally filtered by category or level.
func (s *Store) ListActivity(ctx context.Context, category, level string, limit int) ([]Activity, error) {
	if limit <= 0 || limit > maxActivityRows {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT a.id, a.at, a.category, a.level, a.event, a.summary, coalesce(a.podcast_id, 0), coalesce(a.episode_id, 0), coalesce(e.title, p.title, '')
FROM activity_log a
LEFT JOIN episodes e ON e.id = a.episode_id
LEFT JOIN podcasts p ON p.id = a.podcast_id
WHERE (?1 = '' OR a.category = ?1) AND (?2 = '' OR a.level = ?2)
ORDER BY a.at DESC, a.id DESC
LIMIT ?3`, category, level, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Activity
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, (*dbTime)(&a.At), &a.Category, &a.Level, &a.Event, &a.Summary, &a.PodcastID, &a.EpisodeID, &a.Title); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
