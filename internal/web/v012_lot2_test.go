package web

import (
	"fmt"
	"net/url"
	"testing"
)

func TestWebInboxTriageDismissAndRestore(t *testing.T) {
	v := newVisitor(t)
	v.signUp()

	epID := v.ids["Archivé"]

	// Inbox shows all 3 unplayed subscribed episodes.
	inbox := v.get("/boite", 200)
	has(t, inbox, "Boîte de réception", "À trier (3)", "Ignorés (0)", "Archivé")

	// Dismiss Archivé.
	v.post(fmt.Sprintf("/episodes/%d/ignorer", epID), url.Values{"ignorer": {"oui"}}, "/boite")

	// Gone from inbox "À trier", visible in "Ignorés", and absent from Home downloaded feed.
	inbox = v.get("/boite", 200)
	has(t, inbox, "À trier (2)", "Ignorés (1)")
	hasNot(t, inbox, "Archivé")

	dismissed := v.get("/boite?onglet=ignores", 200)
	has(t, dismissed, "Archivé", "Restaurer")

	home := v.get("/?liste=telecharges", 200)
	hasNot(t, home, "Archivé")

	// History "Terminés" must stay completely untouched!
	history := v.get("/historique?onglet=termines", 200)
	has(t, history, "Terminés (0)", "Aucun épisode terminé")

	// Restore Archivé -> back in inbox & home!
	v.post(fmt.Sprintf("/episodes/%d/ignorer", epID), url.Values{"ignorer": {"non"}}, "/boite?onglet=ignores")
	inbox = v.get("/boite", 200)
	has(t, inbox, "À trier (3)", "Ignorés (0)", "Archivé")

	// English check on /boite (no French leaks).
	v.headers["Accept-Language"] = "en"
	enInbox := v.get("/boite", 200)
	has(t, enInbox, "Inbox", "To triage (3)", "Dismissed (0)", "Dismiss all")

	// Dismiss all clears inbox cleanly.
	v.post("/boite/tout-ignorer", url.Values{}, "/boite")
	enInbox = v.get("/boite", 200)
	has(t, enInbox, "To triage (0)", "Dismissed (3)", "Inbox zero")
}
