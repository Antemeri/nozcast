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
	has(t, v.get(keepTab, 200), "Copies gardées", "Tout garder", "Les 10 plus récents", "déjà écoutés", `action="/podcasts/1/modifier/conservation"`)
	hasNot(t, v.get(keepTab, 200), "NOZCAST_AUTO_DELETE", "désactivée")
}

func TestTheRuleIsSaved(t *testing.T) {
	v := newVisitor(t)
	v.signUp() // one copy only: nothing is beyond ten
	has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {"10"}}, keepTab), "Règle enregistrée")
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

func TestARuleThatDeletesFilesIsSavedAtOnce(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	withCopies(v) // six copies
	has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}}, keepTab), "enregistrée")
	if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.KeepLast != 3 {
		t.Errorf("keep = %d, want 3", p.KeepLast)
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
}

func TestTheRuleHasEnglishToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	has(t, v.get(keepTab, 200), "Copies kept", "Keep everything", "The 10 most recent", "already played")
	has(t, v.do("/podcasts/1/modifier/conservation", url.Values{"garder": {"3"}}, keepTab), "Rule saved")
}
