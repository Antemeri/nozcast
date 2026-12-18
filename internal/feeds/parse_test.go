package feeds

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func parse(t *testing.T, body string) Feed {
	t.Helper()
	f, err := Parse([]byte(body))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	return f
}

// rss wraps items in a minimal feed.
func rss(items string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>T</title>` + items + `</channel></rss>`
}

func byTitle(t *testing.T, f Feed, title string) store.Episode {
	t.Helper()
	for _, e := range f.Episodes {
		if e.Title == title {
			return e
		}
	}
	t.Fatalf("no episode %q in %+v", title, f.Episodes)
	return store.Episode{}
}

func TestParseRealFeed(t *testing.T) {
	body, err := os.ReadFile("testdata/phare.xml")
	if err != nil {
		t.Fatal(err)
	}
	f := parse(t, string(body))

	wantPodcast := store.Podcast{
		Title: "L'Heure du Phare", Description: "<p>Texte raccourci.</p>", Author: "Radio Phare",
		Link: "https://podcasts.example.org/l-heure-du-phare", Language: "fr",
		ImageURL: "https://assets.example.org/shows/show-0001/cover.jpeg",
	}
	if f.Podcast != wantPodcast {
		t.Errorf("podcast = %+v\nwant %+v", f.Podcast, wantPodcast)
	}
	if len(f.Episodes) != 4 || len(f.Skipped) != 0 {
		t.Fatalf("got %d episodes, skipped %v, want 4 and none", len(f.Episodes), f.Skipped)
	}

	want := store.Episode{
		Identity: "5d1e7a90c2b84f3e9a6b1c07", GUID: "5d1e7a90c2b84f3e9a6b1c07",
		Title:           "Ouessant : à la veille de l’automatisation du phare",
		Description:     "<p>Texte raccourci.</p>",
		Link:            "https://podcasts.example.org/l-heure-du-phare/episodes/ouessant-a-la-veille-de-lautomatisation-du-phare",
		PublishedAt:     time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC),
		DurationSeconds: 23*60 + 54, Type: "full",
		ImageURL:        "https://assets.example.org/shows/show-0001/ep-0001.jpeg",
		EnclosureURL:    "https://media.example.org/p/open/s/show-0001/e/5d1e7a90c2b84f3e9a6b1c07/media.mp3",
		EnclosureType:   "audio/mpeg",
		EnclosureLength: 57375125,
	}
	got := byTitle(t, f, want.Title)
	if !got.PublishedAt.Equal(want.PublishedAt) {
		t.Errorf("PublishedAt = %v, want %v", got.PublishedAt, want.PublishedAt)
	}
	got.PublishedAt = want.PublishedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("episode = %+v\nwant %+v", got, want)
	}

	if e := byTitle(t, f, "Votez pour L'Heure du Phare aux Trophées du podcast 💌"); e.Type != "trailer" {
		t.Errorf("Type = %q, want trailer", e.Type)
	}
	e := byTitle(t, f, "REDIFF : Éloïse, la chanteuse bretonne qui bouscule la pop")
	if e.Season == nil || *e.Season != 605493 || e.Number != nil {
		t.Errorf("season = %v, number = %v, want 605493 and unknown", e.Season, e.Number)
	}
}

func TestParseWithoutGUIDUsesEnclosureURL(t *testing.T) {
	f := parse(t, rss(`
<item><title>A</title><enclosure url="https://x.example/a.mp3" type="audio/mpeg"/></item>
<item><title>B</title><enclosure url="https://x.example/b.mp3" type="audio/mpeg"/></item>`))

	a, b := byTitle(t, f, "A"), byTitle(t, f, "B")
	// SHA-256 of the URL: this value must never change, or every episode would be downloaded again.
	if want := "sha256:" + sha256A; a.Identity != want {
		t.Errorf("identity = %q, want %q", a.Identity, want)
	}
	if a.Identity == b.Identity {
		t.Errorf("A and B share the identity %q", a.Identity)
	}
	if a.GUID != "" {
		t.Errorf("GUID = %q, want empty", a.GUID)
	}
}

func TestParseSkipsEntriesWithoutAudio(t *testing.T) {
	f := parse(t, rss(`
<item><title>Article</title><guid>1</guid></item>
<item><title>Image</title><guid>2</guid><enclosure url="https://x.example/i.jpg" type="image/jpeg"/></item>
<item><title>Audio</title><guid>3</guid><enclosure url="https://x.example/a.mp3" type="audio/mpeg"/></item>`))

	if len(f.Episodes) != 1 || f.Episodes[0].Title != "Audio" {
		t.Errorf("episodes = %+v, want Audio only", f.Episodes)
	}
	if len(f.Skipped) != 2 || !strings.Contains(f.Skipped[0], "Article") || !strings.Contains(f.Skipped[1], "Image") {
		t.Errorf("skipped = %v, want Article and Image", f.Skipped)
	}
}

func TestParseChoosesAudioEnclosure(t *testing.T) {
	tests := []struct{ name, enclosures, want string }{
		{"after an image", `<enclosure url="https://x.example/i.jpg" type="image/jpeg"/><enclosure url="https://x.example/a.mp3" type="audio/mpeg"/>`, "https://x.example/a.mp3"},
		{"wrong type but audio extension", `<enclosure url="https://x.example/a.MP3?token=1" type="text/html"/>`, "https://x.example/a.MP3?token=1"},
		{"no type and no extension", `<enclosure url="https://x.example/download?id=3"/>`, "https://x.example/download?id=3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := parse(t, rss(`<item><title>E</title><guid>1</guid>`+tt.enclosures+`</item>`))
			if len(f.Episodes) != 1 || f.Episodes[0].EnclosureURL != tt.want {
				t.Errorf("episodes = %+v, want enclosure %s", f.Episodes, tt.want)
			}
		})
	}
}

func TestParseUnreadableDateKeepsEpisode(t *testing.T) {
	f := parse(t, rss(`<item><title>E</title><guid>1</guid><pubDate>hier soir</pubDate><enclosure url="https://x.example/a.mp3" type="audio/mpeg"/></item>`))
	if len(f.Episodes) != 1 || !f.Episodes[0].PublishedAt.IsZero() {
		t.Errorf("episodes = %+v, want one episode without date", f.Episodes)
	}
}

func TestParseReusedGUIDKeepsBothEpisodes(t *testing.T) {
	older := `<item><title>Ancien</title><guid>same</guid><pubDate>Mon, 01 Jan 2024 00:00:00 GMT</pubDate><enclosure url="https://x.example/old.mp3" type="audio/mpeg"/></item>`
	newer := `<item><title>Nouveau</title><guid>same</guid><pubDate>Tue, 02 Jan 2024 00:00:00 GMT</pubDate><enclosure url="https://x.example/new.mp3" type="audio/mpeg"/></item>`

	f := parse(t, rss(newer+older))
	if len(f.Episodes) != 2 {
		t.Fatalf("got %d episodes, want 2", len(f.Episodes))
	}
	// The older one keeps the GUID: it may already be downloaded under it.
	if e := byTitle(t, f, "Ancien"); e.Identity != "same" {
		t.Errorf("older identity = %q, want the GUID", e.Identity)
	}
	if e := byTitle(t, f, "Nouveau"); !strings.HasPrefix(e.Identity, "sha256:") {
		t.Errorf("newer identity = %q, want a hash of its URL", e.Identity)
	}
}

func TestParseExactDuplicateKeptOnce(t *testing.T) {
	item := `<item><title>E</title><guid>1</guid><enclosure url="https://x.example/a.mp3" type="audio/mpeg"/></item>`
	if f := parse(t, rss(item+item)); len(f.Episodes) != 1 {
		t.Errorf("got %d episodes, want 1", len(f.Episodes))
	}
}

func TestParseLatin1Feed(t *testing.T) {
	// \xe9 is "é" in ISO-8859-1.
	body := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss version=\"2.0\"><channel><title>Caf\xe9</title></channel></rss>"
	if f := parse(t, body); f.Podcast.Title != "Café" {
		t.Errorf("title = %q, want Café", f.Podcast.Title)
	}
}

func TestParseDurations(t *testing.T) {
	tests := map[string]int{"23:54": 1434, "1:02:03": 3723, "3600": 3600, "90.7": 90, "": 0, "long": 0, "1:xx": 0, "-5": 0}
	for text, want := range tests {
		f := parse(t, rss(`<item><title>E</title><guid>1</guid><itunes:duration>`+text+`</itunes:duration><enclosure url="https://x.example/a.mp3" type="audio/mpeg"/></item>`))
		if got := f.Episodes; len(got) != 1 || got[0].DurationSeconds != want {
			t.Errorf("duration %q: episodes = %+v, want %d s", text, got, want)
		}
	}
}

func TestParseRejectsOtherDocuments(t *testing.T) {
	for _, body := range []string{"", "<!DOCTYPE html><html><body>404</body></html>"} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("Parse(%q) error = nil, want an error", body)
		}
	}
}

// sha256A is the output of: printf %s https://x.example/a.mp3 | sha256sum
const sha256A = "44c8e48e0633739c5e3ff761f8a5db732e99e477dd96f474352f5e73b6a39dca"

const podcastNamespace = `xmlns:podcast="https://podcastindex.org/namespace/1.0"`

func TestParseTakesTheChaptersAndTheBestTranscriptOfPodcasting20(t *testing.T) {
	body := `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" ` + podcastNamespace + `><channel><title>T</title>
<item><title>Complet</title><guid>g1</guid><enclosure url="https://h.example/1.mp3" type="audio/mpeg" length="5"/>
  <podcast:chapters url="https://h.example/1/chapters.json" type="application/json+chapters"/>
  <podcast:transcript url="https://h.example/1.html" type="text/html"/>
  <podcast:transcript url="https://h.example/1.srt" type="application/srt" rel="captions"/>
  <podcast:transcript url="https://h.example/1.vtt" type="text/vtt"/>
</item>
<item><title>Rien</title><guid>g2</guid><enclosure url="https://h.example/2.mp3" type="audio/mpeg" length="5"/></item>
<item><title>Seulement du texte</title><guid>g3</guid><enclosure url="https://h.example/3.mp3" type="audio/mpeg" length="5"/>
  <podcast:transcript url="https://h.example/3.txt" type="text/plain"/>
</item>
<item><title>Inutilisable</title><guid>g4</guid><enclosure url="https://h.example/4.mp3" type="audio/mpeg" length="5"/>
  <podcast:chapters url="  " type="application/json"/>
  <podcast:transcript url="https://h.example/4.pdf" type="application/pdf"/>
</item>
</channel></rss>`
	f := parse(t, body)

	full := byTitle(t, f, "Complet")
	if full.ChaptersURL != "https://h.example/1/chapters.json" {
		t.Errorf("chapters = %q", full.ChaptersURL)
	}
	if full.TranscriptURL != "https://h.example/1.vtt" || full.TranscriptType != "text/vtt" {
		t.Errorf("transcript = %q (%s), want the WebVTT one, which carries the times best", full.TranscriptURL, full.TranscriptType)
	}
	if none := byTitle(t, f, "Rien"); none.ChaptersURL != "" || none.TranscriptURL != "" || none.TranscriptType != "" {
		t.Errorf("an episode without them has %+v", none)
	}
	if text := byTitle(t, f, "Seulement du texte"); text.TranscriptURL != "https://h.example/3.txt" || text.TranscriptType != "text/plain" {
		t.Errorf("plain transcript = %q (%s)", text.TranscriptURL, text.TranscriptType)
	}
	if odd := byTitle(t, f, "Inutilisable"); odd.ChaptersURL != "" || odd.TranscriptURL != "" {
		t.Errorf("an empty address and a format nobody reads must be ignored: %+v", odd)
	}
}

func TestParseFindsTheNamespaceWhateverItsPrefix(t *testing.T) {
	body := `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:pc="https://podcastindex.org/namespace/1.0"><channel><title>T</title>
<item><title>Un</title><guid>g1</guid><enclosure url="https://h.example/1.mp3" type="audio/mpeg" length="5"/>
  <pc:chapters url="https://h.example/c.json" type="application/json"/></item></channel></rss>`
	if got := byTitle(t, parse(t, body), "Un").ChaptersURL; got != "https://h.example/c.json" {
		t.Errorf("chapters = %q", got)
	}
}
