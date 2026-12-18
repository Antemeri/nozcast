package web

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/Antemeri/nozcast/internal/i18n"
)

type languageKey struct{}

// withLanguage returns a context that carries the language of the interface.
func withLanguage(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

// languageOf returns the language of a request: the one its person chose, or the one of
// their browser, or English.
func languageOf(ctx context.Context) string {
	if lang, ok := ctx.Value(languageKey{}).(string); ok && i18n.Valid(lang) {
		return lang
	}
	return i18n.Default
}

// negotiate gives each request the language of its browser. A signed-in person who
// chose a language gets it instead, see private.
func negotiate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		lang := i18n.Negotiate(r.Header.Get("Accept-Language"))
		if lang == "" {
			lang = i18n.Default
		}
		rw.Header().Add("Vary", "Accept-Language")
		next.ServeHTTP(rw, r.WithContext(withLanguage(r.Context(), lang)))
	})
}

// translator returns the translator of the language of a request.
func translator(r *http.Request) *i18n.Translator { return i18n.New(languageOf(r.Context())) }

// messageFuncs are the functions that let a template speak the language of its page.
func messageFuncs(tr *i18n.Translator) template.FuncMap {
	return template.FuncMap{
		"lang": tr.Lang,
		// pageText gives the script of the page the messages it shows, as JSON.
		"pageText": func() (string, error) { return pageText(tr) },
		// speeds are the playback speeds the player offers, written the way the language does.
		"speeds": func() []speed { return speeds(tr) },
		"t":      tr.T,
		"n":      tr.N,
		// h is t for a message that holds a little HTML, such as a link. The message is ours,
		// so it is trusted; the arguments are escaped.
		"h": func(key string, args ...any) template.HTML {
			safe := make([]any, len(args))
			for i, a := range args {
				if markup, ok := a.(template.HTML); ok {
					safe[i] = string(markup) // already safe: an icon, for instance
					continue
				}
				safe[i] = html.EscapeString(fmt.Sprint(a))
			}
			return template.HTML(tr.T(key, safe...))
		},
	}
}

// pageText returns the messages of the script of the page (the keys that start with
// "js.") as a JSON object, for the data-text attribute of the page.
func pageText(tr *i18n.Translator) (string, error) {
	texts := map[string]string{}
	for _, key := range i18n.Keys(tr.Lang()) {
		if strings.HasPrefix(key, "js.") {
			texts[strings.TrimPrefix(key, "js.")] = tr.T(key)
		}
	}
	out, err := json.Marshal(texts)
	return string(out), err
}

// speed is a choice of the playback speed menu.
type speed struct{ Value, Label string }

func speeds(tr *i18n.Translator) []speed {
	var all []speed
	for _, v := range []float64{0.8, 0.9, 1, 1.1, 1.2, 1.3, 1.5, 1.75, 2, 2.5, 3} {
		value := strconv.FormatFloat(v, 'f', -1, 64)
		all = append(all, speed{value, strings.Replace(value, ".", tr.T("number.decimal"), 1) + "×"})
	}
	return all
}
