// Package feeds downloads podcast feeds and turns them into podcasts and episodes.
package feeds

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/mmcdole/gofeed"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

// Feed is the content of a parsed feed.
type Feed struct {
	Podcast  store.Podcast // FeedURL is left empty
	Episodes []store.Episode
	Skipped  []string // entries that cannot be downloaded, with the reason
}

// Parse reads an RSS or Atom document.
func Parse(body []byte) (Feed, error) {
	doc, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		return Feed{}, err
	}

	f := Feed{Podcast: podcast(doc)}
	for _, item := range doc.Items {
		enclosure := audioEnclosure(item.Enclosures)
		if enclosure == nil {
			f.Skipped = append(f.Skipped, fmt.Sprintf("%q: no audio file", strings.TrimSpace(item.Title)))
			continue
		}
		f.Episodes = append(f.Episodes, episode(item, enclosure))
	}
	f.Episodes = identify(f.Episodes)
	return f, nil
}

func podcast(doc *gofeed.Feed) store.Podcast {
	p := store.Podcast{
		Title:       strings.TrimSpace(doc.Title),
		Description: strings.TrimSpace(doc.Description),
		Link:        strings.TrimSpace(doc.Link),
		Language:    strings.TrimSpace(doc.Language),
	}
	if it := doc.ITunesExt; it != nil {
		p.Author = strings.TrimSpace(it.Author)
		p.ImageURL = strings.TrimSpace(it.Image)
		p.Description = firstNonEmpty(p.Description, it.Summary)
	}
	if p.Author == "" && len(doc.Authors) > 0 {
		p.Author = strings.TrimSpace(doc.Authors[0].Name)
	}
	if p.ImageURL == "" && doc.Image != nil {
		p.ImageURL = strings.TrimSpace(doc.Image.URL)
	}
	return p
}

func episode(item *gofeed.Item, enclosure *gofeed.Enclosure) store.Episode {
	e := store.Episode{
		GUID:          strings.TrimSpace(item.GUID),
		Title:         strings.TrimSpace(item.Title),
		Description:   firstNonEmpty(item.Content, item.Description),
		Link:          strings.TrimSpace(item.Link),
		Type:          "full",
		EnclosureURL:  strings.TrimSpace(enclosure.URL),
		EnclosureType: strings.TrimSpace(enclosure.Type),
	}
	// Many feeds declare no length or a wrong one: it is only a hint.
	if n, err := strconv.ParseInt(strings.TrimSpace(enclosure.Length), 10, 64); err == nil && n > 0 {
		e.EnclosureLength = n
	}
	switch {
	case item.PublishedParsed != nil:
		e.PublishedAt = *item.PublishedParsed
	case item.UpdatedParsed != nil: // the only date of some Atom feeds
		e.PublishedAt = *item.UpdatedParsed
	}
	if it := item.ITunesExt; it != nil {
		e.Description = firstNonEmpty(e.Description, it.Summary)
		e.DurationSeconds = parseDuration(it.Duration)
		e.Season, e.Number = parseNumber(it.Season), parseNumber(it.Episode)
		e.ImageURL = strings.TrimSpace(it.Image)
		e.Type = firstNonEmpty(strings.ToLower(it.EpisodeType), e.Type)
	}
	if e.ImageURL == "" && item.Image != nil {
		e.ImageURL = strings.TrimSpace(item.Image.URL)
	}
	e.ChaptersURL, e.TranscriptURL, e.TranscriptType = podcasting20(item)
	return e
}

// transcriptTypes lists the formats of transcripts that can be read, the best first:
// WebVTT and SRT give the time of each sentence, plain text and HTML do not.
var transcriptTypes = []string{"text/vtt", "application/srt", "application/json", "text/plain", "text/html"}

// podcasting20 returns what the tags of Podcasting 2.0 give for an item: where
// its chapters are, and the best transcript it offers. The prefix of the
// namespace is whatever the feed chose, so all prefixes are looked at.
func podcasting20(item *gofeed.Item) (chapters, transcript, transcriptType string) {
	best := len(transcriptTypes)
	for _, byName := range item.Extensions {
		for _, tag := range byName["chapters"] {
			if address := webAddress(tag.Attrs["url"]); chapters == "" && address != "" {
				chapters = address
			}
		}
		for _, tag := range byName["transcript"] {
			address := webAddress(tag.Attrs["url"])
			mime := strings.ToLower(strings.TrimSpace(tag.Attrs["type"]))
			if mime == "application/x-subrip" {
				mime = "application/srt"
			}
			if rank := slices.Index(transcriptTypes, mime); address != "" && rank >= 0 && rank < best {
				best, transcript, transcriptType = rank, address, mime
			}
		}
	}
	return chapters, transcript, transcriptType
}

// webAddress returns the address when it is a usable http or https one, and "" otherwise.
func webAddress(text string) string {
	text = strings.TrimSpace(text)
	if u, err := url.Parse(text); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return text
}

// audioEnclosure returns the best audio file among enclosures, or nil. A declared
// audio type comes first, then an audio extension, then an undeclared type.
func audioEnclosure(enclosures []*gofeed.Enclosure) *gofeed.Enclosure {
	var byExtension, undeclared *gofeed.Enclosure
	for _, e := range enclosures {
		u, err := url.Parse(strings.TrimSpace(e.URL))
		if err != nil || u.Host == "" {
			continue
		}
		mime := strings.ToLower(strings.TrimSpace(e.Type))
		switch {
		case strings.HasPrefix(mime, "audio/"):
			return e
		case byExtension == nil && slices.Contains(downloads.AudioExtensions, strings.ToLower(path.Ext(u.Path))):
			byExtension = e
		case undeclared == nil && (mime == "" || mime == "application/octet-stream"):
			undeclared = e
		}
	}
	if byExtension != nil {
		return byExtension
	}
	return undeclared
}

// identify gives each episode the identity under which it is downloaded: its
// GUID, or a hash of its audio URL when the GUID is missing or already used by
// an older episode. Exact duplicates are dropped.
func identify(episodes []store.Episode) []store.Episode {
	// Oldest first, so that an episode keeps its GUID when a newer one reuses it.
	slices.SortStableFunc(episodes, func(a, b store.Episode) int { return a.PublishedAt.Compare(b.PublishedAt) })

	urlByIdentity := map[string]string{}
	kept := episodes[:0] // reuses the memory of episodes
	for _, e := range episodes {
		e.Identity = e.GUID
		if known, used := urlByIdentity[e.GUID]; e.GUID == "" || (used && known != e.EnclosureURL) {
			e.Identity = store.URLIdentity(e.EnclosureURL)
		}
		if _, used := urlByIdentity[e.Identity]; used {
			continue
		}
		urlByIdentity[e.Identity] = e.EnclosureURL
		kept = append(kept, e)
	}
	return kept
}

// parseDuration reads "SS", "MM:SS" or "HH:MM:SS" and returns 0 for anything else.
func parseDuration(text string) int {
	text, _, _ = strings.Cut(strings.TrimSpace(text), ".") // drop fractions of a second
	total := 0
	for part := range strings.SplitSeq(text, ":") {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil {
			return 0
		}
		total = total*60 + int(n)
	}
	return total
}

func parseNumber(text string) *int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return nil
	}
	return &n
}

// firstNonEmpty returns the first value that is not blank, trimmed.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
