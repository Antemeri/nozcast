package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// feedServer serves one made-up feed of three episodes at /feed.
func feedServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/site" {
			io.WriteString(w, `<!doctype html><title>Radio Phare</title><link rel="alternate" type="application/rss+xml" href="/feed">`)
			return
		}
		if r.URL.Path != "/feed" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
<title>L'Heure du Phare</title><itunes:author>Radio Phare</itunes:author><description>Des histoires de nuit.</description>
<item><title>Premier</title><guid>1</guid><pubDate>Mon, 01 Dec 2025 08:00:00 +0000</pubDate><enclosure url="https://h/1.mp3" type="audio/mpeg"/></item>
<item><title>Deuxième</title><guid>2</guid><pubDate>Mon, 08 Dec 2025 08:00:00 +0000</pubDate><enclosure url="https://h/2.mp3" type="audio/mpeg"/></item>
<item><title>Troisième</title><guid>3</guid><pubDate>Mon, 15 Dec 2025 08:00:00 +0000</pubDate><enclosure url="https://h/3.mp3" type="audio/mpeg"/></item>
</channel></rss>`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAnAddressIsConfirmedBeforeSubscribing(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feeds := feedServer(t)

	status, to := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/ajouter")
	if status != http.StatusSeeOther || to != "/podcasts/3/confirmer" {
		t.Fatalf("looking at a feed = %d %s, want the confirmation page of podcast 3", status, to)
	}
	// Reading the feed has not subscribed anyone, nor downloaded anything.
	p, err := v.lib.Podcast(t.Context(), 3)
	v.check(err)
	if p.Subscribed || !p.Discovery {
		t.Fatalf("podcast = subscribed %v, discovery %v: it should only be a preview", p.Subscribed, p.Discovery)
	}

	page := v.get(to, 200)
	has(t, page, "L'Heure du Phare", "Radio Phare", "Des histoires de nuit.", "3 épisodes", feeds.URL+"/feed",
		"Troisième", "Deuxième", "Premier", "C'est bien ce podcast ?", "Oui, s'abonner", `href="/podcasts/ajouter"`)
	hasNot(t, page, "Vous êtes abonné")
	if i, j := strings.Index(page, "Troisième"), strings.Index(page, "Premier"); i > j {
		t.Error("the latest episode must come first")
	}

	// The button of the page subscribes.
	has(t, v.do("/podcasts/ajouter", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/3"), "Vous êtes abonné", "3 épisodes dans le flux")
	if p, _ := v.lib.Podcast(t.Context(), 3); !p.Subscribed {
		t.Error("the podcast is not subscribed after the confirmation")
	}
}

func TestTheConfirmationPageHasEnglishToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	feeds := feedServer(t)
	_, to := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/ajouter")
	has(t, v.get(to, 200), "Is this the podcast you want?", "Yes, subscribe", "3 episodes", "Cancel")
}

func TestABadAddressIsRefusedBeforeTheConfirmation(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feeds := feedServer(t)

	_, page := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {"rien"}}, "/podcasts/ajouter")
	has(t, page, "doit commencer par http", `value="rien"`)
	_, page = v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {feeds.URL + "/non"}}, "/podcasts/ajouter")
	has(t, page, "pas pu être lu", "404")
}

func TestAPageThatPeopleShareLeadsToTheFeed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feeds := feedServer(t)
	v.dir.knows(feeds.URL + "/feed")
	has(t, v.get("/podcasts/ajouter", 200), "Apple Podcasts", "Adresse du podcast")

	for _, page := range []string{"https://podcasts.apple.com/fr/podcast/l-heure-du-phare/id77?i=1000", feeds.URL + "/site"} {
		status, to := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {page}}, "/podcasts/ajouter")
		if status != http.StatusSeeOther || to != "/podcasts/3/confirmer" {
			t.Fatalf("looking at %s = %d %s, want the confirmation page of podcast 3", page, status, to)
		}
		// What is subscribed to is the feed, and it is said.
		has(t, v.get(to, 200), "L'Heure du Phare", "<code>"+feeds.URL+"/feed</code>", "Oui, s'abonner")
	}
	v.do("/podcasts/ajouter", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/3")
	if status, to := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {feeds.URL + "/site"}}, "/podcasts/ajouter"); status != http.StatusSeeOther || to != "/podcasts/3" {
		t.Errorf("the page of a followed podcast = %d %s, want the podcast", status, to)
	}
	has(t, v.get("/podcasts/3", 200), "Vous êtes déjà abonné")
}

func TestAPageWithoutAFeedSaysWhy(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	_, page := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {"https://podcasts.apple.com/fr/podcast/x/id78"}}, "/podcasts/ajouter")
	has(t, page, "Apple Podcasts ne donne pas l'adresse du flux de ce podcast", `value="https://podcasts.apple.com/fr/podcast/x/id78"`)
	v.dir.srv.Close()
	_, page = v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {"https://podcasts.apple.com/fr/podcast/x/id79"}}, "/podcasts/ajouter")
	has(t, page, "Apple Podcasts ne répond pas")
}

func TestAPodcastYouFollowAlreadyGoesToItsPage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feeds := feedServer(t)
	v.do("/podcasts/ajouter", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/3")

	status, to := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/ajouter")
	if status != http.StatusSeeOther || to != "/podcasts/3" {
		t.Fatalf("a followed feed = %d %s, want its page", status, to)
	}
	has(t, v.get(to, 200), "Vous êtes déjà abonné")
	// Its confirmation page is of no use any more.
	if w := v.send(httptest.NewRequest("GET", "/podcasts/3/confirmer", nil)); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/podcasts/3" {
		t.Errorf("confirmation of a followed podcast = %d %s", w.Code, w.Header().Get("Location"))
	}
}

func TestMembersCannotConfirmAnAddress(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	v.logInAs("bob")
	if w := v.send(httptest.NewRequest("GET", "/podcasts/2/confirmer", nil)); w.Code != http.StatusForbidden {
		t.Errorf("GET confirmation = %d, want 403", w.Code)
	}
	if status, _ := v.post("/podcasts/ajouter/apercu", url.Values{"adresse": {"https://x.example/feed"}}, "/"); status != http.StatusForbidden {
		t.Errorf("POST preview = %d, want 403", status)
	}
}
