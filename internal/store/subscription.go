package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// DownloadMode tells what happens to the episodes of a subscribed podcast.
type DownloadMode string

const (
	ModeAuto   DownloadMode = "auto"   // the new episodes are downloaded
	ModeManual DownloadMode = "manual" // only the episodes asked for are downloaded
	ModeStream DownloadMode = "stream" // nothing is downloaded: the episodes are played from their host
)

// Valid tells whether m is one of the modes.
func (m DownloadMode) Valid() bool { return m == ModeAuto || m == ModeManual || m == ModeStream }

// ErrInvalidSettings is returned for settings that no podcast can have.
var ErrInvalidSettings = errors.New("invalid podcast settings")

// Limits of the settings of a podcast.
const (
	DefaultMaxNewPerCheck = 3
	MaxNewPerCheckLimit   = 50
)

// CheckIntervals are the times between two checks of a feed that a podcast may
// choose; zero is the interval of the server.
var CheckIntervals = []time.Duration{0, 30 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour}

// Settings is what a subscriber chooses for a podcast.
type Settings struct {
	Mode           DownloadMode
	MaxNewPerCheck int           // new episodes downloaded by check, in automatic mode
	CheckEvery     time.Duration // 0 for the interval of the server

	// KeepLast is how many of the most recent copies are kept in automatic mode, see KeepChoices;
	// 0 keeps them all. DeletePlayedOnly limits what goes beyond them to the episodes that were played.
	KeepLast         int
	DeletePlayedOnly bool
}

func (s Settings) validate() error {
	switch {
	case !s.Mode.Valid():
		return fmt.Errorf("%w: unknown download mode %q", ErrInvalidSettings, s.Mode)
	case s.MaxNewPerCheck < 1 || s.MaxNewPerCheck > MaxNewPerCheckLimit:
		return fmt.Errorf("%w: new episodes per check must be from 1 to %d", ErrInvalidSettings, MaxNewPerCheckLimit)
	}
	if !slices.Contains(KeepChoices, s.KeepLast) {
		return fmt.Errorf("%w: cannot keep %d copies", ErrInvalidSettings, s.KeepLast)
	}
	for _, every := range CheckIntervals {
		if s.CheckEvery == every {
			return nil
		}
	}
	return fmt.Errorf("%w: unsupported interval %s", ErrInvalidSettings, s.CheckEvery)
}

// UpdateSettings changes how a podcast is followed.
func (s *Store) UpdateSettings(ctx context.Context, podcastID int64, set Settings) error {
	if err := set.validate(); err != nil {
		return err
	}
	return s.updatePodcastRow(ctx, podcastID,
		"UPDATE podcasts SET download_mode = ?, max_new_per_check = ?, check_every_minutes = ?, keep_last = ?, delete_played_only = ? WHERE id = ?",
		set.Mode, set.MaxNewPerCheck, int(set.CheckEvery/time.Minute), set.KeepLast, set.DeletePlayedOnly)
}

// Details are what the owner may write over what the feed says. An empty field
// gives the feed's again.
type Details struct{ Title, Description, Author string }

// UpdateDetails changes the title, description and author shown for a podcast.
// A check of the feed does not undo it.
func (s *Store) UpdateDetails(ctx context.Context, podcastID int64, d Details) error {
	return s.updatePodcastRow(ctx, podcastID,
		"UPDATE podcasts SET custom_title = ?, custom_description = ?, custom_author = ? WHERE id = ?",
		d.Title, d.Description, d.Author)
}

// Subscribe follows a podcast: its feed is checked and its episodes can be downloaded.
func (s *Store) Subscribe(ctx context.Context, podcastID int64) error {
	return s.updatePodcastRow(ctx, podcastID, "UPDATE podcasts SET subscribed = 1, discovery = 0 WHERE id = ?")
}

// Unsubscribe stops the checks and the downloads of a podcast. What is downloaded stays.
func (s *Store) Unsubscribe(ctx context.Context, podcastID int64) error {
	return s.updatePodcastRow(ctx, podcastID, "UPDATE podcasts SET subscribed = 0 WHERE id = ?")
}

// updatePodcastRow runs an UPDATE whose last argument is the ID of the podcast.
func (s *Store) updatePodcastRow(ctx context.Context, podcastID int64, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, append(args, podcastID)...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrPodcastNotFound
	}
	return nil
}

// QueueDownloads asks for the download of episodes. One that is already in the
// queue, done or failed is left as it is: see RetryDownload.
func (s *Store) QueueDownloads(ctx context.Context, episodeIDs ...int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range episodeIDs {
		_, err := tx.ExecContext(ctx, `
INSERT INTO downloads (episode_id, status, attempts, last_error, base_path, audio_path, size, sha256)
SELECT id, 'pending', 0, '', '', '', 0, '' FROM episodes WHERE id = ?
ON CONFLICT (episode_id) DO NOTHING`, id)
		if err != nil {
			return fmt.Errorf("queue episode %d: %w", id, err)
		}
	}
	return tx.Commit()
}
