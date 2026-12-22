package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// create makes a playlist and returns its path.
func (v *visitor) createPlaylist(name string) string {
	v.t.Helper()
	status, to := v.post("/playlists", url.Values{"nom": {name}}, "/playlists")
	if status != http.StatusSeeOther || !strings.HasPrefix(to, "/playlists/") {
		v.t.Fatalf("create playlist %q = %d %s", name, status, to)
	}
	return to
}

func TestPlaylistsAreCreatedAndListed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	has(t, v.get("/playlists", 200), "Playlists", "Aucune playlist", `action="/playlists"`)
	has(t, v.get("/bibliotheque", 200), `href="/playlists"`)

	path := v.createPlaylist("Route des vacances")
	has(t, v.get("/playlists", 200), "Route des vacances", fmt.Sprintf(`href="%s"`, path), "0 épisode")
	has(t, v.get(path, 200), "Route des vacances", "Cette playlist est vide")

	has(t, v.do("/playlists", url.Values{"nom": {"route des vacances"}}, "/playlists"), "déjà")
	has(t, v.do("/playlists", url.Values{"nom": {"  "}}, "/playlists"), "1 à 60 caractères")
}

func TestEpisodesGoIntoAPlaylistFromTheirPageAndComeOut(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	path := v.createPlaylist("Soirée")
	archive, absent := v.ids["Archivé"], v.ids["Absent"]

	page := v.get(fmt.Sprintf("/episodes/%d", archive), 200)
	has(t, page, `name="playlist"`, "Soirée", "Ajouter à une playlist")

	add := func(id int64) string {
		return v.do(fmt.Sprintf("/episodes/%d/playlist", id), url.Values{"playlist": {strings.TrimPrefix(path, "/playlists/")}}, fmt.Sprintf("/episodes/%d", id))
	}
	has(t, add(archive), "Ajouté à « Soirée »")
	add(absent)
	add(archive) // already there: nothing changes
	list := v.get(path, 200)
	has(t, list, "Archivé", "Absent", "2 épisodes")
	if strings.Index(list, "Archivé") > strings.Index(list, "Absent") {
		t.Error("the episodes must be in the order they were added")
	}

	move := func(action string, id int64) string {
		return v.do(path+"/episodes", url.Values{"action": {action}, "episode": {fmt.Sprint(id)}}, path)
	}
	list = move("descendre", archive)
	if strings.Index(list, "Archivé") < strings.Index(list, "Absent") {
		t.Error("moving down must put the episode after the next one")
	}
	list = move("monter", archive)
	if strings.Index(list, "Archivé") > strings.Index(list, "Absent") {
		t.Error("moving up must put the episode before the previous one")
	}
	drop := func(id int64, before string) string {
		return v.do(path+"/episodes", url.Values{"action": {"deplacer"}, "episode": {fmt.Sprint(id)}, "avant": {before}}, path)
	}
	list = drop(absent, fmt.Sprint(archive))
	if strings.Index(list, "Archivé") < strings.Index(list, "Absent") {
		t.Error("an episode dropped on another one must come just before it")
	}
	list = drop(absent, "")
	if strings.Index(list, "Archivé") > strings.Index(list, "Absent") {
		t.Error("an episode dropped at the bottom must come last")
	}
	has(t, list, fmt.Sprintf(`data-sort="%s/episodes"`, path))
	hasNot(t, move("retirer", archive), "Archivé")
	has(t, v.get(fmt.Sprintf("/episodes/%d", archive), 200), "Archivé") // the episode itself is untouched
}

func TestAWholePlaylistGoesIntoTheQueue(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	path := v.createPlaylist("File")
	for _, title := range []string{"Absent", "Archivé"} {
		v.do(fmt.Sprintf("/episodes/%d/playlist", v.ids[title]), url.Values{"playlist": {strings.TrimPrefix(path, "/playlists/")}}, "/")
	}
	has(t, v.do(path+"/file", nil, path), "2 épisodes ajoutés à la file")
	queue := v.get("/file", 200)
	has(t, queue, "Absent", "Archivé")
	if strings.Index(queue, "Absent") > strings.Index(queue, "Archivé") {
		t.Error("the queue must follow the order of the playlist")
	}
}

func TestAPlaylistIsRenamedAndDeleted(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	path := v.createPlaylist("Avant")
	v.createPlaylist("Autre")
	v.do(fmt.Sprintf("/episodes/%d/playlist", v.ids["Archivé"]), url.Values{"playlist": {strings.TrimPrefix(path, "/playlists/")}}, "/")

	has(t, v.do(path+"/renommer", url.Values{"nom": {"Après"}}, path), "Playlist renommée", "Après")
	has(t, v.do(path+"/renommer", url.Values{"nom": {"autre"}}, path), "déjà")

	status, to := v.post(path+"/supprimer", nil, path)
	if status != http.StatusSeeOther || to != "/playlists" {
		t.Fatalf("delete = %d %s, want the list", status, to)
	}
	list := v.get("/playlists", 200)
	hasNot(t, list, "Après")
	has(t, list, "Autre", "Playlist supprimée")

	v.get(path, 404)
	has(t, v.get(fmt.Sprintf("/episodes/%d", v.ids["Archivé"]), 200), "Archivé")
}

func TestEachAccountHasItsOwnPlaylists(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	path := v.createPlaylist("Privée d'Alice")

	v.logInAs("bob")
	hasNot(t, v.get("/playlists", 200), "Privée d'Alice")
	for _, p := range []string{path} {
		if w := v.send(httptest.NewRequest("GET", p, nil)); w.Code != http.StatusNotFound {
			t.Errorf("bob opens alice's playlist: %d, want 404", w.Code)
		}
	}
	status, _ := v.post(path+"/supprimer", nil, "/")
	if status != http.StatusSeeOther { // answered with an error message, then redirected
		t.Errorf("delete = %d", status)
	}
	v.logInAs("alice")
	has(t, v.get(path, 200), "Privée d'Alice") // still there

	// A member makes playlists too: listening is for everyone.
	v.logInAs("bob")
	v.createPlaylist("Celle de Bob")
}

func TestPlaylistsHaveEnglishToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.headers["Accept-Language"] = "en"
	has(t, v.get("/playlists", 200), "No playlist yet", "Create")
	path := v.createPlaylist("Road trip")
	has(t, v.get(path, 200), "This playlist is empty")
	v.do(fmt.Sprintf("/episodes/%d/playlist", v.ids["Archivé"]), url.Values{"playlist": {strings.TrimPrefix(path, "/playlists/")}}, "/")
	has(t, v.get(path, 200), "1 episode", "Add all to the queue")
	has(t, v.get(fmt.Sprintf("/episodes/%d", v.ids["Archivé"]), 200), "Add to a playlist")
}
