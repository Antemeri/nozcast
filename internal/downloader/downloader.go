// Package downloader copies episodes into the downloads folder.
package downloader

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/extras"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

const (
	workers      = 2                // downloads at the same time
	batchSize    = 10               // downloads read from the queue at once
	pollInterval = 10 * time.Second // between two looks at an empty queue
)

// retryDelays are the waits after each failed attempt; the next failure is final.
var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour}

// errLowSpace pauses the downloads without counting as a failed attempt.
var errLowSpace = errors.New("not enough free space on the downloads disk")

// Options holds the settings of a Downloader.
type Options struct {
	UserAgent    string
	MinFreeBytes int64 // free space to leave on the disk of the downloads folder
}

// Downloader works through the download queue.
type Downloader struct {
	db     *store.Store
	files  *downloads.Folder
	log    *slog.Logger
	opts   Options
	audio  *http.Client
	images *feeds.Client // images need no more than a feed: a small body in memory

	mu     sync.Mutex
	active map[int64]bool // episodes being downloaded

	// Replaced by the tests.
	now         func() time.Time
	freeBytes   func() (int64, error)
	idleTimeout time.Duration
}

// New returns a Downloader. Outbound requests refuse private and local networks.
func New(db *store.Store, files *downloads.Folder, log *slog.Logger, opts Options) *Downloader {
	return &Downloader{
		db: db, files: files, log: log, opts: opts,
		// No global timeout: long files are fine as long as data comes in.
		audio:       &http.Client{Transport: feeds.PublicTransport(), CheckRedirect: checkAudioRedirect},
		images:      feeds.NewClient(opts.UserAgent).PublicOnly().WithLimit(8 << 20),
		active:      map[int64]bool{},
		now:         time.Now,
		freeBytes:   files.FreeBytes,
		idleTimeout: time.Minute,
	}
}

// WithLocalClients relaxes SSRF filtering on outbound HTTP clients (for tests using httptest.NewServer).
func (d *Downloader) WithLocalClients() *Downloader {
	d.audio = &http.Client{CheckRedirect: checkAudioRedirect}
	d.images = feeds.NewClient(d.opts.UserAgent).WithLimit(8 << 20)
	return d
}

func checkAudioRedirect(next *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if next.URL.Scheme != "http" && next.URL.Scheme != "https" {
		return errors.New("redirect to non-http(s) URL")
	}
	return nil
}

// Active tells whether an episode is being downloaded right now.
func (d *Downloader) Active(episodeID int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.active[episodeID]
}

func (d *Downloader) setActive(episodeID int64, active bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if active {
		d.active[episodeID] = true
	} else {
		delete(d.active, episodeID)
	}
}

// Run downloads until ctx is cancelled. An interrupted download is resumed at the next start.
func (d *Downloader) Run(ctx context.Context) {
	lastError := ""
	for ctx.Err() == nil {
		n, err := d.RunOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil && err.Error() != lastError: // do not repeat it at every poll
			lastError = err.Error()
			d.log.Error("downloads paused", "error", err)
		case err == nil && lastError != "":
			lastError = ""
			d.log.Info("downloads resumed")
		}
		if err == nil && n > 0 {
			continue // there may be more
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollInterval):
		}
	}
}

// RunOnce handles one batch of due downloads and returns its size. A download
// that fails is planned again; the error is for what prevents any download.
func (d *Downloader) RunOnce(ctx context.Context) (int, error) {
	if err := d.files.Check(); err != nil {
		return 0, err
	}
	due, err := d.db.DueDownloads(ctx, batchSize, d.now())
	if err != nil || len(due) == 0 {
		return 0, err
	}
	if err := d.checkSpace(0); err != nil {
		return 0, err
	}

	podcasts := map[int64]podcast{}
	for _, dl := range due {
		id := dl.Episode.PodcastID
		if _, known := podcasts[id]; !known {
			if podcasts[id], err = d.preparePodcast(ctx, id); err != nil {
				return 0, err
			}
		}
	}

	// Each worker is a goroutine taking downloads from the jobs channel until it is closed.
	jobs := make(chan store.Download)
	errs := make(chan error, len(due))
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for dl := range jobs {
				errs <- d.handle(ctx, dl, podcasts[dl.Episode.PodcastID])
			}
		})
	}
	for _, dl := range due {
		jobs <- dl
	}
	close(jobs)
	wg.Wait()
	close(errs)
	for e := range errs {
		if err == nil {
			err = e // workers usually stop for the same reason: one is enough
		}
	}
	return len(due), err
}

// podcast is what the downloads of a podcast have in common.
type podcast struct {
	slug     string
	imageURL string
	err      error // why its folder cannot be used: its downloads fail, those of the other podcasts go on
}

// preparePodcast creates the folder of a podcast, with its metadata and cover.
func (d *Downloader) preparePodcast(ctx context.Context, id int64) (podcast, error) {
	p, err := d.db.GetPodcast(ctx, id)
	if err != nil {
		return podcast{}, err
	}
	slug, err := d.db.EnsureSlug(ctx, id, downloads.Slug(p.Title))
	if err != nil {
		return podcast{}, err
	}
	if err := d.files.WritePodcast(slug, p); err != nil {
		if down := d.files.CheckWritable(); down != nil {
			return podcast{}, down
		}
		return podcast{slug: slug, err: err}, nil
	}
	if _, err := d.saveImage(ctx, filepath.Join(slug, "cover"), p.ImageURL); err != nil {
		d.log.Warn("podcast cover not saved", "podcast", slug, "error", err)
	}
	return podcast{slug: slug, imageURL: p.ImageURL}, nil
}

// handle downloads one episode and records the outcome. It only returns the
// errors that concern the whole queue.
func (d *Downloader) handle(ctx context.Context, dl store.Download, p podcast) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d.setActive(dl.Episode.ID, true)
	defer d.setActive(dl.Episode.ID, false)
	began := time.Now()
	err := d.download(ctx, &dl, p)
	log := d.log.With("podcast", p.slug, "episode_id", dl.Episode.ID, "title", dl.Episode.Title)

	switch {
	case err == nil:
		dl.Status, dl.NextAttemptAt, dl.CompletedAt = store.DownloadDone, time.Time{}, d.now()
		log.Info("episode downloaded", "bytes", dl.Size, "seconds", int(time.Since(began).Seconds()))
	case ctx.Err() != nil:
		return ctx.Err() // the server is stopping: not a failure
	case errors.Is(err, errLowSpace), errors.Is(err, syscall.ENOSPC):
		return err
	default:
		dl.Attempts++
		dl.LastError = err.Error()
		if dl.Attempts > len(retryDelays) {
			dl.Status, dl.NextAttemptAt = store.DownloadFailed, time.Time{}
			if dl.BasePath != "" {
				_ = d.discardPart(dl.BasePath)
			}
			log.Error("download given up", "attempts", dl.Attempts, "error", err)
		} else {
			dl.NextAttemptAt = d.now().Add(retryDelays[dl.Attempts-1])
			log.Warn("download failed", "attempts", dl.Attempts, "next_attempt", dl.NextAttemptAt, "error", err)
		}
	}
	if err := d.db.SaveDownload(ctx, dl); err != nil {
		return err
	}
	switch dl.Status {
	case store.DownloadDone:
		_ = d.db.LogActivity(ctx, store.Activity{
			At: d.now(), Category: store.ActivityDownload, Level: store.LevelInfo,
			Event: "download.done", Summary: dl.Episode.Title, PodcastID: dl.Episode.PodcastID, EpisodeID: dl.Episode.ID,
		})
		if dl.Episode.ChaptersURL == "" && dl.AudioPath != "" {
			d.extractEmbeddedChapters(ctx, dl)
		}
	case store.DownloadFailed:
		_ = d.db.LogActivity(ctx, store.Activity{
			At: d.now(), Category: store.ActivityDownload, Level: store.LevelError,
			Event: "download.failed", Summary: dl.Episode.Title + ": " + dl.LastError, PodcastID: dl.Episode.PodcastID, EpisodeID: dl.Episode.ID,
		})
	}
	return nil
}

// extractEmbeddedChapters caches chapters found inside a freshly downloaded audio file.
// Any error is ignored so it never turns a completed download into a failure.
func (d *Downloader) extractEmbeddedChapters(ctx context.Context, dl store.Download) {
	chapters, err := extras.ReadEmbeddedChapters(d.files.Path(dl.AudioPath))
	if err != nil {
		return
	}
	body, err := extras.MarshalChapters(chapters)
	if err != nil {
		return
	}
	key := "embedded:" + dl.SHA256
	if dl.SHA256 == "" {
		key = "embedded:" + dl.AudioPath
	}
	_ = d.db.SaveChapters(ctx, dl.Episode.ID, store.Fetched{URL: key, Body: string(body), At: d.now()})
}

// download brings the files of an episode into the downloads folder and fills dl. Files
// that are already there are kept as they are.
func (d *Downloader) download(ctx context.Context, dl *store.Download, p podcast) error {
	if p.err != nil {
		return p.err
	}
	e := dl.Episode
	if dl.BasePath == "" {
		base, err := d.files.Reserve(p.slug, e)
		if err != nil {
			return err
		}
		dl.BasePath = base
	}

	audio, err := d.files.FindAudio(dl.BasePath)
	if err != nil {
		return err
	}
	if audio == "" {
		if audio, err = d.fetchAudio(ctx, e, dl.BasePath); err != nil {
			return err
		}
	}
	size, sum, err := d.files.Hash(audio)
	if err != nil {
		return err
	}

	// A missing image is reported but does not make the audio a failure.
	dl.LastError = ""
	image := ""
	if e.ImageURL != p.imageURL { // many feeds repeat the cover on every episode
		if image, err = d.saveImage(ctx, dl.BasePath, e.ImageURL); err != nil {
			dl.LastError = fmt.Sprintf("image: %v", err)
		}
	}
	if image != "" {
		image = filepath.Base(image)
	}

	dl.AudioPath, dl.Size, dl.SHA256 = audio, size, sum
	return d.files.WriteEpisode(dl.BasePath, e, &downloads.AudioFile{
		File: filepath.Base(audio), Size: size, SHA256: sum, DownloadedAt: d.now().UTC().Truncate(time.Second),
	}, image)
}

// saveImage stores the image at imageURL as base plus its extension, unless
// there is one already. Without URL it does nothing.
func (d *Downloader) saveImage(ctx context.Context, base, imageURL string) (file string, err error) {
	if file, err = d.files.FindImage(base); err != nil || file != "" || imageURL == "" {
		return file, err
	}
	image, err := d.images.Fetch(ctx, imageURL)
	if err != nil {
		return "", err
	}
	return d.files.WriteImage(base, image)
}

// checkSpace makes sure that size more bytes leave enough free space.
func (d *Downloader) checkSpace(size int64) error {
	free, err := d.freeBytes()
	if err != nil {
		return err
	}
	if free-size < d.opts.MinFreeBytes {
		return fmt.Errorf("%w: %d MB free, %d MB to keep", errLowSpace, free/1e6, d.opts.MinFreeBytes/1e6)
	}
	return nil
}
