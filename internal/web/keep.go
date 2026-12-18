package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/store"
)

// A podcast in automatic mode may keep only its most recent copies. This is the one place where the owner decides
// that audio files may be deleted, so the page says what would go before the rule is saved.

// keepRule reads the rule of a form or a link: how many copies to keep, and whether only played episodes go.
func keepRule(r *http.Request) (keep int, playedOnly bool, err error) {
	keep, err = strconv.Atoi(strings.TrimSpace(r.FormValue("garder")))
	if err != nil || !slices.Contains(store.KeepChoices, keep) {
		return 0, false, userErr("err.settings_refused", store.MaxNewPerCheckLimit)
	}
	return keep, keep > 0 && r.FormValue("ecoutes") == "oui", nil
}

func keepURL(id int64, keep int, playedOnly bool) string {
	q := url.Values{"garder": {strconv.Itoa(keep)}}
	if playedOnly {
		q.Set("ecoutes", "oui")
	}
	return fmt.Sprintf("/podcasts/%d/modifier/conservation?%s", id, q.Encode())
}

// saveKeep records the rule of a podcast, after the owner has seen what it would delete when it deletes something.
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
	if keep > 0 && r.FormValue("confirmer") != "oui" {
		count, _, err := w.DB.WouldRemove(r.Context(), p.ID, keep, playedOnly, time.Now())
		if err != nil {
			back("", err)
			return
		}
		if count > 0 {
			http.Redirect(rw, r, keepURL(p.ID, keep, playedOnly), http.StatusSeeOther)
			return
		}
	}
	err = w.DB.UpdateSettings(r.Context(), p.ID, store.Settings{
		Mode: p.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, CheckEvery: p.CheckEvery, KeepLast: keep, DeletePlayedOnly: playedOnly,
	})
	back(translator(r).T("msg.keep_saved"), err)
}

type keepData struct {
	Podcast    library.Podcast
	Keep       int
	PlayedOnly bool
	Count      int
	Size       int64
	AutoDelete bool
}

// keepPage shows what a rule would delete and asks for the owner's agreement.
func (w *web) keepPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	keep, playedOnly, err := keepRule(r)
	if err != nil {
		return page{}, err
	}
	p, err := w.Podcast(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	count, size, err := w.DB.WouldRemove(r.Context(), id, keep, playedOnly, time.Now())
	if err != nil {
		return page{}, err
	}
	if count == 0 { // nothing to agree to
		http.Redirect(rw, r, fmt.Sprintf("/podcasts/%d/modifier?onglet=programmation", id), http.StatusSeeOther)
		return page{}, nil
	}
	return page{template: "keep", Title: translator(r).T("keep.confirm.title"), Section: "library",
		Data: keepData{p, keep, playedOnly, count, size, w.Scheduler.AutoDelete()}}, nil
}
