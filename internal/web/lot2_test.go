package web

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/Antemeri/nozcast/internal/store"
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

func TestDeletingABookmarkThatIsGone(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	has(t, v.do("/signets/999/supprimer", nil, "/signets"), "existe pas") // and not a fault of the server
}

// The titles come from the feeds: they are text, not Markdown. A note is written by its owner, who may want Markdown.
func TestTheExportedTitlesAreNotMarkdown(t *testing.T) {
	got := formatBookmarksMarkdown("Bookmarks", []store.Bookmark{{
		EpisodeID: 7, Position: 65, PodcastTitle: "A [link](https://evil.example)", EpisodeTitle: "<img src=x>\n# *Big*", Note: "see [[Home]]\n#tag",
	}}, "https://noz.example")
	want := "# Bookmarks\n\n" +
		`## A \[link\](https://evil.example) — \<img src=x\> \# \*Big\*` + "\n" +
		"https://noz.example/episodes/7\n\n" +
		"- [1:05](https://noz.example/episodes/7) — see [[Home]] #tag\n\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
