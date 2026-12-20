package scheduler

import (
	"context"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// A podcast may keep only its most recent copies (see store.Settings.KeepLast). This is the one place where an
// audio file is deleted, and it is careful: the server must allow it, the downloads disk must be the right one,
// a file downloaded in the last week stays, and what is queued, in a playlist or being listened to stays; see
// store.RemovableAudio for the rest.
const (
	keepMinAge = 7 * 24 * time.Hour // a copy this young is never removed
	pruneEvery = time.Hour
)

// WithAutoDelete allows the rules of the podcasts that limit their copies to be applied. It is off until the owner
// turns it on for the whole server; without it, the rules are only recorded.
func (s *Scheduler) WithAutoDelete(on bool) *Scheduler {
	s.autoDelete = on
	return s
}

// AutoDelete tells whether the rules are applied.
func (s *Scheduler) AutoDelete() bool { return s.autoDelete }

// pruneDue tells whether it is time to apply the rules, and counts it as done.
func (s *Scheduler) pruneDue(now time.Time) bool {
	if !s.autoDelete || now.Before(s.nextPrune) {
		return false
	}
	s.nextPrune = now.Add(pruneEvery)
	return true
}

// Prune removes the audio files that the rules of the podcasts say can go, and returns how many. Each is logged. The
// episode stays, with its metadata, and can be downloaded again if its host still has it.
func (s *Scheduler) Prune(ctx context.Context) (int, error) {
	if !s.autoDelete {
		return 0, nil
	}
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
		if err := s.files.RemoveAudio(r.BasePath, r.AudioPath, now); err != nil {
			s.log.Error("audio not removed", "podcast_id", r.PodcastID, "episode_id", r.EpisodeID, "error", err)
			continue
		}
		if _, err := s.db.AudioRemoved(ctx, r.EpisodeID, r.AudioPath); err != nil {
			return removed, err
		}
		removed++
		_ = s.db.LogActivity(ctx, store.Activity{
			At: now, Category: store.ActivitySystem, Level: store.LevelInfo,
			Event: "prune.removed", Summary: r.Title, PodcastID: r.PodcastID, EpisodeID: r.EpisodeID,
		})
		s.log.Info("audio removed: the podcast keeps only its most recent copies",
			"podcast_id", r.PodcastID, "episode_id", r.EpisodeID, "episode", r.Title, "file", r.AudioPath, "bytes", r.Size)
	}
	return removed, ctx.Err()
}
