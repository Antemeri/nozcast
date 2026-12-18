package web

import (
	"net/http"

	"github.com/Antemeri/nozcast/internal/store"
)

type usersData struct {
	Users       []store.User
	Me          int64
	Name        string // what was typed in the form, kept when it is refused
	NewPassword string // shown once
	NewFor      string
}

func (w *web) usersPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	return w.users(r, usersData{})
}

func (w *web) users(r *http.Request, d usersData) (page, error) {
	var err error
	d.Me = store.UserID(r.Context())
	d.Users, err = w.auth.Users(r.Context())
	return page{template: "users", Title: translator(r).T("users.title"), Section: "settings", Data: d}, err
}

func (w *web) createUser(r *http.Request) (string, error) {
	name := r.PostFormValue("nom")
	admin := r.PostFormValue("administrateur") == "oui"
	if _, err := w.auth.CreateUser(r.Context(), name, r.PostFormValue("mot_de_passe"), admin); err != nil {
		return "", err
	}
	return translator(r).T("msg.user_created"), nil
}

func (w *web) disableUser(r *http.Request) (string, error) { return w.setDisabled(r, true) }
func (w *web) enableUser(r *http.Request) (string, error)  { return w.setDisabled(r, false) }

// setDisabled stops or restores the access of an account. Its listening, its
// queue and its tokens are kept.
func (w *web) setDisabled(r *http.Request, disabled bool) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	if err := w.auth.SetDisabled(r.Context(), id, disabled); err != nil {
		return "", err
	}
	if disabled {
		return translator(r).T("msg.user_disabled"), nil
	}
	return translator(r).T("msg.user_enabled"), nil
}

// resetUserPassword shows the new password itself, since it is kept nowhere.
func (w *web) resetUserPassword(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	user, err := w.DB.UserByID(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	password, err := w.auth.ResetPassword(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	rw.Header().Set("HX-Push-Url", "/utilisateurs")
	return w.users(r, usersData{NewPassword: password, NewFor: user.Name})
}
