package api

import (
	"fmt"
	"testing"
)

func TestPersonalPodcastFoldersCRUDIsolationAndEpisodeFilter(t *testing.T) {
	f := newFixture(t)

	// Empty initially.
	list := f.call("GET", "/folders", "", 200)
	if len(list["folders"].([]any)) != 0 {
		t.Fatalf("initial folders = %+v, want empty", list)
	}

	// Name validation (empty / duplicate ignoring case & accents).
	f.call("POST", "/folders", `{"name":"   "}`, 400)
	created := f.call("POST", "/folders", `{"name":"Actualités"}`, 201)
	folderID := int64(created["id"].(float64))
	if created["name"] != "Actualités" || created["podcast_count"] != float64(0) {
		t.Fatalf("created folder = %+v", created)
	}
	f.call("POST", "/folders", `{"name":"actualites"}`, 400)

	// Add podcast 1 to folder.
	f.call("POST", fmt.Sprintf("/folders/%d/podcasts", folderID), `{"podcast_id":1}`, 204)

	// GET /folders/{id} returns folder + podcasts array.
	got := f.call("GET", fmt.Sprintf("/folders/%d", folderID), "", 200)
	if got["podcast_count"] != float64(1) || len(got["podcasts"].([]any)) != 1 {
		t.Fatalf("GET /folders/%d = %+v", folderID, got)
	}

	// Podcast JSON exposes folder_ids for the signed-in account.
	pod := f.call("GET", "/podcasts/1", "", 200)
	fids := pod["folder_ids"].([]any)
	if len(fids) != 1 || int64(fids[0].(float64)) != folderID {
		t.Fatalf("podcast folder_ids = %+v, want [%d]", fids, folderID)
	}

	// GET /episodes?folder_id= returns episodes from podcasts in that folder.
	eps := f.call("GET", fmt.Sprintf("/episodes?folder_id=%d", folderID), "", 200)
	if eps["total"].(float64) != 2 {
		t.Fatalf("GET /episodes?folder_id=%d total = %v, want 2", folderID, eps["total"])
	}

	// Member bob has completely independent folders and cannot access or modify alice's folder.
	f.user = f.member
	bobList := f.call("GET", "/folders", "", 200)
	if len(bobList["folders"].([]any)) != 0 {
		t.Fatalf("bob sees alice's folders: %+v", bobList)
	}
	f.call("GET", fmt.Sprintf("/folders/%d", folderID), "", 404)
	f.call("PATCH", fmt.Sprintf("/folders/%d", folderID), `{"name":"Volé"}`, 404)
	f.call("DELETE", fmt.Sprintf("/folders/%d", folderID), "", 404)
	bobEps := f.call("GET", fmt.Sprintf("/episodes?folder_id=%d", folderID), "", 200)
	if bobEps["total"].(float64) != 0 {
		t.Fatalf("bob saw episodes via alice's folder_id: %+v", bobEps)
	}
	// Bob CAN create his own folder with the same name!
	bobFolder := f.call("POST", "/folders", `{"name":"Actualités"}`, 201)
	if bobFolder["name"] != "Actualités" {
		t.Fatalf("bob could not create own folder: %+v", bobFolder)
	}

	// Alice renames, replaces, removes, and deletes her folder (podcast 1 stays untouched!).
	f.user = f.admin
	renamed := f.call("PATCH", fmt.Sprintf("/folders/%d", folderID), `{"name":"Tech & Actu"}`, 200)
	if renamed["name"] != "Tech & Actu" {
		t.Fatalf("renamed = %+v", renamed)
	}
	f.call("PUT", fmt.Sprintf("/folders/%d/podcasts", folderID), `{"podcast_ids":[1]}`, 204)
	f.call("DELETE", fmt.Sprintf("/folders/%d/podcasts/1", folderID), "", 204)
	got = f.call("GET", fmt.Sprintf("/folders/%d", folderID), "", 200)
	if got["podcast_count"] != float64(0) {
		t.Fatalf("after remove podcast_count = %v, want 0", got["podcast_count"])
	}
	f.call("DELETE", fmt.Sprintf("/folders/%d", folderID), "", 204)
	f.call("GET", fmt.Sprintf("/folders/%d", folderID), "", 404)

	// Podcast 1 and its downloaded episode are completely untouched.
	pod = f.call("GET", "/podcasts/1", "", 200)
	if pod["downloaded_count"] != float64(1) {
		t.Fatalf("deleting folder touched podcast downloads: %+v", pod)
	}
}
