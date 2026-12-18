package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrEpisodeNotFound is returned when no episode has the requested ID.
var ErrEpisodeNotFound = errors.New("episode not found")

// DownloadStatus is the state of an episode in the download queue.
type DownloadStatus string

const (
	DownloadPending DownloadStatus = "pending" // to do, or to try again
	DownloadDone    DownloadStatus = "done"
	DownloadFailed  DownloadStatus = "failed" // given up, needs RetryDownload
)

// Download is an episode seen from the download queue.
type Download struct {
	Episode       Episode
	Status        DownloadStatus
	Attempts      int       // failed attempts so far
	NextAttemptAt time.Time // zero when it can start at once
	LastError     string    // on a done download, what is missing besides the audio
	BasePath      string    // path in the downloads folder without extension, once reserved
	AudioPath     string    // path of the audio file in the downloads folder, once done
	Size          int64
	SHA256        string
	CompletedAt   time.Time
}

// downloadColumns suits an episode without any row in downloads.
const downloadColumns = `coalesce(status, 'pending'), coalesce(attempts, 0), next_attempt_at, coalesce(last_error, ''),
       coalesce(base_path, ''), coalesce(audio_path, ''), coalesce(size, 0), coalesce(sha256, ''), completed_at`

// fields returns the targets to scan episodeColumns and downloadColumns into.
func (d *Download) fields() []any {
	return append(d.Episode.fields(), &d.Status, &d.Attempts, (*dbTime)(&d.NextAttemptAt), &d.LastError,
		&d.BasePath, &d.AudioPath, &d.Size, &d.SHA256, (*dbTime)(&d.CompletedAt))
}

// The queue holds the episodes that were asked for, by the owner or by the
// automatic mode of their podcast, and those already started: nothing else is
// ever downloaded.
const selectQueue = `
SELECT ` + episodeColumns + `, ` + downloadColumns + `
FROM episodes JOIN downloads ON episode_id = id`

const newestFirst = ` ORDER BY published_at DESC NULLS LAST, id DESC`

// downloadable is the condition for an episode to be downloaded: its podcast is
// subscribed, and it is not only streamed, as its group says, or its podcast
// when its group follows it. episode names the episodes table in the query.
func downloadable(episode string) string {
	return `(EXISTS (SELECT 1 FROM podcasts p WHERE p.id = ` + episode + `.podcast_id AND p.subscribed)
  AND coalesce((SELECT g.download_mode FROM podcast_groups g WHERE g.id = ` + episode + `.group_id),
               (SELECT p.download_mode FROM podcasts p WHERE p.id = ` + episode + `.podcast_id)) <> 'stream')`
}

// DueDownloads returns at most limit downloads that can start now, newest first.
// The episodes of podcasts that are not subscribed, or of groups or podcasts that are only streamed, have no part in it.
func (s *Store) DueDownloads(ctx context.Context, limit int, now time.Time) ([]Download, error) {
	return s.queryDownloads(ctx, selectQueue+`
WHERE status = 'pending' AND (next_attempt_at IS NULL OR next_attempt_at <= ?1)
  AND `+downloadable("episodes")+``+
		newestFirst+" LIMIT ?2", formatTime(now), limit)
}

// ListDownloads returns the whole queue, done and failed downloads included.
func (s *Store) ListDownloads(ctx context.Context) ([]Download, error) {
	return s.queryDownloads(ctx, selectQueue+newestFirst)
}

func (s *Store) queryDownloads(ctx context.Context, query string, args ...any) ([]Download, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var downloads []Download
	for rows.Next() {
		var d Download
		if err := rows.Scan(d.fields()...); err != nil {
			return nil, err
		}
		downloads = append(downloads, d)
	}
	return downloads, rows.Err()
}

// SaveDownload records the state of a download; only the ID of its episode is used.
func (s *Store) SaveDownload(ctx context.Context, d Download) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO downloads (episode_id, status, attempts, next_attempt_at, last_error,
                       base_path, audio_path, size, sha256, completed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (episode_id) DO UPDATE SET
    status = excluded.status, attempts = excluded.attempts, next_attempt_at = excluded.next_attempt_at,
    last_error = excluded.last_error, base_path = excluded.base_path, audio_path = excluded.audio_path,
    size = excluded.size, sha256 = excluded.sha256, completed_at = excluded.completed_at`,
		d.Episode.ID, d.Status, d.Attempts, nullTime(d.NextAttemptAt), d.LastError,
		d.BasePath, d.AudioPath, d.Size, d.SHA256, nullTime(d.CompletedAt))
	if err != nil {
		return fmt.Errorf("save download of episode %d: %w", d.Episode.ID, err)
	}
	return nil
}

// RetryDownload puts an episode back in the queue. The
// rest of what is known about the download is kept, so that a file already
// downloaded is found again instead of being downloaded twice.
func (s *Store) RetryDownload(ctx context.Context, episodeID int64) error {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO downloads (episode_id, status, attempts, last_error, base_path, audio_path, size, sha256)
SELECT id, 'pending', 0, '', '', '', 0, '' FROM episodes WHERE id = ?
ON CONFLICT (episode_id) DO UPDATE SET status = 'pending', attempts = 0, next_attempt_at = NULL, last_error = ''`, episodeID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrEpisodeNotFound
	}
	return err
}

// DownloadsUsed tells whether a podcast already has a folder in the downloads folder.
func (s *Store) DownloadsUsed(ctx context.Context) (used bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM podcasts WHERE slug IS NOT NULL)").Scan(&used)
	return used, err
}
