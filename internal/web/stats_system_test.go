package web

import (
	"net/http"
	"net/url"
	"testing"
)

func TestStatsAndSystemPagesRespectRoles(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.lib.DataDir = t.TempDir()

	// Admin can view both /statistiques (with disk usage) and /systeme, and trigger a backup.
	stats := v.get("/statistiques", http.StatusOK)
	has(t, stats, "Statistiques", "Espace disque par podcast")

	sys := v.get("/systeme", http.StatusOK)
	has(t, sys, "Santé du serveur", "Journal d&#39;activité")

	if status, _ := v.post("/systeme/sauvegarder", url.Values{}, "/systeme"); status != http.StatusSeeOther {
		t.Fatalf("POST /systeme/sauvegarder = %d, want 303", status)
	}
	sysAfter := v.get("/systeme", http.StatusOK)
	has(t, sysAfter, "Sauvegarde manuelle</strong> nozcast-manual-")

	// A member can view their own /statistiques (without disk usage) and is denied /systeme.
	v.addMember("bob")
	v.logInAs("bob")

	memberStats := v.get("/statistiques", http.StatusOK)
	has(t, memberStats, "Statistiques")
	hasNot(t, memberStats, "Espace disque par podcast")

	v.get("/systeme", http.StatusForbidden)
	for _, path := range []string{"/systeme/sauvegarder", "/systeme/verifier"} {
		if status, _ := v.post(path, url.Values{}, "/systeme"); status != http.StatusForbidden {
			t.Errorf("POST %s as member = %d, want 403", path, status)
		}
	}
}
