package web

import (
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/Antemeri/nozcast/internal/updates"
)

func TestNewVersionIsShownInTheSettingsOfTheAdministratorOnly(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/reglages", http.StatusOK), "est sorti")
	v.withUpdates(`{"latest":"9.8.7"}`)
	has(t, v.get("/reglages", http.StatusOK), "Nozcast 9.8.7 est sorti.", `href="https://github.com/Antemeri/nozcast/releases/tag/server-v9.8.7"`)
	for _, path := range []string{"/", "/systeme"} {
		hasNot(t, v.get(path, http.StatusOK), "est sorti")
	}
	v.addMember("bob")
	v.logInAs("bob")
	hasNot(t, v.get("/reglages", http.StatusOK), "est sorti")
}

// withUpdates gives the server what it keeps about new versions and statistics; it never asks GitHub.
func (v *visitor) withUpdates(kept string) (file string) {
	dir := v.t.TempDir()
	file = filepath.Join(dir, "update-check.json")
	v.check(os.WriteFile(file, []byte(kept), 0o600))
	v.lib.Updates = updates.New("1.2.3", "test", dir, slog.New(slog.DiscardHandler))
	return file
}

func TestAnonymousStatistics(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/reglages", http.StatusOK), "Statistiques anonymes", "data-usage") // NOZCAST_UPDATE_CHECK=false

	file := v.withUpdates(`{}`)
	kept := func() string {
		raw, err := os.ReadFile(file)
		v.check(err)
		return string(raw)
	}
	has(t, v.get("/reglages", http.StatusOK), "Statistiques anonymes", `name="actif" value="oui" checked`, "data-usage")
	for _, mode := range []string{"pwa", "web", "anything"} {
		if status, _ := v.post("/usage", url.Values{"mode": {mode}}, "/"); status != http.StatusNoContent {
			t.Fatalf("POST /usage = %d", status)
		}
	}
	has(t, kept(), `"used":["pwa","web"]`)

	v.post("/reglages/statistiques", url.Values{}, "/reglages")
	page := v.get("/reglages", http.StatusOK)
	has(t, page, "Statistiques anonymes désactivées.", `name="actif" value="oui">`)
	hasNot(t, page, "data-usage")
	v.post("/usage", url.Values{"mode": {"web"}}, "/")
	has(t, kept(), `"stats_off":true`)
	hasNot(t, kept(), "used")

	v.addMember("bob")
	v.logInAs("bob")
	hasNot(t, v.get("/reglages", http.StatusOK), "Statistiques anonymes")
	if status, _ := v.post("/reglages/statistiques", url.Values{"actif": {"oui"}}, "/reglages"); status != http.StatusForbidden || v.lib.Updates.StatsOn() {
		t.Errorf("a member changed the statistics: %d", status)
	}
}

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
