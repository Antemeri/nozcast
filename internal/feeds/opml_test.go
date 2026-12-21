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
    <outline type="rss" text="4 quarts d&amp;apos;heure" title="4 quarts d&amp;apos;heure" xmlUrl="https://x.example/4" description="L&amp;apos;info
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
		{Title: "4 quarts d'heure", FeedURL: "https://x.example/4", Description: "L'info\nen bref"},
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
	if len(got) != 2 || got[0].Title != in[0].Title || got[0].FeedURL != in[0].FeedURL || got[0].Description != in[0].Description || got[1].FeedURL != in[1].FeedURL {
		t.Errorf("round-trip = %+v, want %+v", got, in)
	}
}
