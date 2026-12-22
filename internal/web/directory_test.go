package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// fakeDirectory stands for the podcast directory, and counts the searches it gets.
type fakeDirectory struct {
	srv    *httptest.Server
	hits   atomic.Int32
	charts atomic.Int32 // requests for charts

	mu     sync.Mutex
	pod    string // the feed of the podcast 77
	status int
	body   string // %[1]s is the address of the fake directory
}

func newFakeDirectory(t *testing.T) *fakeDirectory {
	t.Helper()
	d := &fakeDirectory{status: 200, body: `{"results":[
{"collectionName":"Nouveau Podcast","artistName":"Une Autrice","feedUrl":"https://feeds.example/nouveau","artworkUrl100":"%[1]s/cover.jpg","primaryGenreName":"Histoire","trackCount":12,"releaseDate":"2026-12-10T05:00:00Z"},
{"collectionName":"Déjà Là","artistName":"Quelqu'un","feedUrl":"https://feeds.example/deja"},
{"collectionName":"Sans flux public","artistName":"Personne"}]}`}
	d.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			d.hits.Add(1)
			d.mu.Lock()
			status, body := d.status, fmt.Sprintf(d.body, "http://"+r.Host)
			d.mu.Unlock()
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		case "/marketing/api/v2/fr/podcasts/top/100/podcasts.json":
			d.charts.Add(1)
			fmt.Fprintf(w, `{"feed":{"results":[
{"id":"11","name":"Nouveau Podcast","artistName":"Une Autrice","artworkUrl100":"%s/cover.jpg","genres":[{"name":"Histoire"}],"url":"https://podcasts.apple.com/fr/podcast/x/id11"},
{"id":"12","name":"Pod","artistName":"Radio","genres":[{"name":"Actualités"}]}]}}`, "http://"+r.Host)
		case "/fr/rss/toppodcasts/limit=50/genre=1487/json":
			d.charts.Add(1)
			fmt.Fprint(w, `{"feed":{"entry":[{"im:name":{"label":"Nouveau Podcast"},"id":{"attributes":{"im:id":"11"}},"im:artist":{"label":"Une Autrice"},"category":{"attributes":{"label":"Histoire"}}}]}}`)
		case "/marketing/api/v2/fr/podcasts/top/50/podcast-episodes.json":
			d.charts.Add(1)
			fmt.Fprint(w, `{"feed":{"results":[{"id":"900","name":"Un grand épisode","artistName":"Une Autrice","url":"https://podcasts.apple.com/fr/podcast/x/id11?i=900"}]}}`)
		case "/lookup":
			fmt.Fprintf(w, `{"results":[{"collectionId":11,"collectionName":"Nouveau Podcast","feedUrl":"https://feeds.example/nouveau"},{"collectionId":12,"collectionName":"Pod","feedUrl":"https://h.example/rss"},{"collectionId":77,"collectionName":"L'Heure du Phare","feedUrl":%q}]}`, d.feedOf77())
		case "/cover.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			fmt.Fprint(w, "JPEG")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(d.srv.Close)
	return d
}

// knows makes the podcast of the page /id77 of the directory the one of the feed.
func (d *fakeDirectory) knows(feed string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pod = feed
}

func (d *fakeDirectory) feedOf77() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.pod
}

func (d *fakeDirectory) answer(status int, body string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status, d.body = status, body
}

func TestSearchOffersTheDirectoryOnceTheLibraryHasAnswered(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	known, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://feeds.example/deja", Title: "Déjà Là"}, nil, time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC))
	v.check(err)

	page := v.get("/chercher?q=pod", 200)
	has(t, page, "Dans ta bibliothèque", "Pod &lt;b&gt;", `id="directory"`, `hx-trigger="load"`, "q=pod&amp;annuaire=1", "Recherche dans l'annuaire")
	hasNot(t, page, "Nouveau Podcast")
	if v.dir.hits.Load() != 0 {
		t.Fatalf("directory searches = %d: the page must not wait for the directory", v.dir.hits.Load())
	}

	page = v.get("/chercher?q=pod&annuaire=1", 200)
	has(t, page, "Nouveaux podcasts", "Nouveau Podcast", "Une Autrice", "Histoire", "12 épisodes",
		`name="adresse" value="https://feeds.example/nouveau"`, `aria-label="S'abonner à Nouveau Podcast"`,
		"/annuaire/image?u=", "Déjà Là", fmt.Sprintf(`href="/podcasts/%d"`, known.PodcastID), "annuaire Apple Podcasts", "Pod &lt;b&gt;")
	hasNot(t, page, "Sans flux public", `hx-trigger="load"`, `value="https://feeds.example/deja"`)
	if v.dir.hits.Load() != 1 {
		t.Errorf("directory searches = %d, want 1", v.dir.hits.Load())
	}
}

func TestSearchDoesNotAskTheDirectoryForTooLittle(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	for _, path := range []string{"/chercher", "/chercher?q=p&annuaire=1", "/chercher?q=+&annuaire=1"} {
		hasNot(t, v.get(path, 200), `id="directory"`, "Nouveaux podcasts")
	}
	if v.dir.hits.Load() != 0 {
		t.Errorf("directory searches = %d, want 0", v.dir.hits.Load())
	}
	has(t, v.get("/chercher", 200), "Trouve de nouveaux podcasts", `href="/podcasts/ajouter"`)
}

func TestSearchSaysWhatTheDirectoryCouldNotDo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.dir.answer(500, "oops")
	has(t, v.get("/chercher?q=histoire&annuaire=1", 200), "L'annuaire ne répond pas pour le moment", `role="alert"`, `href="/podcasts/ajouter"`)
	v.dir.answer(200, `{"results":[]}`)
	has(t, v.get("/chercher?q=rienrien&annuaire=1", 200), "Aucun podcast trouvé", `href="/podcasts/ajouter"`)
}

func TestSubscribingFromAResult(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feeds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<rss version="2.0"><channel><title>Nouveau Podcast</title><item><title>E</title><guid>g</guid><enclosure url="https://h/1.mp3" type="audio/mpeg"/></item></channel></rss>`)
	}))
	t.Cleanup(feeds.Close)
	status, to := v.post("/podcasts/ajouter", url.Values{"adresse": {feeds.URL}}, "/chercher?q=nouveau")
	if status != http.StatusSeeOther || to != "/podcasts/3" {
		t.Fatalf("subscribe = %d %s", status, to)
	}
	v.dir.answer(200, fmt.Sprintf(`{"results":[{"collectionName":"Nouveau Podcast","artistName":"X","feedUrl":%q}]}`, feeds.URL))
	has(t, v.get("/chercher?q=nouveau&annuaire=1", 200), "Abonné", `href="/podcasts/3"`)

	// Known but not subscribed: the result offers to subscribe, not a link to the library.
	v.check(v.lib.DB.Unsubscribe(t.Context(), 3))
	page := v.get("/chercher?q=nouveau&annuaire=1", 200)
	has(t, page, `aria-label="S'abonner à Nouveau Podcast"`)
	hasNot(t, page, `>Abonné</a>`)
}

func TestDirectoryPicturesComeThroughThisServer(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	w := v.send(httptest.NewRequest("GET", "/annuaire/image?u="+url.QueryEscape(v.dir.srv.URL+"/cover.jpg"), nil))
	if w.Code != 200 || w.Body.String() != "JPEG" || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("picture = %d %q %v", w.Code, w.Body, w.Header())
	}
	for _, bad := range []string{"", "https://evil.example/a.jpg", "file:///etc/passwd", v.dir.srv.URL + "/absent.jpg"} {
		if w := v.send(httptest.NewRequest("GET", "/annuaire/image?u="+url.QueryEscape(bad), nil)); w.Code != 404 {
			t.Errorf("picture %q = %d, want 404", bad, w.Code)
		}
	}
}

func TestExplorePageShowsTheChartWithWhatIsAlreadySubscribed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	_, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, nil, time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC))
	v.check(err)

	page := v.get("/explorer", 200)
	has(t, page, "Explorer", "Populaires", "Nouveau Podcast", "Une Autrice", "Histoire",
		`name="adresse" value="https://feeds.example/nouveau"`, `aria-label="S'abonner à Nouveau Podcast"`,
		"/annuaire/image?u=", `href="/explorer?categorie=1487"`, `href="/explorer"`, `href="/podcasts/`, "Abonné")
	hasNot(t, page, `value="https://h.example/rss"`) // already there: no button to subscribe again
	// The page links to Explore from the menu.
	has(t, page, `href="/explorer" data-section="explore"`)

	// The episodes are asked for after the page, like the directory is in a search.
	has(t, page, `hx-get="/explorer?episodes=1"`, `hx-trigger="load"`)
	hasNot(t, page, "Un grand épisode")
	eps := v.get("/explorer?episodes=1", 200)
	has(t, eps, "Épisodes du moment", "Un grand épisode", "Nouveau Podcast", `href="https://podcasts.apple.com/fr/podcast/x/id11?i=900"`, `value="https://feeds.example/nouveau"`)
	hasNot(t, eps, `hx-trigger="load"`)
}

func TestExploreByCategoryHasNoChartOfEpisodes(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	page := v.get("/explorer?categorie=1487", 200)
	has(t, page, "Nouveau Podcast", "Histoire")
	hasNot(t, page, "Épisodes du moment", `hx-get="/explorer?episodes=1"`)
	v.get("/explorer?categorie=9999", 404)
	v.get("/explorer?pays=zz", 404)
}

func TestExploreSaysWhenTheDirectoryDoesNotAnswer(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.dir.srv.Close()
	has(t, v.get("/explorer", 200), "Les classements ne sont pas disponibles pour le moment")
}

func TestExploreIsForTheAdministrator(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	v.logInAs("bob")
	v.get("/explorer", 403)
	hasNot(t, v.get("/", 200), "/explorer")
	if n := v.dir.charts.Load(); n != 0 {
		t.Errorf("Apple was asked %d times for a member", n)
	}
}

func TestExploreIsReachableFromSearchOnSmallScreens(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	has(t, v.get("/chercher", 200), `href="/explorer"`, "Explorer les classements")
}

// previewHost is a fake host of one feed with one episode.
func previewHost(t *testing.T) string {
	t.Helper()
	feeds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<rss version="2.0"><channel><title>Podcast à voir</title><item><title>Un épisode à écouter</title><guid>g</guid><enclosure url="https://h.example/1.mp3" type="audio/mpeg"/></item></channel></rss>`)
	}))
	t.Cleanup(feeds.Close)
	return feeds.URL
}

func TestPreviewOpensThePodcastWithoutSubscribing(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feed := previewHost(t)
	status, to := v.post("/explorer/apercu", url.Values{"adresse": {feed}}, "/explorer")
	if status != http.StatusSeeOther || to != "/podcasts/3" {
		t.Fatalf("preview = %d %s, want the page of the new podcast", status, to)
	}
	page := v.get("/podcasts/3", 200)
	has(t, page, "Podcast à voir", "Aperçu", "Un épisode à écouter", `data-downloaded="false"`, "S'abonner", "n'est pas dans ta bibliothèque")
	hasNot(t, page, "Pas abonné", "Télécharger")

	// It stays out of the library, the home page and the search.
	for _, path := range []string{"/bibliotheque", "/", "/chercher?q=podcast+%C3%A0+voir", "/chercher?q=%C3%A9pisode+%C3%A0+%C3%A9couter"} {
		hasNot(t, v.get(path, 200), "Podcast à voir", "Un épisode à écouter")
	}
	// Subscribing brings it in.
	v.do("/podcasts/3/abonner", url.Values{}, "/podcasts/3")
	has(t, v.get("/bibliotheque", 200), "Podcast à voir")
	hasNot(t, v.get("/podcasts/3", 200), "n'est pas dans ta bibliothèque")
}

func TestAnEpisodeStartedInAPreviewCanBeResumed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.post("/explorer/apercu", url.Values{"adresse": {previewHost(t)}}, "/explorer")
	eps, err := v.lib.DB.ListEpisodes(t.Context(), 3)
	v.check(err)
	_, err = v.lib.SaveProgress(v.asFirst(), store.Listening{EpisodeID: eps[0].ID, Position: 40, Duration: 100})
	v.check(err)
	has(t, v.get("/", 200), "Un épisode à écouter")
}

func TestExploreLinksToThePreviewsAndOffersToOpenNewPodcasts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	page := v.get("/explorer", 200)
	// A podcast of the chart that is not known: a button that opens its preview, and one that subscribes.
	has(t, page, `action="/explorer/apercu"`, `name="adresse" value="https://feeds.example/nouveau"`, `aria-label="Voir Nouveau Podcast"`)

	// The same podcast once it was previewed: its title leads to its page, and it can still be subscribed to.
	_, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://feeds.example/nouveau", Title: "Nouveau Podcast", Discovery: true}, nil, time.Now())
	v.check(err)
	page = v.get("/explorer", 200)
	has(t, page, `href="/podcasts/3"`, `aria-label="S'abonner à Nouveau Podcast"`)
	hasNot(t, page, `aria-label="Voir Nouveau Podcast"`)
}

func TestPreviewIsForTheAdministratorAndNeedsAFeedAddress(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	if status, to := v.post("/explorer/apercu", url.Values{"adresse": {"ftp://x.example/a"}}, "/explorer"); status != http.StatusSeeOther || to != "/explorer" {
		t.Errorf("an address that is not http(s): %d %s, want to go back to the page with the error", status, to)
	}
	if all, _ := v.lib.DB.ListPodcasts(t.Context()); len(all) != 2 {
		t.Errorf("podcasts = %d, want the 2 of the fixture", len(all))
	}
	v.addMember("bob")
	v.logInAs("bob")
	if status, _ := v.post("/explorer/apercu", url.Values{"adresse": {previewHost(t)}}, "/explorer"); status != http.StatusForbidden {
		t.Errorf("a member opened a preview: %d", status)
	}
}
