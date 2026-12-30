// Package library is what the API and the web interface share: podcasts and
// episodes with their state, the progress of the listener and the files.
package library

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/localrss"
	"github.com/Antemeri/nozcast/internal/relay"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
	"github.com/Antemeri/nozcast/internal/updates"
)

// StateDownloading is the state of an episode being downloaded right now.
const StateDownloading store.EpisodeState = "downloading"

var (
	// ErrNoFile is returned when an episode or a podcast has no such file.
	ErrNoFile = errors.New("no such file in the downloads folder")
	// ErrInvalidProgress is returned for an impossible position.
	ErrInvalidProgress = errors.New("invalid position or duration")
	// ErrNotSubscribed is returned when a download is asked for a podcast that is not subscribed.
	ErrNotSubscribed = errors.New("the podcast is not subscribed")
	// ErrStreamOnly is returned when a download is asked for episodes of a podcast, or of a group, that are only streamed.
	ErrStreamOnly = errors.New("the podcast or its group is only streamed")
)

// Options holds the settings of a Library.
type Options struct {
	PublicURL string // address of the server for the apps
	DataDir   string // folder holding nozcast.db and backups/, for system health
	ThumbDir  string // where the reduced images are kept, outside the downloads folder
	// WaveformDir is where the shapes of the sound are kept, outside the downloads folder too.
	WaveformDir string
	// FeedAlertAfter is how long a feed has to fail to be reported as in trouble; 3 days if zero.
	FeedAlertAfter time.Duration
	MinFreeBytes   int64     // configured free-space threshold, for system health
	StartedAt      time.Time // when the server started, for uptime
	UserAgent      string    // how the server introduces itself to the hosts of podcasts, "Nozcast" if empty
	// Downloading tells whether an episode is being downloaded; nil when unknown.
	Downloading func(episodeID int64) bool
	// Updates knows the version of Nozcast to update to and counts the servers; nil when that is off.
	Updates *updates.Checker
}

// Library gives access to the podcasts. The rest of the fields are for what
// needs no more than a call to the store or to the scheduler.
type Library struct {
	Options
	DB        *store.Store
	Files     *downloads.Folder
	Scheduler *scheduler.Scheduler

	stream     *relay.Relay     // plays the episodes that were not downloaded
	remote     *remoteImages    // the pictures that the downloads folder does not hold
	extras     *remoteExtras    // the chapters and the transcripts that the feeds announce
	resizing   chan struct{}    // limits the images reduced at the same time
	now        func() time.Time // replaced by the tests
	checkMu    sync.Mutex
	checkState CheckState
	closing    context.Context // over once Close is called
	close      context.CancelFunc
	checks     sync.WaitGroup // the integrity check in progress

	waveforms *downloads.Folder // the shapes of the sound worked out so far
	drawing   chan struct{}     // taken while an episode is read for its shape: one at a time
}

// New returns a Library.
func New(db *store.Store, files *downloads.Folder, sched *scheduler.Scheduler, opts Options) *Library {
	if opts.UserAgent == "" {
		opts.UserAgent = "Nozcast"
	}
	closing, stop := context.WithCancel(context.Background())
	return &Library{
		closing: closing, close: stop,
		Options: opts, DB: db, Files: files, Scheduler: sched, now: time.Now, resizing: make(chan struct{}, 2),
		waveforms: downloads.New(opts.WaveformDir), drawing: make(chan struct{}, 1),
		stream: relay.New(opts.UserAgent),
		remote: newRemoteImages(filepath.Join(opts.ThumbDir, "originals"), opts.UserAgent),
		extras: newRemoteExtras(opts.UserAgent),
	}
}

// Close stops the work this Library does in the background, remote image fetches and integrity check, and waits for its end.
func (l *Library) Close() {
	l.checkMu.Lock() // so that no check starts after this
	l.close()
	l.checkMu.Unlock()
	l.checks.Wait()
	if l.remote != nil {
		l.remote.Close()
	}
}

// WithLocalClients relaxes SSRF filtering on outbound HTTP clients (for tests using httptest.NewServer).
func (l *Library) WithLocalClients() *Library {
	l.stream = l.stream.WithTransport(http.DefaultTransport)
	l.remote.client = feeds.NewClient(l.UserAgent).WithLimit(maxRemoteImage)
	l.extras.client = feeds.NewClient(l.UserAgent).WithLimit(maxExtraBytes)
	return l
}

// Podcast is a podcast with its counts and per-user preferences.
type Podcast struct {
	store.Podcast
	Stats     store.Stats
	Favorite  bool
	SkipIntro int
	SkipOutro int
	FolderIDs []int64
}

// Podcasts returns all podcasts by title, the unsubscribed ones last.
func (l *Library) Podcasts(ctx context.Context) ([]Podcast, error) {
	list, err := l.DB.ListLibraryPodcasts(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := l.DB.PodcastStats(ctx)
	if err != nil {
		return nil, err
	}
	favs, err := l.DB.FavoritePodcastIDs(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := l.DB.UserPodcastPrefs(ctx)
	if err != nil {
		return nil, err
	}
	folders, err := l.DB.UserPodcastFolderIDs(ctx)
	if err != nil {
		return nil, err
	}
	podcasts := make([]Podcast, len(list))
	for i, p := range list {
		pr := prefs[p.ID]
		fids := folders[p.ID]
		if fids == nil {
			fids = []int64{}
		}
		podcasts[i] = Podcast{Podcast: p, Stats: stats[p.ID], Favorite: favs[p.ID], SkipIntro: pr.SkipIntro, SkipOutro: pr.SkipOutro, FolderIDs: fids}
	}
	return podcasts, nil
}

// Podcast returns one podcast.
func (l *Library) Podcast(ctx context.Context, id int64) (Podcast, error) {
	p, err := l.DB.GetPodcast(ctx, id)
	if err != nil {
		return Podcast{}, err
	}
	stats, err := l.DB.PodcastStats(ctx)
	if err != nil {
		return Podcast{}, err
	}
	favs, err := l.DB.FavoritePodcastIDs(ctx)
	if err != nil {
		return Podcast{}, err
	}
	prefs, err := l.DB.UserPodcastPrefs(ctx)
	if err != nil {
		return Podcast{}, err
	}
	folders, err := l.DB.UserPodcastFolderIDs(ctx)
	pr := prefs[id]
	fids := folders[id]
	if fids == nil {
		fids = []int64{}
	}
	return Podcast{Podcast: p, Stats: stats[id], Favorite: favs[id], SkipIntro: pr.SkipIntro, SkipOutro: pr.SkipOutro, FolderIDs: fids}, err
}

// Episodes returns the episodes chosen by f and their total number.
func (l *Library) Episodes(ctx context.Context, f store.EpisodeFilter) ([]store.EpisodeView, int, error) {
	episodes, total, err := l.DB.ListEpisodeViews(ctx, f)
	for i := range episodes {
		l.markDownloading(&episodes[i])
	}
	return episodes, total, err
}

// Episode returns one episode.
func (l *Library) Episode(ctx context.Context, id int64) (store.EpisodeView, error) {
	e, err := l.DB.EpisodeView(ctx, id)
	l.markDownloading(&e)
	return e, err
}

func (l *Library) markDownloading(e *store.EpisodeView) {
	if e.State == store.StatePending && l.Downloading != nil && l.Downloading(e.Episode.ID) {
		e.State = StateDownloading
	}
}

// SaveProgress records where the listener is, now unless p says when. A played
// episode leaves the play queue. It returns the progress kept, which is another
// one when a more recent one was already known.
func (l *Library) SaveProgress(ctx context.Context, p store.Listening) (store.Listening, error) {
	for _, seconds := range []float64{p.Position, p.Duration} {
		if math.IsNaN(seconds) || seconds < 0 || seconds > 1e7 {
			return store.Listening{}, ErrInvalidProgress
		}
	}
	if now := l.now(); p.UpdatedAt.IsZero() || p.UpdatedAt.After(now) {
		p.UpdatedAt = now
	}
	if !p.Played && p.Position > 0 && p.Duration > 0 {
		if pct, err := l.DB.UserAutoComplete(ctx, store.UserID(ctx)); err == nil && store.ShouldAutoComplete(p.Position, p.Duration, pct) {
			p.Played = true
		}
	}
	kept, err := l.DB.SaveListening(ctx, p)
	if err == nil && kept.Played {
		err = l.DB.Dequeue(ctx, p.EpisodeID)
	}
	return kept, err
}

// ImportUnsubscribed adds the podcasts of an OPML file without using the
// network: none is subscribed to, which is done one by one with Subscribe.
func (l *Library) ImportUnsubscribed(ctx context.Context, opml []byte) (added, known int, err error) {
	subs, err := feeds.ParseOPML(opml)
	if err != nil {
		return 0, 0, err
	}
	for _, sub := range subs {
		isNew, err := l.DB.AddUnsubscribed(ctx, store.Podcast{FeedURL: sub.FeedURL, Title: sub.Title, Link: sub.Link, Description: sub.Description}, l.now())
		if err != nil {
			return added, known, err
		}
		if isNew {
			added++
		} else {
			known++
		}
	}
	return added, known, nil
}

// ExportOPML writes the library podcasts as an OPML 2.0 file. When local is true,
// each podcast points to its local Nozcast RSS feed instead of its original feed URL.
func (l *Library) ExportOPML(ctx context.Context, local bool) ([]byte, error) {
	podcasts, err := l.DB.ListLibraryPodcasts(ctx)
	if err != nil {
		return nil, err
	}
	subs := make([]feeds.Subscription, 0, len(podcasts))
	for _, p := range podcasts {
		feedURL := p.FeedURL
		if local {
			token, err := l.DB.FeedToken(ctx, p.ID, false)
			if err != nil {
				return nil, err
			}
			feedURL = l.PublicURL + localrss.FeedPath(token)
		}
		if feedURL == "" {
			continue
		}
		subs = append(subs, feeds.Subscription{
			Title:       p.Title,
			FeedURL:     feedURL,
			Link:        p.Link,
			Description: p.Description,
		})
	}
	title := "Nozcast"
	if local {
		title = "Nozcast (local feeds)"
	}
	return feeds.WriteOPML(title, subs, l.now())
}

// RequestDownload asks for the download of an episode, or for another try when it failed.
// The podcast has to be subscribed, and neither its group nor it may be only streamed.
func (l *Library) RequestDownload(ctx context.Context, episodeID int64) error {
	e, err := l.DB.EpisodeView(ctx, episodeID)
	if err != nil {
		return err
	}
	p, err := l.DB.GetPodcast(ctx, e.Episode.PodcastID)
	switch {
	case err != nil:
		return err
	case !p.Subscribed:
		return ErrNotSubscribed
	case !e.CanDownload:
		return ErrStreamOnly
	}
	return l.DB.RetryDownload(ctx, episodeID)
}

// DownloadAll asks for the download of every episode of a podcast that nobody
// asked for yet, and returns how many. The failed ones wait for RequestDownload. The
// episodes of a group that is only streamed are left out. A group ID, or store.NoGroup for the
// episodes in none, restricts it to those; 0 means the whole podcast.
func (l *Library) DownloadAll(ctx context.Context, podcastID, groupID int64) (int, error) {
	p, err := l.DB.GetPodcast(ctx, podcastID)
	switch {
	case err != nil:
		return 0, err
	case !p.Subscribed:
		return 0, ErrNotSubscribed
	}
	missing, _, err := l.DB.ListEpisodeViews(ctx, store.EpisodeFilter{PodcastID: podcastID, Group: groupID, State: store.StateMissing})
	if err != nil {
		return 0, err
	}
	var ids []int64
	for _, e := range missing {
		if e.CanDownload {
			ids = append(ids, e.Episode.ID)
		}
	}
	if len(missing) > 0 && len(ids) == 0 {
		return 0, ErrStreamOnly
	}
	return len(ids), l.DB.QueueDownloads(ctx, ids...)
}

// LocalFeed returns the secret address of the local feed of a podcast, a new one if renew.
func (l *Library) LocalFeed(ctx context.Context, podcastID int64, renew bool) (string, error) {
	token, err := l.DB.FeedToken(ctx, podcastID, renew)
	return l.PublicURL + localrss.FeedPath(token), err
}

// Overview sums up the state of the downloads folder.
type Overview struct {
	store.Stats
	Podcasts       int
	Unsubscribed   int
	FeedErrors     int // podcasts whose last check failed
	FreeBytes      int64
	DownloadsError string // why the downloads folder cannot be used
}

// Overview returns the state of the downloads folder.
func (l *Library) Overview(ctx context.Context) (o Overview, err error) {
	podcasts, err := l.Podcasts(ctx)
	if err != nil {
		return o, err
	}
	for _, p := range podcasts {
		switch {
		case !p.Subscribed:
			o.Unsubscribed++
		case p.LastError != "":
			o.FeedErrors++
		}
		o.Podcasts++
		o.Episodes += p.Stats.Episodes
		o.Downloaded += p.Stats.Downloaded
		o.Pending += p.Stats.Pending
		o.Failed += p.Stats.Failed
		o.Missing += p.Stats.Missing
		o.Bytes += p.Stats.Bytes
		o.ToHear += p.Stats.ToHear
	}
	if err := l.Files.Check(); err != nil {
		o.DownloadsError = err.Error()
	}
	if free, err := l.Files.FreeBytes(); err == nil {
		o.FreeBytes = free
	}
	return o, nil
}

// AudioType returns the MIME type of an audio file.
func AudioType(path string) string { return downloads.ContentType(path) }

// ServeAudio sends the audio of an episode: the downloaded file, or else what its
// host gives, passed on as it arrives. It returns relay.ErrUnavailable, before
// writing anything, when the host does not give it.
func (l *Library) ServeAudio(w http.ResponseWriter, r *http.Request, episodeID int64) error {
	e, err := l.DB.EpisodeView(r.Context(), episodeID)
	if err != nil {
		return err
	}
	switch {
	case e.AudioPath != "":
		return l.Files.Serve(w, r, e.AudioPath, e.SHA256)
	case e.Playable():
		return l.stream.Serve(w, r, e.Episode.EnclosureURL)
	}
	return ErrNoFile
}

// ServeCover sends the cover of a podcast, reduced if small.
func (l *Library) ServeCover(w http.ResponseWriter, r *http.Request, podcastID int64, small bool) error {
	p, err := l.DB.GetPodcast(r.Context(), podcastID)
	if err != nil {
		return err
	}
	return l.serveCover(w, r, p, small)
}

// serveCover sends the cover found in the podcast folder, or else the one its feed names.
func (l *Library) serveCover(w http.ResponseWriter, r *http.Request, p store.Podcast, small bool) error {
	if p.Slug != "" {
		path, err := l.Files.FindImage(filepath.Join(p.Slug, "cover"))
		if err != nil {
			return err
		}
		if path != "" {
			return l.serveImage(w, r, l.Files, path, small)
		}
	}
	return l.serveRemote(w, r, p.ImageURL, small)
}

// serveRemote sends a picture that the downloads folder does not hold, asking its host for it if needed.
func (l *Library) serveRemote(w http.ResponseWriter, r *http.Request, address string, small bool) error {
	path, err := l.remote.File(r.Context(), address)
	if err != nil {
		if r.Context().Err() != nil {
			return r.Context().Err() // the listener left
		}
		return ErrNoFile // the host does not give it, which is not worth more than a cover without picture
	}
	return l.serveImage(w, r, l.remote.files, path, small)
}

// ServeImage sends the image of an episode: the one downloaded with it, else the one its feed
// names, else the cover of its podcast.
func (l *Library) ServeImage(w http.ResponseWriter, r *http.Request, episodeID int64, small bool) error {
	e, err := l.DB.EpisodeView(r.Context(), episodeID)
	if err != nil {
		return err
	}
	if e.BasePath != "" {
		path, err := l.Files.FindImage(e.BasePath)
		if err != nil {
			return err
		}
		if path != "" {
			return l.serveImage(w, r, l.Files, path, small)
		}
	}
	p, err := l.DB.GetPodcast(r.Context(), e.Episode.PodcastID)
	if err != nil {
		return err
	}
	// Many feeds repeat the cover on every episode: that is not a picture of the episode.
	if own := e.Episode.ImageURL; own != "" && own != p.ImageURL {
		if err := l.serveRemote(w, r, own, small); !errors.Is(err, ErrNoFile) {
			return err
		}
	}
	return l.serveCover(w, r, p, small)
}

// Troubled returns the subscribed podcasts whose feed has failed for long, without a good
// check since: it may be gone. Their episodes that are downloaded stay on the disk.
func (l *Library) Troubled(ctx context.Context) ([]store.Podcast, error) {
	after := l.FeedAlertAfter
	if after <= 0 {
		after = 3 * 24 * time.Hour
	}
	return l.DB.Troubled(ctx, l.now().Add(-after))
}

// PreviewKeep is how long a preview is kept before it counts as abandoned: it was opened, and no one went on.
const PreviewKeep = 7 * 24 * time.Hour

// AbandonedPreviews counts the previews that CleanPreviews would remove.
func (l *Library) AbandonedPreviews(ctx context.Context) (int, error) {
	old, err := l.DB.AbandonedPreviews(ctx, l.now().Add(-PreviewKeep))
	return len(old), err
}

// Cleaned tells what CleanPreviews removed.
type Cleaned struct {
	Podcasts int // podcasts removed from the database, with their episodes
	Folders  int // their folders on the disk, which hold nothing but what the server writes for any podcast
}

// CleanPreviews removes the previews that were opened more than PreviewKeep ago and that no one went
// on with: no episode listened to, queued or downloaded, and no subscription. Only then are they gone,
// with their episodes in the database. Their folder is removed too when it holds nothing but podcast.json,
// the cover and the copies of the feed: an audio file is never removed, and keeps its folder.
func (l *Library) CleanPreviews(ctx context.Context) (Cleaned, error) {
	before := l.now().Add(-PreviewKeep)
	old, err := l.DB.AbandonedPreviews(ctx, before)
	var done Cleaned
	if err != nil {
		return done, err
	}
	for _, p := range old {
		gone, err := l.DB.DeletePreview(ctx, p.ID, before)
		if errors.Is(err, store.ErrNotAbandoned) {
			continue // someone went on with it meanwhile
		}
		if err != nil {
			return done, err
		}
		done.Podcasts++
		if gone.Slug == "" {
			continue
		}
		if removed, err := l.Files.RemovePreview(gone.Slug); err != nil {
			slog.Warn("folder of a preview not removed", "podcast_id", gone.ID, "error", err)
		} else if removed {
			done.Folders++
		}
	}
	return done, nil
}

// Unsubscribe stops the checks and the downloads of a podcast. What is downloaded stays.
func (l *Library) Unsubscribe(ctx context.Context, podcastID int64) error {
	if err := l.DB.Unsubscribe(ctx, podcastID); err != nil {
		return err
	}
	l.Scheduler.Describe(ctx, podcastID)
	return nil
}

// UpdateSettings changes how a podcast is followed.
func (l *Library) UpdateSettings(ctx context.Context, podcastID int64, set store.Settings) error {
	if err := l.DB.UpdateSettings(ctx, podcastID, set); err != nil {
		return err
	}
	l.Scheduler.Describe(ctx, podcastID)
	return nil
}
