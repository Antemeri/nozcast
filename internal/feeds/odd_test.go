package feeds

import (
	"strings"
	"testing"
)

// Feeds in the wild are often a little broken; their episodes must not be lost.
func TestParseBrokenFeeds(t *testing.T) {
	const item = `<item><title>Un</title><guid>1</guid><enclosure url="https://h/1.mp3?a=1&amp;b=2" type="audio/mpeg"/></item>`
	doc := func(inside string) string {
		return `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>Pod</title>` + inside + `</channel></rss>`
	}
	for name, body := range map[string]string{
		"byte order mark":         "\xef\xbb\xbf" + doc(item),
		"blank lines first":       "\n\n  " + doc(item),
		"control character":       doc(strings.Replace(item, "Un", "U\x0bn\x00", 1)),
		"bare ampersand":          doc(strings.Replace(item, "Un", "Un & deux", 1)),
		"bare ampersand in a URL": doc(strings.Replace(item, "&amp;", "&", 1)),
		"HTML entities":           doc(strings.Replace(item, "Un", "Un&nbsp;&eacute;t&eacute;", 1)),
		"invalid UTF-8":           doc(strings.Replace(item, "Un", "\xe9t\xe9", 1)),
		"unknown namespace":       doc(strings.Replace(item, "</item>", "<foo:bar>x</foo:bar></item>", 1)),
		"no version":              strings.Replace(doc(item), ` version="2.0"`, "", 1),
		"wrong declared encoding": strings.Replace(doc(item), "UTF-8", "utf8", 1),
	} {
		t.Run(name, func(t *testing.T) {
			feed, err := Parse([]byte(body))
			if err != nil || len(feed.Episodes) != 1 {
				t.Fatalf("Parse() = %d episodes, %v, want 1", len(feed.Episodes), err)
			}
			if e := feed.Episodes[0]; e.Identity != "1" || e.EnclosureURL != "https://h/1.mp3?a=1&b=2" || e.Title == "" {
				t.Errorf("episode = %+v", e)
			}
		})
	}
}

// A feed cut in the middle must be refused: it would look as if episodes had gone.
func TestParseRefusesATruncatedFeed(t *testing.T) {
	body := `<rss version="2.0"><channel><title>Pod</title><item><title>Un</title><guid>1</guid><enclosure url="https://h/1.mp3" type="audio/mpeg"/></item><item><title>De`
	if feed, err := Parse([]byte(body)); err == nil {
		t.Errorf("Parse() = %d episodes, want an error", len(feed.Episodes))
	}
}
