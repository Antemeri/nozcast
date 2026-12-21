package absimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

// Options tunes Copy.
type Options struct {
	MinFreeBytes int64                 // free space to leave on the disk of the downloads folder
	Progress     func(done, total int) // called after each episode, may be nil
}

// Result tells what Copy did.
type Result struct {
	PodcastID int64
	Copied    int
	Known     int     // already in the downloads folder
	Problems  []error // episodes left out
}

// Copy copies the files of a podcast into the downloads folder and checks each copy. An
// unknown podcast is added unsubscribed: its feed is only followed once subscribed to.
// Copying again goes on from where it stopped. The server must not be
// downloading the same podcast meanwhile.
func Copy(ctx context.Context, db *store.Store, files *downloads.Folder, p Podcast, opts Options, now time.Time) (res Result, err error) {
	if p.Podcast.FeedURL == "" {
		return res, errors.New("no feed address in Audiobookshelf")
	}
	if _, err := db.AddUnsubscribed(ctx, p.Podcast, now); err != nil {
		return res, err
	}
	saved, err := db.PodcastByFeedURL(ctx, p.Podcast.FeedURL)
	if err != nil {
		return res, err
	}
	res.PodcastID = saved.ID
	slug, err := db.EnsureSlug(ctx, saved.ID, downloads.Slug(saved.Title))
	if err != nil {
		return res, err
	}
	if err := files.WritePodcast(slug, saved); err != nil {
		return res, err
	}
	if err := copyCover(files, slug, p.Cover); err != nil {
		res.Problems = append(res.Problems, fmt.Errorf("cover: %w", err))
	}

	var found []Episode
	var wanted []store.Episode
	for _, e := range p.Episodes {
		if e.Size == 0 {
			res.Problems = append(res.Problems, fmt.Errorf("%s: no audio file", e.Episode.Title))
			continue
		}
		if ext := strings.ToLower(filepath.Ext(e.File)); !slices.Contains(downloads.AudioExtensions, ext) {
			res.Problems = append(res.Problems, fmt.Errorf("%s: unknown audio format %q", e.Episode.Title, ext))
			continue
		}
		found, wanted = append(found, e), append(wanted, e.Episode)
	}
	episodes, err := db.AddEpisodes(ctx, saved.ID, wanted, now)
	if err != nil {
		return res, err
	}
	views, _, err := db.ListEpisodeViews(ctx, store.EpisodeFilter{PodcastID: saved.ID})
	if err != nil {
		return res, err
	}
	downloads := map[int64]store.Download{}
	for _, v := range views {
		downloads[v.Episode.ID] = v.Download
	}

	for i, e := range episodes {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		d := downloads[e.ID]
		d.Episode = e
		switch {
		case d.Status == store.DownloadDone && d.AudioPath != "":
			res.Known++
		default:
			free, err := files.FreeBytes()
			if err != nil {
				return res, err
			}
			if free-found[i].Size < opts.MinFreeBytes {
				return res, fmt.Errorf("not enough free space: %d MB left, %d MB to keep", free/1e6, opts.MinFreeBytes/1e6)
			}
			if err := copyEpisode(ctx, db, files, slug, d, found[i].File, now); err != nil {
				return res, fmt.Errorf("%s: %w", e.Title, err)
			}
			res.Copied++
		}
		if opts.Progress != nil {
			opts.Progress(i+1, len(episodes))
		}
	}
	return res, nil
}

// copyEpisode copies and records the audio of one episode.
func copyEpisode(ctx context.Context, db *store.Store, files *downloads.Folder, slug string, d store.Download, source string, now time.Time) (err error) {
	if d.BasePath == "" {
		if d.BasePath, err = files.Reserve(slug, d.Episode); err != nil {
			return err
		}
	}
	// A copy interrupted before it was recorded is taken as it is.
	if d.AudioPath, err = files.FindAudio(d.BasePath); err != nil {
		return err
	}
	if d.AudioPath == "" {
		d.AudioPath = d.BasePath + strings.ToLower(filepath.Ext(source))
		if err := copyAudio(files, source, d.BasePath, d.AudioPath); err != nil {
			return err
		}
	}
	if d.Size, d.SHA256, err = files.Hash(d.AudioPath); err != nil {
		return err
	}
	audio := downloads.AudioFile{File: filepath.Base(d.AudioPath), Size: d.Size, SHA256: d.SHA256, DownloadedAt: now.UTC().Truncate(time.Second)}
	if err := files.WriteEpisode(d.BasePath, d.Episode, &audio, ""); err != nil {
		return err
	}
	d.Status, d.CompletedAt, d.NextAttemptAt, d.LastError = store.DownloadDone, now, time.Time{}, ""
	return db.SaveDownload(ctx, d)
}

// copyAudio gives the copy its final name once it is proven equal to the source.
func copyAudio(files *downloads.Folder, source, base, final string) (retErr error) {
	in, err := os.Open(source) // read only
	if err != nil {
		return err
	}
	defer in.Close()

	// A download of the same episode, stopped halfway, must not be resumed on this copy.
	if err := os.Remove(files.Path(base + downloads.ValidatorSuffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	part := base + downloads.PartSuffix
	out, err := os.Create(files.Path(part))
	if err != nil {
		return err
	}
	defer func() {
		if retErr != nil {
			_ = os.Remove(files.Path(part))
		}
	}()
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err := errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	if _, sum, err := files.Hash(part); err != nil {
		return err
	} else if sum != hex.EncodeToString(h.Sum(nil)) {
		return errors.New("the copy differs from the original")
	}
	return files.Commit(part, final)
}

// copyCover keeps the cover known by Audiobookshelf unless there is one already.
func copyCover(files *downloads.Folder, slug, source string) error {
	base := filepath.Join(slug, "cover")
	existing, err := files.FindImage(base)
	if err != nil || existing != "" || source == "" {
		return err
	}
	image, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	_, err = files.WriteImage(base, image)
	return err
}
