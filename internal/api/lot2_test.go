package api

import (
	"fmt"
	"testing"
)

func TestFavoritesAndBookmarksAPI(t *testing.T) {
	f := newFixture(t)

	// Favorite a podcast and filter episodes by favorite=true.
	got := f.call("GET", "/episodes?favorite=true", "", 200)
	if got["total"].(float64) != 0 {
		t.Fatalf("episodes?favorite=true before favoriting = %v, want 0", got["total"])
	}
	pod := f.call("POST", "/podcasts/1/favorite", "", 200)
	if pod["is_favorite"] != true {
		t.Fatalf("POST /podcasts/1/favorite is_favorite = %v, want true", pod["is_favorite"])
	}
	got = f.call("GET", "/episodes?favorite=true", "", 200)
	if got["total"].(float64) == 0 {
		t.Fatalf("episodes?favorite=true after favoriting = 0, want > 0")
	}

	// Member bob has his own independent favorites (empty).
	f.user = f.member
	got = f.call("GET", "/episodes?favorite=true", "", 200)
	if got["total"].(float64) != 0 {
		t.Fatalf("bob episodes?favorite=true = %v, want 0", got["total"])
	}
	f.user = f.admin

	pod = f.call("DELETE", "/podcasts/1/favorite", "", 200)
	if pod["is_favorite"] != false {
		t.Fatalf("DELETE /podcasts/1/favorite is_favorite = %v, want false", pod["is_favorite"])
	}

	// Bookmarks CRUD + per-user isolation.
	created := f.call("POST", f.path("/episodes/%d/bookmarks", f.ep), `{"position_seconds":125,"note":"Passage clé"}`, 201)
	bmID := int64(created["id"].(float64))
	if created["note"] != "Passage clé" || created["position_seconds"] != float64(125) {
		t.Fatalf("created bookmark = %+v", created)
	}
	list := f.call("GET", f.path("/episodes/%d/bookmarks", f.ep), "", 200)
	if len(list["bookmarks"].([]any)) != 1 {
		t.Fatalf("episode bookmarks = %+v, want 1", list)
	}
	all := f.call("GET", "/bookmarks", "", 200)
	if len(all["bookmarks"].([]any)) != 1 {
		t.Fatalf("all bookmarks = %+v, want 1", all)
	}

	// Member bob cannot see or delete alice's bookmark.
	f.user = f.member
	bobAll := f.call("GET", "/bookmarks", "", 200)
	if len(bobAll["bookmarks"].([]any)) != 0 {
		t.Fatalf("bob sees alice's bookmarks: %+v", bobAll)
	}
	f.call("DELETE", fmt.Sprintf("/bookmarks/%d", bmID), "", 404)

	// Alice deletes her own bookmark.
	f.user = f.admin
	f.call("DELETE", fmt.Sprintf("/bookmarks/%d", bmID), "", 204)
	list = f.call("GET", f.path("/episodes/%d/bookmarks", f.ep), "", 200)
	if len(list["bookmarks"].([]any)) != 0 {
		t.Fatalf("episode bookmarks after delete = %+v, want 0", list)
	}
}
