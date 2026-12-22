package feeds

import (
	"bytes"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxAnnounced is how many feeds of a page are worth a look. A site often has one for its
// articles and one for their comments next to the one of its podcast.
const maxAnnounced = 5

// Announced returns the addresses of the feeds that a web page announces in its head, in their
// order: <link rel="alternate" type="application/rss+xml">. It is how a site tells browsers and podcast
// apps where its feed is. address is the one of the page: the others may be relative to it.
func Announced(page []byte, address string) []string {
	base, err := url.Parse(address)
	if err != nil {
		return nil
	}
	self := *base
	var found []string
	for z := html.NewTokenizer(bytes.NewReader(page)); len(found) < maxAnnounced; {
		kind := z.Next()
		if kind == html.ErrorToken {
			break // the end of the page
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		switch tag := z.Token(); tag.DataAtom {
		case atom.Body: // the head is over, and what comes next may be written by visitors
			return found
		case atom.Base:
			if u, err := base.Parse(strings.TrimSpace(attribute(tag, "href"))); err == nil {
				base = u
			}
		case atom.Link:
			if !announcesFeed(tag) {
				continue
			}
			u, err := base.Parse(strings.TrimSpace(attribute(tag, "href")))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				continue
			}
			u.Fragment, self.Fragment = "", ""
			if feed := u.String(); feed != self.String() && !slices.Contains(found, feed) {
				found = append(found, feed)
			}
		}
	}
	return found
}

func announcesFeed(link html.Token) bool {
	kind, _, _ := strings.Cut(strings.ToLower(attribute(link, "type")), ";")
	switch strings.TrimSpace(kind) {
	case "application/rss+xml", "application/atom+xml":
	default:
		return false
	}
	return attribute(link, "href") != "" && slices.Contains(strings.Fields(strings.ToLower(attribute(link, "rel"))), "alternate")
}

func attribute(tag html.Token, name string) string {
	for _, a := range tag.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
