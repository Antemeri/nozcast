// Package updates says one short message a day to the service of Nozcast, which answers with the
// latest version of the server and counts the servers without knowing any of them.
//
// The message holds no number or name that stands for this server. What it takes to count each
// server once, such as the day of the last message, stays here: the message only says "the first of
// this week". The whole of it is in the type message, and the Settings show it. The code of the
// service is in collector/.
//
// One switch turns everything off, and then nothing is sent to anybody. Nothing is ever installed
// from here.
package updates

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// TODO before the release: the address of the service. Until then only GitHub answers.
	service  = "https://nozcast.invalid"
	releases = "https://github.com/Antemeri/nozcast/releases" // asked when the service does not answer

	lookAt   = time.Hour               // between two looks at whether the day has changed
	followed = 12 * 7 * 24 * time.Hour // a server says the week of its installation for this long: few share it
)

// What the server is used with.
const (
	Web     = "web"     // a browser
	PWA     = "pwa"     // the web interface installed as an app
	Android = "android" // the Android app
)

var kinds = []string{Web, PWA, Android}

var number = regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,3}$`)

// Published tells whether version is one that was released, unlike "dev". The others
// have nothing to compare and nothing to count.
func Published(version string) bool { return number.MatchString(version) }

// Release is a version of the server and the page that tells what it brings.
type Release struct{ Version, URL string }

// message is all that the service gets.
type message struct {
	Version      string   `json:"version"`
	Used         []string `json:"used"` // what the server was used with since the last message
	FirstEver    bool     `json:"first_ever"`
	FirstOfWeek  bool     `json:"first_of_week"`
	FirstOfMonth bool     `json:"first_of_month"`
	InstallWeek  string   `json:"install_week,omitempty"` // in the first message of a week, while the server is young
}

// state is kept on the disk, so that a restart does not ask or count again.
type state struct {
	LookedAt    time.Time `json:"looked_at,omitzero"` // the day of the last try, good or not
	Latest      string    `json:"latest,omitempty"`
	Hidden      string    `json:"hidden,omitempty"`    // the version whose notice was closed
	Off         bool      `json:"stats_off,omitempty"` // the name dates from when it only turned the statistics off
	Used        []string  `json:"used,omitempty"`      // what the next message says
	InstalledAt time.Time `json:"installed_at,omitzero"`
	SaidAt      time.Time `json:"said_at,omitzero"` // the last message that arrived
}

// next returns the message of now.
func (s state) next(version string, now time.Time) message {
	m := message{Version: version, Used: append([]string{}, s.Used...), FirstEver: s.SaidAt.IsZero() && !s.InstalledAt.IsZero()}
	m.FirstOfWeek = s.SaidAt.IsZero() || week(s.SaidAt) != week(now)
	m.FirstOfMonth = s.SaidAt.IsZero() || s.SaidAt.UTC().Format("2006-01") != now.UTC().Format("2006-01")
	if m.FirstOfWeek && !s.InstalledAt.IsZero() && now.Sub(s.InstalledAt) <= followed {
		m.InstallWeek = week(s.InstalledAt)
	}
	return m
}

// week returns the week of t, such as 2027-W01.
func week(t time.Time) string {
	year, n := t.UTC().ISOWeek()
	return fmt.Sprintf("%d-W%02d", year, n)
}

func sameDay(a, b time.Time) bool {
	return a.UTC().Format(time.DateOnly) == b.UTC().Format(time.DateOnly)
}

// Checker remembers the latest version and what the next message says. A nil Checker does
// nothing: NOZCAST_UPDATE_CHECK is false.
type Checker struct {
	current, userAgent, file, service, releases string
	client                                      *http.Client
	log                                         *slog.Logger
	now                                         func() time.Time // replaced by the tests
	wake                                        chan struct{}    // to look without waiting for the hour

	mu    sync.Mutex
	state state
}

// New returns a Checker for the running version, which keeps what it knows in dataDir.
func New(current, userAgent, dataDir string, log *slog.Logger) *Checker {
	c := &Checker{
		current: current, userAgent: userAgent, file: filepath.Join(dataDir, "update-check.json"), service: service, releases: releases,
		client: &http.Client{Timeout: 15 * time.Second}, log: log, now: time.Now, wake: make(chan struct{}, 1),
	}
	raw, err := os.ReadFile(c.file)
	if err == nil {
		err = json.Unmarshal(raw, &c.state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// The file may have said that it is off: it stays off until someone says otherwise.
		log.Warn("the file of the version check is unreadable: the version check and the anonymous statistics are off", "error", err)
		c.state = state{Off: true}
	}
	return c
}

// Run says the message of each day until ctx is cancelled, once the server has an account.
func (c *Checker) Run(ctx context.Context, hasAccount func(context.Context) (bool, error)) {
	ticker := time.NewTicker(lookAt)
	defer ticker.Stop()
	for {
		ready, err := hasAccount(ctx)
		if err == nil && ready {
			err = c.look(ctx)
		}
		if err != nil && ctx.Err() == nil {
			c.log.Info("could not check for a new version", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-c.wake:
		}
	}
}

// Welcome is for the first account of a new server, whose owner chose whether this is on.
func (c *Checker) Welcome(on bool) error {
	if c == nil {
		return nil
	}
	if !on {
		return c.SetOn(false)
	}
	now := c.now()
	err := c.change(func(s *state) { *s = state{InstalledAt: now, LookedAt: now.AddDate(0, 0, -1)} }) // the message of today is due
	select {
	case c.wake <- struct{}{}:
	default: // about to look
	}
	return err
}

// Newer returns the latest version if it is newer than the running one, or nil.
func (c *Checker) Newer() *Release {
	release, _ := c.latest()
	return release
}

// Notice returns what Newer does, until Hide is called for this version.
func (c *Checker) Notice() *Release {
	release, hidden := c.latest()
	if hidden {
		return nil
	}
	return release
}

func (c *Checker) latest() (release *Release, hidden bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state.Off || !newer(c.state.Latest, c.current) {
		return nil, false
	}
	return &Release{c.state.Latest, releases + "/tag/server-v" + c.state.Latest}, c.state.Hidden == c.state.Latest
}

// Hide closes the notice until the next version.
func (c *Checker) Hide() error {
	if c == nil {
		return nil
	}
	return c.change(func(s *state) { s.Hidden = s.Latest })
}

// On tells whether the version check and the anonymous statistics are on.
func (c *Checker) On() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.state.Off
}

// SetOn turns both on or off. Off forgets what the next message would have said.
func (c *Checker) SetOn(on bool) error {
	if c == nil || on == c.On() {
		return nil
	}
	return c.change(func(s *state) { s.Off, s.Used, s.Latest = !on, nil, "" })
}

// Message returns the message that would be sent now, to show it. installing is for a server that has no account yet.
func (c *Checker) Message(installing bool) string {
	if c == nil {
		return ""
	}
	now := c.now()
	c.mu.Lock()
	s := c.state
	if installing {
		s = state{InstalledAt: now}
	}
	m := s.next(c.current, now)
	c.mu.Unlock()
	raw, _ := json.MarshalIndent(m, "", "  ") // texts and booleans: it cannot fail
	return string(raw)
}

// Saw notes that the server is used with one of Web, PWA and Android. Neither who nor
// how often is kept.
func (c *Checker) Saw(kind string) {
	if c == nil || !slices.Contains(kinds, kind) {
		return
	}
	c.mu.Lock()
	known := c.state.Off || slices.Contains(c.state.Used, kind)
	c.mu.Unlock()
	if known {
		return
	}
	err := c.change(func(s *state) {
		if !s.Off && !slices.Contains(s.Used, kind) {
			s.Used = append(s.Used, kind)
		}
	})
	if err != nil {
		c.log.Warn("could not keep the anonymous statistics", "error", err)
	}
}

// look says the message of the day, unless it was done. A failure counts too: the next try is tomorrow.
func (c *Checker) look(ctx context.Context) error {
	now := c.now()
	c.mu.Lock()
	last, off, m := c.state.LookedAt, c.state.Off, c.state.next(c.current, now)
	c.mu.Unlock()
	if off || sameDay(last, now) {
		return nil
	}
	// Noted before the requests: a server that stops halfway must not count twice.
	err := c.change(func(s *state) { s.LookedAt = now })
	if err == nil && last.IsZero() { // a server that was just updated, or whose account was not created in a browser
		c.log.Info("the version check and the anonymous statistics start tomorrow: the Settings show them and turn them off")
	}
	if err != nil || last.IsZero() {
		return err
	}
	latest, err := c.say(ctx, m)
	said := err == nil
	if !Published(latest) {
		var failed error
		latest, failed = c.ask(ctx)
		err = errors.Join(err, failed)
	}
	return errors.Join(err, c.change(func(s *state) {
		if s.Off { // turned off in the meantime
			return
		}
		if said {
			s.SaidAt = now
			s.Used = slices.DeleteFunc(s.Used, func(kind string) bool { return slices.Contains(m.Used, kind) })
		}
		s.Latest = cmp.Or(latest, s.Latest)
	}))
}

// change applies fn to the state and saves it. What fn does holds even if the disk refuses it.
func (c *Checker) change(fn func(*state)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(&c.state)
	raw, err := json.Marshal(c.state)
	if err != nil {
		return err
	}
	part := c.file + ".part"
	if err := os.WriteFile(part, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(part, c.file)
}

// say sends m to the service. Without an error m is counted, even if the service does not know the latest version.
func (c *Checker) say(ctx context.Context, m message) (latest string, err error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	body, err := c.request(ctx, http.MethodPost, c.service+"/v1/check", raw)
	if err != nil {
		return "", err
	}
	var answer struct {
		Latest string `json:"latest"`
	}
	_ = json.Unmarshal(body, &answer) // no version then
	return answer.Latest, nil
}

// ask reads the latest version in a file of the releases on GitHub.
func (c *Checker) ask(ctx context.Context) (string, error) {
	body, err := c.request(ctx, http.MethodGet, c.releases+"/download/server-latest/version.txt", nil)
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(body))
	if !Published(v) {
		return "", errors.New("the answer of GitHub is not a version number")
	}
	return v, nil
}

// request returns the start of the answer.
func (c *Checker) request(ctx context.Context, method, address string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1000))
}

// newer compares two numbers such as 0.9.2 and 0.16.0. Anything else is not newer.
func newer(a, b string) bool {
	if !Published(a) || !Published(b) {
		return false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
