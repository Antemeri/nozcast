// Package auth protects the server: the accounts of a household, sessions for
// the web interface and tokens for the apps.
package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/store"
)

const (
	cookieName        = "nozcast_session"
	sessionLength     = 30 * 24 * time.Hour // since the last use
	sessionRenewal    = 24 * time.Hour      // how often a use is written down
	MinPasswordLength = 10
	maxPasswordLength = 1000

	maxFailures        = 8  // failed logins of a client IP within failureWindow
	maxAccountFailures = 20 // failed logins of an account across all IPs within failureWindow
	failureWindow      = 15 * time.Minute
	maxConcurrentKDF   = 4 // concurrent PBKDF2 checks allowed at once
)

// The errors of this package are shown to the user by the web interface, which
// writes them in the language of the page: their text is for the logs.
var (
	ErrBadCredentials  = errors.New("wrong name or password")
	ErrTooManyAttempts = errors.New("too many attempts, try again in a few minutes")
	ErrWeakPassword    = fmt.Errorf("the password must have at least %d characters", MinPasswordLength)
	ErrPasswordTooLong = errors.New("the password is too long")
	ErrNoName          = errors.New("a name is needed")
	ErrNameTaken       = errors.New("this name is already taken")
	ErrDisabled        = errors.New("this account is disabled")
	ErrLastAdmin       = errors.New("at least one active administrator must be kept")
)

// Service checks who makes a request.
type Service struct {
	db             *store.Store
	now            func() time.Time // replaced by the tests
	trustedProxies []netip.Prefix   // reverse proxies trusted to provide X-Forwarded-For

	mu              sync.Mutex // protects failures and accountFailures only (never held during PBKDF2)
	failures        map[string][]time.Time
	accountFailures map[string][]time.Time
	kdfSlots        chan struct{} // bounds concurrent PBKDF2 work

	dummyOnce sync.Once
	dummy     string // a hash to check when the name is unknown, so that the time taken is the same
}

// New returns a Service.
func New(db *store.Store) *Service {
	return &Service{
		db: db, now: time.Now,
		failures:        map[string][]time.Time{},
		accountFailures: map[string][]time.Time{},
		kdfSlots:        make(chan struct{}, maxConcurrentKDF),
	}
}

// WithTrustedProxies configures the reverse-proxy IP ranges whose X-Forwarded-For
// headers are trusted when determining the client IP.
func (s *Service) WithTrustedProxies(prefixes []netip.Prefix) *Service {
	s.trustedProxies = prefixes
	return s
}

// ClientIP returns the address of the client according to the trusted proxies configured on s.
func (s *Service) ClientIP(r *http.Request) string {
	return ClientIPFrom(r, s.trustedProxies)
}

// HasAccount tells whether there is an account: before the first one, the
// server shows its welcome page.
func (s *Service) HasAccount(ctx context.Context) (bool, error) {
	n, err := s.db.CountUsers(ctx)
	return n > 0, err
}

// CreateAccount creates the first account, an administrator. It works only once.
func (s *Service) CreateAccount(ctx context.Context, name, password string) error {
	if name = strings.TrimSpace(name); name == "" {
		return ErrNoName
	}
	if err := checkStrength(password); err != nil {
		return err
	}
	_, err := s.db.CreateFirstAdmin(ctx, name, hashPassword(password), s.now())
	return err
}

// CreateUser creates the account of a member of the household, or of another administrator.
func (s *Service) CreateUser(ctx context.Context, name, password string, admin bool) (store.User, error) {
	if name = strings.TrimSpace(name); name == "" {
		return store.User{}, ErrNoName
	}
	if err := checkStrength(password); err != nil {
		return store.User{}, err
	}
	u, err := s.db.CreateUser(ctx, name, hashPassword(password), admin, s.now())
	if errors.Is(err, store.ErrUserExists) {
		err = ErrNameTaken
	}
	return u, err
}

// Users lists the accounts.
func (s *Service) Users(ctx context.Context) ([]store.User, error) { return s.db.ListUsers(ctx) }

// UserByName finds an account by its name.
func (s *Service) UserByName(ctx context.Context, name string) (store.User, error) {
	u, _, err := s.db.UserByName(ctx, name)
	return u, err
}

// SetDisabled stops or restores the access of an account, which keeps all its data.
func (s *Service) SetDisabled(ctx context.Context, id int64, disabled bool) error {
	err := s.db.SetUserDisabled(ctx, id, disabled)
	if errors.Is(err, store.ErrLastAdmin) {
		err = ErrLastAdmin
	}
	return err
}

// Login opens a session through w when the name and the password are right.
func (s *Service) Login(w http.ResponseWriter, r *http.Request, name, password string) error {
	ctx := r.Context()
	try, err := s.startAttempt(s.ClientIP(r), strings.ToLower(strings.TrimSpace(name)))
	if err != nil {
		return err
	}

	user, hash, err := s.db.UserByName(ctx, name)
	if errors.Is(err, store.ErrUserNotFound) {
		hash = s.dummyHash() // checked all the same: the time taken does not tell whether the name exists
	} else if err != nil {
		s.forget(try)
		return err
	}

	select {
	case s.kdfSlots <- struct{}{}:
		defer func() { <-s.kdfSlots }()
	case <-ctx.Done():
		s.forget(try)
		return ctx.Err()
	}

	if !checkPassword(hash, password) || user.ID == 0 {
		return ErrBadCredentials
	}
	s.mu.Lock()
	delete(s.failures, try.client)
	delete(s.accountFailures, try.account)
	s.mu.Unlock()
	if user.Disabled {
		return ErrDisabled // only said to someone who knows the password
	}

	token := rand.Text()
	if err := s.db.SaveSession(ctx, user.ID, hashToken(token), s.now(), s.now().Add(sessionLength)); err != nil {
		return err
	}
	http.SetCookie(w, newCookie(r, token, int(sessionLength.Seconds())))
	return nil
}

// attempt is a password about to be checked.
type attempt struct {
	client, account string // account is empty when only the client is limited
	at              time.Time
}

// startAttempt refuses an attempt after too many failures. It counts the attempt as a failure
// before the password is checked: requests sent together would otherwise all pass before the first
// of them fails. See forget for an attempt that did not end with an answer.
//
// The limit of an account does not apply to the local network: with it alone, a stranger who fails on purpose
// would lock its owner out of their own home. The limit of each address does.
func (s *Service) startAttempt(client, account string) (attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.mayTryLocked(s.failures, client, maxFailures) {
		return attempt{}, ErrTooManyAttempts
	}
	if account != "" && !s.mayTryLocked(s.accountFailures, account, maxAccountFailures) && !IsPrivate(client) {
		return attempt{}, ErrTooManyAttempts
	}
	try := attempt{client, account, s.now()}
	s.failures[client] = append(s.failures[client], try.at)
	if account != "" {
		s.accountFailures[account] = append(s.accountFailures[account], try.at)
	}
	return try, nil
}

// forget takes back an attempt whose password was not checked.
func (s *Service) forget(try attempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	remove := func(table map[string][]time.Time, key string) {
		if i := slices.Index(table[key], try.at); i >= 0 {
			table[key] = slices.Delete(table[key], i, i+1)
		}
	}
	remove(s.failures, try.client)
	remove(s.accountFailures, try.account)
}

func (s *Service) dummyHash() string {
	s.dummyOnce.Do(func() { s.dummy = hashPassword(rand.Text()) })
	return s.dummy
}

// mayTryLocked forgets old failures and tells whether key has not failed too often.
// Caller must hold s.mu.
func (s *Service) mayTryLocked(table map[string][]time.Time, key string, limit int) bool {
	now := s.now()
	for k, times := range table {
		for len(times) > 0 && now.Sub(times[0]) >= failureWindow {
			times = times[1:]
		}
		if table[k] = times; len(times) == 0 {
			delete(table, k)
		}
	}
	return len(table[key]) < limit
}

// newCookie returns a cookie kept to HTTPS if r came that way: the server is
// also used without it, from the local network.
func newCookie(r *http.Request, token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode,
	}
}

// Authenticate tells who makes an API request: the user of its API token or of
// its session, and false when there is none. It prolongs a session through w.
func (s *Service) Authenticate(w http.ResponseWriter, r *http.Request) (store.User, bool, error) {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return s.db.UseAPIToken(r.Context(), hashToken(token), s.now())
	}
	return s.AuthenticateSession(w, r)
}

// AuthenticateSession tells who makes a web request using only the session cookie
// (never an API Bearer token). It prolongs the session through w.
func (s *Service) AuthenticateSession(w http.ResponseWriter, r *http.Request) (store.User, bool, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return store.User{}, false, nil // no cookie
	}
	hash := hashToken(cookie.Value)
	user, expires, err := s.db.SessionUser(r.Context(), hash)
	if errors.Is(err, store.ErrUserNotFound) {
		return store.User{}, false, nil
	}
	if err != nil || !expires.After(s.now()) {
		return store.User{}, false, err
	}
	if renewed := s.now().Add(sessionLength); renewed.Sub(expires) >= sessionRenewal {
		if err := s.db.SaveSession(r.Context(), user.ID, hash, s.now(), renewed); err != nil {
			return store.User{}, false, err
		}
		http.SetCookie(w, newCookie(r, cookie.Value, int(sessionLength.Seconds())))
	}
	return user, true, nil
}

// Logout ends the session of a request.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) error {
	http.SetCookie(w, newCookie(r, "", -1))
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return nil // there was none
	}
	return s.db.DeleteSession(r.Context(), hashToken(cookie.Value))
}

// ChangePassword replaces the password of the user the request acts for (see
// store.WithUser) and ends their other sessions and their API tokens: the other devices sign in again.
func (s *Service) ChangePassword(r *http.Request, current, next string) error {
	id := store.UserID(r.Context())
	if id == 0 {
		return store.ErrNoUser
	}
	try, err := s.startAttempt(s.ClientIP(r), "")
	if err != nil {
		return err
	}
	hash, err := s.db.PasswordHash(r.Context(), id)
	if err != nil {
		s.forget(try)
		return err
	}
	select {
	case s.kdfSlots <- struct{}{}:
		defer func() { <-s.kdfSlots }()
	case <-r.Context().Done():
		s.forget(try)
		return r.Context().Err()
	}
	if !checkPassword(hash, current) {
		return ErrBadCredentials
	}
	s.forget(try)
	if err := checkStrength(next); err != nil {
		return err
	}
	keep := ""
	if cookie, err := r.Cookie(cookieName); err == nil {
		keep = hashToken(cookie.Value)
	}
	return s.db.SetUserPassword(r.Context(), id, hashPassword(next), keep)
}

// ResetPassword gives an account a random password and ends all its sessions.
func (s *Service) ResetPassword(ctx context.Context, userID int64) (string, error) {
	password := strings.ToLower(rand.Text())
	return password, s.db.SetUserPassword(ctx, userID, hashPassword(password), "")
}

// CreateAPIToken returns a new token of a user for an app. It cannot be shown again later.
func (s *Service) CreateAPIToken(ctx context.Context, userID int64, name string) (string, error) {
	if name = strings.TrimSpace(name); name == "" {
		return "", ErrNoName
	}
	token := "noz_" + rand.Text()
	_, err := s.db.AddAPIToken(ctx, userID, name, hashToken(token), s.now())
	return token, err
}

// ClientIP returns the peer address of r without trusting X-Forwarded-For.
// Use Service.ClientIP or ClientIPFrom when reverse proxies are explicitly trusted.
func ClientIP(r *http.Request) string {
	return ClientIPFrom(r, nil)
}

// ClientIPFrom returns the client IP of r. X-Forwarded-For is only consulted when
// r.RemoteAddr belongs to trusted; hops are walked right-to-left skipping trusted
// proxies so multi-proxy chains cannot be spoofed by clients.
func ClientIPFrom(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if len(trusted) == 0 || !matchesAny(host, trusted) {
		return host
	}
	forwarded := r.Header.Values("X-Forwarded-For")
	if len(forwarded) == 0 {
		return host
	}
	var hops []string
	for _, h := range forwarded {
		for _, part := range strings.Split(h, ",") {
			if p := strings.TrimSpace(part); p != "" {
				hops = append(hops, p)
			}
		}
	}
	for i := len(hops) - 1; i >= 0; i-- {
		if !matchesAny(hops[i], trusted) {
			return hops[i]
		}
	}
	if len(hops) > 0 {
		return hops[0]
	}
	return host
}

func matchesAny(ip string, prefixes []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// IsPrivate tells whether an IP address belongs to this machine or to a local network.
func IsPrivate(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	return addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast()
}

// hashToken hides a random token. A plain hash is enough: there is nothing to guess.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func checkStrength(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ErrWeakPassword
	}
	if len(password) > maxPasswordLength {
		return ErrPasswordTooLong
	}
	return nil
}

const defaultIterations = 600_000 // OWASP's advice for PBKDF2 with SHA-256

var iterations = defaultIterations // reduced by the tests

// hashPassword returns "pbkdf2-sha256$<iterations>$<salt>$<key>".
func hashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt) // never fails
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterations,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(deriveKey(password, salt, iterations)))
}

func checkPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" || len(password) > maxPasswordLength {
		return false
	}
	n, err1 := strconv.Atoi(parts[1])
	salt, err2 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err3 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || n < 1 {
		return false
	}
	return subtle.ConstantTimeCompare(deriveKey(password, salt, n), want) == 1
}

func deriveKey(password string, salt []byte, n int) []byte {
	key, err := pbkdf2.Key(sha256.New, password, salt, n, 32)
	if err != nil {
		panic(err) // only for lengths refused in FIPS mode
	}
	return key
}

type userKey struct{}

// WithUser returns a context for a request made by a user: it carries who they are
// for UserFrom, and their positions and play queue for the store.
func WithUser(ctx context.Context, u store.User) context.Context {
	return context.WithValue(store.WithUser(ctx, u.ID), userKey{}, u)
}

// UserFrom returns the user a request was authenticated as, see WithUser.
func UserFrom(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(userKey{}).(store.User)
	return u, ok
}
