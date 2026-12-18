package web

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/i18n"
)

func TestThePageSpeaksTheLanguageOfTheBrowser(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	for _, c := range []struct{ header, lang, nav, settings string }{
		{"fr-FR,fr;q=0.9,en;q=0.8", "fr", "Accueil", "Réglages"},
		{"en-GB,en;q=0.9", "en", "Home", "Settings"},
		{"de-DE,de;q=0.9", "en", "Home", "Settings"}, // not translated: English
		{"", "en", "Home", "Settings"},
	} {
		v.headers["Accept-Language"] = c.header
		page := v.get("/", 200)
		has(t, page, `<html lang="`+c.lang+`">`, c.nav)
		if got := v.get("/reglages", 200); !strings.Contains(got, c.settings) {
			t.Errorf("Accept-Language %q: settings page does not have %q", c.header, c.settings)
		}
	}
}

func TestTheEnglishInterfaceHasNoFrenchLeftOnItsPages(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	french := regexp.MustCompile(`(?i)\b(épisodes?|téléchargements?|réglages|abonn[ée]s?|bibliothèque|accueil|chercher|enregistrer|supprimer|écouter|file d'attente)\b`)
	for _, path := range []string{"/", "/?liste=tous", "/podcasts/2/confirmer", "/bibliotheque", "/chercher?q=pod", "/explorer", "/file", "/playlists", "/telechargements", "/reglages", "/utilisateurs", "/podcasts/ajouter", "/podcasts/1", "/podcasts/1/modifier", "/podcasts/1/modifier?onglet=groupes", "/episodes/1", "/inconnu"} {
		status := 200
		if path == "/inconnu" {
			status = 404
		}
		page := v.get(path, status)
		body := page[strings.Index(page, "<body"):]
		// The titles and the descriptions come from the feed, in the language of the feed.
		body = regexp.MustCompile(`<script.*?</script>|<[^>]*>`).ReplaceAllString(body, " ") // only the words
		body = strings.ReplaceAll(body, "Archivé", "")
		if m := french.FindString(body); m != "" {
			i := strings.Index(body, m)
			t.Errorf("%s still has French (%q): …%s…", path, m, body[max(0, i-60):min(len(body), i+60)])
		}
	}
}

func TestTheChosenLanguageBeatsTheBrowser(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	has(t, v.get("/reglages", 200), "Automatic", "Save the language")

	got := v.do("/reglages/langue", url.Values{"langue": {"fr"}}, "/reglages")
	has(t, got, "Langue enregistrée.", `<html lang="fr">`, "Réglages", `<option value="fr" selected>`)
	has(t, v.get("/", 200), "Accueil") // the browser asked for English, the account chose French

	v.do("/reglages/langue", url.Values{"langue": {"en"}}, "/reglages")
	v.headers["Accept-Language"] = "fr"
	has(t, v.get("/", 200), `<html lang="en">`, "Home")

	v.do("/reglages/langue", url.Values{"langue": {""}}, "/reglages") // automatic again
	has(t, v.get("/", 200), `<html lang="fr">`, "Accueil")
}

func TestAnUnknownLanguageIsRefused(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	v.do("/reglages/langue", url.Values{"langue": {"fr"}}, "/reglages")

	status, _ := v.post("/reglages/langue", url.Values{"langue": {"klingon"}}, "/reglages")
	if status != 200 && status != 303 {
		t.Fatalf("status = %d", status)
	}
	u, err := v.people.UserByName(v.t.Context(), "alice")
	v.check(err)
	if u.Language != "fr" {
		t.Errorf("language after a refused choice = %q, want it to stay fr", u.Language)
	}
}

func TestEachAccountHasItsOwnLanguage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	v.do("/reglages/langue", url.Values{"langue": {"fr"}}, "/reglages")

	v.logInAs("bob")
	v.headers["Accept-Language"] = "en"
	has(t, v.get("/", 200), `<html lang="en">`)
	v.logInAs("alice")
	has(t, v.get("/", 200), `<html lang="fr">`)
}

func TestThePublicPagesAndTheManifestFollowTheBrowser(t *testing.T) {
	v := newVisitor(t)
	v.headers["Accept-Language"] = "en"
	has(t, v.get("/bienvenue", 200), "Welcome", "Create the account")
	v.headers["Accept-Language"] = "fr"
	has(t, v.get("/bienvenue", 200), "Bienvenue", "Créer le compte")

	v.headers["Accept-Language"] = "en"
	has(t, v.get("/manifest.webmanifest", 200), `"lang":"en"`)
	v.headers["Accept-Language"] = "fr"
	has(t, v.get("/manifest.webmanifest", 200), `"lang":"fr"`)
}

func TestMessagesAndErrorsComeInTheLanguageToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"

	got := v.do("/episodes/1/ecoute", url.Values{"ecoute": {"oui"}}, "/episodes/1")
	has(t, got, "Marked as played.")

	has(t, v.get("/inconnu", 404), "This page does not exist.")
	v.headers["Accept-Language"] = "fr"
	has(t, v.get("/inconnu", 404), "Cette page n'existe pas.")
}

func TestTheNumbersFollowTheLanguage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	has(t, v.get("/telechargements", 200), "1 episode downloaded")
	v.headers["Accept-Language"] = "fr"
	has(t, v.get("/telechargements", 200), "1 épisode téléchargé")
}

// Every message the pages ask for must be in every catalog: the page would show a bare key.
func TestEveryMessageTheCodeAsksForExists(t *testing.T) {
	var keys []string
	add := func(re *regexp.Regexp, dir, ext string) {
		files, err := filepath.Glob(filepath.Join(dir, "*"+ext))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				keys = append(keys, m[1])
			}
		}
	}
	inTemplates := regexp.MustCompile(`\{\{[^}]*?\b(?:t|n|h)\s+"([a-z0-9_.]+)"`)
	nested := regexp.MustCompile(`\((?:t|n|h)\s+"([a-z0-9_.]+)"`)
	inCode := regexp.MustCompile(`(?:\.T|\.N|userErr|tooLong)\("([a-z0-9_.]+)"`)
	for _, dir := range []string{"templates", "templates/shared"} {
		add(inTemplates, dir, ".html")
		add(nested, dir, ".html")
	}
	add(inCode, ".", ".go")
	if len(keys) < 200 {
		t.Fatalf("only %d messages found in the code: the search is broken", len(keys))
	}

	plural := regexp.MustCompile(`\b(?:n)\s+"([a-z0-9_.]+)"`)
	pluralKeys := map[string]bool{}
	add2 := func(dir string) {
		files, _ := filepath.Glob(filepath.Join(dir, "*.html"))
		files2, _ := filepath.Glob(filepath.Join(".", "*.go"))
		for _, f := range append(files, files2...) {
			b, _ := os.ReadFile(f)
			for _, m := range plural.FindAllStringSubmatch(string(b), -1) {
				pluralKeys[m[1]] = true
			}
			for _, m := range regexp.MustCompile(`\.N\("([a-z0-9_.]+)"`).FindAllStringSubmatch(string(b), -1) {
				pluralKeys[m[1]] = true
			}
		}
	}
	add2("templates")
	add2("templates/shared")

	for _, lang := range i18n.Supported {
		have := i18n.Keys(lang)
		for _, k := range keys {
			if pluralKeys[k] {
				for _, form := range []string{".one", ".other"} {
					if !slices.Contains(have, k+form) {
						t.Errorf("%s: no message %q", lang, k+form)
					}
				}
			} else if !slices.Contains(have, k) {
				t.Errorf("%s: no message %q", lang, k)
			}
		}
		for _, g := range directory.Genres {
			if !slices.Contains(have, "genre."+g.ID) {
				t.Errorf("%s: no name for the category %s (%s)", lang, g.ID, g.Name)
			}
		}
	}
}

// The script of the page asks for its messages by name too.
func TestEveryMessageTheScriptAsksForExists(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`say\("([a-z_.]+)"`).FindAllStringSubmatch(string(b), -1)
	if len(found) < 20 {
		t.Fatalf("only %d messages found in app.js: the search is broken", len(found))
	}
	for _, lang := range i18n.Supported {
		have := i18n.Keys(lang)
		for _, m := range found {
			if !slices.Contains(have, "js."+m[1]) {
				t.Errorf("%s: no message js.%s", lang, m[1])
			}
		}
	}
}
