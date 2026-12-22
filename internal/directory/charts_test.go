package directory

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// topPodcasts is what the charts of Apple answer: three shows, of which one has no public feed.
const topPodcasts = `{"feed":{"country":"fr","results":[
{"artistName":"Radio Phare","id":"11","name":"L'Heure du Phare","kind":"podcasts","artworkUrl100":"https://is1-ssl.mzstatic.com/a/100x100bb.png","genres":[{"genreId":"1489","name":"Actualités"},{"genreId":"1303","name":"Humour"}],"url":"https://podcasts.apple.com/fr/podcast/x/id11"},
{"artistName":"Les Veilleurs","id":"12","name":"Veille de nuit","kind":"podcasts","artworkUrl100":"https://is1-ssl.mzstatic.com/b/100x100bb.png","genres":[{"genreId":"1318","name":"Technologies"}],"url":"https://podcasts.apple.com/fr/podcast/y/id12"},
{"artistName":"Personne","id":"13","name":"Sans flux","kind":"podcasts","genres":[]}]}}`

const topEpisodes = `{"feed":{"results":[
{"artistName":"Radio Phare","id":"1000001","name":"Ce soir, la tempête","kind":"podcast-episodes","artworkUrl100":"https://is1-ssl.mzstatic.com/e/100x100bb.png","genres":[{"name":"Actualités"}],"url":"https://podcasts.apple.com/fr/podcast/ce-soir/id11?i=1000001"},
{"artistName":"Quelqu'un","id":"1000002","name":"Épisode orphelin","kind":"podcast-episodes","url":"https://podcasts.apple.com/fr/podcast/z/id99?i=1000002"},
{"artistName":"X","id":"1000003","name":"Sans adresse","kind":"podcast-episodes","url":"https://example.org/rien"}]}}`

// legacy is the chart of one category, in the older format that Apple still serves: with two entries,
// and with one, where the list becomes an object.
const legacy = `{"feed":{"entry":[
{"im:name":{"label":"Veille de nuit"},"im:image":[{"label":"https://is1-ssl.mzstatic.com/b/55x55bb.png"},{"label":"https://is1-ssl.mzstatic.com/b/170x170bb.png"}],"id":{"label":"https://podcasts.apple.com/fr/podcast/y/id12","attributes":{"im:id":"12"}},"im:artist":{"label":"Les Veilleurs"},"category":{"attributes":{"label":"Technologies"}},"link":{"attributes":{"href":"https://podcasts.apple.com/fr/podcast/y/id12"}}},
{"im:name":{"label":"Autre"},"id":{"attributes":{"im:id":"14"}},"im:artist":{"label":"Ailleurs"},"category":{"attributes":{"label":"Technologies"}}}]}}`

const legacyOne = `{"feed":{"entry":{"im:name":{"label":"Seul"},"id":{"attributes":{"im:id":"12"}},"im:artist":{"label":"Les Veilleurs"},"category":{"attributes":{"label":"Technologies"}}}}}`

const lookups = `{"resultCount":3,"results":[
{"collectionId":11,"collectionName":"L'Heure du Phare","feedUrl":"https://feeds.example/hdp"},
{"collectionId":12,"collectionName":"Veille de nuit","feedUrl":"https://feeds.example/veille"},
{"collectionId":14,"collectionName":"Autre","feedUrl":"ftp://feeds.example/odd"}]}`

type apple struct {
	srv  *httptest.Server
	mu   sync.Mutex
	hits map[string]int
	fail bool
	one  bool // the category chart has one entry only
	last []string
}

func newApple(t *testing.T) (*Client, *apple) {
	t.Helper()
	a := &apple{hits: map[string]int{}}
	a.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		kind := "other"
		body := ""
		switch {
		case strings.HasSuffix(r.URL.Path, "/podcasts/top/100/podcasts.json"):
			kind, body = "top", topPodcasts
		case strings.HasSuffix(r.URL.Path, "/podcasts/top/50/podcast-episodes.json"):
			kind, body = "episodes", topEpisodes
		case strings.Contains(r.URL.Path, "/rss/toppodcasts/") && strings.HasSuffix(r.URL.Path, "/json"):
			kind, body = "genre", legacy
			if a.one {
				body = legacyOne
			}
		case r.URL.Path == "/lookup":
			kind, body = "lookup", lookups
			a.last = append(a.last, r.URL.RawQuery)
		}
		a.hits[kind]++
		if a.fail || body == "" {
			http.Error(w, "boum", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(a.srv.Close)
	return NewAt("Nozcast/test", a.srv.URL), a
}

func TestTopPodcastsAreRankedAndHaveTheirFeed(t *testing.T) {
	c, a := newApple(t)
	got, err := c.Top(t.Context(), "fr", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("Top() = %+v, want the two shows that have a public feed", got)
	}
	first := got[0]
	if first.Rank != 1 || first.Title != "L'Heure du Phare" || first.Author != "Radio Phare" || first.FeedURL != "https://feeds.example/hdp" ||
		first.ImageURL != "https://is1-ssl.mzstatic.com/a/100x100bb.png" || first.Page != "https://podcasts.apple.com/fr/podcast/x/id11" ||
		strings.Join(first.Genres, ",") != "Actualités,Humour" {
		t.Errorf("first = %+v", first)
	}
	if got[1].Rank != 2 || got[1].FeedURL != "https://feeds.example/veille" {
		t.Errorf("second = %+v: the rank is the one of the chart, so a show without feed leaves a gap only if it came before", got[1])
	}
	if a.hits["top"] != 1 || a.hits["lookup"] != 1 {
		t.Errorf("hits = %v, want one chart and one lookup", a.hits)
	}
	if q := a.last[0]; !strings.Contains(q, "id=11%2C12%2C13") && !strings.Contains(q, "id=11,12,13") {
		t.Errorf("lookup = %q, want the three ids at once", q)
	}
}

func TestTopOfACategoryUsesItsChart(t *testing.T) {
	c, a := newApple(t)
	got, err := c.Top(t.Context(), "fr", "1318")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Veille de nuit" || got[0].ImageURL != "https://is1-ssl.mzstatic.com/b/170x170bb.png" || got[0].Genres[0] != "Technologies" {
		t.Errorf("Top(1318) = %+v: the second show has a feed that cannot be used", got)
	}
	a.one = true
	one, err := NewAt("Nozcast/test", a.srv.URL).Top(t.Context(), "fr", "1318")
	if err != nil || len(one) != 1 || one[0].Title != "Seul" {
		t.Errorf("a chart with one entry = %+v, %v", one, err)
	}
}

func TestTopEpisodesComeWithTheirShow(t *testing.T) {
	c, _ := newApple(t)
	got, err := c.TopEpisodes(t.Context(), "fr")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("TopEpisodes() = %+v, want the one whose show has a feed", got)
	}
	e := got[0]
	if e.Rank != 1 || e.Title != "Ce soir, la tempête" || e.Show != "L'Heure du Phare" || e.FeedURL != "https://feeds.example/hdp" ||
		e.Page != "https://podcasts.apple.com/fr/podcast/ce-soir/id11?i=1000001" || e.ImageURL == "" {
		t.Errorf("episode = %+v", e)
	}
}

func TestChartsAreRememberedThenAskedForAgain(t *testing.T) {
	c, a := newApple(t)
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	for range 3 {
		if _, err := c.Top(t.Context(), "fr", ""); err != nil {
			t.Fatal(err)
		}
	}
	if a.hits["top"] != 1 || a.hits["lookup"] != 1 {
		t.Errorf("hits = %v, want the chart asked for once", a.hits)
	}
	now = now.Add(chartsKeep + time.Minute)
	if _, err := c.Top(t.Context(), "fr", ""); err != nil {
		t.Fatal(err)
	}
	if a.hits["top"] != 2 {
		t.Errorf("chart asked %d times, want it again after %v", a.hits["top"], chartsKeep)
	}
	if a.hits["lookup"] != 1 {
		t.Errorf("lookups = %d: the feeds of shows already known are not looked up again", a.hits["lookup"])
	}
}

func TestAnOldChartIsBetterThanNone(t *testing.T) {
	c, a := newApple(t)
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	if _, err := c.Top(t.Context(), "fr", ""); err != nil {
		t.Fatal(err)
	}
	a.fail = true
	now = now.Add(2 * chartsKeep)
	got, err := c.Top(t.Context(), "fr", "")
	if err != nil || len(got) != 2 {
		t.Errorf("with Apple down: %+v, %v, want the chart kept", got, err)
	}
	// Without anything kept, the failure shows.
	down := NewAt("Nozcast/test", a.srv.URL)
	if _, err := down.Top(t.Context(), "fr", ""); err == nil || !isUnavailable(err) {
		t.Errorf("error = %v, want ErrUnavailable", err)
	}
}

func TestOnlyKnownCountriesAndCategoriesAreAsked(t *testing.T) {
	c, a := newApple(t)
	for _, tc := range [][2]string{{"zz", ""}, {"fr", "9999"}, {"fr/../x", ""}, {"", ""}} {
		if _, err := c.Top(t.Context(), tc[0], tc[1]); err == nil {
			t.Errorf("Top(%q, %q) was asked for", tc[0], tc[1])
		}
	}
	if len(a.hits) != 0 {
		t.Errorf("Apple was asked %v for things that are not ours to ask", a.hits)
	}
	if got := c.Countries(); len(got) != 1 || got[0] != "fr" {
		t.Errorf("Countries() = %v, want fr by default", got)
	}
	if c.WithCountries("fr", "US", "z1", "fr").Countries()[1] != "us" || len(c.Countries()) != 2 {
		t.Error("countries are lower-cased, and the odd or repeated ones dropped")
	}
	if len(Genres) < 15 || Genres[0].Name == "" {
		t.Errorf("Genres = %v", Genres)
	}
}

func isUnavailable(err error) bool { return strings.Contains(err.Error(), ErrUnavailable.Error()) }

func TestFeedOfReadsThePagesOfApplePodcasts(t *testing.T) {
	for page, want := range map[string]string{
		"https://podcasts.apple.com/fr/podcast/l-heure-du-phare/id11": "country=fr&entity=podcast&id=11",
		"https://podcasts.apple.com/US/podcast/x/id11?i=1000700":      "country=us&entity=podcast&id=11", // an episode leads to its podcast
		"http://itunes.apple.com/podcast/id11":                        "country=fr&entity=podcast&id=11",
	} {
		c, a := newApple(t)
		feed, ok, err := c.FeedOf(t.Context(), page)
		if feed != "https://feeds.example/hdp" || !ok || err != nil {
			t.Errorf("FeedOf(%s) = %q, %v, %v", page, feed, ok, err)
		}
		if len(a.last) != 1 || a.last[0] != want {
			t.Errorf("FeedOf(%s) asked %q, want %q", page, a.last, want)
		}
	}
}

func TestFeedOfAsksNothingForAnotherAddress(t *testing.T) {
	c, a := newApple(t)
	for _, page := range []string{
		"", "phare", "https://feeds.example/id11", "https://podcasts.apple.com/fr/charts", "https://www.apple.com/fr/podcast/x/id11",
		"https://podcasts.apple.com.example.org/fr/podcast/x/id11", "https://example.org/?u=https://podcasts.apple.com/fr/podcast/x/id11", "ftp://podcasts.apple.com/fr/podcast/x/id11",
	} {
		if feed, ok, err := c.FeedOf(t.Context(), page); feed != "" || ok || err != nil {
			t.Errorf("FeedOf(%q) = %q, %v, %v, want nothing", page, feed, ok, err)
		}
	}
	if len(a.last) != 0 {
		t.Errorf("the directory was asked %q", a.last)
	}
}

func TestFeedOfTellsWhyThereIsNoFeed(t *testing.T) {
	c, a := newApple(t)
	for _, id := range []string{"14", "99"} { // one whose feed is not of the web, one that Apple does not know
		if feed, ok, err := c.FeedOf(t.Context(), "https://podcasts.apple.com/fr/podcast/x/id"+id); feed != "" || !ok || !errors.Is(err, ErrNoFeed) {
			t.Errorf("FeedOf(id%s) = %q, %v, %v, want ErrNoFeed", id, feed, ok, err)
		}
	}
	a.mu.Lock()
	a.fail = true
	a.mu.Unlock()
	if _, ok, err := c.FeedOf(t.Context(), "https://podcasts.apple.com/fr/podcast/x/id11"); !ok || !errors.Is(err, ErrUnavailable) {
		t.Errorf("FeedOf() of a directory that is down = %v, %v, want ErrUnavailable", ok, err)
	}
}
