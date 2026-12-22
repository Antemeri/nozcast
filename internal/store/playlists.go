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
	// ErrPlaylistNotFound is returned for a playlist that does not exist, or is someone else's.
	ErrPlaylistNotFound = errors.New("no such playlist")
	// ErrPlaylistName is returned for a name that is empty, too long, or already used by the same person.
	ErrPlaylistName = errors.New("the name of a playlist is 1 to 60 characters, and not one that you already use")
)

// MaxPlaylistName is the longest name of a playlist, in characters.
const MaxPlaylistName = 60

// Playlist is an ordered list of episodes that a person made.
type Playlist struct {
	ID        int64
	Name      string
	CreatedAt time.Time
	Episodes  int // how many
}

// playlistName checks and cleans the name of a playlist.
func playlistName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxPlaylistName {
		return "", ErrPlaylistName
	}
	return name, nil
}

// nameInUse says whether the person already has a playlist of that name, without regard to
// case and accents, other than the one given (0 for none).
func nameInUse(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, user int64, name string, except int64) (bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT name FROM playlists WHERE user_id = ? AND id <> ?", user, except)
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

// CreatePlaylist makes an empty playlist for the user.
func (s *Store) CreatePlaylist(ctx context.Context, name string) (Playlist, error) {
	user := UserID(ctx)
	if user == 0 {
		return Playlist{}, ErrNoUser
	}
	name, err := playlistName(name)
	if err != nil {
		return Playlist{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Playlist{}, err
	}
	defer tx.Rollback()
	used, err := nameInUse(ctx, tx, user, name, 0)
	if err != nil {
		return Playlist{}, err
	}
	if used {
		return Playlist{}, ErrPlaylistName
	}
	now := time.Now()
	res, err := tx.ExecContext(ctx, "INSERT INTO playlists (user_id, name, created_at) VALUES (?, ?, ?)", user, name, formatTime(now))
	if err != nil {
		return Playlist{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Playlist{}, err
	}
	return Playlist{ID: id, Name: name, CreatedAt: now}, tx.Commit()
}

const playlistSelect = `SELECT p.id, p.name, p.created_at, (SELECT count(*) FROM playlist_items i WHERE i.playlist_id = p.id) FROM playlists p WHERE p.user_id = ?`

func scanPlaylists(rows *sql.Rows) ([]Playlist, error) {
	defer rows.Close()
	var all []Playlist
	for rows.Next() {
		var p Playlist
		if err := rows.Scan(&p.ID, &p.Name, (*dbTime)(&p.CreatedAt), &p.Episodes); err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

// ListPlaylists returns the playlists of the user, the oldest first.
func (s *Store) ListPlaylists(ctx context.Context) ([]Playlist, error) {
	user := UserID(ctx)
	if user == 0 {
		return nil, ErrNoUser
	}
	rows, err := s.db.QueryContext(ctx, playlistSelect+" ORDER BY p.created_at, p.id", user)
	if err != nil {
		return nil, err
	}
	return scanPlaylists(rows)
}

// GetPlaylist returns a playlist of the user.
func (s *Store) GetPlaylist(ctx context.Context, id int64) (Playlist, error) {
	user := UserID(ctx)
	if user == 0 {
		return Playlist{}, ErrNoUser
	}
	rows, err := s.db.QueryContext(ctx, playlistSelect+" AND p.id = ?", user, id)
	if err != nil {
		return Playlist{}, err
	}
	all, err := scanPlaylists(rows)
	if err != nil {
		return Playlist{}, err
	}
	if len(all) == 0 {
		return Playlist{}, ErrPlaylistNotFound
	}
	return all[0], nil
}

// owns checks, in a transaction, that the playlist is the user's.
func owns(ctx context.Context, tx *sql.Tx, user, id int64) error {
	var found int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM playlists WHERE id = ? AND user_id = ?", id, user).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPlaylistNotFound
	}
	return err
}

// RenamePlaylist changes the name of a playlist of the user.
func (s *Store) RenamePlaylist(ctx context.Context, id int64, name string) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := owns(ctx, tx, user, id); err != nil {
		return err
	}
	name, err = playlistName(name)
	if err != nil {
		return err
	}
	used, err := nameInUse(ctx, tx, user, name, id)
	if err != nil {
		return err
	}
	if used {
		return ErrPlaylistName
	}
	if _, err := tx.ExecContext(ctx, "UPDATE playlists SET name = ? WHERE id = ?", name, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeletePlaylist deletes a playlist of the user. Its episodes, and their files, stay where they are.
func (s *Store) DeletePlaylist(ctx context.Context, id int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	res, err := s.db.ExecContext(ctx, "DELETE FROM playlists WHERE id = ? AND user_id = ?", id, user)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrPlaylistNotFound
	}
	return nil
}

// AddToPlaylist puts an episode at the end of a playlist of the user. An episode already there stays where it is.
func (s *Store) AddToPlaylist(ctx context.Context, id, episodeID int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := owns(ctx, tx, user, id); err != nil {
		return err
	}
	var known int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM episodes WHERE id = ?", episodeID).Scan(&known); errors.Is(err, sql.ErrNoRows) {
		return ErrEpisodeNotFound
	} else if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO playlist_items (playlist_id, episode_id, place)
VALUES (?1, ?2, (SELECT coalesce(max(place), 0) + 1 FROM playlist_items WHERE playlist_id = ?1))`, id, episodeID); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveFromPlaylist takes an episode out of a playlist of the user.
func (s *Store) RemoveFromPlaylist(ctx context.Context, id, episodeID int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := owns(ctx, tx, user, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM playlist_items WHERE playlist_id = ? AND episode_id = ?", id, episodeID); err != nil {
		return err
	}
	return tx.Commit()
}

// MoveInPlaylist puts an episode of a playlist of the user just before another one, or at the end
// when before is 0. If one of the two has left the playlist meanwhile, the order does not change.
func (s *Store) MoveInPlaylist(ctx context.Context, id, episodeID, before int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := owns(ctx, tx, user, id); err != nil {
		return err
	}
	if err := moveInList(ctx, tx, "playlist_items", "playlist_id", id, episodeID, before); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplacePlaylist sets the whole content of a playlist of the user, in that order. Nothing changes if one
// of the episodes is unknown.
func (s *Store) ReplacePlaylist(ctx context.Context, id int64, episodeIDs []int64) error {
	user := UserID(ctx)
	if user == 0 {
		return ErrNoUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := owns(ctx, tx, user, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM playlist_items WHERE playlist_id = ?", id); err != nil {
		return err
	}
	for place, episodeID := range episodeIDs {
		var known int64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM episodes WHERE id = ?", episodeID).Scan(&known); errors.Is(err, sql.ErrNoRows) {
			return ErrEpisodeNotFound
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO playlist_items (playlist_id, episode_id, place) VALUES (?, ?, ?)", id, episodeID, place+1); err != nil {
			return err
		}
	}
	return tx.Commit()
}
