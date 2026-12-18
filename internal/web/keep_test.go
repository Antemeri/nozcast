package web

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// withCopies gives podcast 1 five more episodes with a copy each, all older than the others, so that it has six.
func withCopies(v *visitor) {
	v.t.Helper()
	day := time.Date(2026, 6, 1, 5, 0, 0, 0, time.UTC)
	var eps []store.Episode
	for i := range 5 {
		eps = append(eps, store.Episode{Identity: fmt.Sprint("old", i), Title: fmt.Sprint("Copie ", i), PublishedAt: day.AddDate(0, 0, i), EnclosureURL: "x"})
	}
	_, err := v.lib.DB.SavePodcast(v.t.Context(), store.Podcast{FeedURL: "u1", Title: "Pod <b>"}, eps, day)
	v.check(err)
	list, err := v.lib.DB.ListEpisodes(v.t.Context(), 1)
	v.check(err)
	for _, e := range list {
		if e.Identity[0] == 'o' {
			v.check(v.lib.DB.SaveDownload(v.t.Context(), store.Download{Episode: e, Status: store.DownloadDone, BasePath: "pod/" + e.Identity, AudioPath: "pod/" + e.Identity + ".mp3", Size: 1000, CompletedAt: day}))
		}
	}
}

const keepTab = "/podcasts/1/modifier?onglet=programmation"

func TestTheRuleThatLimitsCopiesIsOnTheSchedulePage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	has(t, v.get(keepTab, 200), "Copies conservées", "Tout garder", "Les 10 plus récents", "déjà écoutés", `action="/podcasts/1/modifier/conservation"`)
	has(t, v.get(keepTab, 200), "désactivée sur ce serveur") // the switch of the server is off in the tests
}

func TestARuleThatDeletesNothingIsSavedAtOnce(t *testing.T) {
	v := newVisitor(t)
	v.signUp() // one copy only: nothing is beyond ten
	has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {"10"}}, keepTab), "Règle de conservation enregistrée")
	p, err := v.lib.DB.GetPodcast(t.Context(), 1)
	v.check(err)
	if p.KeepLast != 10 || p.DeletePlayedOnly {
		t.Errorf("podcast = keep %d, played only %v, want 10 and false", p.KeepLast, p.DeletePlayedOnly)
	}
	has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {"5"}, "ecoutes": {"oui"}}, keepTab), "enregistrée")
	if p, _ = v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 5 || !p.DeletePlayedOnly {
		t.Errorf("podcast = keep %d, played only %v, want 5 and true", p.KeepLast, p.DeletePlayedOnly)
	}
}

func TestARuleThatDeletesFilesAsksFirst(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	withCopies(v) // six copies

	status, to := v.post("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}}, keepTab)
	if status != http.StatusSeeOther || to != "/podcasts/1/modifier/conservation?garder=3" {
		t.Fatalf("POST = %d %s, want a page to confirm", status, to)
	}
	if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 0 {
		t.Fatalf("keep = %d, want nothing saved before the owner agrees", p.KeepLast)
	}
	page := v.get(to, 200)
	has(t, page, "Supprimer d&#39;anciennes copies", "3 fichiers audio", "Oui, appliquer la règle", `name="confirmer"`, `name="garder" value="3"`)

	has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}, "confirmer": {"oui"}}, keepTab), "enregistrée")
	if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 3 {
		t.Errorf("keep = %d, want 3 after the owner agreed", p.KeepLast)
	}

	// Played only: nothing was played, so nothing would go, and the rule is saved without a question.
	status, to = v.post("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}, "ecoutes": {"oui"}}, keepTab)
	if status != http.StatusSeeOther || to != keepTab {
		t.Errorf("POST = %d %s, want it saved at once: no episode is played", status, to)
	}

	// The whole list again: the audio of the oldest copies is not touched by the page.
	if _, err := v.lib.DB.EpisodeView(t.Context(), v.ids["Archivé"]); err != nil {
		t.Error(err)
	}
}

func TestTheRuleIsRefusedWhenItIsNotOneOfTheChoices(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	for _, bad := range []string{"1", "-3", "abc", "", "1000"} {
		has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {bad}}, keepTab), "pas acceptés")
	}
	if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 0 {
		t.Errorf("keep = %d, want 0", p.KeepLast)
	}
	if got := v.get("/podcasts/1/modifier/conservation?garder=abc", 400); got == "" {
		t.Error("the confirmation page must refuse a rule that is not a choice")
	}
}

func TestChangingTheOtherSettingsKeepsTheRuleUnlessTheModeIsNotAutomatic(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.check(v.lib.DB.UpdateSettings(t.Context(), 1, store.Settings{Mode: store.ModeAuto, MaxNewPerCheck: 3, KeepLast: 10, DeletePlayedOnly: true}))
	save := func(mode string) {
		v.do("/podcasts/1/modifier/programmation", url.Values{"mode": {mode}, "max": {"4"}, "frequence": {"0"}}, keepTab)
	}
	save("auto")
	if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 10 || !p.DeletePlayedOnly || p.MaxNewPerCheck != 4 {
		t.Errorf("podcast = %+v, want the rule kept", p)
	}
	save("manual")
	if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 0 || p.DeletePlayedOnly {
		t.Errorf("podcast = keep %d, played only %v, want the rule cleared outside the automatic mode", p.KeepLast, p.DeletePlayedOnly)
	}
}

func TestOnlyTheAdministratorChoosesTheRule(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	v.logInAs("bob")
	if status, _ := v.post("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}}, "/"); status != http.StatusForbidden {
		t.Errorf("a member chose the rule: %d", status)
	}
	v.get("/podcasts/1/modifier/conservation?garder=3", http.StatusForbidden)
}

func TestTheRuleHasEnglishToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	withCopies(v)
	v.headers["Accept-Language"] = "en"
	has(t, v.get(keepTab, 200), "Copies kept", "Keep everything", "The 10 most recent", "already played")
	_, to := v.post("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}}, keepTab)
	has(t, v.get(to, 200), "Delete old copies?", "3 audio files", "Yes, apply the rule")
}
