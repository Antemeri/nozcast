package web

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/Antemeri/nozcast/internal/store"
)

// A playlist is a list of episodes that a person makes for themselves. Each account has its own.

type playlistsData struct{ List []store.Playlist }

func (w *web) playlistsPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	list, err := w.DB.ListPlaylists(r.Context())
	return page{template: "playlists", Title: translator(r).T("playlists.title"), Section: "playlists", Data: playlistsData{list}}, err
}

type playlistData struct {
	Playlist store.Playlist
	Episodes []store.EpisodeView
}

func (w *web) playlistPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	p, err := w.DB.GetPlaylist(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	episodes, _, err := w.Episodes(r.Context(), store.EpisodeFilter{Playlist: id})
	return page{template: "playlist", Title: p.Name, Section: "playlists", Data: playlistData{p, episodes}}, err
}

func (w *web) createPlaylist(rw http.ResponseWriter, r *http.Request) {
	p, err := w.DB.CreatePlaylist(r.Context(), r.PostFormValue("nom"))
	if err != nil {
		w.answer(rw, r, "/playlists", "", err)
		return
	}
	w.answer(rw, r, fmt.Sprintf("/playlists/%d", p.ID), translator(r).T("msg.playlist_created"), nil)
}

func (w *web) renamePlaylist(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.playlist_renamed"), w.DB.RenamePlaylist(r.Context(), id, r.PostFormValue("nom"))
}

func (w *web) deletePlaylist(rw http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = w.DB.DeletePlaylist(r.Context(), id)
	}
	w.answer(rw, r, "/playlists", translator(r).T("msg.playlist_deleted"), err)
}

// changePlaylist adds, removes or moves one episode of a playlist.
func (w *web) changePlaylist(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	episode, err := strconv.ParseInt(r.PostFormValue("episode"), 10, 64)
	if err != nil {
		return "", errNotFound
	}
	switch r.PostFormValue("action") {
	case "retirer":
		return "", w.DB.RemoveFromPlaylist(r.Context(), id, episode)
	case "monter":
		return "", w.moveInPlaylist(r, id, episode, -1)
	case "descendre":
		return "", w.moveInPlaylist(r, id, episode, 1)
	}
	return "", errNotFound
}

func (w *web) moveInPlaylist(r *http.Request, id, episode int64, by int) error {
	list, _, err := w.Episodes(r.Context(), store.EpisodeFilter{Playlist: id})
	if err != nil {
		return err
	}
	ids := make([]int64, len(list))
	at := -1
	for i, e := range list {
		if ids[i] = e.Episode.ID; ids[i] == episode {
			at = i
		}
	}
	if to := at + by; at >= 0 && to >= 0 && to < len(ids) {
		ids[at], ids[to] = ids[to], ids[at]
	}
	return w.DB.ReplacePlaylist(r.Context(), id, ids)
}

// playlistToQueue puts the episodes of a playlist at the end of the play queue, in order.
func (w *web) playlistToQueue(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	if _, err := w.DB.GetPlaylist(r.Context(), id); err != nil {
		return "", err
	}
	list, _, err := w.Episodes(r.Context(), store.EpisodeFilter{Playlist: id})
	if err != nil {
		return "", err
	}
	for _, e := range list {
		if err := w.DB.Enqueue(r.Context(), e.Episode.ID, false); err != nil {
			return "", err
		}
	}
	return translator(r).N("msg.playlist_queued", len(list)), nil
}

// addToPlaylist puts the episode of a page into a playlist chosen on it.
func (w *web) addToPlaylist(r *http.Request) (string, error) {
	episode, err := pathID(r)
	if err != nil {
		return "", err
	}
	id, err := strconv.ParseInt(r.PostFormValue("playlist"), 10, 64)
	if err != nil {
		return "", errNotFound
	}
	p, err := w.DB.GetPlaylist(r.Context(), id)
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.playlist_added", p.Name), w.DB.AddToPlaylist(r.Context(), id, episode)
}
