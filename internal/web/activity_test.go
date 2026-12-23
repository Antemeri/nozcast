package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
)

func TestTheActivityLogIsToldInTheLanguageOfThePage(t *testing.T) {
	const gone = "fetch feed: unexpected HTTP status 404 Not Found"
	for _, c := range []struct {
		a      store.Activity
		fr, en string
	}{
		{store.Activity{Event: "download.done", Summary: "Le phare"}, "Épisode téléchargé|Le phare", "Episode downloaded|Le phare"},
		{store.Activity{Event: "download.failed", Summary: "Le phare: received an empty file", Title: "Le phare"},
			"Téléchargement en erreur|Le phare : l'hébergeur a envoyé un fichier vide", "Download failed|Le phare: the host sent an empty file"},
		{store.Activity{Event: "feed.failed", Summary: "Mer : le large: " + gone, Title: "Mer : le large"}, // a title with a colon stays whole
			"Flux en erreur|Mer : le large : cette adresse n'existe plus (404)", "Feed failed|Mer : le large: this address no longer exists (404)"},
		{store.Activity{Event: "feed.failed", Summary: "Ancien nom: " + gone, Title: "Nouveau nom"}, // renamed since
			"Flux en erreur|Ancien nom : cette adresse n'existe plus (404)", "Feed failed|Ancien nom: this address no longer exists (404)"},
		{store.Activity{Event: "feed.failed", Summary: "Phare: never seen", Title: "Phare"}, "Flux en erreur|Phare : never seen", "Feed failed|Phare: never seen"},
		{store.Activity{Event: "feed.failed", Summary: "never seen"}, "Flux en erreur|never seen", "Feed failed|never seen"},
		{store.Activity{Event: "feed.recovered", Summary: "Phare"}, "Flux rétabli|Phare", "Feed back to normal|Phare"},
		{store.Activity{Event: "prune.removed", Summary: "Le phare"}, "Fichier audio supprimé|Le phare", "Audio file deleted|Le phare"},
		{store.Activity{Event: "backup.daily", Summary: "nozcast-2026-12-20.db"}, "Sauvegarde du jour|nozcast-2026-12-20.db", "Daily backup|nozcast-2026-12-20.db"},
		{store.Activity{Event: "backup.manual", Summary: "nozcast-manual-1.db"}, "Sauvegarde manuelle|nozcast-manual-1.db", "Manual backup|nozcast-manual-1.db"},
		{store.Activity{Event: "backup.failed", Summary: "backup: database or disk is full (13)"}, "Sauvegarde en erreur|le disque est plein", "Backup failed|the disk is full"},
		{store.Activity{Event: "backup.failed", Summary: "open /data/backups/a.db: no space left on device"}, "Sauvegarde en erreur|le disque est plein", "Backup failed|the disk is full"},
		{store.Activity{Event: "backup.failed", Summary: "open /data/backups/a.db: permission denied"},
			"Sauvegarde en erreur|impossible d'écrire dans le dossier des sauvegardes", "Backup failed|the backups folder cannot be written to"},
		{store.Activity{Event: "check.done", Summary: "1200 files checked, all intact"}, "Vérification des fichiers|1\u202f200 fichiers, aucune anomalie", "File check|1,200 files, no problem"},
		{store.Activity{Event: "check.done", Summary: "1 files checked, 1 problem(s)"}, "Vérification des fichiers|1 fichier, 1 anomalie", "File check|1 file, 1 problem"},
		{store.Activity{Event: "check.done", Summary: "12 files checked, 3 problem(s)"}, "Vérification des fichiers|12 fichiers, 3 anomalies", "File check|12 files, 3 problems"},
		{store.Activity{Event: "check.done", Summary: "no .nozcast-downloads file in /downloads: is the downloads disk mounted?"},
			"Vérification des fichiers|il manque le fichier .nozcast-downloads dans /downloads", "File check|the file .nozcast-downloads is missing from /downloads"},
		{store.Activity{Event: store.LoginFailed, Summary: "192.168.1.20"}, "Connexion refusée|192.168.1.20", "Login refused|192.168.1.20"},
		{store.Activity{Event: "moon.landed", Summary: "one small step"}, "moon.landed|one small step", "moon.landed|one small step"}, // as it was written down
	} {
		for lang, want := range map[string]string{"fr": c.fr, "en": c.en} {
			got := tellEvent(i18n.New(lang), c.a)
			if got.Label+"|"+got.Detail != want {
				t.Errorf("%s: %s %q is told as %q, want %q", lang, c.a.Event, c.a.Summary, got.Label+"|"+got.Detail, want)
			}
		}
	}
}

// Every event that the server records has its label: a new one must not reach the page as a code.
func TestEveryRecordedEventHasALabel(t *testing.T) {
	events := recordedEvents(t)
	for _, known := range []string{"backup.daily", "feed.failed", store.LoginFailed} {
		if !slices.Contains(events, known) {
			t.Fatalf("%s is not among the events found in the code: %v", known, events)
		}
	}
	for _, event := range events {
		for _, lang := range i18n.Supported {
			if got := tellEvent(i18n.New(lang), store.Activity{Event: event}).Label; got == event || got == "" {
				t.Errorf("%s: %s has no label", lang, event)
			}
		}
	}
}

// recordedEvents returns the events of all the store.Activity written in the code of the server.
func recordedEvents(t *testing.T) (events []string) {
	t.Helper()
	err := filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			literal, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if name, ok := literal.Type.(*ast.SelectorExpr); !ok || name.Sel.Name != "Activity" {
				return true
			}
			for _, field := range literal.Elts {
				pair, ok := field.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if key, ok := pair.Key.(*ast.Ident); !ok || key.Name != "Event" {
					continue
				}
				switch value := pair.Value.(type) {
				case *ast.BasicLit:
					event, err := strconv.Unquote(value.Value)
					if err != nil {
						t.Errorf("%s: %v", path, err)
					}
					events = append(events, event)
				case *ast.SelectorExpr:
					if value.Sel.Name != "LoginFailed" {
						t.Errorf("%s: this test does not know the event store.%s", path, value.Sel.Name)
						continue
					}
					events = append(events, store.LoginFailed)
				default:
					t.Errorf("%s: an event must be written as a text for this test to find it", path)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestTheSystemPageHasNoCodeAndNoEnglishInFrench(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	for _, a := range []store.Activity{
		{Category: store.ActivitySystem, Level: store.LevelInfo, Event: "backup.daily", Summary: "nozcast-2026-12-20.db"},
		{Category: store.ActivitySystem, Level: store.LevelInfo, Event: "check.done", Summary: "12 files checked, all intact"},
		{Category: store.ActivityFeed, Level: store.LevelWarn, Event: "feed.failed", Summary: "Pod <b>: fetch feed: unexpected HTTP status 404 Not Found", PodcastID: 1},
		{Category: store.ActivityDownload, Level: store.LevelError, Event: "download.failed", Summary: "Raté: received an empty file", PodcastID: 1, EpisodeID: v.ids["Raté"]},
		{Category: store.ActivityAuth, Level: store.LevelWarn, Event: store.LoginFailed, Summary: "192.168.1.20"},
	} {
		v.check(v.lib.DB.LogActivity(t.Context(), a))
	}

	page := v.get("/systeme", 200)
	has(t, page, "Sauvegarde du jour</strong> nozcast-2026-12-20.db", "12 fichiers, aucune anomalie", "Pod <b> : cette adresse n'existe plus (404)", "Raté : l'hébergeur a envoyé un fichier vide",
		"Connexion refusée", `activity-badge">Téléchargements<`, `activity-badge">Flux<`, `activity-badge">Système<`, `activity-badge">Comptes<`)
	hasNot(t, page, "backup.daily", "check.done", "feed.failed", "download.failed", "auth.login_failed", "files checked", "HTTP status", "received an empty",
		`activity-badge">download<`, `activity-badge">feed<`, `activity-badge">system<`, `activity-badge">auth<`)

	v.headers["Accept-Language"] = "en"
	has(t, v.get("/systeme", 200), "Daily backup", "12 files, no problem", "Raté: the host sent an empty file", `activity-badge">Downloads<`)
}

// The downloads disk is not there: the pages say so, and never in English.
func TestAMissingDiskIsToldInFrench(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.check(os.Remove(v.lib.Files.Path(".nozcast-downloads")))
	v.post("/systeme/verifier", url.Values{}, "/systeme")
	for v.lib.IntegrityCheckState().Running {
		time.Sleep(time.Millisecond)
	}
	page := v.get("/systeme", 200)
	has(t, page, "Il manque le fichier .nozcast-downloads dans ", "(il manque le fichier")
	hasNot(t, page, "is the downloads disk mounted")

	page = v.get("/telechargements", 200)
	has(t, page, "(il manque le fichier .nozcast-downloads dans ")
	hasNot(t, page, "is the downloads disk mounted")
}
