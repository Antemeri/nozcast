package feeds

import (
	"slices"
	"strings"
	"testing"
)

func TestAnnouncedFindsTheFeedsOfAPage(t *testing.T) {
	const page = "https://phare.example/podcast/"
	tests := []struct {
		name, html string
		want       []string
	}{
		{"one feed", `<html><head><link rel="alternate" type="application/rss+xml" title="Pod" href="https://feeds.example/pod"></head>`, []string{"https://feeds.example/pod"}},
		{"in the order of the page", `<link rel="alternate" type="application/rss+xml" href="/articles"><link rel=alternate type=application/atom+xml href=episodes>`,
			[]string{"https://phare.example/articles", "https://phare.example/podcast/episodes"}},
		{"whatever the case and the other words", `<LINK REL="Home ALTERNATE" TYPE="Application/RSS+XML; charset=utf-8" HREF=" /feed ">`, []string{"https://phare.example/feed"}},
		{"from the base of the page", `<head><base href="https://cdn.example/a/"><link rel="alternate" type="application/rss+xml" href="feed">`, []string{"https://cdn.example/a/feed"}},
		{"each one once, and never the page itself", `<link rel="alternate" type="application/rss+xml" href="/feed"><link rel="alternate" type="application/rss+xml" href="/feed#top">
			<link rel="alternate" type="application/rss+xml" href="https://phare.example/podcast/">`, []string{"https://phare.example/feed"}},
		{"only the addresses of the web", `<link rel="alternate" type="application/rss+xml" href="feed://phare.example/a"><link rel="alternate" type="application/rss+xml" href="javascript:alert(1)"><link rel="alternate" type="application/rss+xml">`, nil},
		{"not the other links", `<link rel="stylesheet" href="/a.css"><link rel="alternate" hreflang="en" href="/en"><link rel="alternate" type="application/json+oembed" href="/o"><a rel="alternate" type="application/rss+xml" href="/b">flux</a>`, nil},
		{"not what is written in a script or in a comment", `<script>'<link rel="alternate" type="application/rss+xml" href="/a">'</script><!-- <link rel="alternate" type="application/rss+xml" href="/b"> -->`, nil},
		{"not in the text of the page, that anyone may write", `<head></head><body><p><link rel="alternate" type="application/rss+xml" href="/c"></p>`, nil},
		{"nothing in a feed or in rubbish", "\x00\xff<rss version=\"2.0\"><channel><title>Pod</title></channel></rss>", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Announced([]byte(tt.html), page); !slices.Equal(got, tt.want) {
				t.Errorf("Announced() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAnnouncedStopsAfterAFewFeeds(t *testing.T) {
	html := strings.Repeat(`<link rel="alternate" type="application/rss+xml" href="/x">`, 3)
	for _, c := range "abcdefgh" {
		html += `<link rel="alternate" type="application/rss+xml" href="/` + string(c) + `">`
	}
	if got := Announced([]byte(html), "https://phare.example/"); len(got) != 5 || got[0] != "https://phare.example/x" || got[4] != "https://phare.example/d" {
		t.Errorf("Announced() = %q, want the first five", got)
	}
}
