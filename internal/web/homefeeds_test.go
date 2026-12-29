package web

import (
	"net/url"
	"strings"
	"testing"
)

// The fixture has three episodes in a followed podcast: one downloaded ("Archivé"),
// one that is not ("Absent") and one that failed ("Raté").
func TestTheHomePageOffersTheDownloadedAndAllTheSubscriptions(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	home := v.get("/", 200)
	has(t, home, "Archivé", `href="/?liste=telecharges"`, `href="/?liste=tous"`, "Tous mes abonnements")
	hasNot(t, home, "Absent", "Raté")
	has(t, home, `<a href="/?liste=telecharges" aria-current="true">`)

	all := v.get("/?liste=tous", 200)
	has(t, all, "Archivé", "Absent", "Raté", `<a href="/?liste=tous" aria-current="true">`)
}

func TestTheListChosenOnTheHomePageIsKept(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.get("/?liste=tous", 200)
	has(t, v.get("/", 200), "Absent") // the next visit, with no choice, comes back to the same list
	v.get("/?liste=telecharges", 200)
	hasNot(t, v.get("/", 200), "Absent")
	hasNot(t, v.get("/?liste=nimporte", 200), "Absent") // an unknown list is the default one
}

func TestTheListOfAllTheSubscriptionsLeavesOutWhatIsNotFollowed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.check(v.lib.DB.Unsubscribe(t.Context(), 1))
	page := v.get("/?liste=tous", 200)
	hasNot(t, page, "Absent", "Raté")
}

func TestTheHomeListsHaveEnglishToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	page := v.get("/?liste=tous", 200)
	has(t, page, "All my subscriptions", "Downloaded", "New episodes")
	if strings.Contains(page, "Tous mes") {
		t.Error("French left on the English page")
	}
}

func TestTheFavoritesListKeepsTheDismissedEpisodes(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.post("/podcasts/1/favori", url.Values{"favori": {"oui"}}, "/podcasts/1")
	v.post("/boite/tout-ignorer", url.Values{"jours": {"0"}}, "/boite?jours=0")

	has(t, v.get("/?liste=favoris", 200), "Archivé", "Absent", "Raté")
	hasNot(t, v.get("/?liste=tous", 200), "Archivé", "Absent", "Raté")
	hasNot(t, v.get("/?liste=telecharges", 200), "Archivé")
}
