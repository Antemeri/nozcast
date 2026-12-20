package library

import (
	"os"
	"path/filepath"
	"strings"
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
