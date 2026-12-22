package web

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func TestHomeCountsWhatTheInboxShows(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	now := time.Now().UTC()
	_, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u3", Title: "L'Heure du Phare"}, []store.Episode{
		{Identity: "1", Title: "Hier", PublishedAt: now.AddDate(0, 0, -1), EnclosureURL: "1"},
		{Identity: "2", Title: "L'an dernier", PublishedAt: now.AddDate(-1, 0, 0), EnclosureURL: "2"},
	}, now)
	v.check(err)

	count := func(page, name string) string {
		found := regexp.MustCompile(name + ` \((\d+)\)`).FindStringSubmatch(page)
		if found == nil {
			t.Fatalf("the page does not count %q", name)
		}
		return found[1]
	}
	home, inbox, all := count(v.get("/", 200), "Boîte de réception"), count(v.get("/boite", 200), "À trier"), count(v.get("/boite?jours=0", 200), "À trier")
	if inbox == all {
		t.Fatalf("the inbox shows %s episodes, old ones or not: this test proves nothing", inbox)
	}
	if home != inbox {
		t.Errorf("home announces %s episodes, the inbox shows %s", home, inbox)
	}
}

func TestEachSettingHasItsOwnButton(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	page := v.get("/reglages", 200)
	if n := strings.Count(page, "Enregistrer la langue"); n != 1 {
		t.Errorf("%d buttons save the language, want 1", n)
	}
	_, playback, _ := strings.Cut(page, `action="/reglages/lecture"`)
	playback, _, _ = strings.Cut(playback, "</form>")
	has(t, "<body>"+playback, ">Enregistrer</button>")
}
