package web

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// openedDaysAgo saves a preview opened that long ago.
func (v *visitor) openedDaysAgo(feed string, days int) int64 {
	v.t.Helper()
	res, err := v.lib.DB.SavePodcast(v.t.Context(), store.Podcast{FeedURL: feed, Title: "Vieil aperçu", Discovery: true},
		[]store.Episode{{Identity: "e", Title: "E", PublishedAt: time.Now(), EnclosureURL: feed + "/e.mp3"}}, time.Now().AddDate(0, 0, -days))
	v.check(err)
	return res.PodcastID
}

func TestSettingsOffersToCleanTheAbandonedPreviews(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/reglages", 200), "/reglages/apercus/nettoyer")

	v.openedDaysAgo("https://idle.example", 10)
	v.openedDaysAgo("https://fresh.example", 1) // too soon
	page := v.get("/reglages", 200)
	has(t, page, `action="/reglages/apercus/nettoyer"`, "1 aperçu", "plus de 7 jours", "sans abonnement")
}

func TestCleaningThePreviewsRemovesOnlyTheAbandonedOnes(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	idle := v.openedDaysAgo("https://idle.example", 10)
	fresh := v.openedDaysAgo("https://fresh.example", 1)

	status, to := v.post("/reglages/apercus/nettoyer", url.Values{}, "/reglages")
	if status != http.StatusSeeOther || to != "/reglages" {
		t.Fatalf("clean = %d %s", status, to)
	}
	if _, err := v.lib.DB.GetPodcast(t.Context(), idle); err == nil {
		t.Error("the abandoned preview is still there")
	}
	if _, err := v.lib.DB.GetPodcast(t.Context(), fresh); err != nil {
		t.Errorf("a recent preview was removed: %v", err)
	}
	for _, id := range []int64{1, 2} {
		if _, err := v.lib.DB.GetPodcast(t.Context(), id); err != nil {
			t.Errorf("podcast %d of the library was removed: %v", id, err)
		}
	}
	hasNot(t, v.get("/reglages", 200), "/reglages/apercus/nettoyer")
}

func TestOnlyTheAdministratorCleansThePreviews(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	idle := v.openedDaysAgo("https://idle.example", 10)
	v.addMember("bob")
	v.logInAs("bob")
	hasNot(t, v.get("/reglages", 200), "/reglages/apercus/nettoyer")
	if status, _ := v.post("/reglages/apercus/nettoyer", url.Values{}, "/reglages"); status != http.StatusForbidden {
		t.Errorf("a member cleaned the previews: %d", status)
	}
	if _, err := v.lib.DB.GetPodcast(t.Context(), idle); err != nil {
		t.Errorf("the preview is gone: %v", err)
	}
}
