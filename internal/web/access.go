package web

import (
	"errors"
	"html/template"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
	"github.com/Antemeri/nozcast/internal/updates"
)

// form is a form shown again with what was wrong.
type form struct {
	Name  string
	Error string
}

func (w *web) loginPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	ready, err := w.auth.HasAccount(r.Context())
	if err != nil {
		return page{}, err
	}
	if !ready {
		http.Redirect(rw, r, "/bienvenue", http.StatusSeeOther)
		return page{}, nil
	}
	return page{template: "login", Title: translator(r).T("login.title"), Data: form{}}, nil
}

func (w *web) login(rw http.ResponseWriter, r *http.Request) {
	name := r.PostFormValue("nom")
	if err := w.auth.Login(rw, r, name, r.PostFormValue("mot_de_passe")); err != nil {
		client := w.auth.ClientIP(r)
		w.log.Warn("login refused", "client", client, "reason", err)
		_ = w.DB.LogActivity(r.Context(), store.Activity{
			Category: store.ActivityAuth, Level: store.LevelWarn,
			Event: store.LoginFailed, Summary: client,
		})
		status, text := w.explain(r, err)
		w.render(rw, r, status, page{template: "login", Title: translator(r).T("login.title"), Data: form{name, text}})
		return
	}
	http.Redirect(rw, r, "/", http.StatusSeeOther)
}

var proxyHeaders = []string{
	"X-Forwarded-For", "Forwarded", "X-Real-IP",
	"CF-Connecting-IP", "True-Client-IP", "X-Forwarded-Host", "X-Forwarded-Proto",
}

// maySetup tells whether a request comes directly from the local network and not
// through any reverse proxy: the first visitor creates the account, it must not be a stranger.
func maySetup(r *http.Request) bool {
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return auth.IsPrivate(host)
}

func (w *web) setupPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	ready, err := w.auth.HasAccount(r.Context())
	if err != nil {
		return page{}, err
	}
	if ready {
		http.Redirect(rw, r, "/connexion", http.StatusSeeOther)
		return page{}, nil
	}
	return page{template: "setup", Title: translator(r).T("setup.title"), Data: setupForm{Allowed: maySetup(r), Stats: w.statsBox(true, true)}}, nil
}

type setupForm struct {
	form
	Allowed bool
	Stats   *statsBox
}

// statsBox turns the version check and the anonymous statistics on or off, and shows what is sent.
type statsBox struct {
	On      bool
	Message string
}

// statsBox returns nil when NOZCAST_UPDATE_CHECK is false: there is nothing to choose.
func (w *web) statsBox(on, installing bool) *statsBox {
	if w.Updates == nil {
		return nil
	}
	return &statsBox{on, w.Updates.Message(installing)}
}

func (w *web) setup(rw http.ResponseWriter, r *http.Request) {
	name, password, stats := r.PostFormValue("nom"), r.PostFormValue("mot_de_passe"), r.PostFormValue("actif") != ""
	var err error
	switch {
	case !maySetup(r):
		err = userErr("err.setup_local")
	case password != r.PostFormValue("confirmation"):
		err = userErr("err.passwords_differ")
	default:
		err = w.auth.CreateAccount(r.Context(), name, password)
	}
	if errors.Is(err, store.ErrAccountExists) {
		http.Redirect(rw, r, "/connexion", http.StatusSeeOther)
		return
	}
	if err != nil {
		status, text := w.explain(r, err)
		w.render(rw, r, status, page{template: "setup", Title: translator(r).T("setup.title"), Data: setupForm{form{name, text}, maySetup(r), w.statsBox(stats, true)}})
		return
	}
	w.log.Info("account created", "client", w.auth.ClientIP(r))
	if err := w.Updates.Welcome(stats); err != nil {
		w.log.Warn("could not keep the choice about the version check and the anonymous statistics", "error", err)
	}
	w.login(rw, r)
}

func (w *web) logout(rw http.ResponseWriter, r *http.Request) {
	if err := w.auth.Logout(rw, r); err != nil {
		w.showError(rw, r, err)
		return
	}
	http.Redirect(rw, r, "/connexion", http.StatusSeeOther)
}

func (w *web) changePassword(r *http.Request) (string, error) {
	next := r.PostFormValue("nouveau")
	if next != r.PostFormValue("confirmation") {
		return "", userErr("err.new_passwords_differ")
	}
	err := w.auth.ChangePassword(r, r.PostFormValue("actuel"), next)
	if errors.Is(err, auth.ErrBadCredentials) {
		err = userErr("err.password_wrong")
	}
	return translator(r).T("msg.password_changed"), err
}

type settings struct {
	Update       *updates.Release // for the administrator: the version to update to
	Stats        *statsBox        // for the administrator
	Language     string           // the language this person chose, empty to follow their browser
	Languages    []i18n.Language
	AutoComplete int // 0 = off, else 90/95/98 (capped to last 2 minutes)
	Tokens       []store.APIToken
	NewToken     string // shown once
	NewName      string
	NewQR        template.HTML // inline SVG QR code shown once alongside NewToken
	Overview     any
	Previews     int // previews that nobody went on with, for the administrator
}

func (w *web) settingsPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	return w.settings(r, settings{})
}

func (w *web) settings(r *http.Request, data settings) (p page, err error) {
	data.Tokens, err = w.DB.ListAPITokens(r.Context(), store.UserID(r.Context()))
	user, _ := auth.UserFrom(r.Context())
	data.Language, data.Languages = user.Language, i18n.Languages()
	data.AutoComplete = user.AutoCompletePercent
	if err == nil && user.Admin {
		data.Update, data.Stats = w.Updates.Newer(), w.statsBox(w.Updates.On(), false)
		data.Previews, err = w.AbandonedPreviews(r.Context())
	}
	return page{template: "settings", Title: translator(r).T("nav.settings"), Section: "settings", Data: data}, err
}

// createToken shows the new token itself, since it is kept nowhere.
func (w *web) createToken(rw http.ResponseWriter, r *http.Request) (page, error) {
	name := r.PostFormValue("nom")
	token, err := w.auth.CreateAPIToken(r.Context(), store.UserID(r.Context()), name)
	if err != nil {
		w.answer(rw, r, "/reglages", "", err)
		return page{}, nil
	}
	rw.Header().Set("HX-Push-Url", "/reglages")
	serverURL := strings.TrimRight(w.PublicURL, "/")
	if serverURL == "" && r.Host != "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		serverURL = scheme + "://" + r.Host
	}
	var qr template.HTML
	if serverURL != "" {
		qr, _ = qrSVG(connectionQRURI(serverURL, token), translator(r).T("settings.tokens.qr_label"))
	}
	return w.settings(r, settings{NewToken: token, NewName: name, NewQR: qr})
}

func (w *web) revokeToken(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.token_revoked"), w.DB.DeleteAPIToken(r.Context(), store.UserID(r.Context()), id)
}

// cleanPreviews removes the previews that no one went on with. It removes no audio file.
func (w *web) cleanPreviews(r *http.Request) (string, error) {
	done, err := w.CleanPreviews(r.Context())
	if err != nil {
		return "", err
	}
	return translator(r).N("msg.previews_cleaned", done.Podcasts), nil
}

// setLanguage saves the language of the interface for the person who asks. The
// message is already in the language they chose.
func (w *web) setLanguage(r *http.Request) (string, error) {
	language := r.PostFormValue("langue")
	if err := w.DB.SetUserLanguage(r.Context(), store.UserID(r.Context()), language); err != nil {
		if errors.Is(err, store.ErrBadLanguage) {
			return "", userErr("err.language")
		}
		return "", err
	}
	if language == "" {
		language = i18n.Negotiate(r.Header.Get("Accept-Language"))
	}
	return i18n.New(language).T("msg.language_saved"), nil
}

// setPlayback saves the user's auto-completion threshold.
func (w *web) setPlayback(r *http.Request) (string, error) {
	pct, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("fin_auto")))
	if err != nil {
		return "", store.ErrInvalidSettings
	}
	if err := w.DB.SetUserAutoComplete(r.Context(), store.UserID(r.Context()), pct); err != nil {
		return "", err
	}
	return translator(r).T("msg.playback_saved"), nil
}

// setStats turns the version check and the anonymous statistics on or off.
func (w *web) setStats(r *http.Request) (string, error) {
	on := r.PostFormValue("actif") != ""
	if err := w.Updates.SetOn(on); err != nil {
		return "", err
	}
	if on {
		return translator(r).T("msg.stats_on"), nil
	}
	return translator(r).T("msg.stats_off"), nil
}

// hideUpdate closes the notice of a new version, until the next one.
func (w *web) hideUpdate(*http.Request) (string, error) { return "", w.Updates.Hide() }

// noteUsage is what a page says when it opens: in a browser, or installed as an app.
func (w *web) noteUsage(rw http.ResponseWriter, r *http.Request) {
	kind := updates.Web
	if r.PostFormValue("mode") == updates.PWA {
		kind = updates.PWA
	}
	w.Updates.Saw(kind)
	rw.WriteHeader(http.StatusNoContent)
}

// exportOPML sends the library subscriptions as a downloadable OPML 2.0 file.
func (w *web) exportOPML(rw http.ResponseWriter, r *http.Request) {
	local := r.URL.Query().Get("type") == "local"
	data, err := w.ExportOPML(r.Context(), local)
	if err != nil {
		w.showError(rw, r, err)
		return
	}
	filename := "nozcast-subscriptions.opml"
	if local {
		filename = "nozcast-local-feeds.opml"
	}
	rw.Header().Set("Content-Type", "text/x-opml; charset=utf-8")
	rw.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(http.StatusOK)
	_, _ = rw.Write(data)
}
