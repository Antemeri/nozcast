// Package web is the web interface: listening to the downloaded episodes and
// managing the downloads. Pages are rendered here; htmx replaces their content
// without reloading them, so that the player goes on.
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
	"github.com/Antemeri/nozcast/internal/updates"
)

//go:embed static
var staticFiles embed.FS

//go:embed templates
var templateFiles embed.FS

// Only files of this server run or load here: the text of the feeds cannot add anything.
const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; media-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

type web struct {
	*library.Library
	auth    *auth.Service
	find    *directory.Client
	log     *slog.Logger
	version string
	assets  string                                   // path of the static files, which changes with their content
	pages   map[string]map[string]*template.Template // by language, then by name
}

// pageFunc builds a page. It may write a redirection itself and return a page without template.
type pageFunc func(http.ResponseWriter, *http.Request) (page, error)

// actionFunc does what a form asks for and returns what to tell the user.
type actionFunc func(*http.Request) (message string, err error)

// page is what a template displays.
type page struct {
	template string
	Title    string
	Section  string // entry of the navigation
	Data     any

	// Set by render.
	Assets  string
	User    string
	Admin   bool // the user manages the library and the accounts
	Version string
	Usage   bool             // the page tells whether it is in a browser or installed, for the anonymous statistics
	Notice  *updates.Release // for the administrators: a new version
	Flash   flash
	Current *store.EpisodeView // what the player offers to resume
}

// NewHandler returns the web interface.
func NewHandler(lib *library.Library, accounts *auth.Service, find *directory.Client, log *slog.Logger, version string) http.Handler {
	w := &web{Library: lib, auth: accounts, find: find, log: log, version: version, assets: "/static/" + hashOf(staticFiles) + "/"}
	w.parseTemplates()

	mux := http.NewServeMux()
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // the folder is embedded
	}
	files := http.StripPrefix(w.assets, http.FileServerFS(static))
	mux.HandleFunc("GET "+w.assets, func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(rw, r)
	})
	mux.HandleFunc("GET /manifest.webmanifest", w.manifest)

	// Open to all.
	mux.HandleFunc("GET /connexion", w.page(w.loginPage))
	mux.HandleFunc("POST /connexion", w.login)
	mux.HandleFunc("GET /bienvenue", w.page(w.setupPage))
	mux.HandleFunc("POST /bienvenue", w.setup)

	// For everyone who has an account: listening.
	for route, h := range map[string]pageFunc{
		"GET /{$}":              w.home,
		"GET /bibliotheque":     w.podcastsPage,
		"GET /chercher":         w.searchPage,
		"GET /podcasts/{id}":    w.podcastPage,
		"GET /episodes/{id}":    w.episodePage,
		"GET /file":             w.queuePage,
		"GET /playlists":        w.playlistsPage,
		"GET /playlists/{id}":   w.playlistPage,
		"GET /dossiers":         w.foldersPage,
		"GET /dossiers/{id}":    w.folderPage,
		"GET /historique":       w.historyPage,
		"GET /boite":            w.inboxPage,
		"GET /signets":          w.bookmarksPage,
		"GET /statistiques":     w.statsPage,
		"GET /reglages":         w.settingsPage,
		"POST /reglages/jetons": w.createToken,
		"GET /":                 func(http.ResponseWriter, *http.Request) (page, error) { return page{}, errNotFound },
	} {
		mux.HandleFunc(route, w.private(w.page(h)))
	}
	for route, h := range map[string]actionFunc{
		"POST /episodes/{id}/ecoute":          w.markPlayed,
		"POST /episodes/{id}/ignorer":         w.toggleDismiss,
		"POST /boite/tout-ignorer":            w.dismissAllInbox,
		"POST /episodes/lot":                  w.batchEpisodes,
		"POST /podcasts/{id}/favori":          w.toggleFavorite,
		"POST /podcasts/{id}/preferences":     w.savePodcastPrefs,
		"POST /podcasts/{id}/dossiers":        w.savePodcastFolders,
		"POST /podcasts/{id}/marquer-anciens": w.markOlderPlayed,
		"POST /episodes/{id}/signets":         w.addBookmark,
		"POST /signets/{id}/supprimer":        w.deleteBookmark,
		"POST /file":                          w.changeQueue,
		"POST /playlists/{id}/renommer":       w.renamePlaylist,
		"POST /playlists/{id}/episodes":       w.changePlaylist,
		"POST /playlists/{id}/file":           w.playlistToQueue,
		"POST /dossiers/{id}/renommer":        w.renameFolder,
		"POST /dossiers/{id}/podcasts":        w.changeFolderPodcast,
		"POST /episodes/{id}/playlist":        w.addToPlaylist,
		"POST /reglages/mot-de-passe":         w.changePassword,
		"POST /reglages/langue":               w.setLanguage,
		"POST /reglages/lecture":              w.setPlayback,
		"POST /reglages/jetons/{id}/revoquer": w.revokeToken,
	} {
		mux.HandleFunc(route, w.private(w.action(h)))
	}
	mux.HandleFunc("POST /deconnexion", w.private(w.logout))

	// Only for an administrator: what changes the library, spends the disk or manages the accounts.
	for route, h := range map[string]pageFunc{
		"GET /explorer":                        w.explorePage,
		"GET /podcasts/ajouter":                w.addPage,
		"GET /podcasts/{id}/confirmer":         w.confirmPage,
		"GET /podcasts/{id}/modifier":          w.editPage,
		"GET /telechargements":                 w.downloadsPage,
		"GET /utilisateurs":                    w.usersPage,
		"GET /systeme":                         w.systemPage,
		"POST /utilisateurs/{id}/mot-de-passe": w.resetUserPassword,
	} {
		mux.HandleFunc(route, w.administrator(w.page(h)))
	}
	for route, h := range map[string]actionFunc{
		"POST /utilisateurs":                         w.createUser,
		"POST /utilisateurs/{id}/desactiver":         w.disableUser,
		"POST /utilisateurs/{id}/activer":            w.enableUser,
		"POST /podcasts/importer":                    w.importOPML,
		"POST /podcasts/{id}/verifier":               w.refresh,
		"POST /podcasts/{id}/abonner":                w.subscribe,
		"POST /podcasts/{id}/desabonner":             w.unsubscribe,
		"POST /podcasts/{id}/tout-telecharger":       w.downloadAll,
		"POST /podcasts/{id}/modifier/details":       w.saveDetails,
		"POST /podcasts/{id}/modifier/programmation": w.saveSettings,
		"POST /podcasts/{id}/modifier/couverture":    w.uploadCover,
		"POST /podcasts/{id}/modifier/groupes":       w.saveGroupsOption,
		"POST /groupes/{id}/modifier":                w.saveGroup,
		"POST /groupes/{id}/supprimer":               w.deleteGroup,
		"POST /podcasts/{id}/nouvelle-adresse":       w.renewFeed,
		"POST /episodes/{id}/telecharger":            w.download,
		"POST /telechargements/reessayer":            w.retryAll,
		"POST /reglages/apercus/nettoyer":            w.cleanPreviews,
		"POST /reglages/statistiques":                w.setStats,
		"POST /nouvelle-version/masquer":             w.hideUpdate,
		"POST /systeme/sauvegarder":                  w.systemBackup,
		"POST /systeme/verifier":                     w.systemCheck,
	} {
		mux.HandleFunc(route, w.administrator(w.action(h)))
	}
	mux.HandleFunc("POST /usage", w.private(w.noteUsage))
	mux.HandleFunc("POST /playlists", w.private(w.createPlaylist))
	mux.HandleFunc("POST /playlists/{id}/supprimer", w.private(w.deletePlaylist))
	mux.HandleFunc("POST /dossiers", w.private(w.createFolder))
	mux.HandleFunc("POST /dossiers/{id}/supprimer", w.private(w.deleteFolder))
	mux.HandleFunc("GET /signets/export.md", w.private(w.exportBookmarksMD))
	mux.HandleFunc("GET /episodes/{id}/signets/export.md", w.private(w.exportEpisodeBookmarksMD))
	mux.HandleFunc("POST /podcasts/{id}/modifier/conservation", w.administrator(w.saveKeep))
	mux.HandleFunc("POST /podcasts/ajouter", w.administrator(w.addPodcast))
	mux.HandleFunc("POST /podcasts/ajouter/apercu", w.administrator(w.lookAtFeed))
	mux.HandleFunc("POST /explorer/apercu", w.administrator(w.openPreview))
	mux.HandleFunc("POST /podcasts/{id}/groupes", w.administrator(w.createGroups))
	mux.HandleFunc("GET /annuaire/image", w.administrator(w.directoryImage))
	mux.HandleFunc("GET /reglages/opml", w.administrator(w.exportOPML))
	mux.HandleFunc("GET /reglages/jetons", func(rw http.ResponseWriter, r *http.Request) { http.Redirect(rw, r, "/reglages", http.StatusSeeOther) })

	return negotiate(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		h := rw.Header()
		h.Set("Content-Security-Policy", contentPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(rw, r.Body, 10<<20)
		}
		mux.ServeHTTP(rw, r)
	}))
}

func hashOf(files fs.FS) string {
	sum := sha256.New()
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(files, path)
		sum.Write([]byte(path))
		sum.Write(b)
		return err
	})
	if err != nil {
		panic(err) // the files are embedded
	}
	return fmt.Sprintf("%x", sum.Sum(nil)[:6])
}

// userError is a failure to explain to the user: the key of its message and the
// arguments of the message, which is written in the language of the page.
type userError struct {
	key  string
	args []any
}

func userErr(key string, args ...any) userError { return userError{key, args} }

func (e userError) Error() string { return e.key }

var (
	errNotFound  = errors.New("no such page")
	errForbidden = errors.New("reserved to administrators")
)

// explain returns the status and the text that present an error to the user.
func (w *web) explain(r *http.Request, err error) (status int, text string) {
	var known userError
	var feed scheduler.FeedError
	tr := translator(r)
	switch {
	case errors.As(err, &known):
		return http.StatusBadRequest, tr.T(known.key, known.args...)
	case errors.Is(err, errForbidden):
		return http.StatusForbidden, tr.T("err.admin_only")
	case errors.Is(err, auth.ErrNameTaken):
		return http.StatusBadRequest, tr.T("err.name_taken")
	case errors.Is(err, auth.ErrLastAdmin):
		return http.StatusBadRequest, tr.T("err.last_admin")
	case errors.Is(err, store.ErrUserNotFound):
		return http.StatusNotFound, tr.T("err.not_found")
	case errors.Is(err, errNotFound), errors.Is(err, store.ErrPodcastNotFound), errors.Is(err, store.ErrEpisodeNotFound), errors.Is(err, store.ErrGroupNotFound), errors.Is(err, store.ErrPlaylistNotFound), errors.Is(err, store.ErrFolderNotFound), errors.Is(err, store.ErrBookmarkNotFound):
		return http.StatusNotFound, tr.T("err.not_found")
	case errors.Is(err, store.ErrPlaylistName):
		return http.StatusBadRequest, tr.T("err.playlist_name", store.MaxPlaylistName)
	case errors.Is(err, store.ErrFolderName):
		return http.StatusBadRequest, tr.T("err.folder_name", store.MaxFolderName)
	case errors.Is(err, store.ErrInvalidSkip):
		return http.StatusBadRequest, tr.T("err.skip_range", store.MaxSkipSeconds)
	case errors.Is(err, store.ErrInvalidBatch):
		return http.StatusBadRequest, tr.T("err.batch_invalid")
	case errors.Is(err, auth.ErrBadCredentials):
		return http.StatusForbidden, tr.T("err.bad_credentials")
	case errors.Is(err, auth.ErrDisabled):
		return http.StatusForbidden, tr.T("err.disabled")
	case errors.Is(err, auth.ErrTooManyAttempts):
		return http.StatusForbidden, tr.T("err.too_many_attempts")
	case errors.Is(err, auth.ErrWeakPassword), errors.Is(err, auth.ErrPasswordTooLong):
		return http.StatusForbidden, tr.T("err.weak_password", auth.MinPasswordLength)
	case errors.Is(err, auth.ErrNoName):
		return http.StatusForbidden, tr.T("err.no_name")
	case errors.As(err, &feed):
		return http.StatusUnprocessableEntity, tr.T("err.feed_unreadable", reason(tr, err.Error()))
	}
	if r.Context().Err() == nil {
		w.log.Error("web request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	if w.Files.Check() != nil {
		return http.StatusServiceUnavailable, tr.T("err.downloads_unreachable")
	}
	return http.StatusInternalServerError, tr.T("err.server")
}

// private lets only a logged-in web session through, and makes the request act for them.
func (w *web) private(next http.HandlerFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		user, allowed, err := w.auth.AuthenticateSession(rw, r)
		if err != nil {
			w.showError(rw, r, err)
			return
		}
		if allowed && user.Language != "" {
			r = r.WithContext(withLanguage(r.Context(), user.Language)) // their own choice wins over the browser
		}
		if !allowed {
			if r.Header.Get("HX-Request") != "" { // the whole page changes, not only its content
				rw.Header().Set("HX-Redirect", "/connexion")
				return
			}
			http.Redirect(rw, r, "/connexion", http.StatusSeeOther)
			return
		}
		next(rw, r.WithContext(auth.WithUser(r.Context(), user)))
	}
}

// administrator lets only an administrator through.
func (w *web) administrator(next http.HandlerFunc) http.HandlerFunc {
	return w.private(func(rw http.ResponseWriter, r *http.Request) {
		if user, _ := auth.UserFrom(r.Context()); !user.Admin {
			w.showError(rw, r, errForbidden)
			return
		}
		next(rw, r)
	})
}

// Episodes returns the episodes of a filter. A member of the household cannot
// ask for a download, so none of them is offered one.
func (w *web) Episodes(ctx context.Context, f store.EpisodeFilter) ([]store.EpisodeView, int, error) {
	episodes, total, err := w.Library.Episodes(ctx, f)
	if user, _ := auth.UserFrom(ctx); !user.Admin {
		for i := range episodes {
			episodes[i].CanDownload = false
		}
	}
	return episodes, total, err
}

// Episode returns one episode, see Episodes.
func (w *web) Episode(ctx context.Context, id int64) (store.EpisodeView, error) {
	e, err := w.Library.Episode(ctx, id)
	if user, _ := auth.UserFrom(ctx); !user.Admin {
		e.CanDownload = false
	}
	return e, err
}

func (w *web) page(build pageFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		p, err := build(rw, r)
		switch {
		case err != nil:
			w.showError(rw, r, err)
		case p.template != "":
			w.render(rw, r, http.StatusOK, p)
		}
	}
}

func (w *web) showError(rw http.ResponseWriter, r *http.Request, err error) {
	status, text := w.explain(r, err)
	w.render(rw, r, status, page{template: "error", Title: translator(r).T("error.title"), Data: text})
}

// action runs what a form asks for, then goes back to the page it came from.
func (w *web) action(do actionFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		message, err := do(r)
		w.answer(rw, r, back(r), message, err)
	}
}

// answer redirects to a page that shows a message or an error.
func (w *web) answer(rw http.ResponseWriter, r *http.Request, to, message string, err error) {
	f := flash{Text: message}
	if err != nil {
		_, f.Text = w.explain(r, err)
		f.Error = true
	}
	if f.Text != "" {
		setFlash(rw, r, f)
	}
	http.Redirect(rw, r, to, http.StatusSeeOther)
}

// back returns the page a form was sent from.
func back(r *http.Request) string {
	u, err := url.Parse(r.Referer())
	if err != nil || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "/"
	}
	return (&url.URL{Path: u.Path, RawQuery: u.RawQuery}).String()
}

// flash is a message for the next page displayed.
type flash struct {
	Text  string
	Error bool
}

const flashCookie = "nozcast_message"

func setFlash(rw http.ResponseWriter, r *http.Request, f flash) {
	kind := "i"
	if f.Error {
		kind = "e"
	}
	text := []rune(f.Text)
	value := base64.RawURLEncoding.EncodeToString([]byte(kind + string(text[:min(len(text), 500)])))
	http.SetCookie(rw, &http.Cookie{
		Name: flashCookie, Value: value, Path: "/", MaxAge: 60,
		HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode,
	})
}

func takeFlash(rw http.ResponseWriter, r *http.Request) flash {
	cookie, err := r.Cookie(flashCookie)
	if err != nil {
		return flash{}
	}
	http.SetCookie(rw, &http.Cookie{Name: flashCookie, Path: "/", MaxAge: -1})
	text, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || len(text) < 2 {
		return flash{}
	}
	return flash{Text: string(text[1:]), Error: text[0] == 'e'}
}

func (w *web) render(rw http.ResponseWriter, r *http.Request, status int, p page) {
	p.Assets, p.Version, p.Flash = w.assets, w.version, takeFlash(rw, r)
	if p.template != "login" && p.template != "setup" {
		// Reuse the authenticated user from context when available; fall back to cookie-only auth on error pages.
		user, allowed := auth.UserFrom(r.Context())
		if !allowed {
			var err error
			user, allowed, err = w.auth.AuthenticateSession(rw, r)
			if err != nil {
				allowed = false
			}
		}
		if allowed {
			p.User, p.Admin, p.Usage = user.Name, user.Admin, w.Updates.On()
			if user.Admin {
				p.Notice = w.Updates.Notice()
			}
			if user.Language != "" {
				r = r.WithContext(withLanguage(r.Context(), user.Language))
			}
			if started, _, err := w.Episodes(auth.WithUser(r.Context(), user), store.EpisodeFilter{Listening: store.InProgress, ByListening: true, Limit: 1}); err == nil && len(started) > 0 {
				p.Current = &started[0]
			}
		}
	}
	var body bytes.Buffer // a template that fails must not leave half a page
	if err := w.pages[languageOf(r.Context())][p.template].ExecuteTemplate(&body, "layout", p); err != nil {
		w.log.Error("page not rendered", "page", p.template, "error", err)
		http.Error(rw, "page unavailable", http.StatusInternalServerError)
		return
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(status)
	_, _ = body.WriteTo(rw)
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errNotFound
	}
	return id, nil
}

// manifest lets a phone install the interface on its home screen.
func (w *web) manifest(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Content-Type", "application/manifest+json")
	fmt.Fprintf(rw, `{"name":"Nozcast","short_name":"Nozcast","lang":"`+languageOf(r.Context())+`","start_url":"/","display":"standalone",`+
		`"background_color":"#12100D","theme_color":"#12100D","icons":[{"src":"%sicon.svg","sizes":"any","type":"image/svg+xml"},`+
		`{"src":"%sicon-192.png","sizes":"192x192","type":"image/png","purpose":"any maskable"},`+
		`{"src":"%sicon-512.png","sizes":"512x512","type":"image/png","purpose":"any maskable"}]}`, w.assets, w.assets, w.assets)
}

// parseTemplates parses every page once per language: the functions of a template
// speak the language it was parsed for, so a request only picks its set.
func (w *web) parseTemplates() {
	w.pages = map[string]map[string]*template.Template{}
	names, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		panic(err)
	}
	for _, lang := range i18n.Supported {
		pages := map[string]*template.Template{}
		shared := template.Must(template.New("").Funcs(w.funcs(i18n.New(lang), time.Now)).ParseFS(templateFiles, "templates/shared/*.html"))
		for _, name := range names {
			key := strings.TrimSuffix(strings.TrimPrefix(name, "templates/"), ".html")
			pages[key] = template.Must(template.Must(shared.Clone()).ParseFS(templateFiles, name))
		}
		w.pages[lang] = pages
	}
}
