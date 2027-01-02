package web

import (
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Antemeri/nozcast/internal/updates"
)

func TestNewVersionIsShownToTheAdministratorsUntilTheyHideIt(t *testing.T) {
	const notes = `href="https://github.com/Antemeri/nozcast/releases/tag/server-v9.8.7"`
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/reglages", http.StatusOK), "est sorti")
	v.withUpdates(`{"latest":"9.8.7"}`)
	v.addMember("bob")
	for _, path := range []string{"/", "/systeme", "/reglages"} {
		has(t, v.get(path, http.StatusOK), "Nozcast 9.8.7 est sorti", notes, `action="/nouvelle-version/masquer"`)
	}
	v.logInAs("bob")
	for _, path := range []string{"/", "/reglages"} {
		hasNot(t, v.get(path, http.StatusOK), "est sorti", "/nouvelle-version/")
	}
	if status, _ := v.post("/nouvelle-version/masquer", nil, "/"); status != http.StatusForbidden || v.lib.Updates.Notice() == nil {
		t.Errorf("a member hid the notice: %d", status)
	}

	v.logInAs("alice")
	if status, to := v.post("/nouvelle-version/masquer", nil, "/bibliotheque?tri=nom"); status != http.StatusSeeOther || to != "/bibliotheque?tri=nom" {
		t.Errorf("hide = %d %s", status, to)
	}
	hasNot(t, v.get("/", http.StatusOK), "est sorti", "/nouvelle-version/")
	has(t, v.get("/reglages", http.StatusOK), "Nozcast 9.8.7 est sorti", notes) // for who looks for it
}

// withUpdates gives the server what it keeps about new versions and statistics; it never asks anybody.
func (v *visitor) withUpdates(kept string) (file string) {
	dir := v.t.TempDir()
	file = filepath.Join(dir, "update-check.json")
	v.check(os.WriteFile(file, []byte(kept), 0o600))
	v.lib.Updates = updates.New("1.2.3", "test", dir, slog.New(slog.DiscardHandler))
	return file
}

// What the page of a box says when it is ticked, and when it is not.
const ticked, unticked = `name="actif" value="oui" checked>`, `name="actif" value="oui">`

func TestUpdatesAndAnonymousStatistics(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/reglages", http.StatusOK), "statistiques anonymes", "data-usage") // NOZCAST_UPDATE_CHECK=false

	file := v.withUpdates(`{"latest":"9.8.7"}`)
	kept := func() string {
		raw, err := os.ReadFile(file)
		v.check(err)
		return string(raw)
	}
	has(t, v.get("/reglages", http.StatusOK), "Mises à jour et statistiques anonymes", ticked, "data-usage")
	for _, mode := range []string{"pwa", "web", "anything"} {
		if status, _ := v.post("/usage", url.Values{"mode": {mode}}, "/"); status != http.StatusNoContent {
			t.Fatalf("POST /usage = %d", status)
		}
	}
	has(t, kept(), `"used":["pwa","web"]`)
	// The page shows the message itself, not a description of it.
	has(t, v.get("/reglages", http.StatusOK), "Voir ce qui est envoyé", html.EscapeString(v.lib.Updates.Message(false)))

	v.post("/reglages/statistiques", url.Values{}, "/reglages")
	page := v.get("/reglages", http.StatusOK)
	has(t, page, "plus rien n&#39;est envoyé", unticked)
	hasNot(t, page, "data-usage", "est sorti")
	v.post("/usage", url.Values{"mode": {"web"}}, "/")
	has(t, kept(), `"stats_off":true`)
	hasNot(t, kept(), "used")

	v.addMember("bob")
	v.logInAs("bob")
	hasNot(t, v.get("/reglages", http.StatusOK), "statistiques anonymes")
	if status, _ := v.post("/reglages/statistiques", url.Values{"actif": {"oui"}}, "/reglages"); status != http.StatusForbidden || v.lib.Updates.On() {
		t.Errorf("a member changed the statistics: %d", status)
	}
}

func TestTheFirstAccountChoosesTheStatistics(t *testing.T) {
	t.Run("without the version check", func(t *testing.T) {
		v := newVisitor(t) // NOZCAST_UPDATE_CHECK=false
		hasNot(t, v.get("/bienvenue", http.StatusOK), "statistiques", `name="actif"`)
	})
	for name, c := range map[string]struct {
		choice []string
		box    string
	}{"ticked": {[]string{"oui"}, ticked}, "unticked": {nil, unticked}} {
		t.Run(name, func(t *testing.T) {
			v, on := newVisitor(t), c.choice != nil
			v.lib.Updates = updates.New("1.2.3", "test", t.TempDir(), slog.New(slog.DiscardHandler))
			form := func(repeated string) url.Values {
				return url.Values{"nom": {"alice"}, "mot_de_passe": {password}, "confirmation": {repeated}, "actif": c.choice}
			}
			has(t, v.get("/bienvenue", http.StatusOK), ticked, "Voir ce qui est envoyé", html.EscapeString(v.lib.Updates.Message(true)))
			_, page := v.post("/bienvenue", form("another password"), "/bienvenue")
			has(t, page, "sont différents", c.box) // the choice outlives a mistake in the form
			if status, to := v.post("/bienvenue", form(password), "/bienvenue"); status != http.StatusSeeOther || to != "/" {
				t.Fatalf("sign up = %d %s", status, to)
			}
			if v.lib.Updates.On() != on {
				t.Errorf("on = %v", v.lib.Updates.On())
			}
			if first := strings.Contains(v.lib.Updates.Message(false), `"first_ever": true`); first != on {
				t.Errorf("counted as a new server = %v", first)
			}
		})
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
