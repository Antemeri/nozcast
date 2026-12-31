package scheduler

import (
	"context"
	"errors"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

// A podcast may keep only its most recent copies (see store.Settings.KeepLast): the oldest audio files go once there
// are more. The setting of the podcast is all it takes. What is queued, in a playlist or being listened to stays;
// see store.RemovableAudio.
const (
	keepMinAge = 24 * time.Hour // an old episode downloaded on purpose is not gone within the hour
	pruneEvery = time.Hour
)

// pruneDue tells whether it is time to apply the rules, and counts it as done.
func (s *Scheduler) pruneDue(now time.Time) bool {
	if now.Before(s.nextPrune) {
		return false
	}
	s.nextPrune = now.Add(pruneEvery)
	return true
}

// Prune removes the audio files that the rules of the podcasts say can go, and returns how many. Each is logged. The
// episode stays, with its metadata, and can be downloaded again if its host still has it.
func (s *Scheduler) Prune(ctx context.Context) (int, error) {
	if err := s.files.Check(); err != nil {
		return 0, err
	}
	now := s.now()
	list, err := s.db.RemovableAudio(ctx, now, keepMinAge)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, r := range list {
		if ctx.Err() != nil {
			break
		}
		// Re-check all guards right before deleting: slow disk I/O may overlap with user actions.
		ok, err := s.db.StillRemovable(ctx, r.EpisodeID, r.AudioPath, now, keepMinAge)
		if err != nil {
			return removed, err
		}
		if !ok {
			continue
		}
		err = s.files.RemoveAudio(r.BasePath, r.AudioPath, now)
		if err != nil && !errors.Is(err, downloads.ErrMetadata) {
			s.log.Error("audio not removed", "podcast_id", r.PodcastID, "episode_id", r.EpisodeID, "error", err)
			continue
		}
		// A file that is not there counts as removed, unless it is the disk that went away meanwhile.
		if err := s.files.Check(); err != nil {
			return removed, err
		}
		if errors.Is(err, downloads.ErrMetadata) {
			// The audio file itself is already gone; log the metadata warning and still update the database.
			s.log.Warn("audio removed but metadata not updated", "podcast_id", r.PodcastID, "episode_id", r.EpisodeID, "error", err)
		}
		// Detach from ctx cancellation so a shutdown right after os.Remove never leaves a phantom copy in SQLite.
		if _, err := s.db.AudioRemoved(context.WithoutCancel(ctx), r.EpisodeID, r.AudioPath); err != nil {
			return removed, err
		}
		removed++
		_ = s.db.LogActivity(context.WithoutCancel(ctx), store.Activity{
			At: now, Category: store.ActivitySystem, Level: store.LevelInfo,
			Event: "prune.removed", Summary: r.Title, PodcastID: r.PodcastID, EpisodeID: r.EpisodeID,
		})
		s.log.Info("audio removed: the podcast keeps only its most recent copies",
			"podcast_id", r.PodcastID, "episode_id", r.EpisodeID, "episode", r.Title, "file", r.AudioPath, "bytes", r.Size)
	}
	return removed, ctx.Err()
}
