package library

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
)

const (
	maxRemoteImage = 8 << 20             // bytes: no cover is that big, and the answer is read in memory
	staleAfter     = 14 * 24 * time.Hour // a picture kept this long is asked for again
	retryAfter     = time.Hour           // a host that did not give a picture is left alone this long
	remoteAtOnce   = 4                   // pictures asked for at the same time
	remoteTimeout  = 30 * time.Second
	keptLimit      = 512 << 20 // bytes: the pictures kept are a cache, which must not fill the disk
)

// errNoPicture means the host did not give a picture, or none was announced.
var errNoPicture = errors.New("no picture")

// remoteImages keeps the pictures that the downloads folder does not hold: the
// cover of a podcast nothing was downloaded from, the picture of an episode
// that was not downloaded. They are only there to be shown, so they are kept
// outside the downloads folder, and are asked for again when they get old.
type remoteImages struct {
	files  *downloads.Folder
	client *feeds.Client
	now    func() time.Time // replaced by the tests
	limit  int64            // bytes the kept pictures may take
	slots  chan struct{}    // limits the pictures asked for at the same time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	trimMu sync.Mutex

	mu     sync.Mutex
	closed bool
	asking map[string]*asking   // by address, so that a picture is asked for once
	failed map[string]time.Time // by address: when the host failed
}

// asking is a request that others wait for.
type asking struct {
	done chan struct{}
	file string
	err  error
}

func newRemoteImages(dir, userAgent string) *remoteImages {
	ctx, cancel := context.WithCancel(context.Background())
	return &remoteImages{
		files: downloads.New(dir), client: feeds.NewClient(userAgent).PublicOnly().WithLimit(maxRemoteImage),
		now: time.Now, limit: keptLimit, slots: make(chan struct{}, remoteAtOnce),
		ctx: ctx, cancel: cancel, asking: map[string]*asking{}, failed: map[string]time.Time{},
	}
}

// Close stops background picture fetches and waits for in-flight ones to finish.
func (r *remoteImages) Close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.cancel()
	r.wg.Wait()
}

// File returns the file, in the folder of the kept pictures, of the picture at address.
// It asks the host for it when it is not there yet, or has become old.
func (r *remoteImages) File(ctx context.Context, address string) (string, error) {
	if address == "" {
		return "", errNoPicture
	}
	base := fmt.Sprintf("%x", sha256.Sum256([]byte(address)))[:32]
	file, err := r.files.FindImage(base)
	if err != nil {
		return "", err
	}
	if file != "" && !r.stale(file) {
		return file, nil
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return keep(file)
	}
	if at, ok := r.failed[address]; ok && r.now().Sub(at) < retryAfter {
		r.mu.Unlock()
		return keep(file) // an old picture is better than none
	}
	call, waiting := r.asking[address]
	if !waiting {
		// Someone may have finished since the folder was looked at.
		if found, err := r.files.FindImage(base); err == nil && found != "" && !r.stale(found) {
			r.mu.Unlock()
			return found, nil
		}
		call = &asking{done: make(chan struct{})}
		r.asking[address] = call
		// Whoever asked first may leave before the answer comes, and the others wait for it.
		r.wg.Add(1)
		go r.ask(r.ctx, address, base, call)
	}
	r.mu.Unlock()

	select {
	case <-call.done:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if call.err != nil {
		return keep(file)
	}
	return call.file, nil
}

// keep returns an old picture if there is one.
func keep(file string) (string, error) {
	if file == "" {
		return "", errNoPicture
	}
	return file, nil
}

func (r *remoteImages) stale(file string) bool {
	info, err := os.Stat(r.files.Path(file))
	return err != nil || r.now().Sub(info.ModTime()) > staleAfter
}

func (r *remoteImages) ask(ctx context.Context, address, base string, call *asking) {
	defer r.wg.Done()
	select {
	case r.slots <- struct{}{}:
		fetchCtx, cancel := context.WithTimeout(ctx, remoteTimeout)
		call.file, call.err = r.fetch(fetchCtx, address, base)
		cancel()
		<-r.slots
	case <-ctx.Done():
		call.err = ctx.Err()
	}

	if call.err == nil {
		r.trim()
	}
	r.mu.Lock()
	if call.err != nil {
		if ctx.Err() == nil { // server shutdown is not a host failure
			r.failed[address] = r.now()
		}
	} else {
		delete(r.failed, address)
	}
	delete(r.asking, address)
	r.mu.Unlock()
	close(call.done)
}

func (r *remoteImages) fetch(ctx context.Context, address, base string) (string, error) {
	data, err := r.client.Fetch(ctx, address) // its errors do not hold the address
	if err != nil {
		return "", err
	}
	return r.files.WriteImage(base, data) // refuses what is not a picture, a web page or a vector image for instance
}

// keptName is what a kept picture is called: the start of the hash of its address, and its format.
var keptName = regexp.MustCompile(`^[0-9a-f]{32}\.(jpg|png|webp|gif)$`)

// trim removes the oldest kept pictures when they take more than the limit, down to three quarters of it.
// It removes nothing else, and these files are not the downloads: a picture removed is asked for again when shown.
func (r *remoteImages) trim() {
	r.trimMu.Lock()
	defer r.trimMu.Unlock()
	entries, err := os.ReadDir(r.files.Path(""))
	if err != nil {
		return
	}
	type picture struct {
		name string
		size int64
		at   time.Time
	}
	var kept []picture
	var total int64
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && keptName.MatchString(entry.Name()) {
			kept = append(kept, picture{entry.Name(), info.Size(), info.ModTime()})
			total += info.Size()
		}
	}
	if total <= r.limit {
		return
	}
	slices.SortFunc(kept, func(a, b picture) int { return a.at.Compare(b.at) })
	for _, p := range kept {
		if total <= r.limit*3/4 {
			break
		}
		if os.Remove(r.files.Path(p.name)) == nil {
			total -= p.size
		}
	}
}
