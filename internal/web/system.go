package web

import (
	"net/http"

	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/store"
)

type systemPageData struct {
	Health   library.Health
	Category string
	Filters  []choice
	Events   []store.Activity
}

func (w *web) systemPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	tr := translator(r)
	health, err := w.SystemHealth(r.Context())
	if err != nil {
		return page{}, err
	}
	cat := r.URL.Query().Get("categorie")
	switch cat {
	case "", store.ActivityFeed, store.ActivityDownload, store.ActivitySystem, store.ActivityAuth:
	default:
		cat = ""
	}
	events, err := w.DB.ListActivity(r.Context(), cat, "", 100)
	if err != nil {
		return page{}, err
	}
	d := systemPageData{Health: health, Category: cat, Events: events}
	for _, f := range []struct{ key, label string }{
		{"", tr.T("system.filter.all")},
		{store.ActivityDownload, tr.T("system.filter.download")},
		{store.ActivityFeed, tr.T("system.filter.feed")},
		{store.ActivitySystem, tr.T("system.filter.system")},
		{store.ActivityAuth, tr.T("system.filter.auth")},
	} {
		u := "/systeme"
		if f.key != "" {
			u += "?categorie=" + f.key
		}
		d.Filters = append(d.Filters, choice{Label: f.label, URL: u, Selected: f.key == cat})
	}
	return page{template: "system", Title: tr.T("system.title"), Section: "settings", Data: d}, nil
}

func (w *web) systemBackup(r *http.Request) (string, error) {
	name, err := w.TriggerBackup(r.Context())
	if err != nil {
		return "", err
	}
	return translator(r).T("system.backup.done", name), nil
}

func (w *web) systemCheck(r *http.Request) (string, error) {
	if !w.StartIntegrityCheck(r.Context()) {
		return translator(r).T("system.check.already"), nil
	}
	return translator(r).T("system.check.started"), nil
}
