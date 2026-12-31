package web

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Antemeri/nozcast/internal/store"
)

// A podcast in automatic mode may keep only its most recent copies: the oldest audio files are deleted beyond them.

// keepRule reads the rule of a form: how many copies to keep, and whether only played episodes go.
func keepRule(r *http.Request) (keep int, playedOnly bool, err error) {
	keep, err = strconv.Atoi(strings.TrimSpace(r.FormValue("garder")))
	if err != nil || !slices.Contains(store.KeepChoices, keep) {
		return 0, false, userErr("err.settings_refused", store.MaxNewPerCheckLimit)
	}
	return keep, keep > 0 && r.FormValue("ecoutes") == "oui", nil
}

// saveKeep records the rule of a podcast.
func (w *web) saveKeep(rw http.ResponseWriter, r *http.Request) {
	back := func(message string, err error) {
		id, _ := pathID(r)
		w.answer(rw, r, fmt.Sprintf("/podcasts/%d/modifier?onglet=programmation", id), message, err)
	}
	p, err := w.podcast(r)
	if err != nil {
		back("", err)
		return
	}
	keep, playedOnly, err := keepRule(r)
	if err != nil {
		back("", err)
		return
	}
	if keep > 0 && p.DownloadMode != store.ModeAuto {
		back("", userErr("err.keep_needs_auto"))
		return
	}
	err = w.UpdateSettings(r.Context(), p.ID, store.Settings{
		Mode: p.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, CheckEvery: p.CheckEvery, KeepLast: keep, DeletePlayedOnly: playedOnly,
	})
	back(translator(r).T("msg.keep_saved"), err)
}
