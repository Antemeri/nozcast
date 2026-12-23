package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/i18n"
)

// newUser creates a member or an administrator and returns a context that acts for them.
func newUser(t *testing.T, s *Store, name string, admin bool) (User, context.Context) {
	t.Helper()
	u, err := s.CreateUser(t.Context(), name, "hash-"+name, admin, day1)
	check(t, err)
	return u, WithUser(t.Context(), u.ID)
}

// The single account of the older versions becomes the first administrator, and
// what it listened to, its queue, its sessions and its tokens stay its own.
func TestMigrationGivesTheOldAccountItsListeningSessionsAndTokens(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "old.db"))
	check(t, err)
	defer db.Close()
	all, err := fs.Sub(migrationFiles, "migrations")
	check(t, err)
	names, err := fs.Glob(all, "*.sql")
	check(t, err)
	if len(names) < 10 {
		t.Fatalf("%d migrations, want at least 10", len(names))
	}
	check(t, migrate(t.Context(), db, mapOf(t, all, names[:9])))
	for _, q := range []string{
		`INSERT INTO admin (id, name, password_hash) VALUES (1, 'alice', 'pbkdf2-old')`,
		`INSERT INTO sessions (token_hash, created_at, expires_at) VALUES ('session-hash', '2026-12-01T06:00:00Z', '2027-01-01T06:00:00Z')`,
		`INSERT INTO api_tokens (name, token_hash, created_at) VALUES ('Pixel', 'token-hash', '2026-12-01T06:00:00Z')`,
		`INSERT INTO podcasts (feed_url, title, description, author, link, language, image_url, created_at, updated_at, last_fetched_at)
		 VALUES ('https://a.example', 'T', '', '', '', '', '', '2026-12-01T06:00:00Z', '2026-12-01T06:00:00Z', '2026-12-01T06:00:00Z')`,
		`INSERT INTO episodes (podcast_id, identity, guid, title, description, link, duration_seconds, episode_type, image_url,
		 enclosure_url, enclosure_type, enclosure_length, created_at, updated_at)
		 VALUES (1, 'e1', 'e1', 'E1', '', '', 0, 'full', '', 'u1', '', 0, '2026-12-01T06:00:00Z', '2026-12-01T06:00:00Z')`,
		`INSERT INTO listening VALUES (1, 42, 100, 0, '2026-12-02T06:00:00Z', 7)`,
		`INSERT INTO play_queue VALUES (1, 3)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	check(t, migrate(t.Context(), db, mapOf(t, all, names)))

	var id int64
	var name, hash string
	var admin, disabled bool
	check(t, db.QueryRow("SELECT id, name, password_hash, is_admin, disabled FROM users").Scan(&id, &name, &hash, &admin, &disabled))
	if id != 1 || name != "alice" || hash != "pbkdf2-old" || !admin || disabled {
		t.Errorf("user = %d %q %q admin=%v disabled=%v", id, name, hash, admin, disabled)
	}
	for table, where := range map[string]string{
		"sessions": "token_hash = 'session-hash'", "api_tokens": "token_hash = 'token-hash'",
		"listening": "revision = 7 AND position_seconds = 42", "play_queue": "place = 3",
	} {
		var owner int64
		if err := db.QueryRow("SELECT user_id FROM " + table + " WHERE " + where).Scan(&owner); err != nil || owner != 1 {
			t.Errorf("%s: owner = %d, %v; want user 1 and the row unchanged", table, owner, err)
		}
	}
}

func TestOnlyTheFirstAccountIsCreatedWithoutAnAdministrator(t *testing.T) {
	s := openTemp(t)
	if n, err := s.CountUsers(t.Context()); err != nil || n != 0 {
		t.Fatalf("CountUsers() = %d, %v on a new database", n, err)
	}
	first, err := s.CreateFirstAdmin(t.Context(), "alice", "hash", day1)
	check(t, err)
	if !first.Admin || first.Name != "alice" || first.ID == 0 {
		t.Errorf("first = %+v, want an administrator", first)
	}
	if _, err := s.CreateFirstAdmin(t.Context(), "bob", "hash", day1); !errors.Is(err, ErrAccountExists) {
		t.Errorf("second first account: error = %v, want ErrAccountExists", err)
	}
}

func TestUserNamesAreUniqueWithoutRegardToCaseAndAccents(t *testing.T) {
	s := openTemp(t)
	newUser(t, s, "Éloïse", true)
	for _, name := range []string{"éloïse", "ELOISE", "  eloise "} {
		if _, err := s.CreateUser(t.Context(), name, "h", false, day1); !errors.Is(err, ErrUserExists) {
			t.Errorf("CreateUser(%q) error = %v, want ErrUserExists", name, err)
		}
	}
	if _, err := s.CreateUser(t.Context(), "  ", "h", false, day1); !errors.Is(err, ErrInvalidUser) {
		t.Errorf("empty name: error = %v, want ErrInvalidUser", err)
	}
	got, hash, err := s.UserByName(t.Context(), "ELOISE")
	if err != nil || got.Name != "Éloïse" || hash != "hash-Éloïse" {
		t.Errorf("UserByName = %+v, %q, %v: any spelling must find the account", got, hash, err)
	}
	if _, _, err := s.UserByName(t.Context(), "nobody"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown name: error = %v, want ErrUserNotFound", err)
	}
}

func TestEachUserHasTheirOwnListeningAndQueue(t *testing.T) {
	s, podcastID, ids := library(t)
	_, alice := newUser(t, s, "alice", true)
	_, bob := newUser(t, s, "bob", false)

	_, err := s.SaveListening(alice, Listening{EpisodeID: ids[4], Position: 30, Duration: 100, UpdatedAt: day1})
	check(t, err)
	_, err = s.SaveListening(bob, Listening{EpisodeID: ids[4], Position: 90, Duration: 100, Played: true, UpdatedAt: day2})
	check(t, err)
	check(t, s.Enqueue(alice, ids[3], false))

	a, err := s.EpisodeView(alice, ids[4])
	check(t, err)
	b, err := s.EpisodeView(bob, ids[4])
	check(t, err)
	if a.Position != 30 || a.Played || b.Position != 90 || !b.Played {
		t.Errorf("alice at %v (played %v), bob at %v (played %v)", a.Position, a.Played, b.Position, b.Played)
	}
	if aq, _, _ := s.ListEpisodeViews(alice, EpisodeFilter{Queued: true}); len(aq) != 1 || aq[0].Episode.ID != ids[3] {
		t.Errorf("alice's queue = %+v", aq)
	}
	if bq, _, _ := s.ListEpisodeViews(bob, EpisodeFilter{Queued: true}); len(bq) != 0 {
		t.Errorf("bob's queue = %+v, want empty", bq)
	}
	// Dequeuing and replacing the queue of one leaves the other alone.
	check(t, s.Enqueue(bob, ids[3], false))
	check(t, s.Dequeue(bob, ids[3]))
	check(t, s.ReplaceQueue(bob, []int64{ids[4]}))
	if aq, _, _ := s.ListEpisodeViews(alice, EpisodeFilter{Queued: true}); len(aq) != 1 {
		t.Errorf("alice's queue after bob's changes = %+v, want it unchanged", aq)
	}
	// Each one only gets their own changes, and the revisions keep growing across users.
	if got, err := s.ListeningSince(alice, 0); err != nil || len(got) != 1 || got[0].Position != 30 {
		t.Errorf("alice's changes = %+v, %v", got, err)
	}
	if got, err := s.ListeningSince(bob, 0); err != nil || len(got) != 1 || got[0].Position != 90 || got[0].Revision != 2 {
		t.Errorf("bob's changes = %+v, %v", got, err)
	}
	stats, err := s.PodcastStats(bob)
	check(t, err)
	statsA, err := s.PodcastStats(alice)
	check(t, err)
	// Episodes 3 and 4 are downloaded: bob played the 4th, alice did not.
	if stats[podcastID].ToHear != 1 || statsA[podcastID].ToHear != 2 {
		t.Errorf("to hear: bob %d, alice %d; want 1 and 2", stats[podcastID].ToHear, statsA[podcastID].ToHear)
	}
}

func TestListeningNeedsToKnowWho(t *testing.T) {
	s, _, ids := library(t)
	if _, err := s.SaveListening(t.Context(), Listening{EpisodeID: ids[4], UpdatedAt: day1}); !errors.Is(err, ErrNoUser) {
		t.Errorf("SaveListening without a user: error = %v, want ErrNoUser", err)
	}
	if err := s.Enqueue(t.Context(), ids[4], false); !errors.Is(err, ErrNoUser) {
		t.Errorf("Enqueue without a user: error = %v, want ErrNoUser", err)
	}
	// Reading episodes does not need one: the state is then that of a listener who heard nothing.
	if v, err := s.EpisodeView(t.Context(), ids[4]); err != nil || v.Position != 0 || v.Queued {
		t.Errorf("EpisodeView without a user = %+v, %v", v, err)
	}
}

func TestSessionsAndTokensBelongToTheirUser(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	bob, _ := newUser(t, s, "bob", false)
	ctx := t.Context()

	check(t, s.SaveSession(ctx, bob.ID, "bob-session", day1, day1.Add(time.Hour)))
	u, expires, err := s.SessionUser(ctx, "bob-session")
	if err != nil || u.ID != bob.ID || !expires.Equal(day1.Add(time.Hour)) {
		t.Errorf("SessionUser = %+v, %v, %v", u, expires, err)
	}
	if _, _, err := s.SessionUser(ctx, "unknown"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown session: error = %v, want ErrUserNotFound", err)
	}

	id, err := s.AddAPIToken(ctx, alice.ID, "Pixel", "alice-token", day1)
	check(t, err)
	_, err = s.AddAPIToken(ctx, bob.ID, "Tablette", "bob-token", day1)
	check(t, err)
	if got, ok, err := s.UseAPIToken(ctx, "bob-token", day2); err != nil || !ok || got.ID != bob.ID {
		t.Errorf("UseAPIToken(bob) = %+v, %v, %v", got, ok, err)
	}
	if tokens, err := s.ListAPITokens(ctx, alice.ID); err != nil || len(tokens) != 1 || tokens[0].Name != "Pixel" {
		t.Errorf("alice's tokens = %+v, %v", tokens, err)
	}
	// Bob cannot revoke alice's token.
	check(t, s.DeleteAPIToken(ctx, bob.ID, id))
	if _, ok, _ := s.UseAPIToken(ctx, "alice-token", day2); !ok {
		t.Error("alice's token was revoked by bob")
	}
	check(t, s.DeleteAPIToken(ctx, alice.ID, id))
	if _, ok, _ := s.UseAPIToken(ctx, "alice-token", day2); ok {
		t.Error("alice's token still works after she revoked it")
	}
}

func TestDisablingAUserEndsTheirAccessButKeepsTheirData(t *testing.T) {
	s, _, ids := library(t)
	ctx := t.Context()
	newUser(t, s, "alice", true)
	bob, bobCtx := newUser(t, s, "bob", false)
	check(t, s.SaveSession(ctx, bob.ID, "bob-session", day1, day1.Add(time.Hour)))
	_, err := s.AddAPIToken(ctx, bob.ID, "Pixel", "bob-token", day1)
	check(t, err)
	_, err = s.SaveListening(bobCtx, Listening{EpisodeID: ids[4], Position: 12, UpdatedAt: day1})
	check(t, err)

	check(t, s.SetUserDisabled(ctx, bob.ID, true))
	if _, _, err := s.SessionUser(ctx, "bob-session"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("session of a disabled user: error = %v, want it refused", err)
	}
	if _, ok, _ := s.UseAPIToken(ctx, "bob-token", day2); ok {
		t.Error("the token of a disabled user works")
	}
	check(t, s.SetUserDisabled(ctx, bob.ID, false))
	if _, ok, _ := s.UseAPIToken(ctx, "bob-token", day2); !ok {
		t.Error("the token does not work again once the user is enabled")
	}
	if v, err := s.EpisodeView(bobCtx, ids[4]); err != nil || v.Position != 12 {
		t.Errorf("bob's position after being disabled and enabled = %+v, %v; want 12", v.Position, err)
	}
}

func TestTheLastActiveAdministratorStays(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	bob, _ := newUser(t, s, "bob", false)
	if err := s.SetUserDisabled(t.Context(), alice.ID, true); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("disabling the only administrator: error = %v, want ErrLastAdmin", err)
	}
	check(t, s.SetUserDisabled(t.Context(), bob.ID, true)) // a member is no problem
	if err := s.SetUserDisabled(t.Context(), 999, true); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown user: error = %v, want ErrUserNotFound", err)
	}
}

func TestSettingAPasswordEndsTheOtherSessionsOfThatUserOnly(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	bob, _ := newUser(t, s, "bob", false)
	ctx := t.Context()
	for hash, id := range map[string]int64{"a1": alice.ID, "a2": alice.ID, "b1": bob.ID} {
		check(t, s.SaveSession(ctx, id, hash, day1, day1.Add(time.Hour)))
	}
	check(t, s.SetUserPassword(ctx, alice.ID, "new-hash", "a1"))
	for hash, want := range map[string]bool{"a1": true, "a2": false, "b1": true} {
		_, _, err := s.SessionUser(ctx, hash)
		if got := err == nil; got != want {
			t.Errorf("session %s alive = %v, want %v", hash, got, want)
		}
	}
	if _, hash, err := s.UserByName(ctx, "alice"); err != nil || hash != "new-hash" {
		t.Errorf("password hash = %q, %v", hash, err)
	}
}

func TestUserLanguageIsAutomaticUntilChosen(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	if alice.Language != "" {
		t.Fatalf("a new account should follow its browser, got %q", alice.Language)
	}
	check(t, s.SetUserLanguage(t.Context(), alice.ID, "en"))
	got, err := s.UserByID(t.Context(), alice.ID)
	check(t, err)
	if got.Language != "en" {
		t.Errorf("language %q, want en", got.Language)
	}
	check(t, s.SetUserLanguage(t.Context(), alice.ID, ""))
	if got, _ = s.UserByID(t.Context(), alice.ID); got.Language != "" {
		t.Errorf("language %q, want automatic", got.Language)
	}
}

// The site offers every language that has a catalog, so an account must be able to choose it.
func TestEveryLanguageOfTheInterfaceCanBeSaved(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	for _, lang := range i18n.Supported {
		if err := s.SetUserLanguage(t.Context(), alice.ID, lang); err != nil {
			t.Errorf("%s: %v\nthe CHECK of users.language (migration 0014) refuses this language: a new migration must lift it", lang, err)
		}
	}
}

func TestUserLanguageRefusesAnUnknownLanguage(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	if err := s.SetUserLanguage(t.Context(), alice.ID, "klingon"); !errors.Is(err, ErrBadLanguage) {
		t.Errorf("got %v, want ErrBadLanguage", err)
	}
	if err := s.SetUserLanguage(t.Context(), 999, "fr"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("got %v, want ErrUserNotFound", err)
	}
}

// The language travels with the user found by a session or a token, because the page needs it at once.
func TestUserLanguageComesWithSessionsAndTokens(t *testing.T) {
	s := openTemp(t)
	alice, _ := newUser(t, s, "alice", true)
	check(t, s.SetUserLanguage(t.Context(), alice.ID, "fr"))
	check(t, s.SaveSession(t.Context(), alice.ID, "session-hash", day1, day1.Add(time.Hour)))
	u, _, err := s.SessionUser(t.Context(), "session-hash")
	check(t, err)
	if u.Language != "fr" {
		t.Errorf("session: language %q", u.Language)
	}
	if _, err := s.AddAPIToken(t.Context(), alice.ID, "Pixel", "token-hash", day1); err != nil {
		t.Fatal(err)
	}
	u, ok, err := s.UseAPIToken(t.Context(), "token-hash", day1)
	check(t, err)
	if !ok || u.Language != "fr" {
		t.Errorf("token: ok=%v language %q", ok, u.Language)
	}
}
