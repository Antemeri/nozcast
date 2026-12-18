package localrss

import (
	"context"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

// The prefixes are written as they are, which package xml would not do by
// itself, because some podcast apps only know "itunes:".
type rssDoc struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	ITunes  string     `xml:"xmlns:itunes,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link,omitempty"`
	Description string    `xml:"description"`
	Language    string    `xml:"language,omitempty"`
	Author      string    `xml:"itunes:author,omitempty"`
	Image       *rssImage `xml:"itunes:image"`
	Block       string    `xml:"itunes:block"` // asks the directories not to list the feed
	Items       []rssItem `xml:"item"`
}

type rssImage struct {
	URL string `xml:"href,attr"`
}

type rssItem struct {
	Title       string       `xml:"title"`
	GUID        rssGUID      `xml:"guid"`
	PubDate     string       `xml:"pubDate,omitempty"`
	Link        string       `xml:"link,omitempty"`
	Description string       `xml:"description,omitempty"`
	Enclosure   rssEnclosure `xml:"enclosure"`
	Duration    int          `xml:"itunes:duration,omitempty"`
	Season      *int         `xml:"itunes:season"`
	Number      *int         `xml:"itunes:episode"`
	Type        string       `xml:"itunes:episodeType,omitempty"`
	Image       *rssImage    `xml:"itunes:image"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

type rssEnclosure struct {
	URL    string `xml:"url,attr"`
	Length int64  `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

// buildFeed writes the feed of a podcast, whose files are served below base.
// The same episodes always give the same bytes: there is no build date in it.
func (h *handler) buildFeed(ctx context.Context, p store.Podcast, base string) ([]byte, error) {
	episodes, err := h.db.DownloadedEpisodes(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	cover, err := h.files.FindImage(filepath.Join(p.Slug, "cover"))
	if err != nil {
		return nil, err
	}
	channel := rssChannel{
		Title: p.Title, Link: p.Link, Description: p.Description, Language: p.Language, Author: p.Author, Block: "yes",
	}
	if cover != "" {
		channel.Image = &rssImage{base + "/" + filepath.Base(cover)}
	}

	images := map[string]map[string]string{} // by folder: one listing instead of a search per episode
	for _, d := range episodes {
		dir := filepath.Dir(d.BasePath)
		if _, listed := images[dir]; !listed {
			if images[dir], err = h.files.ImagesIn(dir); err != nil {
				return nil, err
			}
		}
		e := d.Episode
		url := fmt.Sprintf("%s/%d/", base, e.ID)
		item := rssItem{
			Title: e.Title, GUID: rssGUID{Value: e.Identity}, Link: e.Link, Description: e.Description,
			Enclosure: rssEnclosure{url + audioName(d), d.Size, downloads.ContentType(d.AudioPath)},
			Duration:  e.DurationSeconds, Season: e.Season, Number: e.Number, Type: e.Type,
		}
		if !e.PublishedAt.IsZero() {
			item.PubDate = e.PublishedAt.UTC().Format(time.RFC1123Z)
		}
		if image := images[dir][d.BasePath]; image != "" {
			item.Image = &rssImage{url + imageName(image)}
		}
		channel.Items = append(channel.Items, item)
	}

	body, err := xml.MarshalIndent(rssDoc{
		Version: "2.0", ITunes: "http://www.itunes.com/dtds/podcast-1.0.dtd", Channel: channel,
	}, "", "  ")
	return append([]byte(xml.Header), body...), err
}
