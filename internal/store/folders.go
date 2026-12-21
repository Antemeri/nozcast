package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrFolderNotFound is returned for a folder that does not exist, or belongs to someone else.
	ErrFolderNotFound = errors.New("no such folder")
	// ErrFolderName is returned for a folder name that is empty, too long, or already used by the same account.
	ErrFolderName = errors.New("the name of a folder is 1 to 60 characters, and not one that you already use")
)

// MaxFolderName is the maximum length of a folder name in Unicode characters.
const MaxFolderName = 60

// Folder is a personal collection of podcasts belonging to one account.
type Folder struct {
	ID         int64
	Name       string
	Position   int
	CreatedAt  time.Time
	PodcastIDs []int64
}

func folderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxFolderName {
		return "", ErrFolderName
	}
	return name, nil
}

func folderNameInUse(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, user int64, name string, except int64) (bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT name FROM podcast_folders WHERE user_id = ? AND id <> ?", user, except)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var other string
		if err := rows.Scan(&other); err != nil {
			return false, err
		}
		if Fold(other) == Fold(name) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func ownsFolder(ctx context.Context, tx *sql.Tx, user, id int64) error {
	var found int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM podcast_folders WHERE id = ? AND user_id = ?", id, user).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFolderNotFound
	}
	return err
}

// CreateFolder creates a new empty folder for the signed-in user.
func (s *Store) CreateFolder(ctx context.Context, name string, now time.Time) (Folder, error) {
	user := UserID(ctx)
	if user == 0 {
		return Folder{}, ErrNoUser
	}
	name, err := folderName(name)
	if err != nil {
		return Folder{}, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, err
	}
	defer tx.Rollback()
	used, err := folderNameInUse(ctx, tx, user, name, 0)
	if err != nil {
		return Folder{}, err
	}
	if used {
		return Folder{}, ErrFolderName
	}
	var pos int
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(position), 0) + 1 FROM podcast_folders WHERE user_id = ?", user).Scan(&pos); err != nil {
		return Folder{}, err
	}
	res, err := tx.ExecContext(ctx,
		"INSERT INTO podcast_folders (user_id, name, position, created_at) VALUES (?, ?, ?, ?)",
		user, name, pos, formatTime(now))
	if err != nil {
		return Folder{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Folder{}, err
	}
	return Folder{ID: id, Name: name, Position: pos, CreatedAt: now, PodcastIDs: []int64{}}, tx.Commit()
}

// ListFolders returns all folders of the signed-in user with their podcast IDs.
func (s *Store) ListFolders(ctx context.Context) ([]Folder, error) {
	user := UserID(ctx)
	if user == 0 {
		return nil, ErrNoUser
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name, position, created_at FROM podcast_folders WHERE user_id = ? ORDER BY position, created_at, id", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Folder
	index := map[int64]int{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name, &f.Position, (*dbTime)(&f.CreatedAt)); err != nil {
			return nil, err
		}
		f.PodcastIDs = []int64{}
		index[f.ID] = len(list)
		list = append(list, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return list, nil
	}
	itemRows, err := s.db.QueryContext(ctx, `
SELECT fi.folder_id, fi.podcast_id
FROM podcast_folder_items fi
JOIN podcast_folders f ON f.id = fi.folder_id
WHERE f.user_id = ?
ORDER BY fi.added_at, fi.podcast_id`, user)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var fid, pid int64
		if err := itemRows.Scan(&fid, &pid); err != nil {
			return nil, err
		}
		if i, ok := index[fid]; ok {
			list[i].PodcastIDs = append(list[i].PodcastIDs, pid)
		}
	}
	return list, itemRows.Err()
}

// GetFolder returns one folder of the signed-in user with its podcast IDs.
func (s *Store) GetFolder(ctx context.Context, id int64) (Folder, error) {
	user := UserID(ctx)
	if user == 0 {
		return Folder{}, ErrNoUser
	}
	var f Folder
	err := s.db.QueryRowContext(ctx,
		"SELECT id, name, position, created_at FROM podcast_folders WHERE user_id = ? AND id = ?", user, id).
		Scan(&f.ID, &f.Name, &f.Position, (*dbTime)(&f.CreatedAt))
	if errors.Is(err, sql.ErrNoRows) {
		return Folder{}, ErrFolderNotFound
	}
	if err != nil {
		return Folder{}, err
	}
	f.PodcastIDs = []int64{}
	rows, err := s.db.QueryContext(ctx,
		"SELECT podcast_id FROM podcast_folder_items WHERE folder_id = ? ORDER BY added_at, podcast_id", id)
	if err != nil {
		return Folder{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return Folder{}, err
		}
		f.PodcastIDs = append(f.PodcastIDs, pid)
	}
	return f, rows.Err()
}

// RenameFolder renames a folder belonging to the signed-in user.
func (s *Store) RenameFolder(ctx context.Context, id int64, name string) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ownsFolder(ctx, tx, user, id); err != nil {
		return err
	}
	name, err = folderName(name)
	if err != nil {
		return err
	}
	used, err := folderNameInUse(ctx, tx, user, name, id)
	if err != nil {
		return err
	}
	if used {
		return ErrFolderName
	}
	if _, err := tx.ExecContext(ctx, "UPDATE podcast_folders SET name = ? WHERE id = ?", name, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteFolder deletes a folder belonging to the signed-in user. Podcasts and audio are untouched.
func (s *Store) DeleteFolder(ctx context.Context, id int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	res, err := s.db.ExecContext(ctx, "DELETE FROM podcast_folders WHERE id = ? AND user_id = ?", id, user)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFolderNotFound
	}
	return nil
}

// AddPodcastToFolder adds podcastID to folderID (owned by the signed-in user).
func (s *Store) AddPodcastToFolder(ctx context.Context, folderID, podcastID int64, now time.Time) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ownsFolder(ctx, tx, user, folderID); err != nil {
		return err
	}
	var known int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM podcasts WHERE id = ?", podcastID).Scan(&known); errors.Is(err, sql.ErrNoRows) {
		return ErrPodcastNotFound
	} else if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO podcast_folder_items (folder_id, podcast_id, added_at) VALUES (?, ?, ?)",
		folderID, podcastID, formatTime(now)); err != nil {
		return err
	}
	return tx.Commit()
}

// RemovePodcastFromFolder removes podcastID from folderID (owned by the signed-in user).
func (s *Store) RemovePodcastFromFolder(ctx context.Context, folderID, podcastID int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ownsFolder(ctx, tx, user, folderID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM podcast_folder_items WHERE folder_id = ? AND podcast_id = ?",
		folderID, podcastID); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceFolderPodcasts sets the exact set of podcasts in folderID for the signed-in user.
func (s *Store) ReplaceFolderPodcasts(ctx context.Context, folderID int64, podcastIDs []int64, now time.Time) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ownsFolder(ctx, tx, user, folderID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM podcast_folder_items WHERE folder_id = ?", folderID); err != nil {
		return err
	}
	stamp := formatTime(now)
	for _, pid := range podcastIDs {
		var known int64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM podcasts WHERE id = ?", pid).Scan(&known); errors.Is(err, sql.ErrNoRows) {
			return ErrPodcastNotFound
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO podcast_folder_items (folder_id, podcast_id, added_at) VALUES (?, ?, ?)",
			folderID, pid, stamp); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetPodcastFolders assigns podcastID to the given set of folders owned by the signed-in user.
func (s *Store) SetPodcastFolders(ctx context.Context, podcastID int64, folderIDs []int64, now time.Time) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var known int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM podcasts WHERE id = ?", podcastID).Scan(&known); errors.Is(err, sql.ErrNoRows) {
		return ErrPodcastNotFound
	} else if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM podcast_folder_items WHERE podcast_id = ? AND folder_id IN (SELECT id FROM podcast_folders WHERE user_id = ?)",
		podcastID, user); err != nil {
		return err
	}
	stamp := formatTime(now)
	for _, fid := range folderIDs {
		if err := ownsFolder(ctx, tx, user, fid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO podcast_folder_items (folder_id, podcast_id, added_at) VALUES (?, ?, ?)",
			fid, podcastID, stamp); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UserPodcastFolderIDs maps each podcast ID to the folder IDs of the signed-in user that contain it.
func (s *Store) UserPodcastFolderIDs(ctx context.Context) (map[int64][]int64, error) {
	user := UserID(ctx)
	out := map[int64][]int64{}
	if user == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT fi.podcast_id, fi.folder_id
FROM podcast_folder_items fi
JOIN podcast_folders f ON f.id = fi.folder_id
WHERE f.user_id = ?
ORDER BY f.position, f.created_at, f.id`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, fid int64
		if err := rows.Scan(&pid, &fid); err != nil {
			return nil, err
		}
		out[pid] = append(out[pid], fid)
	}
	return out, rows.Err()
}
