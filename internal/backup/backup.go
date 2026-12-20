// Package backup copies the database once a day and keeps the latest copies.
//
// Only the database is concerned: the audio files are never copied nor
// deleted here, and the downloads folder holds everything needed to rebuild
// the rest. Only files named nozcast-YYYY-MM-DD.db are ever removed.
package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

const (
	checkEvery = time.Hour // between two looks at whether today's backup exists
	dayLayout  = "2006-01-02"
)

// ours matches the name of a backup made here, and nothing else.
var ours = regexp.MustCompile(`^nozcast-\d{4}-\d{2}-\d{2}\.db$`)

// Backuper makes a backup of the database each day.
type Backuper struct {
	db   *store.Store
	dir  string
	keep int
	log  *slog.Logger
	now  func() time.Time // replaced by the tests
}

// New returns a Backuper that writes into dir, which it creates, and keeps the
// keep most recent daily backups.
func New(db *store.Store, dir string, keep int, log *slog.Logger) *Backuper {
	return &Backuper{db: db, dir: dir, keep: keep, log: log, now: time.Now}
}

// Run makes today's backup right away if it is missing, then checks every hour,
// until ctx is cancelled. A failure is logged and tried again an hour later.
func (b *Backuper) Run(ctx context.Context) {
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()
	for {
		if err := b.Once(ctx); err != nil && ctx.Err() == nil {
			b.log.Error("database backup failed", "dir", b.dir, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Once writes the backup of today unless it exists, then removes the oldest
// backups beyond the number to keep. Nothing is removed when the new backup
// could not be written.
func (b *Backuper) Once(ctx context.Context) error {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	name := "nozcast-" + b.now().Format(dayLayout) + ".db"
	final := filepath.Join(b.dir, name)
	if _, err := os.Stat(final); err == nil {
		return nil
	}
	// Copied under another name and renamed, so that a crash never leaves a
	// half-written file that looks like a backup. A copy left by an earlier
	// crash is useless.
	part := final + ".part"
	if err := os.Remove(part); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := b.db.Backup(ctx, part); err != nil {
		return err
	}
	if err := os.Rename(part, final); err != nil {
		return errors.Join(fmt.Errorf("backup: %w", err), os.Remove(part))
	}
	b.log.Info("database backed up", "file", final)
	_ = b.db.LogActivity(ctx, store.Activity{
		At: b.now(), Category: store.ActivitySystem, Level: store.LevelInfo,
		Event: "backup.daily", Summary: name,
	})
	return b.rotate()
}

// rotate removes the oldest of our backups beyond keep. The date in the name
// sorts like the date itself.
func (b *Backuper) rotate() error {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return err
	}
	var backups []string
	for _, e := range entries {
		if e.Type().IsRegular() && ours.MatchString(e.Name()) {
			backups = append(backups, e.Name())
		}
	}
	slices.Sort(backups)
	for len(backups) > b.keep {
		if err := os.Remove(filepath.Join(b.dir, backups[0])); err != nil {
			return err
		}
		b.log.Info("old database backup removed", "file", backups[0])
		backups = backups[1:]
	}
	return nil
}
