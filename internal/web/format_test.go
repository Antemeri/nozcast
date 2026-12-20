package web

import (
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
)

func TestSanitize(t *testing.T) {
	for in, want := range map[string]string{
		"<p class='x'>Un <b>gras</b> &amp; <i>beau</i></p>":           "<p>Un <strong>gras</strong> &amp; <em>beau</em></p>",
		"a<script>alert(1)</script><style>b{}</style>c":               "ac",
		"<img src=x onerror=alert(1)>texte":                           "texte",
		"<div><h1>Titre</h1></div>":                                   "<h3>Titre</h3>",
		`<a href="https://a.example/?x=1&y=2" onclick="z">lien</a>`:   `<a href="https://a.example/?x=1&amp;y=2" target="_blank" rel="noopener noreferrer nofollow">lien</a>`,
		`<a href="javascript:alert(1)">non</a>`:                       "non",
		`<a href=" JaVaScRiPt:alert(1)">non</a>`:                      "non",
		`<a href="data:text/html,x">non</a><a>rien</a>`:               "nonrien",
		"ligne 1\nligne 2 <b>et</b> suite\n":                          "ligne 1<br>ligne 2 <strong>et</strong> suite",
		"<p>déjà</p>\n<p>mis en page</p>":                             "<p>déjà</p>\n<p>mis en page</p>",
		"&lt;script&gt;alert(1)&lt;/script&gt;":                       "&lt;script&gt;alert(1)&lt;/script&gt;",
		"<svg><a href='javascript:x'><script>alert(1)</script></svg>": "",
		"<p>pas fermé": "<p>pas fermé</p>",
		"":             "",
	} {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormats(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	fr, en := i18n.New("fr"), i18n.New("en")
	for got, want := range map[string]string{
		formatDay(fr, now.Add(-time.Hour), now):                               "Aujourd'hui",
		formatDay(fr, now.AddDate(0, 0, -1), now):                             "Hier",
		formatDay(fr, time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local), now):    "1er août",
		formatDay(fr, time.Date(2024, 2, 29, 12, 0, 0, 0, time.Local), now):   "29 févr. 2024",
		formatDay(fr, time.Time{}, now):                                       "Date inconnue",
		formatMoment(fr, now, now):                                            "aujourd'hui à 12:00",
		formatMoment(fr, time.Date(2026, 8, 1, 14, 5, 0, 0, time.Local), now): "1er août à 14:05",
		formatMoment(fr, time.Time{}, now):                                    "jamais",
		formatDuration(0):                                                     "",
		formatDuration(20):                                                    "1 min",
		formatDuration(3599):                                                  "1 h 00",
		formatDuration(6720):                                                  "1 h 52",
		formatSize(fr, 140_000_000):                                           "140,0 Mo",
		formatSize(fr, 5_250_000_000):                                         "5,2 Go",
		formatSize(fr, 0):                                                     "0 ko",
		greeting(fr, now):                                                     "Bonjour",
		greeting(fr, now.Add(9*time.Hour)):                                    "Bonsoir",
		initials("2 heures de route"):                                         "2h",
		initials("L'Heure du Phare"):                                          "He",
		initials("!?"):                                                        "?",
		plainText("<p>Un deux</p><p>trois</p>", 7):                            "Un deux…",

		formatDay(en, now.Add(-time.Hour), now):                               "Today",
		formatDay(en, now.AddDate(0, 0, -1), now):                             "Yesterday",
		formatDay(en, time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local), now):    "Aug 1",
		formatDay(en, time.Date(2024, 2, 29, 12, 0, 0, 0, time.Local), now):   "Feb 29, 2024",
		formatDay(en, time.Time{}, now):                                       "Unknown date",
		formatMoment(en, now, now):                                            "today at 12:00 PM",
		formatMoment(en, time.Date(2026, 8, 1, 14, 5, 0, 0, time.Local), now): "Aug 1 at 2:05 PM",
		formatMoment(en, time.Time{}, now):                                    "never",
		formatSize(en, 140_000_000):                                           "140.0 MB",
		formatSize(en, 5_250_000_000):                                         "5.2 GB",
		formatSize(en, 0):                                                     "0 kB",
		greeting(en, now):                                                     "Hello",
		greeting(en, now.Add(9*time.Hour)):                                    "Good evening",
	} {
		if strings.TrimSpace(got) != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestNumberingAndRules(t *testing.T) {
	season, number := 2, 14
	e := store.Episode{Season: &season, Number: &number}
	if got := numbering(i18n.New("fr"), e); got != "S2 · É14" {
		t.Errorf("fr numbering %q", got)
	}
	if got := numbering(i18n.New("en"), e); got != "S2 · E14" {
		t.Errorf("en numbering %q", got)
	}
	rule := store.Rule{Kind: store.RuleBracket, Value: "NBA"}
	if got := ruleLabel(i18n.New("fr"), rule); got != "Titres qui commencent par [NBA]" {
		t.Errorf("fr rule %q", got)
	}
	if got := ruleLabel(i18n.New("en"), rule); got != "Titles that start with [NBA]" {
		t.Errorf("en rule %q", got)
	}
}

func TestFormatEpisodeNotesClickableTimestamps(t *testing.T) {
	ep := store.EpisodeView{
		PodcastTitle: "L'Heure du Phare",
		Download: store.Download{
			Episode: store.Episode{
				ID: 7, PodcastID: 3, Title: "Tempête", DurationSeconds: 4000,
				EnclosureURL: "https://example.org/ep.mp3",
				Description: `<p>00:05 Intro, (12:34) Débat, 1:05:30 Fin.</p>` +
					`<p>Ne pas toucher : 10:30 AM, 99:00, <a href="https://example.org/12:34">02:00</a>, v1.2:30, 01:02:03:04.</p>` +
					`<script>alert(1)</script>`,
			},
		},
	}
	got := string(formatEpisodeNotes(i18n.New("fr"), ep))
	for _, want := range []string{
		`class="stamp-inline"`,
		`data-play="7"`,
		`data-at="5"`,
		`data-at="754"`,
		`data-at="3930"`,
		`aria-label="Écouter à partir de 12:34"`,
		`>00:05</button>`,
		`>12:34</button>`,
		`>1:05:30</button>`,
		`>02:00</a>`,
		`10:30 AM`,
		`99:00`,
		`v1.2:30`,
		`01:02:03:04`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("notes missing %q in:\n%s", want, got)
		}
	}
	for _, forbidden := range []string{`data-at="630"`, `data-at="5940"`, `data-at="120"`, `<script`} {
		if strings.Contains(got, forbidden) {
			t.Errorf("notes unexpectedly contains %q in:\n%s", forbidden, got)
		}
	}

	// Unplayable episodes must keep plain text without clickable buttons.
	ep.Episode.EnclosureURL = ""
	if plain := string(formatEpisodeNotes(i18n.New("en"), ep)); strings.Contains(plain, "<button") {
		t.Errorf("unplayable episode produced buttons: %s", plain)
	}
}
