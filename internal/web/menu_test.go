package web

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// places returns what a part of a page links to, by section of the menu.
func places(t *testing.T, page, start, end string) map[string]string {
	t.Helper()
	_, part, found := strings.Cut(page, start)
	if !found {
		t.Fatalf("the page has no %s", start)
	}
	part, _, _ = strings.Cut(part, end)
	all := map[string]string{}
	for _, m := range regexp.MustCompile(`<a href="([^"]*)"[^>]*data-section="([^"]*)"`).FindAllStringSubmatch(part, -1) {
		all[m[2]] = m[1]
	}
	return all
}

func TestTheMenuLeadsEverywhere(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	want := map[string]string{
		"home": "/", "inbox": "/boite", "search": "/chercher", "explore": "/explorer", "library": "/bibliotheque", "queue": "/file", "playlists": "/playlists",
		"folders": "/dossiers", "bookmarks": "/signets", "history": "/historique", "stats": "/statistiques", "downloads": "/telechargements", "settings": "/reglages",
	}
	check := func(who string) {
		t.Helper()
		page := v.get("/", 200)
		for _, menu := range []struct{ name, start, end string }{{"column", `<nav id="nav"`, "</nav>"}, {"sheet of the phone", `<dialog id="menu"`, "</dialog>"}} {
			if got := places(t, page, menu.start, menu.end); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s, %s = %v, want %v", who, menu.name, got, want)
			}
		}
	}
	check("the administrator")
	delete(want, "explore")
	delete(want, "downloads")
	v.logInAs("bob")
	check("a member")
}

func TestTheMenuShowsWhereEachPageIs(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.post("/playlists", url.Values{"nom": {"Route"}}, "/playlists")
	v.post("/dossiers", url.Values{"nom": {"Mer"}}, "/dossiers")
	for path, want := range map[string]string{
		"/": "home", "/boite": "inbox", "/chercher": "search", "/explorer": "explore", "/bibliotheque": "library", "/podcasts/1": "library", "/podcasts/ajouter": "library",
		fmt.Sprint("/episodes/", v.ids["Archivé"]): "library", "/file": "queue", "/playlists": "playlists", "/playlists/1": "playlists", "/dossiers": "folders", "/dossiers/1": "folders",
		"/signets": "bookmarks", "/historique": "history", "/statistiques": "stats", "/telechargements": "downloads", "/reglages": "settings", "/systeme": "settings", "/utilisateurs": "settings",
	} {
		page := v.get(path, 200)
		m := regexp.MustCompile(`<span id="section" data-name="([^"]*)"`).FindStringSubmatch(page)
		if m == nil || m[1] != want {
			t.Errorf("%s is in %v of the menu, want %s", path, m, want)
		}
		if _, there := places(t, page, `<nav id="nav"`, "</nav>")[want]; !there {
			t.Errorf("%s: the menu has no entry %s", path, want)
		}
	}
}

// The bar of a phone has room for four places: the others are behind its last button.
func TestTheBarOfThePhoneHasFourPlacesAndTheMenu(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	_, nav, _ := strings.Cut(v.get("/", 200), `<nav id="nav"`)
	nav, _, _ = strings.Cut(nav, "</nav>")
	var bar []string
	for _, m := range regexp.MustCompile(`<a href="[^"]*" data-section="([^"]*)">`).FindAllStringSubmatch(nav, -1) { // the others are "wide-only"
		bar = append(bar, m[1])
	}
	if want := []string{"home", "search", "library", "queue"}; !slices.Equal(bar, want) {
		t.Errorf("bar = %v, want %v", bar, want)
	}
	has(t, nav, `data-do="menu"`, `aria-haspopup="dialog"`)
}

func TestTheIconsOfTheMenuExist(t *testing.T) {
	sprite, err := staticFiles.ReadFile("static/icons.svg")
	if err != nil {
		t.Fatal(err)
	}
	v := newVisitor(t)
	v.signUp()
	used := regexp.MustCompile(`icons\.svg#([a-z-]+)"`).FindAllStringSubmatch(v.get("/", 200), -1)
	if len(used) < 26 {
		t.Fatalf("only %d icons found: the search is broken", len(used))
	}
	for _, m := range used {
		if !bytes.Contains(sprite, fmt.Appendf(nil, `id="%s"`, m[1])) {
			t.Errorf("unknown icon %s", m[1])
		}
	}
}

// What the menu holds is not repeated at the top of the library.
func TestTheLibraryIsAboutPodcasts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	_, page, _ := strings.Cut(v.get("/bibliotheque", 200), `<main id="page"`)
	page, _, _ = strings.Cut(page, "</main>")
	has(t, page, `href="/podcasts/ajouter"`)
	hasNot(t, page, `href="/boite"`, `href="/historique"`, `href="/signets"`, `href="/playlists"`)
}
