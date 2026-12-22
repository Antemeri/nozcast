// Package directory looks podcasts up in the Apple Podcasts directory, to find
// the address of their feed. It uses the public search of iTunes, which needs
// no account and no key.
//
// Only the words searched for leave the server, and nothing else about it.
// The pictures of the results are fetched here too, so that the browser never
// talks to the directory itself.
package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/feeds"
)

const (
	// Directory sources supported by SearchIn.
	SourceApple        = "apple"
	SourceFyyd         = "fyyd"
	SourcePodcastIndex = "podcastindex"
)

const (
	searchURL = "https://itunes.apple.com/search"
	country   = "FR" // the store searched: most podcasts are in all of them
	maxTerm   = 100  // characters of the words searched for
	limit     = 20   // results per search
	maxAnswer = 4 << 20
	maxImage  = 1 << 20
	timeout   = 8 * time.Second
	keep      = 15 * time.Minute // how long a search is remembered
	remember  = 64               // searches remembered
)

var (
	// ErrUnavailable means the directory did not answer properly.
	ErrUnavailable = errors.New("the podcast directory does not answer")
	// ErrNotAllowed means a picture is not one the directory serves.
	ErrNotAllowed = errors.New("not a picture of the podcast directory")
	// ErrNoFeed means the directory does not give the address of the feed of a podcast.
	ErrNoFeed = errors.New("the podcast directory has no feed for this podcast")
	// ErrUnknownSource means the requested directory source is unknown or not configured.
	ErrUnknownSource = errors.New("unknown podcast directory source")
)

// Podcast is a search result that can be subscribed to.
type Podcast struct {
	Title    string
	Author   string
	FeedURL  string
	Genre    string
	Page     string // its page in the directory
	ImageURL string
	Episodes int
	Latest   time.Time // its latest episode
}

type remembered struct {
	podcasts []Podcast
	at       time.Time
}

// Client searches the podcast directories.
type Client struct {
	http       *http.Client
	images     *http.Client
	safeImages *feeds.Client // for covers from non-Apple directories (fyyd, Podcast Index): blocks local/private IPs
	search     string
	itunes     string // root of the lookup and of the older charts
	marketing  string // root of the charts
	fyydRoot   string
	piRoot     string
	piKey      string
	piSecret   string
	userAgent  string
	testHost   string // the fake directory of the tests, whose pictures are fetched over http
	now        func() time.Time

	mu            sync.Mutex
	seen          map[string]remembered
	allowedImages map[string]time.Time // cover URLs recently returned by fyyd / Podcast Index
	countries     []string             // the charts that can be looked at
	charts        map[string]kept
	feeds         map[string]knownFeed // by identifier in the directory
}

// New returns a Client that introduces itself as userAgent.
func New(userAgent string) *Client {
	return newClient(userAgent, strings.TrimSuffix(searchURL, "/search"), marketingURL, "")
}

// NewAt returns a Client for a directory at root, for tests.
func NewAt(userAgent, root string) *Client {
	u, _ := url.Parse(root)
	host := ""
	if u != nil {
		host = u.Host
	}
	root = strings.TrimSuffix(root, "/")
	return newClient(userAgent, root, root+"/marketing", host)
}

func newClient(userAgent, itunes, marketing, testHost string) *Client {
	return &Client{
		http:          &http.Client{Timeout: timeout},
		images:        &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		safeImages:    feeds.NewClient(userAgent).PublicOnly().WithLimit(maxImage),
		search:        itunes + "/search",
		itunes:        itunes,
		marketing:     marketing,
		charts:        map[string]kept{},
		feeds:         map[string]knownFeed{},
		userAgent:     userAgent,
		testHost:      testHost,
		now:           time.Now,
		seen:          map[string]remembered{},
		allowedImages: map[string]time.Time{},
	}
}

// Sources returns the directory sources available on this server, Apple first.
func (c *Client) Sources() []string {
	out := []string{SourceApple, SourceFyyd}
	if c.hasPodcastIndex() {
		out = append(out, SourcePodcastIndex)
	}
	return out
}

// HasSource reports whether source is enabled.
func (c *Client) HasSource(source string) bool {
	switch source {
	case "", SourceApple, SourceFyyd:
		return true
	case SourcePodcastIndex:
		return c.hasPodcastIndex()
	}
	return false
}

// Search returns the podcasts that match the words in Apple Podcasts.
func (c *Client) Search(ctx context.Context, words string) ([]Podcast, error) {
	return c.SearchIn(ctx, SourceApple, words)
}

// SearchIn returns the podcasts that match the words in the chosen directory
// source (apple, fyyd, or podcastindex). The same search is cached for a while.
func (c *Client) SearchIn(ctx context.Context, source, words string) ([]Podcast, error) {
	if source == "" {
		source = SourceApple
	}
	if !c.HasSource(source) {
		return nil, ErrUnknownSource
	}
	words = strings.Join(strings.Fields(words), " ")
	if utf8.RuneCountInString(words) > maxTerm {
		words = string([]rune(words)[:maxTerm])
	}
	if utf8.RuneCountInString(words) < 2 {
		return nil, nil
	}
	key := source + "\x00" + strings.ToLower(words)
	if found, ok := c.recall(key); ok {
		return found, nil
	}

	var (
		podcasts []Podcast
		err      error
	)
	switch source {
	case SourceApple:
		podcasts, err = c.searchApple(ctx, words)
	case SourceFyyd:
		podcasts, err = c.searchFyyd(ctx, words)
	case SourcePodcastIndex:
		podcasts, err = c.searchPodcastIndex(ctx, words)
	default:
		return nil, ErrUnknownSource
	}
	if err != nil {
		return nil, err
	}
	c.remember(key, podcasts)
	return podcasts, nil
}

func (c *Client) searchApple(ctx context.Context, words string) ([]Podcast, error) {
	q := url.Values{"term": {words}, "media": {"podcast"}, "entity": {"podcast"}, "country": {country}, "limit": {fmt.Sprint(limit)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.search+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, shorten(err)) // the error holds the address, which has the words
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var answer struct {
		Results []struct {
			Title    string `json:"collectionName"`
			Author   string `json:"artistName"`
			FeedURL  string `json:"feedUrl"`
			Genre    string `json:"primaryGenreName"`
			Page     string `json:"collectionViewUrl"`
			Image    string `json:"artworkUrl100"`
			Episodes int    `json:"trackCount"`
			Latest   string `json:"releaseDate"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("%w: unreadable answer", ErrUnavailable)
	}

	var podcasts []Podcast
	known := map[string]bool{}
	for _, r := range answer.Results {
		feed := strings.TrimSpace(r.FeedURL)
		if !validHTTPURL(feed) || strings.TrimSpace(r.Title) == "" || known[feed] {
			continue // a podcast without a public feed cannot be subscribed to
		}
		known[feed] = true
		p := Podcast{Title: strings.TrimSpace(r.Title), Author: strings.TrimSpace(r.Author), FeedURL: feed, Genre: r.Genre, Page: r.Page, ImageURL: r.Image, Episodes: r.Episodes}
		p.Latest, _ = time.Parse(time.RFC3339, r.Latest)
		podcasts = append(podcasts, p)
	}
	return podcasts, nil
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (c *Client) recall(key string) ([]Podcast, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.seen[key]
	if !ok || c.now().Sub(r.at) > keep {
		return nil, false
	}
	return r.podcasts, true
}

func (c *Client) remember(key string, podcasts []Podcast) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.seen) >= remember {
		for k, r := range c.seen {
			if now.Sub(r.at) > keep {
				delete(c.seen, k)
			}
		}
		if len(c.seen) >= remember {
			clear(c.seen)
		}
	}
	c.seen[key] = remembered{podcasts, now}
	if len(c.allowedImages) > remember*limit {
		for img, at := range c.allowedImages {
			if now.Sub(at) > keep*2 {
				delete(c.allowedImages, img)
			}
		}
	}
	for _, p := range podcasts {
		if p.ImageURL != "" {
			c.allowedImages[p.ImageURL] = now
		}
	}
}

func (c *Client) isAllowedImage(address string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	at, ok := c.allowedImages[address]
	return ok && c.now().Sub(at) <= keep*2
}

// Image returns a picture of the directory and its type. Any other address is
// refused: this must not become a way to make the server fetch what it likes.
func (c *Client) Image(ctx context.Context, address string) (data []byte, kind string, err error) {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.Opaque != "" {
		return nil, "", ErrNotAllowed
	}
	if c.fromCDN(u) {
		return c.fetchAppleImage(ctx, u.String())
	}
	if !validHTTPURL(address) || !c.isAllowedImage(address) {
		return nil, "", ErrNotAllowed
	}
	data, err = c.safeImages.Fetch(ctx, address)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %s", ErrUnavailable, shorten(err))
	}
	kind = http.DetectContentType(data)
	switch kind {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return data, kind, nil
	default:
		return nil, "", fmt.Errorf("%w: not a picture", ErrUnavailable)
	}
}

func (c *Client) fetchAppleImage(ctx context.Context, address string) (data []byte, kind string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.images.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %s", ErrUnavailable, shorten(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	kind, _, _ = mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch kind {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, "", fmt.Errorf("%w: not a picture", ErrUnavailable)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil || len(data) > maxImage {
		return nil, "", fmt.Errorf("%w: picture unreadable or too big", ErrUnavailable)
	}
	return data, kind, nil
}

// ServeImage answers a request with a picture of the directory. It writes
// nothing when it fails, so that the caller can answer the failure its own way.
func (c *Client) ServeImage(w http.ResponseWriter, r *http.Request, address string) error {
	data, kind, err := c.Image(r.Context(), address)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
	return nil
}

// fromCDN tells whether u is on the servers that hold the pictures of the directory.
func (c *Client) fromCDN(u *url.URL) bool {
	if c.testHost != "" && u.Scheme == "http" && u.Host == c.testHost {
		return true
	}
	host := u.Hostname()
	return u.Scheme == "https" && u.Port() == "" && (host == "mzstatic.com" || strings.HasSuffix(host, ".mzstatic.com"))
}

// shorten keeps the reason of a network error, without the address it holds.
func shorten(err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return err.Error()
}
