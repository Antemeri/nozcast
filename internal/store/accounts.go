package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/i18n"
)

var (
	// ErrAccountExists is returned when the first account is created twice.
	ErrAccountExists = errors.New("the first account already exists")
	// ErrUserNotFound is returned for a name, an ID, a session that does not
	// belong to an enabled user.
	ErrUserNotFound = errors.New("no such user")
	// ErrUserExists is returned when a name is already taken, whatever its case and accents.
	ErrUserExists = errors.New("this name is already taken")
	// ErrInvalidUser is returned for an empty name.
	ErrInvalidUser = errors.New("invalid user")
	// ErrLastAdmin is returned when the only administrator that can log in would be disabled.
	ErrLastAdmin = errors.New("at least one administrator must stay enabled")
	// ErrNoUser is returned when something personal (a position, the play queue)
	// is asked for without telling who is listening, see WithUser.
	ErrNoUser = errors.New("no user in the request")
)

// AutoCompleteChoices are the allowed per-account auto-completion percentages (0 disables it).
var AutoCompleteChoices = []int{0, 90, 95, 98}

// AutoCompleteMaxRemainingSeconds caps auto-completion to the last 2 minutes of an episode,
// so a 2-hour podcast at 95% is not marked played with 6 minutes left.
const AutoCompleteMaxRemainingSeconds = 120.0

// ShouldAutoComplete tells whether position/duration meets the user's auto-completion rule.
func ShouldAutoComplete(position, duration float64, percent int) bool {
	if percent <= 0 || duration <= 0 || position <= 0 {
		return false
	}
	return position/duration >= float64(percent)/100.0 && (duration-position) <= AutoCompleteMaxRemainingSeconds
}

// User is an account. The library is shared; what each user listens to is their own.
type User struct {
	ID                  int64
	Name                string
	Admin               bool   // manages the library and the accounts
	Disabled            bool   // cannot log in, keeps all their data
	Language            string // language of the web interface ("fr", "en"), empty to follow the browser
	AutoCompletePercent int    // 0 = off, else 90/95/98 (capped to last 2 minutes)
	CreatedAt           time.Time
}

type userKey struct{}

// WithUser returns a context that acts for a user: it carries their positions
// and play queue.
func WithUser(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, userKey{}, id)
}

// UserID returns who ctx acts for, 0 for nobody.
func UserID(ctx context.Context) int64 {
	id, _ := ctx.Value(userKey{}).(int64)
	return id
}

const userColumns = "id, name, is_admin, disabled, language, auto_complete_percent, created_at"

func (u *User) fields() []any {
	return []any{&u.ID, &u.Name, &u.Admin, &u.Disabled, &u.Language, &u.AutoCompletePercent, (*dbTime)(&u.CreatedAt)}
}

// CountUsers returns the number of accounts, disabled ones included.
func (s *Store) CountUsers(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n)
	return n, err
}

// CreateFirstAdmin creates the first account, an administrator. It works only
// while there is no account: the visitor who sets the server up creates it.
func (s *Store) CreateFirstAdmin(ctx context.Context, name, passwordHash string, now time.Time) (User, error) {
	return s.createUser(ctx, name, passwordHash, true, now, true)
}

// CreateUser creates an account. Names are unique without regard to case and accents.
func (s *Store) CreateUser(ctx context.Context, name, passwordHash string, admin bool, now time.Time) (User, error) {
	return s.createUser(ctx, name, passwordHash, admin, now, false)
}

func (s *Store) createUser(ctx context.Context, name, passwordHash string, admin bool, now time.Time, first bool) (User, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return User{}, ErrInvalidUser
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	users, err := listUsers(ctx, tx)
	if err != nil {
		return User{}, err
	}
	if first && len(users) > 0 {
		return User{}, ErrAccountExists
	}
	for _, u := range users {
		if AccountKey(u.Name) == AccountKey(name) {
			return User{}, ErrUserExists
		}
	}
	u := User{Name: name, Admin: admin, AutoCompletePercent: 95, CreatedAt: now}
	err = tx.QueryRowContext(ctx, "INSERT INTO users (name, password_hash, is_admin, created_at) VALUES (?, ?, ?, ?) RETURNING id",
		name, passwordHash, admin, formatTime(now)).Scan(&u.ID)
	if err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

type userRows interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func listUsers(ctx context.Context, q userRows) ([]User, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+userColumns+" FROM users ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(u.fields()...); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// ListUsers returns all the accounts, the oldest first.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) { return listUsers(ctx, s.db) }

// AccountKey returns what two spellings of the name of an account have in common: neither the case, the accents nor the
// spaces around it tell two accounts apart.
func AccountKey(name string) string { return normalize(name) }

// UserByName finds an account by its name, whatever the case and the accents,
// and returns its password hash. A disabled account is found too: refusing it is for the caller.
func (s *Store) UserByName(ctx context.Context, name string) (User, string, error) {
	users, err := s.ListUsers(ctx)
	if err != nil {
		return User{}, "", err
	}
	for _, u := range users {
		if AccountKey(u.Name) == AccountKey(name) {
			var hash string
			err := s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id = ?", u.ID).Scan(&hash)
			return u, hash, err
		}
	}
	return User{}, "", ErrUserNotFound
}

// UserByID returns an account.
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = ?", id).Scan(u.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUserNotFound
	}
	return u, err
}

// PasswordHash returns the password hash of an account.
func (s *Store) PasswordHash(ctx context.Context, id int64) (hash string, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id = ?", id).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUserNotFound
	}
	return hash, err
}

// SetUserPassword changes a password and ends the other sessions of that user.
// When keepSession is empty (an administrator or CLI reset), all API tokens of
// that user are also revoked so every device is signed out.
func (s *Store) SetUserPassword(ctx context.Context, id int64, passwordHash, keepSession string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrUserNotFound
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", id, keepSession); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM api_tokens WHERE user_id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrBadLanguage is the refusal of a language the interface does not offer.
var ErrBadLanguage = errors.New("unknown language")

// SetUserLanguage saves the language of the interface for a person: "fr", "en",
// or "" to follow the language of their browser.
func (s *Store) SetUserLanguage(ctx context.Context, id int64, language string) error {
	if language != "" && !i18n.Valid(language) {
		return ErrBadLanguage
	}
	res, err := s.db.ExecContext(ctx, "UPDATE users SET language = ? WHERE id = ?", language, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// SetUserAutoComplete saves the auto-completion percentage of an account (0, 90, 95 or 98).
func (s *Store) SetUserAutoComplete(ctx context.Context, id int64, percent int) error {
	if !slices.Contains(AutoCompleteChoices, percent) {
		return ErrInvalidSettings
	}
	res, err := s.db.ExecContext(ctx, "UPDATE users SET auto_complete_percent = ? WHERE id = ?", percent, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// UserAutoComplete returns the auto-completion percentage of an account (0 when unknown).
func (s *Store) UserAutoComplete(ctx context.Context, id int64) (int, error) {
	if id == 0 {
		return 0, nil
	}
	var pct int
	err := s.db.QueryRowContext(ctx, "SELECT auto_complete_percent FROM users WHERE id = ?", id).Scan(&pct)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return pct, err
}

// SetUserDisabled stops or restores the access of an account. Nothing it owns
// is deleted: positions, queue and tokens are back when it is enabled again.
// The last administrator that can log in cannot be disabled.
func (s *Store) SetUserDisabled(ctx context.Context, id int64, disabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admin bool
	if err := tx.QueryRowContext(ctx, "SELECT is_admin FROM users WHERE id = ?", id).Scan(&admin); errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	} else if err != nil {
		return err
	}
	if disabled && admin {
		var others int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE is_admin AND NOT disabled AND id <> ?", id).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET disabled = ? WHERE id = ?", disabled, id); err != nil {
		return err
	}
	if disabled {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveSession creates or prolongs a session, and drops the expired ones.
func (s *Store) SaveSession(ctx context.Context, userID int64, tokenHash string, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", formatTime(now))
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)
ON CONFLICT (token_hash) DO UPDATE SET expires_at = excluded.expires_at`, tokenHash, userID, formatTime(now), formatTime(expires))
	return err
}

// SessionUser returns who a session belongs to and when it ends, or
// ErrUserNotFound when there is no such session or its user is disabled.
func (s *Store) SessionUser(ctx context.Context, tokenHash string) (User, time.Time, error) {
	var u User
	var expires time.Time
	err := s.db.QueryRowContext(ctx, `
SELECT u.id, u.name, u.is_admin, u.disabled, u.language, u.auto_complete_percent, u.created_at, s.expires_at
FROM sessions AS s JOIN users AS u ON u.id = s.user_id
WHERE s.token_hash = ? AND NOT u.disabled`, tokenHash).Scan(append(u.fields(), (*dbTime)(&expires))...)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUserNotFound
	}
	return u, expires, err
}

// DeleteSession ends a session.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

// APIToken describes a token given to an app; the token itself is not kept.
type APIToken struct {
	ID         int64
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time // zero when never used, precise to the hour
}

// AddAPIToken records a token for a user.
func (s *Store) AddAPIToken(ctx context.Context, userID int64, name, tokenHash string, now time.Time) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, "INSERT INTO api_tokens (user_id, name, token_hash, created_at) VALUES (?, ?, ?, ?) RETURNING id",
		userID, name, tokenHash, formatTime(now)).Scan(&id)
	return id, err
}

// UseAPIToken tells whose token it is, when it is valid and its user is enabled,
// and notes that it was used.
func (s *Store) UseAPIToken(ctx context.Context, tokenHash string, now time.Time) (User, bool, error) {
	var u User
	var tokenID int64
	var lastUsed time.Time
	err := s.db.QueryRowContext(ctx, `
SELECT t.id, t.last_used_at, u.id, u.name, u.is_admin, u.disabled, u.language, u.auto_complete_percent, u.created_at
FROM api_tokens AS t JOIN users AS u ON u.id = t.user_id
WHERE t.token_hash = ? AND NOT u.disabled`, tokenHash).Scan(append([]any{&tokenID, (*dbTime)(&lastUsed)}, u.fields()...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, nil
	}
	if err == nil && now.Sub(lastUsed) >= time.Hour { // not a write per request; best effort so a busy DB never rejects a valid token
		_, _ = s.db.ExecContext(ctx, "UPDATE api_tokens SET last_used_at = ? WHERE id = ?", formatTime(now), tokenID)
	}
	return u, err == nil, err
}

// ListAPITokens returns the tokens of a user, newest first.
func (s *Store) ListAPITokens(ctx context.Context, userID int64) ([]APIToken, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, created_at, last_used_at FROM api_tokens WHERE user_id = ? ORDER BY id DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tokens []APIToken
	for rows.Next() {
		var t APIToken
		if err := rows.Scan(&t.ID, &t.Name, (*dbTime)(&t.CreatedAt), (*dbTime)(&t.LastUsedAt)); err != nil {
			return nil, err
		}
		tokens = append(tokens, t)
	}
	return tokens, rows.Err()
}

// DeleteAPIToken revokes a token of a user. Another user's token is left alone.
func (s *Store) DeleteAPIToken(ctx context.Context, userID, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM api_tokens WHERE id = ? AND user_id = ?", id, userID)
	return err
}
