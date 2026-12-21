package store

import (
	"context"
	"errors"
	"time"
)

// ErrNotAbandoned is returned when a podcast cannot be deleted because it is not an abandoned preview.
var ErrNotAbandoned = errors.New("the podcast is not an abandoned preview")

// abandoned selects the previews that nobody went on with: opened before ?1, never subscribed to, and no
// episode of them listened to, queued or downloaded by anyone.
const abandoned = `discovery AND NOT subscribed AND created_at <= ?1
  AND NOT EXISTS (SELECT 1 FROM user_favorites f WHERE f.podcast_id = podcasts.id)
  AND NOT EXISTS (SELECT 1 FROM user_podcast_prefs pr WHERE pr.podcast_id = podcasts.id)
  AND NOT EXISTS (SELECT 1 FROM podcast_folder_items fi WHERE fi.podcast_id = podcasts.id)
  AND NOT EXISTS (SELECT 1 FROM episodes e WHERE e.podcast_id = podcasts.id AND (
        EXISTS (SELECT 1 FROM listening l WHERE l.episode_id = e.id)
     OR EXISTS (SELECT 1 FROM play_queue q WHERE q.episode_id = e.id)
     OR EXISTS (SELECT 1 FROM playlist_items i WHERE i.episode_id = e.id)
     OR EXISTS (SELECT 1 FROM bookmarks b WHERE b.episode_id = e.id)
     OR EXISTS (SELECT 1 FROM dismissed_episodes dm WHERE dm.episode_id = e.id)
     OR EXISTS (SELECT 1 FROM downloads d WHERE d.episode_id = e.id)))`

// AbandonedPreviews returns the previews opened before the time that nobody went on with, oldest first.
func (s *Store) AbandonedPreviews(ctx context.Context, before time.Time) ([]Podcast, error) {
	return s.queryPodcasts(ctx, "WHERE "+abandoned+" ORDER BY created_at, id", formatTime(before))
}

// DeletePreview deletes an abandoned preview with its episodes, and returns it. The rule is checked again
// in the same transaction, so what was listened to, queued, downloaded or subscribed to meanwhile stays; so
// does everything else, since the references of the database are all restrictive.
func (s *Store) DeletePreview(ctx context.Context, id int64, before time.Time) (Podcast, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Podcast{}, err
	}
	defer tx.Rollback()

	var p Podcast
	rows, err := tx.QueryContext(ctx, "SELECT "+podcastColumns+" FROM podcasts WHERE id = ?2 AND "+abandoned, formatTime(before), id)
	if err != nil {
		return Podcast{}, err
	}
	if rows.Next() {
		err = rows.Scan(p.fields()...)
	} else if err = rows.Err(); err == nil {
		err = ErrNotAbandoned
	}
	rows.Close()
	if err != nil {
		return Podcast{}, err
	}
	for _, query := range []string{
		"DELETE FROM episodes_fts WHERE rowid IN (SELECT id FROM episodes WHERE podcast_id = ?)",
		"DELETE FROM episode_chapters WHERE episode_id IN (SELECT id FROM episodes WHERE podcast_id = ?)",
		"DELETE FROM episode_transcripts WHERE episode_id IN (SELECT id FROM episodes WHERE podcast_id = ?)",
		"DELETE FROM episodes WHERE podcast_id = ?",
		"DELETE FROM podcast_groups WHERE podcast_id = ?",
		"DELETE FROM former_feed_urls WHERE podcast_id = ?",
		"DELETE FROM podcasts WHERE id = ?",
	} {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return Podcast{}, err
		}
	}
	return p, tx.Commit()
}
