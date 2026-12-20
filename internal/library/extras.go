package library

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Antemeri/nozcast/internal/extras"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

const maxExtraBytes = 8 << 20 // a transcript of a long episode takes a few hundred kilobytes

var (
	// ErrNoChapters is returned for an episode whose feed gives no chapters, or none that can be shown.
	ErrNoChapters = errors.New("the episode has no chapters")
	// ErrNoTranscript is returned for an episode whose feed gives no transcript, or none that can be shown.
	ErrNoTranscript = errors.New("the episode has no transcript")
	// ErrUnavailable is returned when the host of a chapters file or of a transcript
	// does not give it, or gives something else.
	ErrUnavailable = errors.New("the host did not give the file")
)

// remoteExtras asks the hosts for the chapters and the transcripts the feeds
// announce. It is done when somebody opens an episode, not for the whole library,
// and a file is asked for once: it is kept as it was sent.
type remoteExtras struct {
	client *feeds.Client
	now    func() time.Time // replaced by the tests

	mu     sync.Mutex
	failed map[string]time.Time // by file: when its host failed, so that it is left alone for a while
}

func newRemoteExtras(userAgent string) *remoteExtras {
	return &remoteExtras{
		// The address comes from the feed: it must lead to the Internet, never to this machine or the local network.
		client: feeds.NewClient(userAgent).PublicOnly().WithLimit(maxExtraBytes),
		now:    time.Now, failed: map[string]time.Time{},
	}
}

// Chapters returns the chapters of an episode in order. When the feed does not
// announce a chapters file, chapters embedded in the downloaded audio file
// (ID3v2 CHAP or MP4/M4A) are read and kept in the database. ErrNoChapters tells
// that there is nothing to show, ErrUnavailable that the host could not be asked.
func (l *Library) Chapters(ctx context.Context, episodeID int64) ([]extras.Chapter, error) {
	e, err := l.DB.EpisodeView(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	if e.Episode.ChaptersURL != "" {
		return keptOrFetched(ctx, l.extras, fmt.Sprint("chapters ", episodeID), e.Episode.ChaptersURL, ErrNoChapters,
			func() (store.Fetched, error) { return l.DB.Chapters(ctx, episodeID) },
			func(f store.Fetched) error { return l.DB.SaveChapters(ctx, episodeID, f) },
			func(body []byte) ([]extras.Chapter, error) { return extras.ParseChapters(body) })
	}
	return l.embeddedChapters(ctx, e)
}

func (l *Library) embeddedChapters(ctx context.Context, e store.EpisodeView) ([]extras.Chapter, error) {
	kept, err := l.DB.Chapters(ctx, e.Episode.ID)
	if err != nil && !errors.Is(err, store.ErrNotFetched) {
		return nil, err
	}
	if e.AudioPath == "" {
		if err == nil && len(kept.URL) > 0 && kept.URL[:min(len(kept.URL), 9)] == "embedded:" {
			if items, parseErr := extras.ParseChapters([]byte(kept.Body)); parseErr == nil {
				return nonEmpty(items, ErrNoChapters)
			}
		}
		return nil, ErrNoChapters
	}
	key := "embedded:" + e.SHA256
	if e.SHA256 == "" {
		key = "embedded:" + e.AudioPath
	}
	if err == nil && kept.URL == key {
		if items, parseErr := extras.ParseChapters([]byte(kept.Body)); parseErr == nil {
			return nonEmpty(items, ErrNoChapters)
		}
	}
	chapters, readErr := extras.ReadEmbeddedChapters(l.Files.Path(e.AudioPath))
	if readErr != nil {
		return nil, readErr
	}
	body, err := extras.MarshalChapters(chapters)
	if err != nil {
		return nil, err
	}
	if err := l.DB.SaveChapters(ctx, e.Episode.ID, store.Fetched{URL: key, Body: string(body), At: l.now()}); err != nil {
		return nil, err
	}
	return nonEmpty(chapters, ErrNoChapters)
}

// Transcript returns the transcript of an episode, see Chapters.
func (l *Library) Transcript(ctx context.Context, episodeID int64) ([]extras.Segment, error) {
	e, err := l.DB.EpisodeView(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	mime := e.Episode.TranscriptType
	return keptOrFetched(ctx, l.extras, fmt.Sprint("transcript ", episodeID), e.Episode.TranscriptURL, ErrNoTranscript,
		func() (store.Fetched, error) { return l.DB.Transcript(ctx, episodeID) },
		func(f store.Fetched) error { f.Type = mime; return l.DB.SaveTranscript(ctx, episodeID, f) },
		func(body []byte) ([]extras.Segment, error) { return extras.ParseTranscript(body, mime) })
}

// keptOrFetched returns the parsed file at address: the kept copy when it is the
// one of that address, otherwise what its host gives, which is then kept. Nothing
// is kept that cannot be read, and a host that failed is left alone for an hour.
func keptOrFetched[T any](ctx context.Context, r *remoteExtras, key, address string, none error,
	load func() (store.Fetched, error), save func(store.Fetched) error, parse func([]byte) ([]T, error)) ([]T, error) {
	if address == "" {
		return nil, none
	}
	kept, err := load()
	if err != nil && !errors.Is(err, store.ErrNotFetched) {
		return nil, err
	}
	if err == nil && kept.URL == address {
		if items, err := parse([]byte(kept.Body)); err == nil {
			return nonEmpty(items, none)
		}
	}

	r.mu.Lock()
	when, failed := r.failed[key]
	r.mu.Unlock()
	if failed && r.now().Sub(when) < retryAfter {
		return nil, ErrUnavailable
	}
	body, err := r.client.Fetch(ctx, address)
	var items []T
	if err == nil {
		items, err = parse(body)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		r.mu.Lock()
		r.failed[key] = r.now()
		r.mu.Unlock()
		return nil, errors.Join(ErrUnavailable, err)
	}
	r.mu.Lock()
	delete(r.failed, key)
	r.mu.Unlock()
	if err := save(store.Fetched{URL: address, Body: string(body), At: r.now()}); err != nil {
		return nil, err
	}
	return nonEmpty(items, none)
}

func nonEmpty[T any](items []T, none error) ([]T, error) {
	if len(items) == 0 {
		return nil, none
	}
	return items, nil
}
