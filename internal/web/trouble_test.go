package web

import (
	"testing"
	"time"
)

// fail makes the feed of the podcast fail since days days, with the error.
func (v *visitor) fail(id int64, days int, reason string) {
	v.t.Helper()
	since := time.Now().AddDate(0, 0, -days)
	v.check(v.lib.DB.MarkFetchFailed(v.t.Context(), id, reason, time.Now().Add(time.Hour), since))
}

func TestTheHomePageWarnsAboutAFeedThatIsGone(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/", 200), "ne répond plus", "n'existe plus")

	v.fail(1, 1, "unexpected HTTP status 404 Not Found") // too recent
	hasNot(t, v.get("/", 200), "n'existe plus")

	v.fail(1, 1, "unexpected HTTP status 404 Not Found")
	v.check(v.lib.DB.MarkFetched(t.Context(), 1, "", "", time.Now()))
	v.fail(1, 6, "unexpected HTTP status 404 Not Found")
	page := v.get("/", 200)
	has(t, page, `role="alert"`, "Pod &lt;b&gt;", "n'existe plus", "depuis 6 jours", `href="/podcasts/1"`, "Les nouveaux épisodes n'arrivent plus")
}

func TestTheHomePageSaysThatAFeedDoesNotAnswer(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.fail(1, 4, "Get: timeout")
	has(t, v.get("/", 200), "ne répond plus", "depuis 4 jours")
}

func TestTheWarningIsForTheAdministrator(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.fail(1, 6, "unexpected HTTP status 410 Gone")
	v.addMember("bob")
	v.logInAs("bob")
	hasNot(t, v.get("/", 200), "n'existe plus", "ne répond plus")
}

func TestAPodcastThatIsNotFollowedAnyMoreIsNotWarnedAbout(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.fail(1, 6, "unexpected HTTP status 404 Not Found")
	v.check(v.lib.DB.Unsubscribe(t.Context(), 1))
	hasNot(t, v.get("/", 200), "n'existe plus")
}
