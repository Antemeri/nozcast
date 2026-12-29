// Package api is the REST API of the server, below /api/v1. Its specification is openapi.yaml.
package api

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/relay"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
	"github.com/Antemeri/nozcast/internal/updates"
)

//go:embed openapi.yaml
var specification []byte

const (
	prefix       = "/api/v1"
	maxBody      = 4 << 20
	defaultLimit = 50
	maxLimit     = 1000
)

type api struct {
	*library.Library
	find    *directory.Client
	log     *slog.Logger
	version string
}

// handlerFunc answers with a value to send as JSON, or nil for an empty answer.
// What it writes itself must be a whole answer, see file.
type handlerFunc func(http.ResponseWriter, *http.Request) (any, error)

// routes lists the routes as they are in the specification.
func (a *api) routes() map[string]handlerFunc {
	return map[string]handlerFunc{
		"GET /me":                                      a.me,
		"PATCH /me/settings":                           a.meSettings,
		"GET /status":                                  a.status,
		"GET /stats":                                   a.stats,
		"GET /directory":                               a.searchDirectory,
		"GET /directory/image":                         a.directoryImage,
		"GET /explore":                                 a.explore,
		"GET /explore/episodes":                        a.exploreEpisodes,
		"POST /explore/preview":                        a.preview,
		"GET /podcasts":                                a.listPodcasts,
		"POST /podcasts":                               a.addPodcast,
		"GET /podcasts/{id}":                           a.getPodcast,
		"POST /podcasts/{id}/refresh":                  a.refresh,
		"POST /podcasts/{id}/subscribe":                a.subscribe,
		"POST /podcasts/{id}/unsubscribe":              a.unsubscribe,
		"POST /podcasts/{id}/activate":                 a.subscribe,   // the old name of subscribe
		"POST /podcasts/{id}/pause":                    a.unsubscribe, // the old name of unsubscribe
		"PATCH /podcasts/{id}/settings":                a.settings,
		"PATCH /podcasts/{id}/preferences":             a.podcastPreferences,
		"POST /podcasts/{id}/mark-older-played":        a.markOlderPlayed,
		"POST /podcasts/{id}/download-all":             a.downloadAll,
		"GET /podcasts/{id}/groups":                    a.listGroups,
		"POST /podcasts/{id}/favorite":                 a.addFavorite,
		"DELETE /podcasts/{id}/favorite":               a.removeFavorite,
		"GET /podcasts/{id}/cover":                     a.cover,
		"GET /episodes":                                a.listEpisodes,
		"POST /episodes/batch":                         a.batchEpisodes,
		"POST /episodes/inbox/dismiss-all":             a.dismissAllInbox,
		"GET /episodes/{id}":                           a.getEpisode,
		"GET /episodes/{id}/audio":                     a.audio,
		"GET /episodes/{id}/image":                     a.image,
		"GET /episodes/{id}/chapters":                  a.chapters,
		"GET /episodes/{id}/transcript":                a.transcript,
		"GET /episodes/{id}/waveform":                  a.waveform,
		"GET /episodes/{id}/bookmarks":                 a.listEpisodeBookmarks,
		"POST /episodes/{id}/bookmarks":                a.createBookmark,
		"POST /episodes/{id}/download":                 a.download,
		"POST /episodes/{id}/dismiss":                  a.dismissEpisode,
		"DELETE /episodes/{id}/dismiss":                a.undismissEpisode,
		"PUT /episodes/{id}/progress":                  a.saveProgress,
		"GET /bookmarks":                               a.listAllBookmarks,
		"DELETE /bookmarks/{id}":                       a.deleteBookmark,
		"GET /progress":                                a.listProgress,
		"POST /progress":                               a.sendProgress,
		"GET /queue":                                   a.listQueue,
		"PUT /queue":                                   a.replaceQueue,
		"POST /queue":                                  a.enqueue,
		"DELETE /queue/{id}":                           a.dequeue,
		"GET /playlists":                               a.listPlaylists,
		"POST /playlists":                              a.createPlaylist,
		"GET /playlists/{id}":                          a.getPlaylist,
		"PATCH /playlists/{id}":                        a.renamePlaylist,
		"DELETE /playlists/{id}":                       a.deletePlaylist,
		"PUT /playlists/{id}/episodes":                 a.replacePlaylist,
		"POST /playlists/{id}/episodes":                a.addToPlaylist,
		"DELETE /playlists/{id}/episodes/{episode_id}": a.removeFromPlaylist,
		"GET /folders":                                 a.listFolders,
		"POST /folders":                                a.createFolder,
		"GET /folders/{id}":                            a.getFolder,
		"PATCH /folders/{id}":                          a.renameFolder,
		"DELETE /folders/{id}":                         a.deleteFolder,
		"PUT /folders/{id}/podcasts":                   a.replaceFolderPodcasts,
		"POST /folders/{id}/podcasts":                  a.addPodcastToFolder,
		"DELETE /folders/{id}/podcasts/{podcast_id}":   a.removePodcastFromFolder,
	}
}

// adminOnly lists the routes that change the library or spend the disk of the
// server: only an administrator may use them. Listening is for everyone.
var adminOnly = map[string]bool{
	"GET /directory":                   true,
	"GET /directory/image":             true,
	"GET /explore":                     true,
	"GET /explore/episodes":            true,
	"POST /explore/preview":            true,
	"POST /podcasts":                   true,
	"POST /podcasts/{id}/refresh":      true,
	"POST /podcasts/{id}/subscribe":    true,
	"POST /podcasts/{id}/unsubscribe":  true,
	"POST /podcasts/{id}/activate":     true,
	"POST /podcasts/{id}/pause":        true,
	"PATCH /podcasts/{id}/settings":    true,
	"POST /podcasts/{id}/download-all": true,
	"POST /episodes/{id}/download":     true,
}

var errForbidden = httpError{status: http.StatusForbidden, text: "only an administrator can do this"}

// Authenticator tells who makes a request, and whether they may use the API.
type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (store.User, bool, error)
}

// NewHandler returns the routes below /api/v1. find is the directory of the web
// page, so that both remember the same searches.
func NewHandler(lib *library.Library, who Authenticator, find *directory.Client, log *slog.Logger, version string) http.Handler {
	a := &api{lib, find, log, version}
	mux := http.NewServeMux()
	methods := map[string]map[string]bool{}
	for route, h := range a.routes() {
		var method, path string
		fmt.Sscan(route, &method, &path)
		if adminOnly[route] {
			h = requireAdmin(h)
		}
		mux.HandleFunc(method+" "+prefix+path, a.handle(h))
		if methods[path] == nil {
			methods[path] = map[string]bool{}
		}
		methods[path][method] = true
	}
	// Without these, the answers of the mux for a wrong method or path are not JSON.
	notAllowed := func(w http.ResponseWriter, r *http.Request) {
		a.fail(w, r, httpError{status: http.StatusMethodNotAllowed, text: "method not allowed"})
	}
	for path, registered := range methods {
		for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			if !registered[m] {
				mux.HandleFunc(m+" "+prefix+path, notAllowed)
			}
		}
	}
	mux.HandleFunc(prefix+"/", func(w http.ResponseWriter, r *http.Request) { a.fail(w, r, errNotFound) })
	mux.HandleFunc("GET "+prefix+"/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(specification)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, allowed, err := who.Authenticate(w, r)
		if err == nil && !allowed {
			w.Header().Set("WWW-Authenticate", "Bearer")
			err = httpError{status: http.StatusUnauthorized, text: "a valid API token is required"}
		}
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if strings.HasPrefix(r.UserAgent(), "okhttp/") { // the Android app, for the anonymous statistics
			lib.Updates.Saw(updates.Android)
		}
		mux.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), user)))
	})
}

// requireAdmin refuses the request of anybody else than an administrator.
func requireAdmin(h handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		if user, _ := auth.UserFrom(r.Context()); !user.Admin {
			return nil, errForbidden
		}
		return h(w, r)
	}
}

// httpError is an error whose text can be shown to the client.
type httpError struct {
	status int
	text   string
	// what a rule refused without the agreement of the caller would delete, see checkKeepRule
	wouldDelete      int
	wouldDeleteBytes int64
}

func (e httpError) Error() string { return e.text }

var errNotFound = httpError{status: http.StatusNotFound, text: "not found"}

func badRequest(format string, args ...any) error {
	return httpError{status: http.StatusBadRequest, text: fmt.Sprintf(format, args...)}
}

// created marks an answer to send with status 201.
type created struct{ value any }

// accepted tells that the work is planned, with status 202.
type accepted struct{}

// sent tells that the answer is already written.
type sent struct{}

func (a *api) handle(h handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		value, err := h(w, r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		switch v := value.(type) {
		case sent:
		case nil:
			w.WriteHeader(http.StatusNoContent)
		case accepted:
			writeJSON(w, http.StatusAccepted, v)
		case created:
			writeJSON(w, http.StatusCreated, v.value)
		default:
			writeJSON(w, http.StatusOK, v)
		}
	}
}

// fail sends an error as JSON.
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var known httpError
	var feed scheduler.FeedError
	switch {
	case errors.As(err, &known):
	case errors.Is(err, store.ErrPodcastNotFound), errors.Is(err, store.ErrEpisodeNotFound), errors.Is(err, store.ErrGroupNotFound), errors.Is(err, store.ErrPlaylistNotFound), errors.Is(err, store.ErrFolderNotFound), errors.Is(err, store.ErrBookmarkNotFound), errors.Is(err, library.ErrNoFile),
		errors.Is(err, library.ErrNoChapters), errors.Is(err, library.ErrNoTranscript), errors.Is(err, library.ErrNoWaveform):
		known = httpError{status: http.StatusNotFound, text: err.Error()}
	case errors.Is(err, library.ErrInvalidProgress), errors.Is(err, store.ErrInvalidSettings), errors.Is(err, store.ErrPlaylistName), errors.Is(err, store.ErrFolderName), errors.Is(err, store.ErrInvalidBookmark), errors.Is(err, store.ErrInvalidSkip), errors.Is(err, store.ErrInvalidBatch):
		known = httpError{status: http.StatusBadRequest, text: err.Error()}
	case errors.Is(err, library.ErrNotSubscribed), errors.Is(err, library.ErrStreamOnly):
		known = httpError{status: http.StatusConflict, text: err.Error()}
	case errors.Is(err, library.ErrUnavailable): // the cause may say too much about the host: only the fixed text goes out
		known = httpError{status: http.StatusBadGateway, text: library.ErrUnavailable.Error()}
	case errors.Is(err, relay.ErrUnavailable): // the host of a podcast, not this server, is at fault
		a.log.Warn("relay unavailable", "path", r.URL.Path, "error", err)
		known = httpError{status: http.StatusBadGateway, text: relay.ErrUnavailable.Error()}
	case errors.As(err, &feed):
		known = httpError{status: http.StatusUnprocessableEntity, text: err.Error()}
	case r.Context().Err() != nil:
		return // the client is gone
	default:
		a.log.Error("api request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		known = httpError{status: http.StatusServiceUnavailable, text: "temporarily unavailable, see the log of the server"}
	}
	writeJSON(w, known.status, errorJSON{known.text, known.wouldDelete, known.wouldDeleteBytes})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // an error means that the client is gone
}

func readJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return badRequest("invalid JSON body: %v", err)
	}
	return nil
}

// readStrictJSON is readJSON for requests where a field that is not known is a
// mistake to report, not something to ignore.
func readStrictJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badRequest("invalid JSON body: %v", err)
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errNotFound
	}
	return id, nil
}

// queryNumber reads a number of the query string between low and high.
func queryNumber(r *http.Request, name string, fallback, low, high int64) (int64, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < low || n > high {
		return 0, badRequest("%s must be a number from %d to %d", name, low, high)
	}
	return n, nil
}

// me tells who is asking.
func (a *api) me(w http.ResponseWriter, r *http.Request) (any, error) {
	user, _ := auth.UserFrom(r.Context())
	return meJSON{ID: user.ID, Name: user.Name, IsAdmin: user.Admin, AutoCompletePercent: user.AutoCompletePercent}, nil
}

// meSettings updates per-account listening preferences of the signed-in user.
func (a *api) meSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		AutoCompletePercent *int `json:"auto_complete_percent"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	user, _ := auth.UserFrom(r.Context())
	if body.AutoCompletePercent != nil {
		if err := a.DB.SetUserAutoComplete(r.Context(), user.ID, *body.AutoCompletePercent); err != nil {
			return nil, err
		}
		user.AutoCompletePercent = *body.AutoCompletePercent
	}
	return meJSON{ID: user.ID, Name: user.Name, IsAdmin: user.Admin, AutoCompletePercent: user.AutoCompletePercent}, nil
}

func (a *api) status(w http.ResponseWriter, r *http.Request) (any, error) {
	o, err := a.Overview(r.Context())
	if user, _ := auth.UserFrom(r.Context()); !user.Admin && o.DownloadsError != "" {
		o.DownloadsError = "the downloads folder is unavailable" // the reason holds its path on the server
	}
	return statusJSON{
		Version: a.version, Podcasts: o.Podcasts, Paused: o.Unsubscribed, Unsubscribed: o.Unsubscribed, FeedErrors: o.FeedErrors, counts: countsOf(o.Stats),
		FreeBytes: o.FreeBytes, DownloadsError: o.DownloadsError, AutoDelete: a.Scheduler.AutoDelete(),
	}, err
}

func (a *api) stats(w http.ResponseWriter, r *http.Request) (any, error) {
	period := r.URL.Query().Get("period")
	switch period {
	case "", "7d", "30d", "year", "all":
	default:
		return nil, badRequest("period must be one of: 7d, 30d, year, all")
	}
	s, err := a.DB.ListeningStats(r.Context(), period, time.Now())
	return statsOf(s), err
}

func (a *api) listPodcasts(w http.ResponseWriter, r *http.Request) (any, error) {
	podcasts, err := a.Podcasts(r.Context())
	list := make([]podcastJSON, len(podcasts))
	for i, p := range podcasts {
		list[i] = podcastOf(p)
	}
	return map[string]any{"podcasts": list}, err
}

func (a *api) getPodcast(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.podcast(r.Context(), id)
}

// listGroups lists the groups of a podcast: none when it does not sort its episodes in groups.
func (a *api) listGroups(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	p, err := a.Podcast(r.Context(), id)
	if err != nil {
		return nil, err
	}
	list := []groupJSON{}
	if p.GroupsEnabled {
		groups, err := a.DB.ListGroups(r.Context(), id)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			list = append(list, groupOf(g))
		}
	}
	return map[string]any{"groups": list}, nil
}

func (a *api) podcast(ctx context.Context, id int64) (any, error) {
	p, err := a.Podcast(ctx, id)
	return podcastOf(p), err
}

func (a *api) addFavorite(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.setFavorite(r, true)
}

func (a *api) removeFavorite(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.setFavorite(r, false)
}

func (a *api) setFavorite(r *http.Request, fav bool) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	if err := a.DB.SetFavorite(r.Context(), id, fav, time.Now()); err != nil {
		return nil, err
	}
	return a.podcast(r.Context(), id)
}

func (a *api) podcastPreferences(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		SkipIntro *int `json:"skip_intro_seconds"`
		SkipOutro *int `json:"skip_outro_seconds"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	cur, err := a.Podcast(r.Context(), id)
	if err != nil {
		return nil, err
	}
	prefs := store.PodcastPrefs{SkipIntro: cur.SkipIntro, SkipOutro: cur.SkipOutro}
	if body.SkipIntro != nil {
		prefs.SkipIntro = *body.SkipIntro
	}
	if body.SkipOutro != nil {
		prefs.SkipOutro = *body.SkipOutro
	}
	if err := a.DB.SetPodcastPrefs(r.Context(), id, prefs, time.Now()); err != nil {
		return nil, err
	}
	return a.podcast(r.Context(), id)
}

func (a *api) markOlderPlayed(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		EpisodeID int64 `json:"episode_id"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	if body.EpisodeID < 1 {
		return nil, badRequest("episode_id must be a positive integer")
	}
	marked, err := a.DB.MarkOlderPlayed(r.Context(), id, body.EpisodeID, time.Now())
	if err != nil {
		return nil, err
	}
	return map[string]int{"marked": marked}, nil
}

func (a *api) batchEpisodes(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		EpisodeIDs []int64 `json:"episode_ids"`
		Action     string  `json:"action"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	updated, err := a.DB.BatchEpisodes(r.Context(), body.EpisodeIDs, body.Action, time.Now())
	if err != nil {
		return nil, err
	}
	return map[string]int{"updated": updated}, nil
}

func (a *api) listAllBookmarks(w http.ResponseWriter, r *http.Request) (any, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := a.DB.ListBookmarksFiltered(r.Context(), q)
	if err != nil {
		return nil, err
	}
	list := make([]bookmarkJSON, len(items))
	for i, b := range items {
		list[i] = bookmarkOf(b)
	}
	return map[string]any{"bookmarks": list}, nil
}

func (a *api) listEpisodeBookmarks(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	if _, err := a.DB.EpisodeView(r.Context(), id); err != nil {
		return nil, err
	}
	return a.bookmarksResponse(r.Context(), id)
}

func (a *api) bookmarksResponse(ctx context.Context, episodeID int64) (any, error) {
	items, err := a.DB.ListBookmarks(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	list := make([]bookmarkJSON, len(items))
	for i, b := range items {
		list[i] = bookmarkOf(b)
	}
	return map[string]any{"bookmarks": list}, nil
}

func (a *api) createBookmark(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Position float64 `json:"position_seconds"`
		Note     string  `json:"note"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	b, err := a.DB.AddBookmark(r.Context(), id, body.Position, body.Note, time.Now())
	if err != nil {
		return nil, err
	}
	return created{bookmarkOf(b)}, nil
}

func (a *api) deleteBookmark(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return nil, a.DB.DeleteBookmark(r.Context(), id)
}

func (a *api) addPodcast(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		FeedURL string `json:"feed_url"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	if u, err := url.Parse(body.FeedURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, badRequest("feed_url must be an http(s) address")
	}
	res, err := a.Scheduler.Add(r.Context(), body.FeedURL)
	if err != nil {
		return nil, err
	}
	p, err := a.podcast(r.Context(), res.Podcast.ID)
	if res.New {
		return created{p}, err
	}
	return p, err
}

// withPodcast applies an action to the podcast of the path and answers with its new state.
func (a *api) withPodcast(r *http.Request, action func(store.Podcast) error) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	p, err := a.DB.GetPodcast(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if err := action(p); err != nil {
		return nil, err
	}
	return a.podcast(r.Context(), id)
}

func (a *api) refresh(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.withPodcast(r, func(p store.Podcast) error {
		if !p.Subscribed {
			return httpError{status: http.StatusConflict, text: "this podcast is not subscribed, subscribe to it first"}
		}
		_, err := a.Scheduler.Refresh(r.Context(), p)
		return err
	})
}

func (a *api) subscribe(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.withPodcast(r, func(p store.Podcast) error {
		_, err := a.Scheduler.Subscribe(r.Context(), p)
		return err
	})
}

func (a *api) unsubscribe(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.withPodcast(r, func(p store.Podcast) error { return a.Unsubscribe(r.Context(), p.ID) })
}

// settings changes how a podcast is followed; what the request does not hold is left as it is.
func (a *api) settings(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		DownloadMode      *store.DownloadMode `json:"download_mode"`
		MaxNewPerCheck    *int                `json:"max_new_per_check"`
		CheckEveryMinutes *int                `json:"check_every_minutes"`
		KeepLast          *int                `json:"keep_last"`
		DeletePlayedOnly  *bool               `json:"delete_played_only"`
		ConfirmDeletion   bool                `json:"confirm_deletion"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	return a.withPodcast(r, func(p store.Podcast) error {
		set := store.Settings{Mode: p.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, CheckEvery: p.CheckEvery, KeepLast: p.KeepLast, DeletePlayedOnly: p.DeletePlayedOnly}
		if body.DownloadMode != nil {
			set.Mode = *body.DownloadMode
		}
		if body.MaxNewPerCheck != nil {
			set.MaxNewPerCheck = *body.MaxNewPerCheck
		}
		if body.CheckEveryMinutes != nil {
			set.CheckEvery = time.Duration(*body.CheckEveryMinutes) * time.Minute
		}
		if body.KeepLast != nil {
			set.KeepLast = *body.KeepLast
		}
		if body.DeletePlayedOnly != nil {
			set.DeletePlayedOnly = *body.DeletePlayedOnly
		}
		if err := a.checkKeepRule(r, p, &set, body.KeepLast != nil, body.ConfirmDeletion); err != nil {
			return err
		}
		return a.UpdateSettings(r.Context(), p.ID, set)
	})
}

// checkKeepRule settles the rule that limits the copies of a podcast, which only lives in the automatic mode. A rule
// that would delete audio files now is not accepted until the caller says it agrees: the answer says how many files.
func (a *api) checkKeepRule(r *http.Request, p store.Podcast, set *store.Settings, asked, agreed bool) error {
	if set.Mode != store.ModeAuto {
		if asked && set.KeepLast > 0 {
			return badRequest("keep_last only applies in the automatic mode")
		}
		set.KeepLast = 0
	}
	if set.KeepLast == 0 {
		set.DeletePlayedOnly = false
	}
	if !slices.Contains(store.KeepChoices, set.KeepLast) {
		return fmt.Errorf("%w: keep_last is one of %v", store.ErrInvalidSettings, store.KeepChoices)
	}
	if set.KeepLast == 0 || agreed || (set.KeepLast == p.KeepLast && set.DeletePlayedOnly == p.DeletePlayedOnly) {
		return nil
	}
	count, size, err := a.DB.WouldRemove(r.Context(), p.ID, set.KeepLast, set.DeletePlayedOnly, time.Now())
	if err != nil || count == 0 {
		return err
	}
	files := fmt.Sprintf("%d audio files", count)
	if count == 1 {
		files = "1 audio file"
	}
	return httpError{
		status:      http.StatusConflict,
		text:        fmt.Sprintf("this rule would delete %s (%d bytes) now or within a week; send \"confirm_deletion\": true with it to agree", files, size),
		wouldDelete: count, wouldDeleteBytes: size,
	}
}

// downloadAll asks for the download of all the episodes of a podcast that were not asked for yet.
func (a *api) downloadAll(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	n, err := a.DownloadAll(r.Context(), id, 0)
	return map[string]int{"queued": n}, err
}

// searchDirectory looks for new podcasts, as the page "Chercher" does.
func (a *api) searchDirectory(w http.ResponseWriter, r *http.Request) (any, error) {
	words := strings.TrimSpace(r.URL.Query().Get("q"))
	if words == "" {
		return nil, badRequest("q is required: the words to search for")
	}
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	found, err := a.find.SearchIn(r.Context(), source, words)
	if errors.Is(err, directory.ErrUnknownSource) {
		return nil, badRequest("source must be one of: %s", strings.Join(a.find.Sources(), ", "))
	}
	if err != nil {
		return nil, a.directoryFailed(r, "directory search failed", err)
	}
	list := make([]directoryResultJSON, len(found))
	for i, p := range found {
		list[i] = directoryResultOf(p)
		if err := a.markKnown(r.Context(), &list[i]); err != nil {
			return nil, err
		}
	}
	return map[string]any{"results": list, "sources": a.find.Sources()}, nil
}

// directoryImage gives a picture of a result: the app never talks to the directory.
func (a *api) directoryImage(w http.ResponseWriter, r *http.Request) (any, error) {
	address := r.URL.Query().Get("u")
	if address == "" {
		return nil, badRequest("u is required: the image_url of a result of the directory")
	}
	err := a.find.ServeImage(w, r, address)
	if errors.Is(err, directory.ErrNotAllowed) {
		return nil, badRequest("u is not a picture of the podcast directory")
	}
	if err != nil {
		return nil, a.directoryFailed(r, "", err)
	}
	return sent{}, nil
}

// chartQuery reads which chart is asked for, and refuses what is not one: nothing
// of the query goes to Apple unless it is one of the countries and categories we know.
func (a *api) chartQuery(r *http.Request) (country, category string, err error) {
	q := r.URL.Query()
	country = q.Get("country")
	if country == "" {
		country = a.find.Countries()[0]
	}
	if !slices.Contains(a.find.Countries(), country) {
		return "", "", badRequest("country must be one of: %s", strings.Join(a.find.Countries(), ", "))
	}
	if category = q.Get("category"); category != "" && !slices.ContainsFunc(directory.Genres, func(g directory.Genre) bool { return g.ID == category }) {
		return "", "", badRequest("category is not one of the categories listed by GET /explore")
	}
	return country, category, nil
}

// explore gives the charts of the directory, to find podcasts to subscribe to.
func (a *api) explore(w http.ResponseWriter, r *http.Request) (any, error) {
	country, category, err := a.chartQuery(r)
	if err != nil {
		return nil, err
	}
	top, err := a.find.Top(r.Context(), country, category)
	if err != nil {
		return nil, a.directoryFailed(r, "chart failed", err)
	}
	list := make([]exploreJSON, len(top))
	for i, p := range top {
		list[i] = exploreJSON{Rank: p.Rank, Genres: p.Genres, directoryResultJSON: directoryResultOf(p.Podcast)}
		if err := a.markKnown(r.Context(), &list[i].directoryResultJSON); err != nil {
			return nil, err
		}
	}
	categories := make([]map[string]string, len(directory.Genres))
	for i, g := range directory.Genres {
		categories[i] = map[string]string{"id": g.ID, "name": g.Name}
	}
	return map[string]any{"country": country, "countries": a.find.Countries(), "category": category, "categories": categories, "podcasts": list}, nil
}

// exploreEpisodes gives the chart of episodes of the directory.
func (a *api) exploreEpisodes(w http.ResponseWriter, r *http.Request) (any, error) {
	country, _, err := a.chartQuery(r)
	if err != nil {
		return nil, err
	}
	top, err := a.find.TopEpisodes(r.Context(), country)
	if err != nil {
		return nil, a.directoryFailed(r, "chart of episodes failed", err)
	}
	list := make([]exploreEpisodeJSON, len(top))
	for i, e := range top {
		list[i] = exploreEpisodeJSON{Rank: e.Rank, Title: e.Title, Show: e.Show, PageURL: e.Page,
			directoryResultJSON: directoryResultJSON{FeedURL: e.FeedURL}}
		if e.ImageURL != "" {
			list[i].ImageURL = prefix + "/directory/image?u=" + url.QueryEscape(e.ImageURL)
		}
		if err := a.markKnown(r.Context(), &list[i].directoryResultJSON); err != nil {
			return nil, err
		}
	}
	return map[string]any{"country": country, "episodes": list}, nil
}

// preview saves a podcast of the charts to look at it and listen to it, without subscribing.
func (a *api) preview(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		FeedURL string `json:"feed_url"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	if u, err := url.Parse(body.FeedURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, badRequest("feed_url must be an http(s) address")
	}
	p, err := a.Scheduler.Preview(r.Context(), body.FeedURL)
	if err != nil {
		return nil, err
	}
	return a.podcast(r.Context(), p.ID)
}

// markKnown says whether the podcast of a result is already in the library. A
// feed that was moved is still known by its former address.
func (a *api) markKnown(ctx context.Context, j *directoryResultJSON) error {
	known, err := a.DB.PodcastByFeedURL(ctx, j.FeedURL)
	if errors.Is(err, store.ErrPodcastNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	paused := !known.Subscribed
	j.PodcastID, j.Paused, j.Subscribed = &known.ID, &paused, &known.Subscribed
	return nil
}

// directoryFailed turns a failure of the directory into a 502. The reason goes
// to the log, not to the app: it could hold the words that were searched for.
func (a *api) directoryFailed(r *http.Request, what string, err error) error {
	if !errors.Is(err, directory.ErrUnavailable) {
		return err
	}
	if what != "" && r.Context().Err() == nil {
		a.log.Warn(what, "error", err)
	}
	return httpError{status: http.StatusBadGateway, text: directory.ErrUnavailable.Error()}
}

// file answers with a file found by serve.
func file(w http.ResponseWriter, r *http.Request, serve func(id int64) error) (any, error) {
	id, err := pathID(r)
	if err == nil {
		err = serve(id)
	}
	return sent{}, err
}

func small(r *http.Request) bool { return r.URL.Query().Get("size") == "small" }

func (a *api) cover(w http.ResponseWriter, r *http.Request) (any, error) {
	return file(w, r, func(id int64) error { return a.ServeCover(w, r, id, small(r)) })
}

func (a *api) image(w http.ResponseWriter, r *http.Request) (any, error) {
	return file(w, r, func(id int64) error { return a.ServeImage(w, r, id, small(r)) })
}

func (a *api) audio(w http.ResponseWriter, r *http.Request) (any, error) {
	return file(w, r, func(id int64) error { return a.ServeAudio(w, r, id) })
}

func (a *api) waveform(w http.ResponseWriter, r *http.Request) (any, error) {
	return file(w, r, func(id int64) error { return a.ServeWaveform(w, r, id) })
}

func (a *api) listEpisodes(w http.ResponseWriter, r *http.Request) (any, error) {
	q := r.URL.Query()
	f := store.EpisodeFilter{State: store.EpisodeState(q.Get("state")), Listening: store.ListeningState(q.Get("listening")), Search: q.Get("search")}
	switch f.State {
	case "", store.StateDownloaded, store.StatePending, store.StateFailed, store.StateMissing:
	default:
		return nil, badRequest("state must be downloaded, pending, failed or missing")
	}
	switch f.Listening {
	case "", store.Unplayed, store.InProgress, store.Played:
	default:
		return nil, badRequest("listening must be unplayed, in_progress or played")
	}
	switch q.Get("order") {
	case "", "newest":
	case "oldest":
		f.OldestFirst = true
	case "listened":
		f.ByListening = true
	default:
		return nil, badRequest("order must be newest, oldest or listened")
	}
	switch q.Get("subscribed") {
	case "", "false", "0":
	case "true", "1":
		f.Subscribed = true
	default:
		return nil, badRequest("subscribed must be true or false")
	}
	switch q.Get("favorite") {
	case "", "false", "0":
	case "true", "1":
		f.Favorite = true
	default:
		return nil, badRequest("favorite must be true or false")
	}
	switch q.Get("inbox") {
	case "", "false", "0":
	case "true", "1":
		f.Inbox = true
	default:
		return nil, badRequest("inbox must be true or false")
	}
	switch q.Get("dismissed") {
	case "", "false", "0":
	case "true", "1":
		f.Dismissed = true
	default:
		return nil, badRequest("dismissed must be true or false")
	}
	if f.Inbox && f.Dismissed {
		return nil, badRequest("inbox and dismissed cannot both be true")
	}
	podcast, err1 := queryNumber(r, "podcast_id", 0, 1, 1<<62)
	limit, err2 := queryNumber(r, "limit", defaultLimit, 1, maxLimit)
	offset, err3 := queryNumber(r, "offset", 0, 0, 1<<31)
	group, err4 := queryNumber(r, "group_id", 0, store.NoGroup, 1<<62)
	folder, err5 := queryNumber(r, "folder_id", 0, 1, 1<<62)
	sinceDays, err6 := queryNumber(r, "since_days", 0, 0, 3650)
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		return nil, err
	}
	f.PodcastID, f.Limit, f.Offset, f.Group, f.Folder = podcast, int(limit), int(offset), group, folder
	if sinceDays > 0 {
		f.PublishedSince = time.Now().UTC().AddDate(0, 0, -int(sinceDays))
	}
	// A dismissed episode leaves the unplayed feeds, except the one of the favorites.
	if f.Listening == store.Unplayed && f.PodcastID == 0 && !f.Favorite && !f.Dismissed {
		f.ExcludeDismissed = true
	}
	return a.episodes(r.Context(), f)
}

func (a *api) episodes(ctx context.Context, f store.EpisodeFilter) (any, error) {
	episodes, total, err := a.Episodes(ctx, f)
	list := make([]episodeJSON, len(episodes))
	for i, e := range episodes {
		list[i] = episodeOf(e)
	}
	return map[string]any{"episodes": list, "total": total}, err
}

func (a *api) getEpisode(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	e, err := a.Episode(r.Context(), id)
	if err == nil && e.Episode.ChaptersURL == "" && e.AudioPath != "" && !e.EmbeddedChapters {
		if ch, chErr := a.Chapters(r.Context(), id); chErr == nil && len(ch) > 0 {
			e.EmbeddedChapters = true
		}
	}
	answer := episodeOf(e)
	answer.Description = e.Episode.Description
	return answer, err
}

func (a *api) chapters(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	list, err := a.Chapters(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"chapters": chaptersOf(list)}, nil
}

func (a *api) transcript(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	list, err := a.Transcript(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"segments": segmentsOf(list)}, nil
}

func (a *api) download(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err == nil {
		err = a.RequestDownload(r.Context(), id)
	}
	if err != nil {
		return nil, err
	}
	return accepted{}, nil
}

func (a *api) dismissEpisode(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.setDismissed(r, true)
}

func (a *api) undismissEpisode(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.setDismissed(r, false)
}

func (a *api) dismissAllInbox(w http.ResponseWriter, r *http.Request) (any, error) {
	sinceDays, err := queryNumber(r, "since_days", 0, 0, 3650)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var since time.Time
	if sinceDays > 0 {
		since = now.AddDate(0, 0, -int(sinceDays))
	}
	n, err := a.DB.DismissAllInbox(r.Context(), now, since)
	if err != nil {
		return nil, err
	}
	return map[string]int{"dismissed": n}, nil
}

func (a *api) setDismissed(r *http.Request, dismissed bool) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	if err := a.DB.SetDismissed(r.Context(), id, dismissed, time.Now()); err != nil {
		return nil, err
	}
	e, err := a.Episode(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return episodeOf(e), nil
}

func progressSource(r *http.Request) string {
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return "api"
	}
	return "web"
}

func (a *api) saveProgress(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body progressJSON
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	body.EpisodeID = id
	l := body.listening()
	l.Source = progressSource(r)
	kept, err := a.SaveProgress(r.Context(), l)
	return progressOf(kept), err
}

func (a *api) listProgress(w http.ResponseWriter, r *http.Request) (any, error) {
	since, err := queryNumber(r, "since", 0, 0, 1<<62)
	if err != nil {
		return nil, err
	}
	all, err := a.DB.ListeningSince(r.Context(), since)
	for _, l := range all {
		since = max(since, l.Revision)
	}
	return map[string]any{"revision": since, "progress": progressList(all)}, err
}

// sendProgress records what an app did, possibly while offline. Unknown
// episodes are left out, so that one of them does not block the others.
func (a *api) sendProgress(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		Progress []progressJSON `json:"progress"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	src := progressSource(r)
	var kept []store.Listening
	for _, p := range body.Progress {
		in := p.listening()
		in.Source = src
		l, err := a.SaveProgress(r.Context(), in)
		if errors.Is(err, store.ErrEpisodeNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		kept = append(kept, l)
	}
	return map[string]any{"progress": progressList(kept)}, nil
}

func (a *api) listQueue(w http.ResponseWriter, r *http.Request) (any, error) {
	return a.episodes(r.Context(), store.EpisodeFilter{Queued: true})
}

func (a *api) replaceQueue(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		EpisodeIDs *[]int64 `json:"episode_ids"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	if body.EpisodeIDs == nil {
		return nil, badRequest("episode_ids is required")
	}
	return nil, a.DB.ReplaceQueue(r.Context(), *body.EpisodeIDs)
}

func (a *api) enqueue(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		EpisodeID int64 `json:"episode_id"`
		First     bool  `json:"first"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	return nil, a.DB.Enqueue(r.Context(), body.EpisodeID, body.First)
}

func (a *api) dequeue(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return nil, a.DB.Dequeue(r.Context(), id)
}

// timeOrNil leaves out an unknown date.
func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
