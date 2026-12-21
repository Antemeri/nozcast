package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func (w *web) toggleFavorite(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	fav := r.PostFormValue("favori") == "oui"
	if err := w.DB.SetFavorite(r.Context(), id, fav, time.Now()); err != nil {
		return "", err
	}
	if fav {
		return translator(r).T("msg.favorite_added"), nil
	}
	return translator(r).T("msg.favorite_removed"), nil
}

func (w *web) addBookmark(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	secs, ok := parseClockSeconds(r.PostFormValue("position"))
	if !ok {
		return "", userErr("err.bookmark_position")
	}
	_, err = w.DB.AddBookmark(r.Context(), id, secs, r.PostFormValue("note"), time.Now())
	if errors.Is(err, store.ErrInvalidBookmark) {
		return "", userErr("err.bookmark_invalid")
	}
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.bookmark_added"), nil
}

func (w *web) deleteBookmark(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	if err := w.DB.DeleteBookmark(r.Context(), id); err != nil {
		return "", err
	}
	return translator(r).T("msg.bookmark_deleted"), nil
}

// parseClockSeconds parses "MM:SS", "HH:MM:SS" or plain seconds into seconds.
func parseClockSeconds(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if !strings.Contains(s, ":") {
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil && v >= 0 && v <= 1e7
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var total float64
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || (i > 0 && n >= 60) {
			return 0, false
		}
		total = total*60 + float64(n)
	}
	return total, total <= 1e7
}
