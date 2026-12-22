package library

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func TestSystemHealthBackupAndIntegrityCheck(t *testing.T) {
	l, _, _ := newLibrary(t)
	dataDir := t.TempDir()
	l.DataDir = dataDir
	l.StartedAt = day.Add(-2 * time.Hour)
	l.now = func() time.Time { return day }

	name, err := l.TriggerBackup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "nozcast-manual-") || !strings.HasSuffix(name, ".db") {
		t.Fatalf("backup name = %q", name)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "backups", name)); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	h, err := l.SystemHealth(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if h.BackupCount != 1 || h.LastBackupName != name || h.Uptime != 2*time.Hour {
		t.Fatalf("health = %+v", h)
	}

	if started := l.StartIntegrityCheck(t.Context()); !started {
		t.Fatal("StartIntegrityCheck() = false, want true")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !l.IntegrityCheckState().Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st := l.IntegrityCheckState()
	if st.Running || st.FinishedAt.IsZero() || st.Err != "" {
		t.Fatalf("check state = %+v", st)
	}

	events, err := l.DB.ListActivity(t.Context(), store.ActivitySystem, "", 10)
	if err != nil || len(events) < 2 {
		t.Fatalf("activity events = %+v, err = %v", events, err)
	}
}

func TestOnlyTheLastManualBackupsAreKept(t *testing.T) {
	l, _, _ := newLibrary(t)
	l.DataDir = t.TempDir()
	dir := filepath.Join(l.DataDir, "backups")
	check(t, os.MkdirAll(dir, 0o700))
	others := []string{"nozcast-2026-12-01.db", "nozcast-manual-before-the-move.db", "notes.txt"}
	for _, name := range others {
		check(t, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
	}
	for i := range maxManualBackups + 2 {
		l.now = func() time.Time { return day.Add(time.Duration(i) * time.Minute) }
		if _, err := l.TriggerBackup(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range others {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was removed", name)
		}
	}
	entries, err := os.ReadDir(dir)
	check(t, err)
	if n := len(entries) - len(others); n != maxManualBackups {
		t.Errorf("%d manual backups, want %d", n, maxManualBackups)
	}
	oldest := "nozcast-manual-" + day.Local().Format("20060102-150405") + ".db"
	if _, err := os.Stat(filepath.Join(dir, oldest)); err == nil {
		t.Error("the oldest manual backup is still there")
	}
}

// The check of a large folder takes hours: it must not outlive the server, nor report what it did not finish.
func TestTheIntegrityCheckStopsWithTheServer(t *testing.T) {
	l, _, _ := newLibrary(t)
	pipe := l.Files.Path("pod/2.mp3") // reading a pipe that nobody writes to never ends
	check(t, os.Remove(pipe))
	check(t, syscall.Mkfifo(pipe, 0o600))
	writer, err := os.OpenFile(pipe, os.O_RDWR, 0)
	check(t, err)
	if !l.StartIntegrityCheck(t.Context()) {
		t.Fatal("StartIntegrityCheck() = false")
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		writer.Close()
	}()
	l.Close()
	if st := l.IntegrityCheckState(); st.Running {
		t.Error("the check still runs after Close()")
	}
	if events, err := l.DB.ListActivity(t.Context(), store.ActivitySystem, "", 10); err != nil || len(events) != 0 {
		t.Errorf("activity = %+v, %v, want nothing about a check that was stopped", events, err)
	}
	if l.StartIntegrityCheck(t.Context()) {
		t.Error("a check starts after Close()")
	}
}
