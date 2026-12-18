package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

// FeedToken returns the secret of the local feed of a podcast, making one the
// first time, or a new one when renew is set.
func (s *Store) FeedToken(ctx context.Context, podcastID int64, renew bool) (token string, err error) {
	// Only the database decides whether a token exists, so that two calls at once agree.
	err = s.db.QueryRowContext(ctx, `
UPDATE podcasts SET feed_token = CASE WHEN ?1 OR feed_token IS NULL THEN ?2 ELSE feed_token END
WHERE id = ?3
RETURNING feed_token`, renew, rand.Text(), podcastID).Scan(&token)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrPodcastNotFound
	}
	return token, err
}

// PodcastByFeedToken returns the podcast whose local feed has this secret.
func (s *Store) PodcastByFeedToken(ctx context.Context, token string) (Podcast, error) {
	podcasts, err := s.queryPodcasts(ctx, "WHERE feed_token = ?", token)
	if err != nil {
		return Podcast{}, err
	}
	if len(podcasts) == 0 {
		return Podcast{}, ErrPodcastNotFound
	}
	return podcasts[0], nil
}

// An episode asked for again keeps its file, hence the path rather than the status.
const selectDownloaded = `SELECT ` + episodeColumns + `, ` + downloadColumns + `
FROM episodes JOIN downloads ON episode_id = id
WHERE audio_path <> '' AND podcast_id = ?`

// DownloadedEpisodes returns the episodes of a podcast whose audio is in the downloads folder, newest first.
func (s *Store) DownloadedEpisodes(ctx context.Context, podcastID int64) ([]Download, error) {
	return s.queryDownloads(ctx, selectDownloaded+newestFirst, podcastID)
}

// DownloadedEpisode returns one of them, or ErrEpisodeNotFound.
func (s *Store) DownloadedEpisode(ctx context.Context, podcastID, episodeID int64) (Download, error) {
	downloads, err := s.queryDownloads(ctx, selectDownloaded+" AND id = ?", podcastID, episodeID)
	if err != nil {
		return Download{}, err
	}
	if len(downloads) == 0 {
		return Download{}, ErrEpisodeNotFound
	}
	return downloads[0], nil
}
