package feeds

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
)

// Subscription is a podcast listed in an OPML file.
type Subscription struct {
	Title       string
	FeedURL     string
	Description string
}

// outline is an entry of an OPML file: a podcast, or a folder of outlines.
type outline struct {
	Text        string    `xml:"text,attr"`
	Title       string    `xml:"title,attr"`
	FeedURL     string    `xml:"xmlUrl,attr"`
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
