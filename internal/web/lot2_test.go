package web

import (
	"fmt"
	"net/url"
	"testing"
)

func TestWebFavoritesFeedAndBookmarks(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	// Empty favorites feed before favoriting.
	home := v.get("/?liste=favoris", 200)
	has(t, home, "Aucun nouvel épisode dans tes podcasts favoris")

	// Mark podcast 1 as favorite.
	v.post("/podcasts/1/favori", url.Values{"favori": {"oui"}}, "/")
	home = v.get("/?liste=favoris", 200)
	has(t, home, "Archivé")
	lib := v.get("/bibliotheque", 200)
	has(t, lib, "Favoris", "Pod &lt;b&gt;")

	// Add a timestamped bookmark on an episode, verify it appears, then delete it.
	epID := v.ids["Archivé"]
	v.post(fmt.Sprintf("/episodes/%d/signets", epID), url.Values{"position": {"02:05"}, "note": {"Moment fort"}}, "/")
	epPage := v.get(fmt.Sprintf("/episodes/%d", epID), 200)
	has(t, epPage, "2:05", "Moment fort", `data-at="125"`)

	v.post("/signets/1/supprimer", url.Values{}, "/")
	epPage = v.get(fmt.Sprintf("/episodes/%d", epID), 200)
	hasNot(t, epPage, "Moment fort")
}
