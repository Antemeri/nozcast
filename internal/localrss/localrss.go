// Package localrss publishes the downloaded episodes as RSS feeds, each one
// protected by the secret in its address:
//
//	/rss/<token>/feed.xml, /rss/<token>/cover.jpg
//	/rss/<token>/<episode id>/audio.mp3 and image.jpg
package localrss

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

// FeedPath is the path of a local feed on the server.
func FeedPath(token string) string { return "/rss/" + token + "/feed.xml" }

type handler struct {
	db        *store.Store
	files     *downloads.Folder
	log       *slog.Logger
	publicURL string
}

// NewHandler returns the routes below /rss/. publicURL is the address of the
// server as podcast apps see it.
func NewHandler(db *store.Store, files *downloads.Folder, log *slog.Logger, publicURL string) http.Handler {
	h := &handler{db, files, log, publicURL}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rss/{token}/feed.xml", h.withPodcast(h.feed))
	mux.HandleFunc("GET /rss/{token}/{file}", h.withPodcast(h.cover))
	mux.HandleFunc("GET /rss/{token}/{episode}/{file}", h.withPodcast(h.episodeFile))
	return mux
}

// withPodcast finds the podcast of the token, the only way into the routes.
// Nothing below may log the address of the request, because it holds the token.
func (h *handler) withPodcast(next func(http.ResponseWriter, *http.Request, store.Podcast) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.db.PodcastByFeedToken(r.Context(), r.PathValue("token"))
		if err == nil {
			err = next(w, r, p)
		}
		switch {
		case err == nil, r.Context().Err() != nil: // done, or the client is gone
		case errors.Is(err, errNotFound), errors.Is(err, store.ErrPodcastNotFound), errors.Is(err, store.ErrEpisodeNotFound):
			http.NotFound(w, r)
		default:
			h.log.Error("local feed request failed", "podcast_id", p.ID, "error", err)
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
		}
	}
}

var errNotFound = errors.New("not found")

func (h *handler) feed(w http.ResponseWriter, r *http.Request, p store.Podcast) error {
	body, err := h.buildFeed(r.Context(), p, h.publicURL+"/rss/"+r.PathValue("token"))
	if err != nil {
		return err
	}
	h.log.Debug("local feed requested", "podcast", p.Slug, "client", r.RemoteAddr)
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(body)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body)) // answers 304 when the ETag matches
	return nil
}

func (h *handler) cover(w http.ResponseWriter, r *http.Request, p store.Podcast) error {
	path, err := h.files.FindImage(filepath.Join(p.Slug, "cover"))
	if err != nil {
		return err
	}
	if path == "" || r.PathValue("file") != filepath.Base(path) {
		return errNotFound
	}
	return h.files.Serve(w, r, path, "")
}

// episodeFile serves the audio or the image of an episode. The request only
// chooses among the files the database knows: it never forms a path.
func (h *handler) episodeFile(w http.ResponseWriter, r *http.Request, p store.Podcast) error {
	id, err := strconv.ParseInt(r.PathValue("episode"), 10, 64)
	if err != nil {
		return errNotFound
	}
	d, err := h.db.DownloadedEpisode(r.Context(), p.ID, id)
	if err != nil {
		return err
	}
	switch file := r.PathValue("file"); {
	case file == audioName(d):
		h.log.Debug("episode requested", "podcast", p.Slug, "episode_id", id, "range", r.Header.Get("Range"), "client", r.RemoteAddr)
		return h.files.Serve(w, r, d.AudioPath, d.SHA256)
	case strings.HasPrefix(file, "image."):
		path, err := h.files.FindImage(d.BasePath)
		if err != nil {
			return err
		}
		if path == "" || file != imageName(path) {
			return errNotFound
		}
		return h.files.Serve(w, r, path, "")
	default:
		return errNotFound
	}
}

func audioName(d store.Download) string { return "audio" + filepath.Ext(d.AudioPath) }
func imageName(path string) string      { return "image" + filepath.Ext(path) }
