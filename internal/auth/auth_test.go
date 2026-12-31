package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

const password = "un mot de passe long"

func newService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	iterations = 10 // the real number would make the tests slow
	t.Cleanup(func() { iterations = defaultIterations })
	s := New(db).WithTrustedProxies([]netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")})
	clock := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	return s, &clock
}

func setUp(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	s, clock := newService(t)
	if err := s.CreateAccount(t.Context(), "alice", password); err != nil {
		t.Fatal(err)
	}
	return s, clock
}

// addMember creates a member named name, with the usual password.
func (s *Service) addMember(t *testing.T, name string) store.User {
	t.Helper()
	u, err := s.CreateUser(t.Context(), name, password, false)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// who returns the user a request is authenticated as, and whether it is.
func (s *Service) who(t *testing.T, edit func(*http.Request)) (store.User, bool) {
	t.Helper()
	r := httptest.NewRequest("GET", "/", nil)
	edit(r)
	u, ok, err := s.Authenticate(httptest.NewRecorder(), r)
	if err != nil {
		t.Fatal(err)
	}
	return u, ok
}

func (s *Service) mustLogin(t *testing.T) *http.Cookie { return s.mustLoginAs(t, "alice") }

func (s *Service) mustLoginAs(t *testing.T, name string) *http.Cookie {
	t.Helper()
	cookie, err := s.login(name, password, "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	return cookie
}

// login logs in through a proxy that handles HTTPS.
func (s *Service) login(name, password, client string) (*http.Cookie, error) {
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "172.18.0.2:1"
	r.Header.Set("X-Forwarded-For", client)
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	if err := s.Login(w, r, name, password); err != nil {
		return nil, err
	}
	return w.Result().Cookies()[0], nil
}

func (s *Service) allows(t *testing.T, edit func(*http.Request)) bool {
	t.Helper()
	_, ok := s.who(t, edit)
	return ok
}

func withCookie(c *http.Cookie) func(*http.Request) { return func(r *http.Request) { r.AddCookie(c) } }
func withBearer(tok string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

func TestAccountIsCreatedOnce(t *testing.T) {
	s, _ := newService(t)
	if ready, err := s.HasAccount(t.Context()); err != nil || ready {
		t.Errorf("HasAccount() = %v, %v, want false", ready, err)
	}
	for _, bad := range [][2]string{{"", password}, {" ", password}, {"alice", "court"}} {
		if err := s.CreateAccount(t.Context(), bad[0], bad[1]); err == nil {
			t.Errorf("CreateAccount(%q) error = nil, want an error", bad)
		}
	}
	if err := s.CreateAccount(t.Context(), "alice", password); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAccount(t.Context(), "intrus", password); !errors.Is(err, store.ErrAccountExists) {
		t.Errorf("second account: error = %v, want ErrAccountExists", err)
	}
	if ready, _ := s.HasAccount(t.Context()); !ready {
		t.Error("HasAccount() = false, want true")
	}
}

func TestSessionLifecycle(t *testing.T) {
	s, clock := setUp(t)
	cookie := s.mustLogin(t)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie = %+v, want it protected", cookie)
	}
	if !s.allows(t, withCookie(cookie)) {
		t.Fatal("the session is refused")
	}
	if s.allows(t, func(*http.Request) {}) || s.allows(t, withCookie(&http.Cookie{Name: cookie.Name, Value: "x"})) || s.allows(t, withBearer(cookie.Value)) {
		t.Error("a request without a valid session is allowed")
	}

	*clock = clock.Add(20 * 24 * time.Hour) // used meanwhile: prolonged
	if !s.allows(t, withCookie(cookie)) {
		t.Fatal("refused after 20 days")
	}
	*clock = clock.Add(20 * 24 * time.Hour)
	if !s.allows(t, withCookie(cookie)) {
		t.Error("refused 20 days after the last use")
	}
	*clock = clock.Add(31 * 24 * time.Hour)
	if s.allows(t, withCookie(cookie)) {
		t.Error("allowed 31 days after the last use")
	}

	cookie = s.mustLogin(t)
	r := httptest.NewRequest("POST", "/", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	if err := s.Logout(w, r); err != nil {
		t.Fatal(err)
	}
	if s.allows(t, withCookie(cookie)) || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Error("the session survives the logout")
	}
}

func TestLoginIsSlowedDownAfterFailures(t *testing.T) {
	s, clock := setUp(t)
	for range maxFailures {
		if _, err := s.login("alice", "faux", "1.2.3.4"); !errors.Is(err, ErrBadCredentials) {
			t.Fatalf("error = %v, want ErrBadCredentials", err)
		}
	}
	if _, err := s.login("alice", password, "1.2.3.4"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("error = %v, want ErrTooManyAttempts", err)
	}
	if _, err := s.login("alice", password, "5.6.7.8"); err != nil {
		t.Errorf("another client: error = %v, want none", err)
	}
	*clock = clock.Add(failureWindow)
	if _, err := s.login("alice", password, "1.2.3.4"); err != nil {
		t.Errorf("later: error = %v, want none", err)
	}
	if _, err := s.login("quelqu'un", password, "9.9.9.9"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("wrong name: error = %v, want ErrBadCredentials", err)
	}
}

func TestChangePassword(t *testing.T) {
	s, _ := setUp(t)
	here, elsewhere := s.mustLogin(t), s.mustLogin(t)
	r := httptest.NewRequest("POST", "/", nil)
	r.AddCookie(here)
	user, _ := s.who(t, withCookie(here))
	phone, err := s.CreateAPIToken(t.Context(), user.ID, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	r = r.WithContext(store.WithUser(r.Context(), user.ID))
	if err := s.ChangePassword(r, "faux", "un autre mot de passe"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("wrong current password: error = %v, want ErrBadCredentials", err)
	}
	if err := s.ChangePassword(r, password, "un autre mot de passe"); err != nil {
		t.Fatal(err)
	}
	if !s.allows(t, withCookie(here)) || s.allows(t, withCookie(elsewhere)) {
		t.Error("want this session kept and the others ended")
	}
	if s.allows(t, withBearer(phone)) {
		t.Error("the token of a phone survives, although the page says that the other devices must sign in again")
	}

	fresh, err := s.ResetPassword(t.Context(), user.ID)
	if err != nil || len(fresh) < 16 {
		t.Fatalf("ResetPassword() = %q, %v", fresh, err)
	}
	if s.allows(t, withCookie(here)) {
		t.Error("a session survives the reset")
	}
	if _, err := s.login("alice", fresh, "1.2.3.4"); err != nil {
		t.Errorf("login with the new password: %v", err)
	}
}

func TestAPITokens(t *testing.T) {
	s, _ := setUp(t)
	alice, _ := s.who(t, withCookie(s.mustLogin(t)))
	token, err := s.CreateAPIToken(t.Context(), alice.ID, "Pixel")
	if err != nil || !strings.HasPrefix(token, "noz_") {
		t.Fatalf("CreateAPIToken() = %q, %v", token, err)
	}
	if !s.allows(t, withBearer(token)) || s.allows(t, withBearer("noz_x")) || s.allows(t, withBearer("")) {
		t.Error("want only the right token allowed")
	}
	tokens, err := s.db.ListAPITokens(t.Context(), alice.ID)
	if err != nil || len(tokens) != 1 || tokens[0].Name != "Pixel" || tokens[0].LastUsedAt.IsZero() {
		t.Errorf("tokens = %+v, %v", tokens, err)
	}
	if err := s.db.DeleteAPIToken(t.Context(), alice.ID, tokens[0].ID); err != nil || s.allows(t, withBearer(token)) {
		t.Errorf("revoked token: %v, still allowed", err)
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16"), netip.MustParsePrefix("10.0.0.0/8")}
	for _, tt := range []struct {
		remote, forwarded string
		trusted           []netip.Prefix
		want              string
	}{
		{"203.0.113.9:1", "", nil, "203.0.113.9"},
		{"192.168.1.20:1", "6.6.6.6", nil, "192.168.1.20"}, // LAN client cannot spoof XFF without trusted proxies
		{"172.18.0.2:1", "6.6.6.6, 203.0.113.9", trusted, "203.0.113.9"},
		{"172.18.0.2:1", "6.6.6.6, 203.0.113.9, 10.0.0.5", trusted, "203.0.113.9"}, // multi-proxy skips trusted hops
		{"203.0.113.9:1", "6.6.6.6", trusted, "203.0.113.9"},                       // not from a trusted proxy
		{"192.168.1.20:1", "", trusted, "192.168.1.20"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tt.remote
		if tt.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tt.forwarded)
		}
		if got := ClientIPFrom(r, tt.trusted); got != tt.want {
			t.Errorf("ClientIPFrom(%s, %q) = %q, want %q", tt.remote, tt.forwarded, got, tt.want)
		}
	}
	if !IsPrivate("::ffff:127.0.0.1") || !IsPrivate("::ffff:192.168.1.1") {
		t.Error("IPv4-mapped IPv6 loopback/private must be detected as private")
	}
}

func TestAuthenticateSessionRejectsBearerToken(t *testing.T) {
	s, _ := setUp(t)
	alice, _ := s.who(t, withCookie(s.mustLogin(t)))
	token, err := s.CreateAPIToken(t.Context(), alice.ID, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	if _, ok, err := s.AuthenticateSession(httptest.NewRecorder(), r); err != nil || ok {
		t.Errorf("AuthenticateSession(Bearer) = %v, %v, want false", ok, err)
	}
}

func TestPasswordHash(t *testing.T) {
	iterations = 10
	defer func() { iterations = defaultIterations }()
	a, b := hashPassword(password), hashPassword(password)
	if a == b || strings.Contains(a, password) || !checkPassword(a, password) || checkPassword(a, "faux") || checkPassword("", "") || checkPassword("x$y$z$t", "") {
		t.Errorf("hashes %q and %q do not behave", a, b)
	}
}

func TestTheFirstAccountIsAnAdministratorAndTheNextOnesAreMembers(t *testing.T) {
	s, _ := setUp(t)
	bob := s.addMember(t, "bob")
	if bob.Admin {
		t.Error("a user created by CreateUser is an administrator")
	}
	alice, ok := s.who(t, withCookie(s.mustLogin(t)))
	if !ok || !alice.Admin || alice.Name != "alice" {
		t.Errorf("alice = %+v, %v, want the administrator", alice, ok)
	}
	got, ok := s.who(t, withCookie(s.mustLoginAs(t, "BOB")))
	if !ok || got.ID != bob.ID || got.Admin {
		t.Errorf("bob = %+v, %v: any spelling of the name must log in, as a member", got, ok)
	}
}

func TestCreateUserRefusesWeakPasswordsAndNamesInUse(t *testing.T) {
	s, _ := setUp(t)
	if _, err := s.CreateUser(t.Context(), "bob", "court", false); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("weak password: error = %v, want ErrWeakPassword", err)
	}
	if _, err := s.CreateUser(t.Context(), " ", password, false); !errors.Is(err, ErrNoName) {
		t.Errorf("no name: error = %v, want ErrNoName", err)
	}
	if _, err := s.CreateUser(t.Context(), "ALICE", password, false); !errors.Is(err, ErrNameTaken) {
		t.Errorf("name in use: error = %v, want ErrNameTaken", err)
	}
}

func TestEachUserHasTheirOwnSessionsAndTokens(t *testing.T) {
	s, _ := setUp(t)
	bob := s.addMember(t, "bob")
	token, err := s.CreateAPIToken(t.Context(), bob.ID, "Tablette")
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s.who(t, withBearer(token))
	if !ok || got.ID != bob.ID || got.Admin {
		t.Errorf("the token of bob gives %+v, %v", got, ok)
	}
}

func TestADisabledUserCannotLogInAndTheirSessionsEnd(t *testing.T) {
	s, _ := setUp(t)
	bob := s.addMember(t, "bob")
	cookie := s.mustLoginAs(t, "bob")
	token, _ := s.CreateAPIToken(t.Context(), bob.ID, "Tablette")

	if err := s.SetDisabled(t.Context(), bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if s.allows(t, withCookie(cookie)) || s.allows(t, withBearer(token)) {
		t.Error("a disabled user is still allowed")
	}
	if _, err := s.login("bob", password, "1.2.3.4"); !errors.Is(err, ErrDisabled) {
		t.Errorf("login of a disabled user: error = %v, want ErrDisabled", err)
	}
	if _, err := s.login("bob", "faux", "1.2.3.4"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("wrong password on a disabled account: error = %v, want ErrBadCredentials: do not tell it exists", err)
	}
	if err := s.SetDisabled(t.Context(), bob.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.login("bob", password, "1.2.3.4"); err != nil {
		t.Errorf("login once enabled again: %v", err)
	}
	alice, _ := s.who(t, withCookie(s.mustLogin(t)))
	if err := s.SetDisabled(t.Context(), alice.ID, true); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("disabling the last administrator: error = %v, want ErrLastAdmin", err)
	}
}

func TestResettingAPasswordOnlyEndsThatUsersSessions(t *testing.T) {
	s, _ := setUp(t)
	bob := s.addMember(t, "bob")
	alice, bobs := s.mustLogin(t), s.mustLoginAs(t, "bob")
	aliceUser, _ := s.who(t, withCookie(alice))
	aliceTok, err := s.CreateAPIToken(t.Context(), aliceUser.ID, "Alice phone")
	if err != nil {
		t.Fatal(err)
	}
	bobTok, err := s.CreateAPIToken(t.Context(), bob.ID, "Bob phone")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := s.ResetPassword(t.Context(), bob.ID)
	if err != nil || len(fresh) < 16 {
		t.Fatalf("ResetPassword() = %q, %v", fresh, err)
	}
	if s.allows(t, withCookie(bobs)) || s.allows(t, withBearer(bobTok)) {
		t.Error("want bob's sessions and API tokens ended")
	}
	if !s.allows(t, withCookie(alice)) || !s.allows(t, withBearer(aliceTok)) {
		t.Error("want alice's sessions and API tokens kept")
	}
	if _, err := s.login("bob", fresh, "1.2.3.4"); err != nil {
		t.Errorf("login with the new password: %v", err)
	}
}

// The wrong passwords sent together count as much as those sent one after the other.
func TestABurstOfLoginsIsSlowedDownToo(t *testing.T) {
	s, _ := setUp(t)
	iterations = 60_000 // slow enough for the requests to overlap
	s.dummyHash()
	var checked atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 60 {
		wg.Go(func() {
			<-start
			if _, err := s.login("nobody", "a wrong password", "9.9.9.9"); !errors.Is(err, ErrTooManyAttempts) {
				checked.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	if n := checked.Load(); n != maxFailures {
		t.Errorf("%d passwords checked, want %d", n, maxFailures)
	}
}

func TestALoginThatIsNotCheckedDoesNotCount(t *testing.T) {
	s, _ := setUp(t)
	for range maxConcurrentKDF {
		s.kdfSlots <- struct{}{} // the server is busy
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range maxFailures {
		r := httptest.NewRequestWithContext(ctx, "POST", "/", nil)
		r.RemoteAddr = "1.2.3.4:1"
		if err := s.Login(httptest.NewRecorder(), r, "alice", password); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	}
	for range maxConcurrentKDF {
		<-s.kdfSlots
	}
	s.mustLogin(t)
}

// Anyone can fail on purpose with the name of somebody else: it must not lock them out of their own home.
func TestAStrangerCannotLockSomeoneOutOfTheirHome(t *testing.T) {
	s, _ := setUp(t)
	for i := range maxAccountFailures {
		if _, err := s.login("alice", "a wrong password", fmt.Sprintf("203.0.113.%d", i)); !errors.Is(err, ErrBadCredentials) {
			t.Fatalf("error = %v, want ErrBadCredentials", err)
		}
	}
	if _, err := s.login("alice", password, "198.51.100.7"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("from the internet: error = %v, want ErrTooManyAttempts", err)
	}
	if _, err := s.login("alice", password, "192.168.1.20"); err != nil {
		t.Errorf("from the local network: error = %v, want none", err)
	}
}

// An account is found whatever the accents and the spaces of its name, so its limit must not depend on them either.
func TestTheLimitOfAnAccountCountsEverySpellingOfItsName(t *testing.T) {
	s, _ := setUp(t)
	s.addMember(t, "zoé")
	spellings := []string{"zoé", "zoe", "ZOÈ", " zoê "}
	for i := range maxAccountFailures {
		if _, err := s.login(spellings[i%len(spellings)], "a wrong password", fmt.Sprintf("203.0.113.%d", i)); !errors.Is(err, ErrBadCredentials) {
			t.Fatalf("error = %v, want ErrBadCredentials", err)
		}
	}
	if _, err := s.login("zoë", "a wrong password", "198.51.100.7"); !errors.Is(err, ErrTooManyAttempts) {
		t.Errorf("error = %v, want ErrTooManyAttempts", err)
	}
}
