package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
{"collectionName":"Nouveau Podcast","artistName":"Une Autrice","feedUrl":"https://feeds.example/nouveau","artworkUrl100":"%[1]s/cover.jpg"},
{"collectionName":"Déjà Là","artistName":"Quelqu'un","feedUrl":"https://feeds.example/deja"},
{"collectionName":"En Pause","feedUrl":"https://feeds.example/pause"},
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
			fmt.Fprint(w, `{"feed":{"results":[
{"id":"11","name":"Nouveau Podcast","artistName":"Une Autrice","artworkUrl100":"https://is1-ssl.mzstatic.com/a/100x100bb.png","genres":[{"name":"Histoire"}],"url":"https://podcasts.apple.com/fr/podcast/x/id11"},
{"id":"12","name":"Pod","artistName":"Radio","genres":[{"name":"Actualités"}]}]}}`)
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
		case "/page.html":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<p>not a picture</p>")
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

// result finds a result of a search by its title.
func result(t *testing.T, got map[string]any, title string) map[string]any {
	t.Helper()
	list, ok := got["results"].([]any)
	if !ok {
		t.Fatalf("results = %v, want a list", got["results"])
	}
	for _, r := range list {
		if r := r.(map[string]any); r["title"] == title {
			return r
		}
	}
	t.Fatalf("no result %q in %v", title, list)
	return nil
}

func TestDirectoryFindsNewPodcastsInTheOrderOfTheDirectory(t *testing.T) {
	f := newFixture(t)
	got := f.call("GET", "/directory?q=pod", "", 200)
	if names := titles(got["results"]); names != "Nouveau Podcast,Déjà Là,En Pause" {
		t.Fatalf("results = %s, want the podcasts with a feed, in the order of the directory", names)
	}
	nouveau := result(t, got, "Nouveau Podcast")
	if nouveau["author"] != "Une Autrice" || nouveau["feed_url"] != "https://feeds.example/nouveau" {
		t.Errorf("result = %v", nouveau)
	}
	if nouveau["podcast_id"] != nil || nouveau["paused"] != nil {
		t.Errorf("a podcast that is not followed has no podcast_id nor paused: %v", nouveau)
	}
	if result(t, got, "En Pause")["author"] != nil || result(t, got, "Déjà Là")["image_url"] != nil {
		t.Errorf("what the directory does not know is left out: %v", got)
	}

	// The picture is asked from this server, with the same token: the app never goes to the directory.
	image, _ := nouveau["image_url"].(string)
	if want := "/api/v1/directory/image?u=" + url.QueryEscape(f.dir.srv.URL+"/cover.jpg"); image != want {
		t.Fatalf("image_url = %q, want %q", image, want)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, httptest.NewRequest("GET", image, nil))
	if w.Code != 200 || w.Body.String() != "JPEG" || w.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(w.Header().Get("Cache-Control"), "private") {
		t.Errorf("picture = %d %q %v", w.Code, w.Body, w.Header())
	}

	// The same words are not searched again for a while.
	f.call("GET", "/directory?q=POD", "", 200)
	if f.dir.hits.Load() != 1 {
		t.Errorf("directory searches = %d, want 1", f.dir.hits.Load())
	}
}

func TestDirectoryTellsWhichPodcastsAreAlreadyFollowed(t *testing.T) {
	f := newFixture(t)
	saved, err := f.lib.DB.SavePodcast(t.Context(), podcast("https://feeds.example/deja", "Déjà Là"), nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got := f.call("GET", "/directory?q=pod", "", 200)
	deja := result(t, got, "Déjà Là")
	if deja["podcast_id"] != float64(saved.PodcastID) || deja["paused"] != false || deja["subscribed"] != true {
		t.Errorf("followed podcast = %v, want its id and paused false", deja)
	}
	if nouveau := result(t, got, "Nouveau Podcast"); nouveau["podcast_id"] != nil {
		t.Errorf("another podcast has the id of the followed one: %v", nouveau)
	}
}

func TestDirectoryTellsWhichPodcastsAreAlreadyKnownButNotSubscribed(t *testing.T) {
	f := newFixture(t)
	if _, err := f.lib.DB.AddUnsubscribed(t.Context(), podcast("https://feeds.example/pause", "En Pause"), time.Now()); err != nil {
		t.Fatal(err)
	}
	known, err := f.lib.DB.PodcastByFeedURL(t.Context(), "https://feeds.example/pause")
	if err != nil {
		t.Fatal(err)
	}
	pause := result(t, f.call("GET", "/directory?q=pod", "", 200), "En Pause")
	if pause["podcast_id"] != float64(known.ID) || pause["paused"] != true || pause["subscribed"] != false {
		t.Errorf("paused podcast = %v, want its id and paused true", pause)
	}
}

func TestDirectoryWithNothingFoundAnswersWithAnEmptyList(t *testing.T) {
	f := newFixture(t)
	f.dir.answer(200, `{"results":[{"collectionName":"Sans flux","artistName":"X"}]}`)
	got := f.call("GET", "/directory?q=rien", "", 200)
	if list, ok := got["results"].([]any); !ok || len(list) != 0 {
		t.Errorf("results = %#v, want an empty list and not null", got["results"])
	}
	// Under two letters the directory is not asked at all, as in the web page.
	f.call("GET", "/directory?q=a", "", 200)
	if f.dir.hits.Load() != 1 {
		t.Errorf("directory searches = %d, want 1", f.dir.hits.Load())
	}
}

func TestDirectoryNeedsWordsToSearch(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/directory", "/directory?q=", "/directory?q=%20%20", "/directory?podcast=pod"} {
		if got := f.call("GET", path, "", 400); got["error"] == "" {
			t.Errorf("%s: no reason given", path)
		}
	}
	if f.dir.hits.Load() != 0 {
		t.Errorf("directory searches = %d, want 0", f.dir.hits.Load())
	}
}

func TestDirectoryThatDoesNotAnswerIsABadGateway(t *testing.T) {
	f := newFixture(t)
	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"server error":      {500, "oops"},
		"unreadable answer": {200, "<html>not json"},
	} {
		f.dir.answer(answer.status, answer.body)
		got := f.call("GET", "/directory?q="+url.QueryEscape(name), "", http.StatusBadGateway)
		if text, _ := got["error"].(string); text == "" || strings.Contains(text, name) {
			t.Errorf("%s: error = %q, which must not repeat the words searched", name, text)
		}
	}
	// Once the directory is back, the failure was not remembered.
	f.dir.answer(200, `{"results":[{"collectionName":"Revenu","feedUrl":"https://feeds.example/revenu"}]}`)
	if names := titles(f.call("GET", "/directory?q=server+error", "", 200)["results"]); names != "Revenu" {
		t.Errorf("results = %s", names)
	}
}

func TestDirectoryPicturesComeFromTheDirectoryOnly(t *testing.T) {
	f := newFixture(t)
	for _, address := range []string{
		"https://evil.example/cover.jpg",
		"http://169.254.169.254/latest/meta-data",
		"http://localhost:8080/api/v1/status",
		"file:///etc/passwd",
		"https://user:pass@is1-ssl.mzstatic.com/cover.jpg", // an address with a password
		"http://is1-ssl.mzstatic.com/cover.jpg",            // not https
		"https://mzstatic.com.evil.example/cover.jpg",
		"",
	} {
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/directory/image?u="+url.QueryEscape(address), nil))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) || w.Header().Get("Content-Type") != "application/json" {
			t.Errorf("picture at %q = %d %s %v, want 400 with an error", address, w.Code, w.Body, w.Header())
		}
	}
	f.call("GET", "/directory/image", "", 400)
	// A picture the directory does not give is a failure of the directory.
	f.call("GET", "/directory/image?u="+url.QueryEscape(f.dir.srv.URL+"/missing.jpg"), "", http.StatusBadGateway)
	f.call("GET", "/directory/image?u="+url.QueryEscape(f.dir.srv.URL+"/page.html"), "", http.StatusBadGateway)
}

func TestExploreGivesTheChartsWithWhatIsAlreadySubscribed(t *testing.T) {
	f := newFixture(t)
	got := f.call("GET", "/explore", "", 200)
	if got["country"] != "fr" || len(got["countries"].([]any)) != 1 || len(got["categories"].([]any)) < 15 || got["category"] != "" {
		t.Errorf("explore = country %v, countries %v, category %v", got["country"], got["countries"], got["category"])
	}
	list := got["podcasts"].([]any)
	if titles(list) != "Nouveau Podcast,Pod" {
		t.Fatalf("podcasts = %v", titles(list))
	}
	first, second := list[0].(map[string]any), list[1].(map[string]any)
	if first["rank"] != float64(1) || first["feed_url"] != "https://feeds.example/nouveau" || first["author"] != "Une Autrice" ||
		!strings.HasPrefix(first["image_url"].(string), "/api/v1/directory/image?u=") || first["genres"].([]any)[0] != "Histoire" {
		t.Errorf("first = %v", first)
	}
	if _, known := first["podcast_id"]; known {
		t.Errorf("a podcast that is not in the library has an id: %v", first)
	}
	if second["podcast_id"] == nil || second["subscribed"] != true {
		t.Errorf("second = %v, want the podcast of the library, subscribed", second)
	}
}

func TestExploreByCategoryAndEpisodes(t *testing.T) {
	f := newFixture(t)
	cat := f.call("GET", "/explore?category=1487", "", 200)
	if cat["category"] != "1487" || titles(cat["podcasts"]) != "Nouveau Podcast" {
		t.Errorf("category chart = %v", cat)
	}
	eps := f.call("GET", "/explore/episodes", "", 200)
	list := eps["episodes"].([]any)
	if len(list) != 1 {
		t.Fatalf("episodes = %v", eps)
	}
	e := list[0].(map[string]any)
	if e["title"] != "Un grand épisode" || e["show"] != "Nouveau Podcast" || e["feed_url"] != "https://feeds.example/nouveau" || e["rank"] != float64(1) ||
		e["page_url"] != "https://podcasts.apple.com/fr/podcast/x/id11?i=900" {
		t.Errorf("episode = %v", e)
	}
}

func TestExploreRefusesWhatIsNotAChart(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/explore?country=zz", "/explore?category=9999", "/explore?category=../x", "/explore/episodes?country=fr/x"} {
		f.call("GET", path, "", 400)
	}
	if n := f.dir.charts.Load(); n != 0 {
		t.Errorf("Apple was asked %d times for charts that do not exist", n)
	}
}

func TestExploreIsForTheAdministratorAndFailsAsABadGateway(t *testing.T) {
	f := newFixture(t)
	f.user = f.member
	f.call("GET", "/explore", "", 403)
	f.call("GET", "/explore/episodes", "", 403)
	f.user = f.admin
	f.deny = true
	f.call("GET", "/explore", "", 401)
	f.deny = false

	// Apple does not answer.
	down := newFixture(t)
	down.dir.srv.Close()
	down.call("GET", "/explore", "", 502)
}

func TestPreviewLetsYouListenWithoutSubscribing(t *testing.T) {
	f := newFixture(t)
	feed := f.feeds.URL + "/feed"
	body := fmt.Sprintf(`{"feed_url":%q}`, feed)
	got := f.call("POST", "/explore/preview", body, 200)
	id := int64(got["id"].(float64))
	if got["discovery"] != true || got["subscribed"] != false || got["title"] != "Neuf" {
		t.Errorf("preview = %v, want a discovery that is not subscribed", got)
	}
	// The same call again gives the same podcast and asks nobody.
	if again := f.call("POST", "/explore/preview", body, 200); int64(again["id"].(float64)) != id {
		t.Errorf("second preview = %v", again)
	}

	// It is not in the library...
	for _, p := range f.call("GET", "/podcasts", "", 200)["podcasts"].([]any) {
		if int64(p.(map[string]any)["id"].(float64)) == id {
			t.Errorf("the preview is in the list of the podcasts")
		}
	}
	if list := f.call("GET", "/episodes", "", 200)["episodes"].([]any); strings.Contains(titles(list), "Un") {
		t.Errorf("episodes of the library = %v", titles(list))
	}
	// ...but its page and its episodes are there, and can be played from their host.
	pod := f.call("GET", f.path("/podcasts/%d", id), "", 200)
	if pod["discovery"] != true {
		t.Errorf("podcast = %v", pod)
	}
	eps := f.call("GET", f.path("/episodes?podcast_id=%d", id), "", 200)["episodes"].([]any)
	if len(eps) != 1 || eps[0].(map[string]any)["audio_url"] == nil || eps[0].(map[string]any)["state"] == "downloaded" {
		t.Errorf("episodes of the preview = %v", eps)
	}
	// Subscribing brings it into the library.
	f.call("POST", "/podcasts", body, 200)
	after := f.call("GET", f.path("/podcasts/%d", id), "", 200)
	if after["discovery"] != false || after["subscribed"] != true {
		t.Errorf("after subscribing: %v", after)
	}
}

func TestPreviewRefusesWhatIsNotAFeedAddressAndMembers(t *testing.T) {
	f := newFixture(t)
	f.call("POST", "/explore/preview", `{"feed_url":"ftp://x.example/a"}`, 400)
	f.call("POST", "/explore/preview", `{}`, 400)
	f.user = f.member
	f.call("POST", "/explore/preview", fmt.Sprintf(`{"feed_url":%q}`, f.feeds.URL+"/feed"), 403)
}

func TestAPodcastWhoseFeedFailsTellsSince(t *testing.T) {
	f := newFixture(t)
	got := f.call("GET", "/podcasts/1", "", 200)
	if _, has := got["failing_since"]; has {
		t.Errorf("a podcast that is well has failing_since: %v", got)
	}
	since := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	if err := f.lib.DB.MarkFetchFailed(t.Context(), 1, "unexpected HTTP status 404 Not Found", since.Add(time.Hour), since); err != nil {
		t.Fatal(err)
	}
	got = f.call("GET", "/podcasts/1", "", 200)
	if got["failing_since"] != "2026-12-10T08:00:00Z" || got["last_error"] == "" {
		t.Errorf("podcast = %v, want failing_since 2026-12-10T08:00:00Z", got)
	}
}
