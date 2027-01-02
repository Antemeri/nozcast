package i18n

import (
	"regexp"
	"slices"
	"testing"
)

func TestNegotiate(t *testing.T) {
	for header, want := range map[string]string{
		"":                                 "",
		"fr":                               "fr",
		"fr-FR,fr;q=0.9,en;q=0.8":          "fr",
		"en-US,en;q=0.9,fr;q=0.8":          "en",
		"de-DE,de;q=0.9,fr;q=0.5":          "fr",
		"de, es":                           "",
		"en;q=0.2, fr;q=0.9":               "fr",
		"FR-ca":                            "fr",
		"*":                                "",
		"fr;q=0, en":                       "en",
		"garbage;;;q==":                    "",
		"en-GB;q=0.8, fr-CH;q=0.8, de;q=1": "en", // same weight: the first one wins
	} {
		if got := Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestValid(t *testing.T) {
	for lang, want := range map[string]bool{"fr": true, "en": true, "": false, "de": false, "FR": false} {
		if got := Valid(lang); got != want {
			t.Errorf("Valid(%q) = %v, want %v", lang, got, want)
		}
	}
}

func TestTranslatorUsesItsLanguage(t *testing.T) {
	fr, en := New("fr"), New("en")
	if fr.Lang() != "fr" || en.Lang() != "en" {
		t.Fatalf("languages: %q %q", fr.Lang(), en.Lang())
	}
	if a, b := fr.T("nav.home"), en.T("nav.home"); a == b || a == "nav.home" || b == "nav.home" {
		t.Errorf("nav.home: %q and %q should be two different translations", a, b)
	}
}

func TestUnknownLanguageFallsBackToEnglish(t *testing.T) {
	if got, want := New("de").T("nav.home"), New("en").T("nav.home"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if New("").Lang() != "en" {
		t.Errorf("an empty language should be English")
	}
}

func TestMissingKeyIsVisible(t *testing.T) {
	if got := New("en").T("no.such.key"); got != "no.such.key" {
		t.Errorf("got %q", got)
	}
}

func sample(lang string) *Translator {
	return &Translator{lang: lang, messages: map[string]string{
		"args":             map[string]string{"en": "%[1]s has %[2]s episodes", "fr": "%[2]s épisodes pour %[1]s"}[lang],
		"episodes.one":     "%s " + map[string]string{"en": "episode", "fr": "épisode"}[lang],
		"episodes.other":   "%s " + map[string]string{"en": "episodes", "fr": "épisodes"}[lang],
		"number.thousands": raw(lang, "number.thousands"),
		"plural.zero":      raw(lang, "plural.zero"),
		"left.one":         "%[1]s day left for %[2]s",
		"left.other":       "%[1]s days left for %[2]s",
	}}
}

func TestArguments(t *testing.T) {
	if got := sample("en").T("args", "Radio Phare", 3); got != "Radio Phare has 3 episodes" {
		t.Errorf("got %q", got)
	}
	if got := sample("fr").T("args", "Radio Phare", 3); got != "3 épisodes pour Radio Phare" {
		t.Errorf("arguments must be usable in any order, got %q", got)
	}
}

func TestPlurals(t *testing.T) {
	for _, c := range []struct {
		lang string
		n    int
		want string
	}{
		{"en", 0, "0 episodes"}, {"en", 1, "1 episode"}, {"en", 2, "2 episodes"},
		{"fr", 0, "0 épisode"}, {"fr", 1, "1 épisode"}, {"fr", 2, "2 épisodes"}, {"fr", 1500, "1\u202f500 épisodes"}, {"en", 1500, "1,500 episodes"}, {"en", 1234567, "1,234,567 episodes"},
	} {
		if got := sample(c.lang).N("episodes", c.n); got != c.want {
			t.Errorf("%s N(%d) = %q, want %q", c.lang, c.n, got, c.want)
		}
	}
}

func TestNumberGroupsThousands(t *testing.T) {
	for _, c := range []struct {
		lang string
		n    int
		want string
	}{
		{"en", 0, "0"}, {"en", 999, "999"}, {"en", 1000, "1,000"}, {"en", -1234, "-1,234"},
		{"fr", 999, "999"}, {"fr", 1000, "1\u202f000"}, {"fr", 4600, "4\u202f600"}, {"fr", -1234, "-1\u202f234"},
	} {
		if got := New(c.lang).Number(c.n); got != c.want {
			t.Errorf("%s Number(%d) = %q, want %q", c.lang, c.n, got, c.want)
		}
	}
}

func TestNumbersInArgumentsAreGroupedAndStayStrings(t *testing.T) {
	m := &Translator{lang: "fr", messages: map[string]string{"k": "%[1]s, %[2]s, %[3]s", "number.thousands": "\u202f"}}
	if got := m.T("k", 4600, int64(1234567), "2024"); got != "4\u202f600, 1\u202f234\u202f567, 2024" {
		t.Errorf("got %q", got)
	}
}

func TestPluralWithMoreArguments(t *testing.T) {
	if got := sample("en").N("left", 2, "Phare"); got != "2 days left for Phare" {
		t.Errorf("got %q", got)
	}
}

// Each catalog says how its language is called and how it counts.
func TestEachCatalogDescribesItsLanguage(t *testing.T) {
	names := map[string]string{}
	for _, l := range Languages() {
		if l.Name == "" || names[l.Name] != "" {
			t.Errorf("%s: the name %q is empty or already the one of %q", l.Code, l.Name, names[l.Name])
		}
		names[l.Name] = l.Code
		if zero := raw(l.Code, "plural.zero"); zero != "one" && zero != "other" {
			t.Errorf("%s: plural.zero is %q, want one or other", l.Code, zero)
		}
	}
	if names["Français"] != "fr" || names["English"] != "en" || !Valid(Default) {
		t.Errorf("languages: %v", names)
	}
}

// The catalogs of the languages must say the same things: same keys, same placeholders.
func TestCatalogsAgree(t *testing.T) {
	placeholders := regexp.MustCompile(`%(\[\d+\])?[a-z]`)
	base := Keys("en")
	if len(base) == 0 {
		t.Fatal("the English catalog is empty")
	}
	for _, lang := range Supported {
		keys := Keys(lang)
		if !slices.Equal(keys, base) {
			for _, k := range base {
				if !slices.Contains(keys, k) {
					t.Errorf("%s misses %s", lang, k)
				}
			}
			for _, k := range keys {
				if !slices.Contains(base, k) {
					t.Errorf("%s has %s, which English does not", lang, k)
				}
			}
		}
		for _, k := range keys {
			a, b := placeholders.FindAllString(raw("en", k), -1), placeholders.FindAllString(raw(lang, k), -1)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				t.Errorf("%s: %s has the placeholders %v, English has %v", lang, k, b, a)
			}
			if raw(lang, k) == "" {
				t.Errorf("%s: %s is empty", lang, k)
			}
		}
	}
}

// A plural key needs both of its forms in every language.
func TestPluralFormsComeInPairs(t *testing.T) {
	for _, lang := range Supported {
		keys := Keys(lang)
		for _, k := range keys {
			switch {
			case len(k) > 4 && k[len(k)-4:] == ".one":
				if !slices.Contains(keys, k[:len(k)-4]+".other") {
					t.Errorf("%s: %s has no .other", lang, k)
				}
			case len(k) > 6 && k[len(k)-6:] == ".other":
				if !slices.Contains(keys, k[:len(k)-6]+".one") {
					t.Errorf("%s: %s has no .one", lang, k)
				}
			}
		}
	}
}

// See "Tone and words" in docs/translating.md.
func TestFrenchSaysVous(t *testing.T) {
	familiar := regexp.MustCompile(`(?i)(^|[^\pL])(tu|toi|ton|ta|tes|t')([^\pL]|$)|(?i)[^\pL]t'\pL`)
	for _, k := range Keys("fr") {
		if text := raw("fr", k); familiar.MatchString(text) {
			t.Errorf("%s: %s", k, text)
		}
	}
}
