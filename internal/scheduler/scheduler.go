// Package scheduler subscribes to feeds and keeps them up to date.
package scheduler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

const (
	workers      = 2                // feeds checked at the same time
	pollInterval = time.Minute      // between two looks for feeds to check
	pageTimeout  = 30 * time.Second // to look at the feeds that a page announces, all of them
	maxBackoff   = 24 * time.Hour   // between two checks of a feed that keeps failing
	alertRetry   = 15 * time.Minute // between two tries to send an announcement that was refused
)

// Scheduler checks the feeds of the podcasts.
type Scheduler struct {
	db       *store.Store
	files    *downloads.Folder
	log      *slog.Logger
	client   *feeds.Client
	pages    Directory // nil: none
	interval time.Duration
	now      func() time.Time // replaced by the tests

	alerts      Notifier      // told when a feed seems gone; nil: nobody
	alertAfter  time.Duration // how long a feed has to fail for that
	alertsAfter time.Time     // no announcement before this, after one that could not be sent

	autoDelete bool      // the rules that limit the copies of a podcast are applied, see Prune
	nextPrune  time.Time // not before this

	describing sync.Mutex // held while a podcast.json is written, see describe
}

// Notifier tells the owner something in a sentence.
type Notifier interface {
	Notify(ctx context.Context, text string) error
}

// Directory knows the feeds of the podcasts that it has a page about.
type Directory interface {
	// FeedOf returns the address of the feed of the podcast of a page. ok is false
	// when the page is not one of the directory.
	FeedOf(ctx context.Context, page string) (feed string, ok bool, err error)
}

// Result tells what a check changed.
type Result struct {
	Podcast     store.Podcast
	New         bool // the podcast was not known before
	NotModified bool
	Added       int
	Updated     int
	Queued      int // new episodes put in the download queue, see Refresh

	newIDs []int64 // the new episodes, newest first
}

// notFeed is the failure to read a document that is not a feed. When it is a web page, it may
// announce some.
type notFeed struct {
	error
	announced []string
}

// FeedError is a failure due to the feed or its host, not to this server.
type FeedError struct{ error }

// Unwrap gives access to the cause.
func (e FeedError) Unwrap() error { return e.error }

// New returns a Scheduler that checks each feed every interval.
// Outbound feed requests refuse loopback and private networks by default.
func New(db *store.Store, files *downloads.Folder, log *slog.Logger, userAgent string, interval time.Duration) *Scheduler {
	return &Scheduler{
		db: db, files: files, log: log, client: feeds.NewClient(userAgent).PublicOnly(), interval: interval, now: time.Now,
	}
}

// WithClient replaces the feed HTTP client (for tests using httptest.NewServer).
func (s *Scheduler) WithClient(c *feeds.Client) *Scheduler {
	s.client = c
	return s
}

// WithDirectory lets Add and Preview take the page of a podcast in a directory.
func (s *Scheduler) WithDirectory(d Directory) *Scheduler {
	s.pages = d
	return s
}

// withFeed calls use with the address of the feed that address leads to, which is what people have
// at hand: the feed itself, its page in the directory, or a page of the web that announces it. A
// page is only a way to find the feed: its own address is never saved.
func (s *Scheduler) withFeed(ctx context.Context, address string, use func(feedURL string) error) error {
	if s.pages != nil {
		feed, ok, err := s.pages.FeedOf(ctx, address)
		if err != nil {
			return FeedError{fmt.Errorf("look up the podcast: %w", err)}
		}
		if ok {
			return use(feed)
		}
	}
	err := use(address)
	page, ok := errors.AsType[notFeed](err)
	if !ok {
		return err
	}
	look, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()
	for _, feedURL := range page.announced {
		if _, err := s.db.PodcastByFeedURL(ctx, feedURL); err == nil {
			return use(feedURL)
		}
		// The feed of the articles of a site is one too, without any audio.
		if _, feed, err := s.fetch(look, feedURL, feeds.Validators{}); err == nil && len(feed.Episodes) > 0 {
			return use(feedURL)
		}
	}
	return err
}

// Add subscribes to the podcast at address, or checks it when it is already known
// and subscribed. The address is the one of its feed, or of a page that leads to it, see withFeed.
// Nothing is saved when the feed cannot be read. The episodes
// that a feed already holds when it is subscribed to are listed, never
// downloaded on their own: only the ones that come later are, see Refresh.
func (s *Scheduler) Add(ctx context.Context, address string) (res Result, err error) {
	err = s.withFeed(ctx, address, func(feedURL string) (err error) {
		res, err = s.add(ctx, feedURL)
		return err
	})
	return res, err
}

func (s *Scheduler) add(ctx context.Context, feedURL string) (Result, error) {
	known, err := s.db.PodcastByFeedURL(ctx, feedURL)
	if err == nil && !known.Subscribed {
		return s.Subscribe(ctx, known)
	}
	if err == nil {
		return s.Refresh(ctx, known)
	}
	if !errors.Is(err, store.ErrPodcastNotFound) {
		return Result{}, err
	}
	return s.addNew(ctx, feedURL, false)
}

// Preview saves a podcast that is not known yet to be looked at and listened to, from
// the charts: its episodes are listed but nothing is downloaded, and it stays out
// of the library, and is not checked again, until someone subscribes to it. A podcast that
// is known is returned as it is, without asking its host. The address is like the one of Add.
func (s *Scheduler) Preview(ctx context.Context, address string) (p store.Podcast, err error) {
	err = s.withFeed(ctx, address, func(feedURL string) (err error) {
		p, err = s.preview(ctx, feedURL)
		return err
	})
	return p, err
}

func (s *Scheduler) preview(ctx context.Context, feedURL string) (store.Podcast, error) {
	known, err := s.db.PodcastByFeedURL(ctx, feedURL)
	if err == nil {
		return known, nil
	}
	if !errors.Is(err, store.ErrPodcastNotFound) {
		return store.Podcast{}, err
	}
	res, err := s.addNew(ctx, feedURL, true)
	return res.Podcast, err
}

// addNew reads the feed of a podcast that is not known, and saves it: as a discovery or not.
func (s *Scheduler) addNew(ctx context.Context, feedURL string, discovery bool) (Result, error) {
	if err := s.files.Check(); err != nil {
		return Result{}, err
	}

	resp, feed, err := s.fetch(ctx, feedURL, feeds.Validators{})
	if err != nil {
		return Result{}, err
	}
	address := cmp.Or(resp.MovedTo, feedURL)
	_, err = s.db.PodcastByFeedURL(ctx, address)
	isNew := errors.Is(err, store.ErrPodcastNotFound)
	if err != nil && !isNew {
		return Result{}, err
	}
	for _, reason := range feed.Skipped {
		s.log.Warn("feed entry skipped", "podcast", feed.Podcast.Title, "entry", reason)
	}
	feed.Podcast.Discovery = discovery
	res, err := s.save(ctx, address, resp, feed)
	if err != nil {
		return Result{}, err
	}
	res.New = isNew
	if address != feedURL {
		err = s.db.RememberFeedURL(ctx, res.Podcast.ID, feedURL, s.now())
	}
	return res, err
}

// Refresh checks the feed of a podcast now and records the outcome. A failure
// never touches the episodes: it only postpones the next check. In automatic
// mode, or in that of their group, the new episodes it finds are put in the download queue,
// at most the podcast's MaxNewPerCheck newest ones; the others wait for a request.
func (s *Scheduler) Refresh(ctx context.Context, p store.Podcast) (Result, error) {
	if err := s.files.Check(); err != nil {
		return Result{}, err // not the fault of the feed
	}
	log := s.log.With("podcast_id", p.ID, "podcast", p.Title)

	res, err := s.check(ctx, p, log)
	switch {
	case err == nil:
		log.Debug("feed checked", "not_modified", res.NotModified, "added", res.Added, "updated", res.Updated)
		if p.FetchFailures > 0 {
			_ = s.db.LogActivity(ctx, store.Activity{
				At: s.now(), Category: store.ActivityFeed, Level: store.LevelInfo,
				Event: "feed.recovered", Summary: p.Title, PodcastID: p.ID,
			})
		}
		if res.Added > 0 {
			res.Queued = s.queueNew(ctx, res, log)
			log.Info("new episodes", "added", res.Added, "queued", res.Queued)
		}
		return res, nil
	case ctx.Err() != nil:
		return Result{}, ctx.Err() // the server is stopping: not a failure either
	}
	var feedErr FeedError
	if !errors.As(err, &feedErr) {
		// Local database or disk failure: do not blame the feed or trigger missing-feed alerts.
		return Result{}, err
	}
	next := s.now().Add(s.retryDelay(p))
	log.Warn("feed check failed", "failures", p.FetchFailures+1, "next_check", next, "error", err)
	if p.FetchFailures == 0 {
		_ = s.db.LogActivity(ctx, store.Activity{
			At: s.now(), Category: store.ActivityFeed, Level: store.LevelWarn,
			Event: "feed.failed", Summary: p.Title + ": " + err.Error(), PodcastID: p.ID,
		})
	}
	return Result{}, errors.Join(err, s.db.MarkFetchFailed(ctx, p.ID, err.Error(), next, s.now()))
}

// queueNew puts the new episodes of a check in the download queue when they are
// downloaded by themselves, and returns how many: those of a subscribed podcast whose
// mode, or the one of their group, is automatic. A failure is logged and not returned: the
// episodes are saved, and the owner can still ask for them.
func (s *Scheduler) queueNew(ctx context.Context, res Result, log *slog.Logger) int {
	auto, err := s.db.AutoEpisodes(ctx, res.newIDs)
	if err != nil {
		log.Error("new episodes not sorted", "error", err)
		return 0
	}
	ids := auto[:min(len(auto), res.Podcast.MaxNewPerCheck)]
	if err := s.db.QueueDownloads(ctx, ids...); err != nil {
		log.Error("new episodes not queued", "error", err)
		return 0
	}
	return len(ids)
}

// retryDelay doubles the interval of the podcast after each failure, up to maxBackoff.
func (s *Scheduler) retryDelay(p store.Podcast) time.Duration {
	every := cmp.Or(p.CheckEvery, s.interval)
	limit := max(maxBackoff, every)
	delay := every
	for range p.FetchFailures {
		if delay *= 2; delay >= limit {
			return limit
		}
	}
	return delay
}

// check fetches the feed of a known podcast and saves what changed.
func (s *Scheduler) check(ctx context.Context, p store.Podcast, log *slog.Logger) (Result, error) {
	resp, feed, err := s.fetch(ctx, p.FeedURL, feeds.Validators{ETag: p.ETag, LastModified: p.LastModified})
	if err != nil {
		return Result{}, err
	}
	if resp.MovedTo != "" {
		// An abandoned address may end up on an unrelated feed, which must not mix with ours.
		if !resp.NotModified && p.EpisodeCount > 0 {
			same, err := s.db.SharesEpisodes(ctx, p.ID, feed.Episodes)
			if err != nil {
				return Result{}, err
			}
			if !same {
				return Result{}, FeedError{errors.New("the feed now redirects to one without any known episode")}
			}
		}
		if err := s.move(ctx, &p, resp.MovedTo, log); err != nil {
			return Result{}, err
		}
	}
	if resp.NotModified {
		if err := s.db.MarkFetched(ctx, p.ID, p.ETag, p.LastModified, s.now()); err != nil {
			return Result{}, err
		}
		p, err = s.db.GetPodcast(ctx, p.ID)
		return Result{Podcast: p, NotModified: true}, err
	}
	for _, reason := range feed.Skipped {
		log.Debug("feed entry skipped", "entry", reason)
	}
	return s.save(ctx, p.FeedURL, resp, feed)
}

// move gives a podcast its new address, unless it is the one of another podcast.
func (s *Scheduler) move(ctx context.Context, p *store.Podcast, newURL string, log *slog.Logger) error {
	owner, err := s.db.PodcastByFeedURL(ctx, newURL)
	if err != nil && !errors.Is(err, store.ErrPodcastNotFound) {
		return err
	}
	if err == nil && owner.ID != p.ID {
		log.Warn("feed moved to the address of another podcast, address kept", "other_podcast_id", owner.ID)
		return nil
	}
	if err := s.db.MoveFeed(ctx, p.ID, newURL, s.now()); err != nil {
		return err
	}
	p.FeedURL = newURL
	log.Info("feed moved, new address adopted")
	return nil
}

// fetch downloads and reads a feed. The Feed is empty when it is not modified.
func (s *Scheduler) fetch(ctx context.Context, feedURL string, known feeds.Validators) (feeds.Response, feeds.Feed, error) {
	resp, err := s.client.FetchIfChanged(ctx, feedURL, known)
	if err != nil {
		return resp, feeds.Feed{}, FeedError{fmt.Errorf("fetch feed: %w", err)}
	}
	if resp.NotModified {
		return resp, feeds.Feed{}, nil
	}
	feed, err := feeds.Parse(resp.Body)
	if err != nil {
		return resp, feeds.Feed{}, FeedError{notFeed{fmt.Errorf("read feed: %w", err), feeds.Announced(resp.Body, resp.Address)}}
	}
	return resp, feed, nil
}

// save records a feed in the database and in the downloads folder.
func (s *Scheduler) save(ctx context.Context, feedURL string, resp feeds.Response, feed feeds.Feed) (Result, error) {
	now := s.now()
	feed.Podcast.FeedURL = feedURL
	saved, err := s.db.SavePodcast(ctx, feed.Podcast, feed.Episodes, now)
	if err != nil {
		return Result{}, err
	}
	slug, err := s.db.EnsureSlug(ctx, saved.PodcastID, downloads.Slug(feed.Podcast.Title))
	if err != nil {
		return Result{}, err
	}
	p, err := s.describe(ctx, saved.PodcastID)
	if err != nil {
		return Result{}, err
	}
	if _, err := s.files.SaveSnapshot(slug, resp.Body, now); err != nil {
		return Result{}, err
	}
	// Last, so that the feed is sent again in full if anything above failed.
	if err := s.db.MarkFetched(ctx, p.ID, resp.Validators.ETag, resp.Validators.LastModified, now); err != nil {
		return Result{}, err
	}
	return Result{Podcast: p, Added: saved.Added, Updated: saved.Updated, newIDs: saved.AddedIDs}, nil
}

// Run checks the feeds when they are due, until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	// Wait one prune interval after startup so feeds are checked (and failing feeds detected) first.
	if s.nextPrune.IsZero() {
		s.nextPrune = s.now().Add(pruneEvery)
	}
	lastError, described := "", false
	for ctx.Err() == nil {
		if !described {
			described = s.describeAll(ctx) == nil // RunOnce tells about a folder that is not there
		}
		_, err := s.RunOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil && err.Error() != lastError: // do not repeat it every minute
			lastError = err.Error()
			s.log.Error("feed checks paused", "error", err)
		case err == nil && lastError != "":
			lastError = ""
			s.log.Info("feed checks resumed")
		}
		if ctx.Err() == nil && s.pruneDue(s.now()) {
			if _, err := s.Prune(ctx); err != nil && ctx.Err() == nil {
				s.log.Error("copies not limited", "error", err)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollInterval):
		}
	}
}

// RunOnce checks the feeds that are due and returns their number. The error is
// for what prevents any check; the failure of a feed is recorded with its podcast.
func (s *Scheduler) RunOnce(ctx context.Context) (int, error) {
	if err := s.files.Check(); err != nil {
		return 0, err
	}
	now := s.now()
	due, err := s.db.DuePodcasts(ctx, now, s.interval)
	if err != nil {
		return 0, err
	}

	jobs := make(chan store.Podcast)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for p := range jobs {
				if ctx.Err() == nil {
					s.Refresh(ctx, p) // logs and records its own failures
				}
			}
		})
	}
	for _, p := range due {
		jobs <- p
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() == nil {
		s.announce(ctx, now)
	}
	return len(due), ctx.Err()
}

// WithAlerts makes the scheduler tell n once, in a sentence, about each subscribed podcast whose feed has failed
// for after without a good check since: the feed may be gone, and its copies may be all that is left.
func (s *Scheduler) WithAlerts(after time.Duration, n Notifier) *Scheduler {
	s.alerts, s.alertAfter = n, after
	return s
}

// announce tells about the feeds in trouble that nobody was told about. One that cannot be sent
// is tried again a little later; the logs hold what went wrong, never the address it was sent to.
func (s *Scheduler) announce(ctx context.Context, now time.Time) {
	if s.alerts == nil || now.Before(s.alertsAfter) {
		return
	}
	troubled, err := s.db.Unannounced(ctx, now.Add(-s.alertAfter))
	if err != nil {
		s.log.Error("feeds in trouble not listed", "error", err)
		return
	}
	for _, p := range troubled {
		if err := s.alerts.Notify(ctx, trouble(p, now)); err != nil {
			s.log.Warn("announcement not sent", "podcast_id", p.ID, "error", err)
			s.alertsAfter = now.Add(alertRetry)
			return
		}
		if err := s.db.MarkAlerted(ctx, p.ID, now); err != nil {
			s.log.Error("announcement not recorded", "podcast_id", p.ID, "error", err)
			return
		}
		s.log.Info("feed in trouble announced", "podcast_id", p.ID, "podcast", p.Title)
	}
}

// trouble is the sentence that announces a feed in trouble.
func trouble(p store.Podcast, now time.Time) string {
	what := "answers"
	if p.FeedGone() {
		what = "exists"
	}
	since := "1 day"
	if days := int(now.Sub(p.FailingSince) / (24 * time.Hour)); days > 1 {
		since = fmt.Sprintf("%d days", days)
	}
	return fmt.Sprintf("\"%s\": its feed no longer %s, for %s. The copies of the episodes stay on your server.", p.Title, what, since)
}

// Subscribe checks the feed of a podcast that is not subscribed, and subscribes
// to it if it can be read. The episodes it holds are only listed: see Add.
func (s *Scheduler) Subscribe(ctx context.Context, p store.Podcast) (Result, error) {
	if err := s.files.Check(); err != nil {
		return Result{}, err
	}
	res, err := s.check(ctx, p, s.log.With("podcast_id", p.ID, "podcast", p.Title))
	if err != nil {
		return Result{}, err
	}
	res.Podcast.Subscribed, res.Podcast.Discovery = true, false
	if err := s.db.Subscribe(ctx, p.ID); err != nil {
		return res, err
	}
	s.Describe(ctx, p.ID)
	return res, nil
}

// Describe writes in the downloads folder how a podcast is followed now, see library.Rebuild. The choice is
// already in the database: a disk that cannot be reached only delays its copy to the next start of the server.
func (s *Scheduler) Describe(ctx context.Context, podcastID int64) {
	err := s.files.Check()
	if err == nil {
		_, err = s.describe(ctx, podcastID)
	}
	if err != nil && ctx.Err() == nil {
		s.log.Warn("podcast.json not updated", "podcast_id", podcastID, "error", err)
	}
}

// describe writes podcast.json from the database. One at a time: an older state must not replace a newer one.
func (s *Scheduler) describe(ctx context.Context, podcastID int64) (store.Podcast, error) {
	s.describing.Lock()
	defer s.describing.Unlock()
	p, err := s.db.GetPodcast(ctx, podcastID)
	if err != nil || p.Slug == "" { // without a slug, nothing of this podcast is in the downloads folder
		return p, err
	}
	return p, s.files.WritePodcast(p.Slug, p)
}

// describeAll completes the podcast.json of the versions that did not say how a podcast is followed. The next
// check of a feed is not enough: one that did not change is not saved again.
func (s *Scheduler) describeAll(ctx context.Context) error {
	if err := s.files.Check(); err != nil {
		return err
	}
	podcasts, err := s.db.ListPodcasts(ctx)
	if err != nil {
		return err
	}
	for _, p := range podcasts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.Describe(ctx, p.ID)
	}
	return nil
}
