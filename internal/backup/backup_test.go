package backup

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

func newDB(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func at(day string) func() time.Time {
	d, err := time.ParseInLocation("2006-01-02 15:04", day+" 03:30", time.Local)
	if err != nil {
		panic(err)
	}
	return func() time.Time { return d }
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func touch(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOnceWritesTheBackupOfTheDayAsAValidDatabase(t *testing.T) {
	db := newDB(t)
	dir := filepath.Join(t.TempDir(), "backups") // does not exist yet
	b := New(db, dir, 7, quiet())
	b.now = at("2026-12-18")

	if err := b.Once(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := names(t, dir); len(got) != 1 || got[0] != "nozcast-2026-12-18.db" {
		t.Fatalf("files = %v, want only nozcast-2026-12-18.db", got)
	}
	info, err := os.Stat(filepath.Join(dir, "nozcast-2026-12-18.db"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600: the file holds secret feed addresses", info.Mode().Perm())
	}
	copyDB, err := store.Open(t.Context(), filepath.Join(dir, "nozcast-2026-12-18.db"))
	if err != nil {
		t.Fatalf("the backup is not a database Nozcast can open: %v", err)
	}
	copyDB.Close()
}

func TestOnceDoesNothingWhenTodaysBackupExists(t *testing.T) {
	db := newDB(t)
	dir := t.TempDir()
	touch(t, dir, "nozcast-2026-12-18.db")
	b := New(db, dir, 7, quiet())
	b.now = at("2026-12-18")

	if err := b.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "nozcast-2026-12-18.db"))
	if string(data) != "x" {
		t.Error("the existing backup was overwritten")
	}
}

func TestOnceKeepsTheNewestBackupsAndNothingElseIsTouched(t *testing.T) {
	db := newDB(t)
	dir := t.TempDir()
	for _, day := range []string{"10", "11", "12", "13", "14", "15", "16", "17"} {
		touch(t, dir, "nozcast-2026-12-"+day+".db")
	}
	// Not ours: a manual backup, a note, a file of the same shape but another name.
	for _, other := range []string{"avant-0.2.0.db", "notes.txt", "nozcast-2026-12-01.db.bak", "nozcast-hier.db"} {
		touch(t, dir, other)
	}
	b := New(db, dir, 7, quiet())
	b.now = at("2026-12-18")

	if err := b.Once(t.Context()); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"avant-0.2.0.db", "notes.txt", "nozcast-2026-12-01.db.bak", "nozcast-2026-12-12.db", "nozcast-2026-12-13.db",
		"nozcast-2026-12-14.db", "nozcast-2026-12-15.db", "nozcast-2026-12-16.db", "nozcast-2026-12-17.db",
		"nozcast-2026-12-18.db", "nozcast-hier.db",
	}
	got := names(t, dir)
	if len(got) != len(want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("files = %v, want %v", got, want)
		}
	}
}

func TestOnceRemovesAnUnfinishedCopyLeftByACrash(t *testing.T) {
	db := newDB(t)
	dir := t.TempDir()
	touch(t, dir, "nozcast-2026-12-18.db.part")
	b := New(db, dir, 7, quiet())
	b.now = at("2026-12-18")

	if err := b.Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir); len(got) != 1 || got[0] != "nozcast-2026-12-18.db" {
		t.Fatalf("files = %v, want only the finished backup", got)
	}
}

func TestOnceKeepsOldBackupsWhenTheNewOneFails(t *testing.T) {
	db := newDB(t)
	dir := t.TempDir()
	for _, day := range []string{"15", "16", "17"} {
		touch(t, dir, "nozcast-2026-12-"+day+".db")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // the copy cannot run
	b := New(db, dir, 2, quiet())
	b.now = at("2026-12-18")

	if err := b.Once(ctx); err == nil {
		t.Fatal("expected an error")
	}
	if got := names(t, dir); len(got) != 3 {
		t.Fatalf("files = %v: old backups must stay when there is no new one", got)
	}
}

func TestRunMakesTheBackupAtStartAndStopsWithTheContext(t *testing.T) {
	db := newDB(t)
	dir := t.TempDir()
	b := New(db, dir, 7, quiet())
	b.now = at("2026-12-18")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { b.Run(ctx); close(done) }()

	deadline := time.After(5 * time.Second)
	for len(names(t, dir)) == 0 {
		select {
		case <-deadline:
			t.Fatal("no backup after 5 seconds")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
