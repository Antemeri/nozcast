package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

const defaultInboxDays = 21

type inboxData struct {
	Tab            string // "a-trier" or "ignores"
	Days           int    // 0 = all, otherwise number of recent days (default 21 = 3 weeks)
	InboxCount     int
	DismissedCount int
	List           episodeList
}

func parseInboxDays(raw string) int {
	if raw == "" {
		return defaultInboxDays
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 3650 {
		return defaultInboxDays
	}
	return n
}

// inboxSince is the oldest day that the inbox shows for a number of days, or no day for all of them.
func inboxSince(days int) time.Time {
	if days == 0 {
		return time.Time{}
	}
	return time.Now().UTC().AddDate(0, 0, -days)
}

func (w *web) inboxPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	tab := r.URL.Query().Get("onglet")
	if tab != "ignores" {
		tab = "a-trier"
	}
	days := parseInboxDays(r.URL.Query().Get("jours"))
	since := inboxSince(days)
	_, inboxTotal, err := w.Episodes(r.Context(), store.EpisodeFilter{Inbox: true, PublishedSince: since, Limit: 1})
	if err != nil {
		return page{}, err
	}
	_, dismissedTotal, err := w.Episodes(r.Context(), store.EpisodeFilter{Dismissed: true, Limit: 1})
	if err != nil {
		return page{}, err
	}
	f := store.EpisodeFilter{Inbox: true, PublishedSince: since}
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
		Section:  "inbox",
		Data: inboxData{
			Tab:            tab,
			Days:           days,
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
	days := parseInboxDays(r.PostFormValue("jours"))
	now := time.Now().UTC()
	var since time.Time
	if days > 0 {
		since = now.AddDate(0, 0, -days)
	}
	n, err := w.DB.DismissAllInbox(r.Context(), now, since)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return translator(r).T("msg.inbox_dismissed_all.none"), nil
	}
	return translator(r).N("msg.inbox_dismissed_all", n), nil
}
