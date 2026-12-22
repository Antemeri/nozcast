package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/store"
)

type foldersData struct {
	List []store.Folder
}

func (w *web) foldersPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	list, err := w.DB.ListFolders(r.Context())
	return page{
		template: "folders",
		Title:    translator(r).T("folders.title"),
		Section:  "folders",
		Data:     foldersData{List: list},
	}, err
}

type folderData struct {
	Folder    store.Folder
	Podcasts  []library.Podcast
	Available []library.Podcast
	List      episodeList
}

func (w *web) folderPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	f, err := w.DB.GetFolder(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	allPodcasts, err := w.Podcasts(r.Context())
	if err != nil {
		return page{}, err
	}
	inFolder := make(map[int64]bool, len(f.PodcastIDs))
	for _, pid := range f.PodcastIDs {
		inFolder[pid] = true
	}
	var assigned, available []library.Podcast
	for _, p := range allPodcasts {
		if inFolder[p.ID] {
			assigned = append(assigned, p)
		} else {
			available = append(available, p)
		}
	}
	list, err := w.episodeList(r, store.EpisodeFilter{Folder: id, ExcludeDismissed: true})
	if err != nil {
		return page{}, err
	}
	return page{
		template: "folder",
		Title:    f.Name,
		Section:  "folders",
		Data: folderData{
			Folder:    f,
			Podcasts:  assigned,
			Available: available,
			List:      list,
		},
	}, nil
}

func (w *web) createFolder(rw http.ResponseWriter, r *http.Request) {
	f, err := w.DB.CreateFolder(r.Context(), r.PostFormValue("nom"), time.Now())
	if err != nil {
		w.answer(rw, r, "/dossiers", "", err)
		return
	}
	w.answer(rw, r, fmt.Sprintf("/dossiers/%d", f.ID), translator(r).T("msg.folder_created"), nil)
}

func (w *web) renameFolder(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.folder_renamed"), w.DB.RenameFolder(r.Context(), id, r.PostFormValue("nom"))
}

func (w *web) deleteFolder(rw http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = w.DB.DeleteFolder(r.Context(), id)
	}
	w.answer(rw, r, "/dossiers", translator(r).T("msg.folder_deleted"), err)
}

func (w *web) changeFolderPodcast(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	podcastID, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("podcast")), 10, 64)
	if err != nil || podcastID < 1 {
		return "", errNotFound
	}
	switch r.PostFormValue("action") {
	case "ajouter":
		if err := w.DB.AddPodcastToFolder(r.Context(), id, podcastID, time.Now()); err != nil {
			return "", err
		}
		return translator(r).T("msg.folder_podcast_added"), nil
	case "retirer":
		if err := w.DB.RemovePodcastFromFolder(r.Context(), id, podcastID); err != nil {
			return "", err
		}
		return translator(r).T("msg.folder_podcast_removed"), nil
	}
	return "", errNotFound
}

func (w *web) savePodcastFolders(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	if err := r.ParseForm(); err != nil {
		return "", errNotFound
	}
	var folderIDs []int64
	for _, raw := range r.PostForm["folder_id"] {
		fid, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || fid < 1 {
			return "", errNotFound
		}
		folderIDs = append(folderIDs, fid)
	}
	if err := w.DB.SetPodcastFolders(r.Context(), id, folderIDs, time.Now()); err != nil {
		return "", err
	}
	return translator(r).T("msg.podcast_folders_saved"), nil
}
