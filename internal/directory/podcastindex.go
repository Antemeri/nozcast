package directory

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const podcastIndexDefaultRoot = "https://api.podcastindex.org/api/1.0"

// WithPodcastIndex enables searching the Podcast Index directory with the
// operator's API key and secret. Both must be non-empty; secrets are never logged.
func (c *Client) WithPodcastIndex(key, secret string) *Client {
	c.piKey = strings.TrimSpace(key)
	c.piSecret = strings.TrimSpace(secret)
	return c
}

// WithPodcastIndexRoot overrides the Podcast Index API root, for tests.
func (c *Client) WithPodcastIndexRoot(root string) *Client {
	c.piRoot = strings.TrimSuffix(root, "/")
	return c
}

func (c *Client) hasPodcastIndex() bool {
	return c.piKey != "" && c.piSecret != ""
}

func (c *Client) searchPodcastIndex(ctx context.Context, words string) ([]Podcast, error) {
	if !c.hasPodcastIndex() {
		return nil, ErrUnknownSource
	}
	root := c.piRoot
	if root == "" {
		root = podcastIndexDefaultRoot
	}
	q := url.Values{"q": {words}, "max": {fmt.Sprint(limit)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/search/byterm?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	authDate := strconv.FormatInt(c.now().Unix(), 10)
	// Podcast Index API authentication requires SHA-1(apiKey + apiSecret + authDate).
	sum := sha1.Sum([]byte(c.piKey + c.piSecret + authDate))
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("X-Auth-Key", c.piKey)
	req.Header.Set("X-Auth-Date", authDate)
	req.Header.Set("Authorization", hex.EncodeToString(sum[:]))

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, shorten(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var answer struct {
		Feeds []struct {
			Title             string            `json:"title"`
			Author            string            `json:"author"`
			URL               string            `json:"url"`
			Artwork           string            `json:"artwork"`
			Image             string            `json:"image"`
			Link              string            `json:"link"`
			EpisodeCount      int               `json:"episodeCount"`
			NewestItemPubdate int64             `json:"newestItemPubdate"`
			Categories        map[string]string `json:"categories"`
		} `json:"feeds"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("%w: unreadable answer", ErrUnavailable)
	}

	var podcasts []Podcast
	known := map[string]bool{}
	for _, r := range answer.Feeds {
		feed := strings.TrimSpace(r.URL)
		title := strings.TrimSpace(r.Title)
		if !validHTTPURL(feed) || title == "" || known[feed] {
			continue
		}
		known[feed] = true
		img := strings.TrimSpace(r.Artwork)
		if !validHTTPURL(img) {
			img = strings.TrimSpace(r.Image)
		}
		if !validHTTPURL(img) {
			img = ""
		}
		genre := ""
		for _, g := range r.Categories {
			if g = strings.TrimSpace(g); g != "" {
				genre = g
				break
			}
		}
		p := Podcast{
			Title: title, Author: strings.TrimSpace(r.Author), FeedURL: feed,
			Genre: genre, Page: strings.TrimSpace(r.Link), ImageURL: img, Episodes: r.EpisodeCount,
		}
		if r.NewestItemPubdate > 0 {
			p.Latest = time.Unix(r.NewestItemPubdate, 0).UTC()
		}
		podcasts = append(podcasts, p)
	}
	return podcasts, nil
}
