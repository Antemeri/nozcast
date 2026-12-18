package api

import (
	"fmt"
	"testing"
)

func TestPlaylists(t *testing.T) {
	f := newFixture(t)
	a, b := f.ep, f.ep+1

	made := f.call("POST", "/playlists", `{"name":" Soirée "}`, 201)
	id := int64(made["id"].(float64))
	if made["name"] != "Soirée" || made["episode_count"] != 0.0 || made["created_at"] == nil {
		t.Fatalf("created = %v, want a trimmed name, no episode and a date", made)
	}
	f.call("POST", "/playlists", `{"name":"soirée"}`, 400) // the name is already used
	f.call("POST", "/playlists", `{"name":""}`, 400)
	f.call("POST", "/playlists", `{}`, 400)

	path := f.path("/playlists/%d", id)
	f.call("POST", path+"/episodes", fmt.Sprintf(`{"episode_id":%d}`, b), 204)
	f.call("POST", path+"/episodes", fmt.Sprintf(`{"episode_id":%d}`, a), 204)
	f.call("POST", path+"/episodes", fmt.Sprintf(`{"episode_id":%d}`, a), 204) // already there
	f.call("POST", path+"/episodes", `{"episode_id":999}`, 404)

	got := f.call("GET", path, "", 200)
	if got["name"] != "Soirée" || got["episode_count"] != 2.0 || titles(got["episodes"]) != "Absent,Archivé" {
		t.Errorf("playlist = %v, want its two episodes in the order they were added", got)
	}
	list := f.call("GET", "/playlists", "", 200)["playlists"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["episode_count"] != 2.0 {
		t.Errorf("playlists = %v, want one of two episodes", list)
	}

	f.call("PUT", path+"/episodes", fmt.Sprintf(`{"episode_ids":[%d,%d]}`, a, b), 204)
	if got := titles(f.call("GET", path, "", 200)["episodes"]); got != "Archivé,Absent" {
		t.Errorf("after reordering = %s", got)
	}
	f.call("PUT", path+"/episodes", `{}`, 400) // a mistake must not empty the playlist
	f.call("PUT", path+"/episodes", `{"episode_ids":[999]}`, 404)
	f.call("DELETE", f.path(path+"/episodes/%d", b), "", 204)
	if got := titles(f.call("GET", path, "", 200)["episodes"]); got != "Archivé" {
		t.Errorf("after removing = %s", got)
	}

	if renamed := f.call("PATCH", path, `{"name":"Matin"}`, 200); renamed["name"] != "Matin" {
		t.Errorf("renamed = %v", renamed)
	}
	f.call("PATCH", path, `{"name":""}`, 400)

	f.user = f.member
	f.call("GET", path, "", 404) // a playlist is its owner's
	f.call("POST", path+"/episodes", fmt.Sprintf(`{"episode_id":%d}`, b), 404)
	f.call("DELETE", path, "", 404)
	if mine := f.call("GET", "/playlists", "", 200)["playlists"].([]any); len(mine) != 0 {
		t.Errorf("a member sees the playlists of another: %v", mine)
	}
	f.call("POST", "/playlists", `{"name":"Soirée"}`, 201) // another person may use the same name

	f.user = f.admin
	f.call("DELETE", path, "", 204)
	f.call("GET", path, "", 404)
	f.call("GET", f.path("/episodes/%d", a), "", 200) // the episode is still there
}
