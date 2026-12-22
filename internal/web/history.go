package web

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/Antemeri/nozcast/internal/store"
)

const (
	historyInProgress = "en-cours"
	historyPlayed     = "termines"
)

type historyData struct {
	Tab             string
	InProgressCount int
	PlayedCount     int
	List            episodeList
}

func (w *web) historyPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	tab := r.URL.Query().Get("onglet")
	if tab != historyPlayed {
		tab = historyInProgress
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("decalage"))
	if offset < 0 {
		offset = 0
	}

	_, inProgressCount, err := w.Episodes(r.Context(), store.EpisodeFilter{Listening: store.InProgress, Limit: 1})
	if err != nil {
		return page{}, err
	}
	_, playedCount, err := w.Episodes(r.Context(), store.EpisodeFilter{Listening: store.Played, ByListening: true, Limit: 1})
	if err != nil {
		return page{}, err
	}

	state := store.InProgress
	if tab == historyPlayed {
		state = store.Played
	}
	episodes, total, err := w.Episodes(r.Context(), store.EpisodeFilter{
		Listening:   state,
		ByListening: true,
		Limit:       perPage,
		Offset:      offset,
	})
	if err != nil {
		return page{}, err
	}
	more := ""
	if next := offset + len(episodes); next < total {
		more = fmt.Sprintf("/historique?onglet=%s&decalage=%d", tab, next)
	}
	return page{
		template: "history",
		Title:    translator(r).T("history.title"),
		Section:  "library",
		Data: historyData{
			Tab:             tab,
			InProgressCount: inProgressCount,
			PlayedCount:     playedCount,
			List:            episodeList{Episodes: episodes, More: more},
		},
	}, nil
}
