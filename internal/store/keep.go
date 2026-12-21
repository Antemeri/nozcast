package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// KeepChoices are the numbers of copies a podcast may keep; 0 keeps them all.
var KeepChoices = []int{0, 3, 5, 10, 20, 50}

// Removable is an audio file that the rule of its podcast says can go.
type Removable struct {
	EpisodeID, PodcastID int64
	Title                string
	BasePath, AudioPath  string
	Size                 int64
}

// removableSQL selects the audio files beyond the ?2 most recent of the podcast ?1 that nothing needs:
// downloaded (status = 'done'), not in a manual/stream-only group, not in anyone's queue, playlist or
// progress, downloaded before ?3 (with a known completion date), and, when ?4, listened to by someone.
// The most recent are those published last among the episodes that have a completed copy.
const removableSQL = `
SELECT e.id, e.podcast_id, e.title, d.base_path, d.audio_path, d.size
FROM episodes e JOIN downloads d ON d.episode_id = e.id
WHERE e.podcast_id = ?1 AND d.status = 'done' AND d.audio_path <> ''
  AND coalesce((SELECT g.download_mode FROM podcast_groups g WHERE g.id = e.group_id), 'auto') = 'auto'
  AND e.id NOT IN (SELECT e2.id FROM episodes e2 JOIN downloads d2 ON d2.episode_id = e2.id
                   WHERE e2.podcast_id = ?1 AND d2.status = 'done' AND d2.audio_path <> ''
                   ORDER BY e2.published_at DESC NULLS LAST, e2.id DESC LIMIT ?2)
  AND d.completed_at IS NOT NULL AND d.completed_at <= ?3
  AND NOT EXISTS (SELECT 1 FROM play_queue q WHERE q.episode_id = e.id)
  AND NOT EXISTS (SELECT 1 FROM playlist_items i WHERE i.episode_id = e.id)
  AND NOT EXISTS (SELECT 1 FROM listening l WHERE l.episode_id = e.id AND NOT l.played AND l.position_seconds > 0)
  AND (NOT ?4 OR EXISTS (SELECT 1 FROM listening l WHERE l.episode_id = e.id AND l.played))
ORDER BY e.published_at NULLS FIRST, e.id`

func (s *Store) removableOf(ctx context.Context, podcastID int64, keep int, playedOnly bool, downloadedBefore time.Time) ([]Removable, error) {
	if keep < 1 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, removableSQL, podcastID, keep, formatTime(downloadedBefore), playedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []Removable
	for rows.Next() {
		var r Removable
		if err := rows.Scan(&r.EpisodeID, &r.PodcastID, &r.Title, &r.BasePath, &r.AudioPath, &r.Size); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, rows.Err()
}

// RemovableAudio returns the audio files that the rules of the podcasts say can go now, the oldest of each
// podcast first. Only a followed podcast in the automatic mode, whose feed answers, has a rule that applies:
// when the feed fails, the copies may be all that is left. A file downloaded less than minAge before now stays.
func (s *Store) RemovableAudio(ctx context.Context, now time.Time, minAge time.Duration) ([]Removable, error) {
	podcasts, err := s.queryPodcasts(ctx, "WHERE subscribed AND download_mode = 'auto' AND keep_last > 0 AND failing_since IS NULL ORDER BY id")
	if err != nil {
		return nil, err
	}
	var all []Removable
	for _, p := range podcasts {
		list, err := s.removableOf(ctx, p.ID, p.KeepLast, p.DeletePlayedOnly, now.Add(-minAge))
		if err != nil {
			return nil, err
		}
		all = append(all, list...)
	}
	return all, nil
}

// WouldRemove tells how many files, and how many bytes, a rule would remove from a podcast now, to show it
// before the rule is chosen. The age of a download does not count here: those would go within days.
func (s *Store) WouldRemove(ctx context.Context, podcastID int64, keep int, playedOnly bool, now time.Time) (count int, size int64, err error) {
	list, err := s.removableOf(ctx, podcastID, keep, playedOnly, now)
	for _, r := range list {
		size += r.Size
	}
	return len(list), size, err
}

// StillRemovable re-checks every guard on a single episode right before its audio
// file is deleted, so concurrent queue/play/playlist/settings/feed changes are respected.
func (s *Store) StillRemovable(ctx context.Context, episodeID int64, audioPath string, now time.Time, minAge time.Duration) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var podcastID int64
	var keepLast int
	var playedOnly bool
	err = tx.QueryRowContext(ctx, `
SELECT p.id, p.keep_last, p.delete_played_only
FROM episodes e JOIN podcasts p ON p.id = e.podcast_id
WHERE e.id = ?1
  AND p.subscribed AND p.download_mode = 'auto' AND p.keep_last > 0 AND p.failing_since IS NULL`, episodeID).Scan(&podcastID, &keepLast, &playedOnly)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	var ok bool
	err = tx.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM episodes e
  JOIN downloads d ON d.episode_id = e.id
  WHERE e.id = ?1 AND e.podcast_id = ?2
    AND d.status = 'done' AND d.audio_path = ?3 AND d.audio_path <> ''
    AND coalesce((SELECT g.download_mode FROM podcast_groups g WHERE g.id = e.group_id), 'auto') = 'auto'
    AND e.id NOT IN (SELECT e2.id FROM episodes e2 JOIN downloads d2 ON d2.episode_id = e2.id
                     WHERE e2.podcast_id = ?2 AND d2.status = 'done' AND d2.audio_path <> ''
                     ORDER BY e2.published_at DESC NULLS LAST, e2.id DESC LIMIT ?4)
    AND d.completed_at IS NOT NULL AND d.completed_at <= ?5
    AND NOT EXISTS (SELECT 1 FROM play_queue q WHERE q.episode_id = e.id)
    AND NOT EXISTS (SELECT 1 FROM playlist_items i WHERE i.episode_id = e.id)
    AND NOT EXISTS (SELECT 1 FROM listening l WHERE l.episode_id = e.id AND NOT l.played AND l.position_seconds > 0)
    AND (NOT ?6 OR EXISTS (SELECT 1 FROM listening l WHERE l.episode_id = e.id AND l.played))
)`, episodeID, podcastID, audioPath, keepLast, formatTime(now.Add(-minAge)), playedOnly).Scan(&ok)
	return ok, err
}

// AudioRemoved records that the audio file of an episode is gone. Nothing is recorded unless the download still
// names that file, so a copy that was replaced meanwhile is not forgotten. The episode stays, to be downloaded
// again on request.
func (s *Store) AudioRemoved(ctx context.Context, episodeID int64, audioPath string) (bool, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE downloads SET audio_path = '', size = 0, sha256 = '' WHERE episode_id = ? AND audio_path = ?", episodeID, audioPath)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
