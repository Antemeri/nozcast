package feeds

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Subscription is a podcast listed in an OPML file.
type Subscription struct {
	Title       string
	FeedURL     string
	Link        string
	Description string
}

// outline is an entry of an OPML file: a podcast, or a folder of outlines.
type outline struct {
	Text        string    `xml:"text,attr"`
	Title       string    `xml:"title,attr"`
	FeedURL     string    `xml:"xmlUrl,attr"`
	Link        string    `xml:"htmlUrl,attr"`
	Description string    `xml:"description,attr"`
	Outlines    []outline `xml:"outline"`
}

// unescapeXML undoes the second escaping of Audiobookshelf, which turns "&" into
// "&amp;amp;". Package html would go too far and read "&copy=1" as "©=1".
var unescapeXML = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'")

// ParseOPML returns the podcasts of an OPML file, in order and without duplicates.
func ParseOPML(data []byte) ([]Subscription, error) {
	var doc struct {
		XMLName  xml.Name  `xml:"opml"`
		Outlines []outline `xml:"body>outline"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("not a valid OPML file: %w", err)
	}

	var subs []Subscription
	seen := map[string]bool{}
	var walk func([]outline)
	walk = func(outlines []outline) {
		for _, o := range outlines {
			feedURL := strings.TrimSpace(unescapeXML.Replace(o.FeedURL))
			if feedURL != "" && !seen[feedURL] {
				seen[feedURL] = true
				subs = append(subs, Subscription{
					Title:       unescapeXML.Replace(firstNonEmpty(o.Title, o.Text)),
					FeedURL:     feedURL,
					Link:        strings.TrimSpace(unescapeXML.Replace(o.Link)),
					Description: unescapeXML.Replace(strings.TrimSpace(o.Description)),
				})
			}
			walk(o.Outlines)
		}
	}
	walk(doc.Outlines)
	if len(subs) == 0 {
		return nil, errors.New("no podcast in this OPML file")
	}
	return subs, nil
}

// WriteOPML serializes subscriptions as a valid OPML 2.0 XML document.
func WriteOPML(title string, subs []Subscription, created time.Time) ([]byte, error) {
	type outOutline struct {
		Type        string `xml:"type,attr"`
		Text        string `xml:"text,attr"`
		Title       string `xml:"title,attr"`
		XMLURL      string `xml:"xmlUrl,attr"`
		HTMLURL     string `xml:"htmlUrl,attr,omitempty"`
		Description string `xml:"description,attr,omitempty"`
	}
	type outHead struct {
		Title       string `xml:"title"`
		DateCreated string `xml:"dateCreated,omitempty"`
	}
	type outBody struct {
		Outlines []outOutline `xml:"outline"`
	}
	type outDoc struct {
		XMLName xml.Name `xml:"opml"`
		Version string   `xml:"version,attr"`
		Head    outHead  `xml:"head"`
		Body    outBody  `xml:"body"`
	}

	outlines := make([]outOutline, 0, len(subs))
	for _, s := range subs {
		if strings.TrimSpace(s.FeedURL) == "" {
			continue
		}
		name := firstNonEmpty(s.Title, s.FeedURL)
		outlines = append(outlines, outOutline{
			Type:        "rss",
			Text:        name,
			Title:       name,
			XMLURL:      s.FeedURL,
			HTMLURL:     s.Link,
			Description: strings.TrimSpace(s.Description),
		})
	}
	doc := outDoc{
		Version: "2.0",
		Head:    outHead{Title: firstNonEmpty(title, "Nozcast")},
		Body:    outBody{Outlines: outlines},
	}
	if !created.IsZero() {
		doc.Head.DateCreated = created.UTC().Format(time.RFC1123Z)
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
