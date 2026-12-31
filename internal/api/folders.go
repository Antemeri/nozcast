package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

type folderJSON struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	PodcastCount int       `json:"podcast_count"`
	PodcastIDs   []int64   `json:"podcast_ids"`
	CreatedAt    time.Time `json:"created_at"`
}

func folderOf(f store.Folder) folderJSON {
	ids := f.PodcastIDs
	if ids == nil {
		ids = []int64{}
	}
	return folderJSON{
		ID:           f.ID,
		Name:         f.Name,
		PodcastCount: len(ids),
		PodcastIDs:   ids,
		CreatedAt:    f.CreatedAt,
	}
}

func (a *api) listFolders(w http.ResponseWriter, r *http.Request) (any, error) {
	all, err := a.DB.ListFolders(r.Context())
	list := make([]folderJSON, len(all))
	for i, f := range all {
		list[i] = folderOf(f)
	}
	return map[string]any{"folders": list}, err
}

func (a *api) createFolder(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	f, err := a.DB.CreateFolder(r.Context(), body.Name, time.Now())
	return created{folderOf(f)}, err
}

func (a *api) getFolder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	f, err := a.DB.GetFolder(r.Context(), id)
	if err != nil {
		return nil, err
	}
	inFolder := make(map[int64]bool, len(f.PodcastIDs))
	for _, pid := range f.PodcastIDs {
		inFolder[pid] = true
	}
	podcasts, err := a.Podcasts(r.Context())
	if err != nil {
		return nil, err
	}
	matched := make([]podcastJSON, 0, len(f.PodcastIDs))
	for _, p := range podcasts {
		if inFolder[p.ID] {
			matched = append(matched, podcastOf(r.Context(), p))
		}
	}
	return struct {
		folderJSON
		Podcasts []podcastJSON `json:"podcasts"`
	}{folderOf(f), matched}, nil
}

func (a *api) renameFolder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	if err := a.DB.RenameFolder(r.Context(), id, body.Name); err != nil {
		return nil, err
	}
	f, err := a.DB.GetFolder(r.Context(), id)
	return folderOf(f), err
}

func (a *api) deleteFolder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return nil, a.DB.DeleteFolder(r.Context(), id)
}

func (a *api) replaceFolderPodcasts(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		PodcastIDs *[]int64 `json:"podcast_ids"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	if body.PodcastIDs == nil {
		return nil, badRequest("podcast_ids is required")
	}
	return nil, a.DB.ReplaceFolderPodcasts(r.Context(), id, *body.PodcastIDs, time.Now())
}

func (a *api) addPodcastToFolder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		PodcastID int64 `json:"podcast_id"`
	}
	if err := readStrictJSON(r, &body); err != nil {
		return nil, err
	}
	if body.PodcastID < 1 {
		return nil, badRequest("podcast_id must be a positive integer")
	}
	return nil, a.DB.AddPodcastToFolder(r.Context(), id, body.PodcastID, time.Now())
}

func (a *api) removePodcastFromFolder(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	podcastID, err := strconv.ParseInt(r.PathValue("podcast_id"), 10, 64)
	if err != nil || podcastID < 1 {
		return nil, errNotFound
	}
	return nil, a.DB.RemovePodcastFromFolder(r.Context(), id, podcastID)
}
