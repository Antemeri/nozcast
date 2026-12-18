package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

type playlistJSON struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	EpisodeCount int       `json:"episode_count"`
	CreatedAt    time.Time `json:"created_at"`
}

func playlistOf(p store.Playlist) playlistJSON {
	return playlistJSON{p.ID, p.Name, p.Episodes, p.CreatedAt}
}

func (a *api) listPlaylists(w http.ResponseWriter, r *http.Request) (any, error) {
	all, err := a.DB.ListPlaylists(r.Context())
	list := make([]playlistJSON, len(all))
	for i, p := range all {
		list[i] = playlistOf(p)
	}
	return map[string]any{"playlists": list}, err
}

func (a *api) createPlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	p, err := a.DB.CreatePlaylist(r.Context(), body.Name)
	return created{playlistOf(p)}, err
}

func (a *api) getPlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	p, err := a.DB.GetPlaylist(r.Context(), id)
	if err != nil {
		return nil, err
	}
	episodes, _, err := a.Episodes(r.Context(), store.EpisodeFilter{Playlist: id})
	list := make([]episodeJSON, len(episodes))
	for i, e := range episodes {
		list[i] = episodeOf(e)
	}
	return struct {
		playlistJSON
		Episodes []episodeJSON `json:"episodes"`
	}{playlistOf(p), list}, err
}

func (a *api) renamePlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	if err := a.DB.RenamePlaylist(r.Context(), id, body.Name); err != nil {
		return nil, err
	}
	p, err := a.DB.GetPlaylist(r.Context(), id)
	return playlistOf(p), err
}

func (a *api) deletePlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return nil, a.DB.DeletePlaylist(r.Context(), id)
}

func (a *api) replacePlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		EpisodeIDs *[]int64 `json:"episode_ids"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	if body.EpisodeIDs == nil {
		return nil, badRequest("episode_ids is required")
	}
	return nil, a.DB.ReplacePlaylist(r.Context(), id, *body.EpisodeIDs)
}

func (a *api) addToPlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		EpisodeID int64 `json:"episode_id"`
	}
	if err := readJSON(r, &body); err != nil {
		return nil, err
	}
	return nil, a.DB.AddToPlaylist(r.Context(), id, body.EpisodeID)
}

func (a *api) removeFromPlaylist(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	episode, err := strconv.ParseInt(r.PathValue("episode_id"), 10, 64)
	if err != nil || episode < 1 {
		return nil, errNotFound
	}
	return nil, a.DB.RemoveFromPlaylist(r.Context(), id, episode)
}
