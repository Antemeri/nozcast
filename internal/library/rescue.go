package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

// Rebuilt tells what Rebuild found in the downloads folder.
type Rebuilt struct {
	Podcasts   int
	Episodes   int
	Downloaded int
	Problems   []error
}

// Rebuild fills an empty database from the files of the downloads folder. What is only
// in the database cannot come back: account, positions, tokens and podcasts
// without any file.
func Rebuild(ctx context.Context, db *store.Store, files *downloads.Folder, now time.Time) (res Rebuilt, err error) {
	if err := files.Check(); err != nil {
		return res, err
	}
	known, err := db.ListPodcasts(ctx)
	if err != nil {
		return res, err
	}
	if len(known) > 0 {
		return res, errors.New("the database already has podcasts: only an empty one can be rebuilt")
	}
	podcasts, problems, err := files.Read()
	if err != nil {
		return res, err
	}
	res.Problems = problems

	for _, p := range podcasts {
		// The files first, then the feed: it may have changed the GUID of an episode since its download, or
		// given it to another one, and saving a feed over known episodes is what tells them apart.
		onDisk := make([]store.Episode, len(p.Episodes))
		for i, e := range p.Episodes {
			onDisk[i] = e.Episode
		}
		saved, err := db.SavePodcast(ctx, p.Podcast, onDisk, now)
		if err != nil {
			return res, fmt.Errorf("%s: %w", p.Slug, err)
		}
		list, err := db.ListEpisodes(ctx, saved.PodcastID)
		if err != nil {
			return res, err
		}
		ids := map[string]int64{} // by the identity written on the disk
		for _, e := range list {
			ids[e.Identity] = e.ID
		}
		if p.Feed != nil {
			feed, err := feeds.Parse(p.Feed)
			if err != nil {
				res.Problems = append(res.Problems, fmt.Errorf("%s: last feed snapshot: %w", p.Slug, err))
			}
			if _, err := db.SavePodcast(ctx, p.Podcast, feed.Episodes, now); err != nil {
				return res, fmt.Errorf("%s: %w", p.Slug, err)
			}
		}
		slug, err := db.EnsureSlug(ctx, saved.PodcastID, p.Slug)
		if err != nil {
			return res, err
		}
		if slug != p.Slug {
			res.Problems = append(res.Problems, fmt.Errorf("%s: same feed as %s, left out", p.Slug, slug))
			continue
		}
		res.Podcasts++
		if err := restoreFollow(ctx, db, saved.PodcastID, p.Podcast); err != nil {
			return res, fmt.Errorf("%s: %w", p.Slug, err)
		}

		if list, err = db.ListEpisodes(ctx, saved.PodcastID); err != nil {
			return res, err
		}
		res.Episodes += len(list)
		for _, e := range p.Episodes {
			if e.AudioPath == "" && e.AudioRemovedAt != nil {
				// Intentionally removed by keep_last: keep the episode in the database without re-downloading it.
				continue
			}
			d := store.Download{Episode: store.Episode{ID: ids[e.Episode.Identity]}, Status: store.DownloadPending, BasePath: e.BasePath}
			if d.Episode.ID == 0 {
				res.Problems = append(res.Problems, fmt.Errorf("%s: episode not found in the database", e.BasePath))
				continue
			}
			if e.AudioPath != "" {
				d.Status, d.AudioPath, d.Size, d.SHA256, d.CompletedAt = store.DownloadDone, e.AudioPath, e.Size, e.SHA256, e.DownloadedAt
				res.Downloaded++
			}
			if err := db.SaveDownload(ctx, d); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// restoreFollow gives a podcast back the way it was followed. When its folder does not say, it stays
// unsubscribed: subscribing again is one click, a whole podcast downloaded by mistake is not.
func restoreFollow(ctx context.Context, db *store.Store, id int64, was store.Podcast) error {
	if !was.Subscribed && !was.Discovery {
		if err := db.Unsubscribe(ctx, id); err != nil {
			return err
		}
	}
	if !was.DownloadMode.Valid() {
		return nil
	}
	p, err := db.GetPodcast(ctx, id)
	if err != nil {
		return err
	}
	return db.UpdateSettings(ctx, id, store.Settings{
		Mode: was.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, CheckEvery: p.CheckEvery, KeepLast: p.KeepLast, DeletePlayedOnly: p.DeletePlayedOnly,
	})
}

// Problem is a downloaded file that is not as it should be.
type Problem struct {
	EpisodeID int64
	Path      string
	Reason    string
}

// CheckDownloads reads every downloaded audio file again and compares it with what
// was downloaded. It changes nothing. progress, if any, is called after each file.
func CheckDownloads(ctx context.Context, db *store.Store, files *downloads.Folder, progress func(done, total int)) (checked int, problems []Problem, err error) {
	if err := files.Check(); err != nil {
		return 0, nil, err
	}
	episodes, total, err := db.ListEpisodeViews(ctx, store.EpisodeFilter{State: store.StateDownloaded})
	if err != nil {
		return 0, nil, err
	}
	for _, e := range episodes {
		if ctx.Err() != nil {
			return checked, problems, ctx.Err()
		}
		reason := ""
		size, sum, err := files.Hash(e.AudioPath)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			reason = "file missing"
		case err != nil:
			reason = "file unreadable: " + err.Error()
		case size != e.Size:
			reason = fmt.Sprintf("file damaged or modified: %d bytes instead of %d", size, e.Size)
		case sum != e.SHA256:
			reason = "file damaged or modified: its content changed"
		}
		if reason != "" {
			problems = append(problems, Problem{e.Episode.ID, e.AudioPath, reason})
		}
		checked++
		if progress != nil {
			progress(checked, total)
		}
	}
	return checked, problems, nil
}
