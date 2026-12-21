package web

import (
	"fmt"
	"net/url"
	"testing"
)

func TestWebPersonalFoldersLibraryFilterAndFeed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	// Create a folder from /dossiers.
	v.post("/dossiers", url.Values{"nom": {"Tech"}}, "/dossiers")
	pageFolders := v.get("/dossiers", 200)
	has(t, pageFolders, "Dossiers", "Tech", "0 podcast")

	// Assign podcast 1 to folder 1 from podcast page form.
	v.post("/podcasts/1/dossiers", url.Values{"folder_id": {"1"}}, "/podcasts/1")

	podHTML := v.get("/podcasts/1", 200)
	has(t, podHTML, "Dossiers", "(Tech)")

	// Library shows folder chips and filters by ?dossier=1 (showing Pod <b>, hiding Dort).
	libAll := v.get("/bibliotheque", 200)
	has(t, libAll, "Tech (1)", "Dort")

	libFiltered := v.get("/bibliotheque?dossier=1", 200)
	has(t, libFiltered, "Pod &lt;b&gt;", "Ouvrir le fil du dossier")
	hasNot(t, libFiltered, "Dort")

	// Folder page shows podcast + its themed episode feed.
	folderHTML := v.get("/dossiers/1", 200)
	has(t, folderHTML, "Tech", "Pod &lt;b&gt;", "Derniers épisodes du dossier", "Archivé")

	// Rename folder.
	v.post("/dossiers/1/renommer", url.Values{"nom": {"Sciences"}}, "/dossiers/1")
	folderHTML = v.get("/dossiers/1", 200)
	has(t, folderHTML, "Sciences")

	// Remove podcast from folder via folder page.
	v.post("/dossiers/1/podcasts", url.Values{"podcast": {"1"}, "action": {"retirer"}}, "/dossiers/1")
	folderHTML = v.get("/dossiers/1", 200)
	has(t, folderHTML, "Ce dossier est vide")

	// English check on /dossiers (no French leaks).
	v.headers["Accept-Language"] = "en"
	enFolders := v.get("/dossiers", 200)
	has(t, enFolders, "Folders", "Sciences", "New folder")

	// Delete folder: redirects to /dossiers, podcast 1 stays intact.
	v.headers["Accept-Language"] = "fr"
	v.post("/dossiers/1/supprimer", url.Values{}, "/dossiers")
	pageFolders = v.get("/dossiers", 200)
	has(t, pageFolders, "Aucun dossier")
	has(t, v.get(fmt.Sprintf("/podcasts/%d", 1), 200), "Pod &lt;b&gt;")
}
