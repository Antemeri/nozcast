package directory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const fyydDefaultRoot = "https://api.fyyd.de/0.2"

// WithFyydRoot overrides the fyyd API root, for tests.
func (c *Client) WithFyydRoot(root string) *Client {
	c.fyydRoot = strings.TrimSuffix(root, "/")
	return c
}

func (c *Client) searchFyyd(ctx context.Context, words string) ([]Podcast, error) {
	root := c.fyydRoot
	if root == "" {
		root = fyydDefaultRoot
	}
	q := url.Values{"title": {words}, "count": {fmt.Sprint(limit)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/search/podcast?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, shorten(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil // fyyd returns 404 when no podcast matches
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var answer struct {
		Status int `json:"status"`
		Data   []struct {
			Title         string `json:"title"`
			Author        string `json:"author"`
			FeedURL       string `json:"xmlURL"`
			ImageURL      string `json:"imgURL"`
			SmallImageURL string `json:"smallImageURL"`
			Page          string `json:"url_fyyd"`
			Episodes      int    `json:"episode_count"`
			LastPub       string `json:"lastpub"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("%w: unreadable answer", ErrUnavailable)
	}

	var podcasts []Podcast
	known := map[string]bool{}
	for _, r := range answer.Data {
		feed := strings.TrimSpace(r.FeedURL)
		title := strings.TrimSpace(r.Title)
		if !validHTTPURL(feed) || title == "" || known[feed] {
			continue
		}
		known[feed] = true
		img := strings.TrimSpace(r.SmallImageURL)
		if !validHTTPURL(img) {
			img = strings.TrimSpace(r.ImageURL)
		}
		if !validHTTPURL(img) {
			img = ""
		}
		p := Podcast{
			Title: title, Author: strings.TrimSpace(r.Author), FeedURL: feed,
			Page: strings.TrimSpace(r.Page), ImageURL: img, Episodes: r.Episodes,
		}
		if r.LastPub != "" {
			if t, err := time.Parse("2006-01-02 15:04:05", r.LastPub); err == nil {
				p.Latest = t.UTC()
			} else if t, err := time.Parse(time.RFC3339, r.LastPub); err == nil {
				p.Latest = t.UTC()
			}
		}
		podcasts = append(podcasts, p)
	}
	return podcasts, nil
}
