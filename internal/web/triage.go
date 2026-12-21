package web

import (
	"net/http"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

type inboxData struct {
	Tab            string // "a-trier" or "ignores"
	InboxCount     int
	DismissedCount int
	List           episodeList
}

func (w *web) inboxPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	tab := r.URL.Query().Get("onglet")
	if tab != "ignores" {
		tab = "a-trier"
	}
	_, inboxTotal, err := w.Episodes(r.Context(), store.EpisodeFilter{Inbox: true, Limit: 1})
	if err != nil {
		return page{}, err
	}
	_, dismissedTotal, err := w.Episodes(r.Context(), store.EpisodeFilter{Dismissed: true, Limit: 1})
	if err != nil {
		return page{}, err
	}
	f := store.EpisodeFilter{Inbox: true}
	triage := "inbox"
	if tab == "ignores" {
		f = store.EpisodeFilter{Dismissed: true}
		triage = "dismissed"
	}
	list, err := w.episodeList(r, f)
	if err != nil {
		return page{}, err
	}
	list.Triage = triage
	return page{
		template: "inbox",
		Title:    translator(r).T("inbox.title"),
		Section:  "home",
		Data: inboxData{
			Tab:            tab,
			InboxCount:     inboxTotal,
			DismissedCount: dismissedTotal,
			List:           list,
		},
	}, nil
}

func (w *web) toggleDismiss(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	dismiss := r.PostFormValue("ignorer") == "oui"
	if err := w.DB.SetDismissed(r.Context(), id, dismiss, time.Now()); err != nil {
		return "", err
	}
	if dismiss {
		return translator(r).T("msg.episode_dismissed"), nil
	}
	return translator(r).T("msg.episode_restored"), nil
}

func (w *web) dismissAllInbox(r *http.Request) (string, error) {
	n, err := w.DB.DismissAllInbox(r.Context(), time.Now())
	if err != nil {
		return "", err
	}
	if n == 0 {
		return translator(r).T("msg.inbox_dismissed_all.none"), nil
	}
	return translator(r).N("msg.inbox_dismissed_all", n), nil
}
