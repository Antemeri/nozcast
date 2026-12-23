// Package i18n translates the web interface into the supported languages.
//
// Each language has a catalog of messages (fr.json, en.json): a flat JSON object
// from a key to a text. A text is a fmt format: %s takes the arguments in order,
// %[2]s takes the second one, which lets a language reorder them. Numbers are
// written by the translator, so a message uses %s for them too. A key
// with a plural has two forms, "key.one" and "key.other".
//
// The site offers every language that has a catalog. Three keys describe the
// language itself: "language.name" is its name in the settings, "number.thousands"
// separates the thousands, and "plural.zero" is the form that zero takes, "one" or
// "other". docs/translating.md says how to add a language.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Default is the language of someone whose language is not known or not supported.
const Default = "en"

//go:embed *.json
var files embed.FS

var catalogs = func() map[string]map[string]string {
	all := map[string]map[string]string{}
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		panic(err) // the pattern is ours
	}
	for _, name := range names {
		lang := strings.TrimSuffix(name, ".json")
		data, err := files.ReadFile(name)
		if err != nil {
			panic(err) // the file is embedded
		}
		messages := map[string]string{}
		if err := json.Unmarshal(data, &messages); err != nil {
			panic(fmt.Sprintf("i18n: %s.json: %v", lang, err))
		}
		all[lang] = messages
	}
	return all
}()

// Supported lists the languages of the interface, one for each catalog, sorted.
var Supported = slices.Sorted(maps.Keys(catalogs))

// Language is a language someone can choose: its code and its own name.
type Language struct{ Code, Name string }

// Languages returns the languages of the interface, in the order of Supported.
func Languages() []Language {
	all := make([]Language, len(Supported))
	for i, lang := range Supported {
		all[i] = Language{Code: lang, Name: raw(lang, "language.name")}
	}
	return all
}

// Valid reports whether lang is one of the supported languages.
func Valid(lang string) bool { return slices.Contains(Supported, lang) }

// Keys returns the keys of the catalog of a language, sorted.
func Keys(lang string) []string {
	keys := make([]string, 0, len(catalogs[lang]))
	for k := range catalogs[lang] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// raw returns the text of a key, as written in the catalog.
func raw(lang, key string) string { return catalogs[lang][key] }

// Negotiate returns the supported language that an Accept-Language header prefers,
// or "" when it names none of them.
func Negotiate(header string) string {
	best, bestQ := "", 0.0
	for _, item := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(item), ";")
		q := 1.0
		if params != "" {
			name, value, ok := strings.Cut(strings.TrimSpace(params), "=")
			if !ok || strings.TrimSpace(name) != "q" {
				continue
			}
			var err error
			if q, err = strconv.ParseFloat(strings.TrimSpace(value), 64); err != nil {
				continue
			}
		}
		primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		if q > bestQ && Valid(primary) {
			best, bestQ = primary, q
		}
	}
	return best
}

// Translator writes the messages of one language.
type Translator struct {
	lang     string
	messages map[string]string
}

// New returns the translator of a language; an unknown one gets English.
func New(lang string) *Translator {
	if !Valid(lang) {
		lang = Default
	}
	return &Translator{lang: lang, messages: catalogs[lang]}
}

// Lang returns the language of the translator.
func (t *Translator) Lang() string { return t.lang }

// T returns the message of a key, with its arguments. A key that is not in the
// catalog is returned as it is, so that the page shows what is missing.
func (t *Translator) T(key string, args ...any) string {
	text, ok := t.messages[key]
	if !ok {
		return key
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, t.localize(args)...)
}

// localize writes the integers among the arguments the way the language does, with
// their thousands separated. This is why a message uses %s for a number, never %d.
// A year or an identifier is passed as a string to stay as it is.
func (t *Translator) localize(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		switch n := a.(type) {
		case int:
			out[i] = t.Number(n)
		case int64:
			out[i] = t.Number(int(n))
		default:
			out[i] = a
		}
	}
	return out
}

// N returns the message of a key in the singular or plural form that fits n.
// The first argument of the message is n, written with its thousands separated
// (so the message uses %s for it), the others follow.
func (t *Translator) N(key string, n int, args ...any) string {
	form := ".other"
	if t.isOne(n) {
		form = ".one"
	}
	return t.T(key+form, append([]any{t.Number(n)}, args...)...)
}

// isOne tells whether n takes the singular: only 1 in English, 0 and 1 in French.
func (t *Translator) isOne(n int) bool {
	return n == 1 || n == 0 && t.messages["plural.zero"] == "one"
}

// Number writes an integer with its thousands separated, the way the language does it.
func (t *Translator) Number(n int) string {
	sep := t.messages["number.thousands"]
	digits := strconv.Itoa(max(n, -n)) // n = minint cannot happen here
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + sep + digits[i:]
	}
	if n < 0 {
		digits = "-" + digits
	}
	return digits
}
