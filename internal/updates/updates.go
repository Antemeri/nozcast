// Package updates asks once a day whether a newer version of the server is out,
// and counts the servers without knowing any of them.
//
// Both read small public files attached to the releases on GitHub. The number of
// the latest version is in one of them. The others only exist to be downloaded:
// GitHub counts the downloads, one file for each thing to count. The requests
// carry nothing but the name and the version of Nozcast, like all the others, and
// nothing is ever installed from here.
package updates

import (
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
	releases = "https://github.com/Antemeri/nozcast/releases"

	every  = 24 * time.Hour // between two requests, restarts included
	lookAt = time.Hour      // between two looks at whether a day has passed
)

// What the server is used with. Each one has its file in every release, usage-web.txt for
// instance, next to usage-server.txt that every server reads: see release-image.yml.
const (
	Web     = "web"     // a browser
	PWA     = "pwa"     // the web interface installed as an app
	Android = "android" // the Android app
)

var kinds = []string{Web, PWA, Android}

var number = regexp.MustCompile(`^\d{1,5}\.\d{1,5}\.\d{1,5}$`)

// Published tells whether version is one that was released, unlike "dev". The others
// have nothing to compare and nothing to count.
func Published(version string) bool { return number.MatchString(version) }

// Release is a version of the server and the page that tells what it brings.
type Release struct{ Version, URL string }

// state is kept on the disk, so that a restart does not ask or count again.
type state struct {
	AskedAt   time.Time `json:"asked_at"`
	Latest    string    `json:"latest,omitempty"`
	StatsOff  bool      `json:"stats_off,omitempty"`
	CountedAt time.Time `json:"counted_at"`
	Used      []string  `json:"used,omitempty"` // what the server was used with since CountedAt
}

// Checker remembers the latest version that GitHub gave, and what the server is used with
// until the next count. A nil Checker does nothing: the owner turned everything off.
type Checker struct {
	current, userAgent, file, base string
	client                         *http.Client
	log                            *slog.Logger
	now                            func() time.Time // replaced by the tests

	mu    sync.Mutex
	state state
}

// New returns a Checker for the running version, which keeps what it knows in dataDir.
func New(current, userAgent, dataDir string, log *slog.Logger) *Checker {
	c := &Checker{
		current: current, userAgent: userAgent, file: filepath.Join(dataDir, "update-check.json"), base: releases,
		client: &http.Client{Timeout: 15 * time.Second}, log: log, now: time.Now,
	}
	raw, err := os.ReadFile(c.file)
	if err == nil {
		err = json.Unmarshal(raw, &c.state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// The file may have said that the statistics are off: they stay off until someone says otherwise.
		log.Warn("the file of the version check is unreadable, anonymous statistics are off", "error", err)
		c.state = state{StatsOff: true}
	}
	return c
}

// Run asks and counts once a day until ctx is cancelled.
func (c *Checker) Run(ctx context.Context) {
	ticker := time.NewTicker(lookAt)
	defer ticker.Stop()
	for {
		if err := c.check(ctx); err != nil && ctx.Err() == nil {
			c.log.Info("could not check for a new version", "error", err)
		}
		if err := c.count(ctx); err != nil && ctx.Err() == nil {
			c.log.Info("could not send the anonymous statistics", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Newer returns the latest version if it is newer than the running one, or nil.
func (c *Checker) Newer() *Release {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !newer(c.state.Latest, c.current) {
		return nil
	}
	return &Release{c.state.Latest, releases + "/tag/server-v" + c.state.Latest}
}

// StatsOn tells whether the anonymous statistics are on.
func (c *Checker) StatsOn() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.state.StatsOff
}

// SetStats turns the anonymous statistics on or off. Off forgets what was noted, and
// on starts a new day.
func (c *Checker) SetStats(on bool) error {
	if c == nil || on == c.StatsOn() {
		return nil
	}
	return c.change(func(s *state) { s.StatsOff, s.CountedAt, s.Used = !on, c.now(), nil })
}

// Saw notes that the server is used with one of Web, PWA and Android. Neither who nor
// how often is kept.
func (c *Checker) Saw(kind string) {
	if c == nil || !slices.Contains(kinds, kind) {
		return
	}
	c.mu.Lock()
	known := c.state.StatsOff || slices.Contains(c.state.Used, kind)
	c.mu.Unlock()
	if known {
		return
	}
	err := c.change(func(s *state) {
		if !s.StatsOff && !slices.Contains(s.Used, kind) {
			s.Used = append(s.Used, kind)
		}
	})
	if err != nil {
		c.log.Warn("could not keep the anonymous statistics", "error", err)
	}
}

// check asks for the latest version unless it did in the last day. A failure counts too:
// the next try is tomorrow.
func (c *Checker) check(ctx context.Context) error {
	c.mu.Lock()
	last := c.state.AskedAt
	c.mu.Unlock()
	if !c.dayPassed(last) {
		return nil
	}
	latest, err := c.ask(ctx)
	return errors.Join(err, c.change(func(s *state) {
		s.AskedAt = c.now()
		if err == nil {
			s.Latest = latest
		}
	}))
}

// count reads the files that stand for this server and for what it was used with, once a
// day. The first count comes a day after the update, which leaves time to turn it off.
func (c *Checker) count(ctx context.Context) error {
	c.mu.Lock()
	off, last, used := c.state.StatsOff, c.state.CountedAt, slices.Clone(c.state.Used)
	c.mu.Unlock()
	if off || !c.dayPassed(last) {
		return nil
	}
	// Noted before the requests: a server that stops halfway must not count twice.
	err := c.change(func(s *state) { s.CountedAt, s.Used = c.now(), nil })
	if err != nil || last.IsZero() {
		return err
	}
	for _, name := range append([]string{"server"}, used...) {
		if !c.StatsOn() { // turned off in the meantime
			return nil
		}
		if _, err := c.get(ctx, "/download/server-v"+c.current+"/usage-"+name+".txt"); err != nil {
			return err
		}
	}
	return nil
}

// dayPassed is also true when the clock went back, or nothing was ever done.
func (c *Checker) dayPassed(last time.Time) bool {
	since := c.now().Sub(last)
	return since < 0 || since >= every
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

func (c *Checker) ask(ctx context.Context) (string, error) {
	body, err := c.get(ctx, "/download/server-latest/version.txt")
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(body)
	if !Published(v) {
		return "", errors.New("the answer is not a version number")
	}
	return v, nil
}

// get returns the start of a file of the releases.
func (c *Checker) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.userAgent)
	res, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64))
	return string(body), err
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
