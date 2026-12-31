package feeds

import (
	"reflect"
	"testing"
	"time"
)

func TestParseOPML(t *testing.T) {
	// The first two entries are written like Audiobookshelf 2.38 does, escaping everything twice.
	got, err := ParseOPML([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<opml version="1.0">
  <head><title>Audiobookshelf Podcast Subscriptions</title></head>
  <body>
    <outline type="rss" text="4 quarts d&amp;apos;heure" title="4 quarts d&amp;apos;heure" xmlUrl="https://x.example/4" htmlUrl="https://x.example/site?a=1&amp;amp;b=2" description="L&amp;apos;info
en bref "/>
    <outline type="rss" text="Profils" xmlUrl="https://x.example/flux?name=%22P%22&amp;amp;copy=1"/>
    <outline text="Dossier">
      <outline type="rss" text="Dans un dossier" xmlUrl=" https://x.example/nested?a=1&amp;copy=2 "/>
    </outline>
    <outline type="rss" text="En double" xmlUrl="https://x.example/4"/>
    <outline text="Simple note"/>
  </body>
</opml>`))
	if err != nil {
		t.Fatalf("ParseOPML() error = %v", err)
	}
	want := []Subscription{
		{Title: "4 quarts d'heure", FeedURL: "https://x.example/4", Link: "https://x.example/site?a=1&b=2", Description: "L'info\nen bref"},
		{Title: "Profils", FeedURL: "https://x.example/flux?name=%22P%22&copy=1"},
		{Title: "Dans un dossier", FeedURL: "https://x.example/nested?a=1&copy=2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseOPML() = %+v\nwant %+v", got, want)
	}
}

func TestParseOPMLRejectsOtherDocuments(t *testing.T) {
	for name, doc := range map[string]string{
		"empty": "", "feed": rss(""), "truncated": `<opml><body><outline xmlUrl="https://x.example/1"/>`,
		"no podcast": `<opml version="1.0"><body/></opml>`,
	} {
		if got, err := ParseOPML([]byte(doc)); err == nil {
			t.Errorf("%s: ParseOPML() = %v, want an error", name, got)
		}
	}
}

func TestParseOPMLKeepsOnlyWebAddressesAsWebsite(t *testing.T) {
	for _, htmlURL := range []string{"javascript:alert(1)", "data:text/html,hello", "ftp://example.com/", "/about", "example.com", "no website"} {
		got, err := ParseOPML([]byte(`<opml version="2.0"><body><outline type="rss" text="Pod" xmlUrl="https://example.com/rss" htmlUrl="` + htmlURL + `"/></body></opml>`))
		if err != nil {
			t.Fatalf("%s: ParseOPML() error = %v", htmlURL, err)
		}
		if len(got) != 1 || got[0].Link != "" {
			t.Errorf("%s: ParseOPML() = %+v, want the podcast without a website", htmlURL, got)
		}
	}
}

func TestWriteOPMLRoundTrip(t *testing.T) {
	in := []Subscription{
		{Title: "L'Heure du Phare", FeedURL: "https://example.com/phare.xml", Link: "https://example.com", Description: "Chroniques & récits"},
		{Title: "Cap Nord", FeedURL: "https://example.org/nord.xml?a=1&b=2"},
	}
	raw, err := WriteOPML("Nozcast", in, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("WriteOPML() error = %v", err)
	}
	got, err := ParseOPML(raw)
	if err != nil {
		t.Fatalf("ParseOPML(WriteOPML) error = %v\n%s", err, raw)
	}
	if !reflect.DeepEqual(got, in) {
		t.Errorf("round-trip = %+v, want %+v", got, in)
	}
}
