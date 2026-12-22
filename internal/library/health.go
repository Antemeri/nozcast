package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

var (
	backupFileName = regexp.MustCompile(`^nozcast-.*\.db$`)
	// manualBackupName matches what TriggerBackup writes, and nothing else: only those files are ever removed here.
	manualBackupName = regexp.MustCompile(`^nozcast-manual-\d{8}-\d{6}\.db$`)
)

// maxManualBackups is how many of the backups asked for by hand are kept.
const maxManualBackups = 10

// CheckState describes the running or latest on-demand download integrity check.
type CheckState struct {
	Running    bool
	Checked    int
	Total      int
	StartedAt  time.Time
	FinishedAt time.Time
	Problems   []Problem
	Err        string
}

// Health sums up the operational state of the server for administrators.
type Health struct {
	Overview
	Uptime          time.Duration
	DatabaseBytes   int64
	BackupCount     int
	LastBackupName  string
	LastBackupAt    time.Time
	LastBackupBytes int64
	MinFreeBytes    int64
	LowSpace        bool
	AutoDelete      bool
	Check           CheckState
}

// SystemHealth returns disk, database, backup, feed, and integrity-check status.
func (l *Library) SystemHealth(ctx context.Context) (Health, error) {
	ov, err := l.Overview(ctx)
	if err != nil {
		return Health{}, err
	}
	h := Health{
		Overview:     ov,
		MinFreeBytes: l.MinFreeBytes,
		LowSpace:     l.MinFreeBytes > 0 && ov.FreeBytes > 0 && ov.FreeBytes < l.MinFreeBytes,
		Check:        l.IntegrityCheckState(),
	}
	if l.Scheduler != nil {
		h.AutoDelete = l.Scheduler.AutoDelete()
	}
	if !l.StartedAt.IsZero() {
		h.Uptime = max(l.now().Sub(l.StartedAt), 0)
	}
	if l.DataDir != "" {
		for _, name := range []string{"nozcast.db", "nozcast.db-wal"} {
			if info, err := os.Stat(filepath.Join(l.DataDir, name)); err == nil {
				h.DatabaseBytes += info.Size()
			}
		}
		h.BackupCount, h.LastBackupName, h.LastBackupAt, h.LastBackupBytes = scanBackups(filepath.Join(l.DataDir, "backups"))
	}
	return h, nil
}

func scanBackups(dir string) (count int, lastName string, lastAt time.Time, lastBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, "", time.Time{}, 0
	}
	type item struct {
		name string
		at   time.Time
		size int64
	}
	var found []item
	for _, e := range entries {
		if !e.Type().IsRegular() || !backupFileName.MatchString(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil {
			found = append(found, item{e.Name(), info.ModTime(), info.Size()})
		}
	}
	if len(found) == 0 {
		return 0, "", time.Time{}, 0
	}
	slices.SortFunc(found, func(a, b item) int {
		if a.at.Before(b.at) {
			return -1
		}
		if a.at.After(b.at) {
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	last := found[len(found)-1]
	return len(found), last.name, last.at, last.size
}

// TriggerBackup writes a timestamped on-demand SQLite backup into DataDir/backups.
func (l *Library) TriggerBackup(ctx context.Context) (string, error) {
	if l.DataDir == "" {
		return "", fmt.Errorf("data directory not configured")
	}
	dir := filepath.Join(l.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	now := l.now()
	name := "nozcast-manual-" + now.Local().Format("20060102-150405") + ".db"
	path := filepath.Join(dir, name)
	if err := l.DB.Backup(ctx, path); err != nil {
		_ = l.DB.LogActivity(context.WithoutCancel(ctx), store.Activity{
			At: now, Category: store.ActivitySystem, Level: store.LevelError,
			Event: "backup.failed", Summary: err.Error(),
		})
		return "", err
	}
	_ = l.DB.LogActivity(ctx, store.Activity{
		At: now, Category: store.ActivitySystem, Level: store.LevelInfo,
		Event: "backup.manual", Summary: name,
	})
	return name, removeOldManualBackups(dir)
}

// removeOldManualBackups keeps the last ones. The date in the name sorts like the date itself.
func removeOldManualBackups(dir string) error {
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && manualBackupName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	for _, name := range names[:max(len(names)-maxManualBackups, 0)] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// IntegrityCheckState returns a snapshot of the running or latest integrity check.
func (l *Library) IntegrityCheckState() CheckState {
	l.checkMu.Lock()
	defer l.checkMu.Unlock()
	cp := l.checkState
	if len(l.checkState.Problems) > 0 {
		cp.Problems = slices.Clone(l.checkState.Problems)
	}
	return cp
}

// StartIntegrityCheck launches CheckDownloads in the background when none is
// already running, and returns true if a new check started.
func (l *Library) StartIntegrityCheck(parent context.Context) bool {
	l.checkMu.Lock()
	if l.checkState.Running || l.closing.Err() != nil {
		l.checkMu.Unlock()
		return false
	}
	started := l.now()
	l.checkState = CheckState{Running: true, StartedAt: started}
	l.checks.Add(1)
	l.checkMu.Unlock()

	go func() {
		defer l.checks.Done()
		ctx, cancel := context.WithCancel(context.WithoutCancel(parent)) // it goes on after the request that asked for it
		defer cancel()
		defer context.AfterFunc(l.closing, cancel)()
		checked, problems, err := CheckDownloads(ctx, l.DB, l.Files, func(done, total int) {
			l.checkMu.Lock()
			l.checkState.Checked, l.checkState.Total = done, total
			l.checkMu.Unlock()
		})
		finished := l.now()
		l.checkMu.Lock()
		l.checkState.Running = false
		l.checkState.Checked = checked
		l.checkState.FinishedAt = finished
		l.checkState.Problems = problems
		if err != nil {
			l.checkState.Err = err.Error()
		}
		l.checkMu.Unlock()
		if ctx.Err() != nil {
			return // the server is stopping: nothing was found out
		}

		level, summary := store.LevelInfo, fmt.Sprintf("%d files checked, all intact", checked)
		if err != nil {
			level, summary = store.LevelError, err.Error()
		} else if len(problems) > 0 {
			level, summary = store.LevelWarn, fmt.Sprintf("%d files checked, %d problem(s)", checked, len(problems))
		}
		_ = l.DB.LogActivity(ctx, store.Activity{
			At: finished, Category: store.ActivitySystem, Level: level,
			Event: "check.done", Summary: summary,
		})
	}()
	return true
}
