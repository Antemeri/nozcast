package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/Antemeri/nozcast/internal/store"
)

func TestWebSkipPreferencesMarkOlderBatchAndBookmarksExport(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	// 1. Per-podcast intro/outro skip preferences (accessible to any user).
	v.post("/podcasts/1/preferences", url.Values{
		"skip_intro": {"40"},
		"skip_outro": {"25"},
	}, "/podcasts/1")

	podHTML := v.get("/podcasts/1", 200)
	has(t, podHTML, "intro 40 s · outro 25 s", `data-skip-intro="40"`, `data-skip-outro="25"`)

	// 2. Bookmarks page (/signets), search (?q=), and Obsidian Markdown export.
	epID := v.ids["Archivé"]
	v.post(fmt.Sprintf("/episodes/%d/signets", epID), url.Values{
		"position": {"02:15"},
		"note":     {"Citation remarquable sur l'océan"},
	}, fmt.Sprintf("/episodes/%d", epID))

	bmPage := v.get("/signets", 200)
	has(t, bmPage, "Signets", "Citation remarquable", "Exporter Markdown")

	bmFiltered := v.get("/signets?q=ocean", 200)
	has(t, bmFiltered, "Citation remarquable")

	bmNone := v.get("/signets?q=inexistant", 200)
	has(t, bmNone, "Aucun signet ne correspond.")

	md := v.get("/signets/export.md", 200)
	if !strings.Contains(md, "# Signets Nozcast") || !strings.Contains(md, "[2:15](") || !strings.Contains(md, "Citation remarquable") {
		t.Fatalf("unexpected bookmarks markdown export:\n%s", md)
	}
	epMD := v.get(fmt.Sprintf("/episodes/%d/signets/export.md", epID), 200)
	if !strings.Contains(epMD, "# Archivé") || !strings.Contains(epMD, "[2:15](") {
		t.Fatalf("unexpected episode markdown export:\n%s", epMD)
	}

	// 3. Mark older episodes as played: Absent is newer than Raté and older than Archivé.
	absentID := v.ids["Absent"]
	rateID := v.ids["Raté"]
	v.post("/podcasts/1/marquer-anciens", url.Values{
		"episode_id": {fmt.Sprintf("%d", absentID)},
	}, fmt.Sprintf("/episodes/%d", absentID))

	admin, err := v.people.UserByName(t.Context(), "alice")
	v.check(err)
	ctx := store.WithUser(t.Context(), admin.ID)
	evOld, err := v.lib.Episode(ctx, rateID)
	v.check(err)
	if !evOld.Played {
		t.Fatalf("older episode %d (Raté) was not marked played", rateID)
	}
	evMid, err := v.lib.Episode(ctx, absentID)
	v.check(err)
	if evMid.Played {
		t.Fatalf("target episode %d (Absent) should not be marked played", absentID)
	}

	// 4. Batch episodes form (/episodes/lot).
	v.post("/episodes/lot", url.Values{
		"action":     {"mark_played"},
		"episode_id": {fmt.Sprintf("%d", absentID)},
	}, "/podcasts/1")
	evMid, err = v.lib.Episode(ctx, absentID)
	v.check(err)
	if !evMid.Played {
		t.Fatalf("batch mark_played did not mark episode %d", absentID)
	}

	// 5. English rendering check on /signets (no French leaks).
	v.headers["Accept-Language"] = "en"
	enBM := v.get("/signets", 200)
	has(t, enBM, "Bookmarks", "Export Markdown")
}
