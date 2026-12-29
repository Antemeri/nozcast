package updates

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// site stands for the releases on GitHub.
type site struct {
	*httptest.Server
	answer string
	status int
	asked  int      // requests for the latest version
	read   []string // files read to be counted
}

func newSite(t *testing.T, answer string) *site {
	s := &site{answer: answer, status: http.StatusOK}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "Nozcast/0.15.2" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.ContentLength != 0 {
			t.Errorf("the request says more than the version: %v %v", r.URL, r.Header)
		}
		if file, ok := strings.CutPrefix(r.URL.Path, "/download/server-v0.15.2/"); ok {
			s.read = append(s.read, file)
			return
		}
		if r.URL.Path != "/download/server-latest/version.txt" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		s.asked++
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.answer)
	}))
	t.Cleanup(s.Close)
	return s
}

// start is what a start of the server does with the files of dir.
func start(s *site, dir string, now *time.Time) *Checker {
	c := New("0.15.2", "Nozcast/0.15.2", dir, slog.New(slog.DiscardHandler))
	c.base, c.now = s.URL, func() time.Time { return *now }
	return c
}

func noon() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) }

func TestAsksOnceADayEvenAfterARestart(t *testing.T) {
	s, dir, now := newSite(t, "0.16.0\n"), t.TempDir(), noon()
	for range 3 {
		c := start(s, dir, &now)
		if err := c.check(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := c.Newer(); got == nil || got.Version != "0.16.0" || got.URL != "https://github.com/Antemeri/nozcast/releases/tag/server-v0.16.0" {
			t.Fatalf("Newer = %+v", got)
		}
	}
	if s.asked != 1 {
		t.Fatalf("asked %d times in a day, want 1", s.asked)
	}
	now = now.Add(every)
	if err := start(s, dir, &now).check(t.Context()); err != nil || s.asked != 2 {
		t.Fatalf("the next day: asked %d times, error %v", s.asked, err)
	}
}

func TestAFailureKeepsTheLastAnswerAndWaitsForTomorrow(t *testing.T) {
	s, now := newSite(t, "0.16.0"), noon()
	c := start(s, t.TempDir(), &now)
	if err := c.check(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct {
		status int
		answer string
	}{{http.StatusNotFound, "0.17.0"}, {http.StatusOK, "<html>0.17.0</html>"}, {http.StatusOK, ""}} {
		s.status, s.answer = bad.status, bad.answer
		now = now.Add(every)
		before := s.asked
		if err := c.check(t.Context()); err == nil {
			t.Errorf("%+v: no error", bad)
		}
		_ = c.check(t.Context())
		if s.asked != before+1 {
			t.Errorf("%+v: asked %d times, want 1", bad, s.asked-before)
		}
		if got := c.Newer(); got == nil || got.Version != "0.16.0" {
			t.Errorf("%+v: Newer = %+v, want the last good answer", bad, got)
		}
	}
}

func TestCountsOnceADayWhatTheServerWasUsedWith(t *testing.T) {
	s, dir, now := newSite(t, ""), t.TempDir(), noon()
	// count is a start of the server, then a look at whether a day has passed.
	count := func(want ...string) {
		t.Helper()
		s.read = nil
		if err := start(s, dir, &now).count(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(s.read, want) {
			t.Errorf("read %q, want %q", s.read, want)
		}
	}
	c := start(s, dir, &now)
	c.Saw(Web)
	count() // the day of the update: time to turn it off
	now = now.Add(every - time.Minute)
	count()
	c = start(s, dir, &now)
	for _, kind := range []string{Android, PWA, Android, "../../x"} {
		c.Saw(kind)
	}
	now = now.Add(time.Minute)
	count("usage-server.txt", "usage-android.txt", "usage-pwa.txt")
	count()
	now = now.Add(every)
	count("usage-server.txt") // nobody listened that day
}

func TestStatisticsTurnedOffStayOff(t *testing.T) {
	s, dir, now := newSite(t, "0.16.0"), t.TempDir(), noon()
	c := start(s, dir, &now)
	if !c.StatsOn() {
		t.Fatal("off by default")
	}
	if err := c.count(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.Saw(Web)
	if err := c.SetStats(false); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		now = now.Add(every)
		c = start(s, dir, &now)
		c.Saw(Android)
		if err := c.count(t.Context()); err != nil || c.StatsOn() || len(c.state.Used) != 0 {
			t.Fatalf("on = %v, noted %q, error %v", c.StatsOn(), c.state.Used, err)
		}
		if err := c.check(t.Context()); err != nil { // goes on without them
			t.Fatal(err)
		}
	}
	if len(s.read) != 0 || s.asked != 3 {
		t.Errorf("read %q and asked %d times, want nothing and 3", s.read, s.asked)
	}
	// On again: a new day starts.
	if err := c.SetStats(true); err != nil {
		t.Fatal(err)
	}
	if err := c.count(t.Context()); err != nil || len(s.read) != 0 {
		t.Errorf("read %q at once, error %v", s.read, err)
	}
	now = now.Add(every)
	if err := c.count(t.Context()); err != nil || !slices.Equal(s.read, []string{"usage-server.txt"}) {
		t.Errorf("read %q, error %v", s.read, err)
	}
}

func TestADamagedFileCountsNothing(t *testing.T) {
	s, dir, now := newSite(t, "0.16.0"), t.TempDir(), noon()
	c := start(s, dir, &now)
	if err := os.WriteFile(c.file, []byte(`{"stats_off":true,"latest":"9.9.9","asked_at":`), 0o600); err != nil {
		t.Fatal(err)
	}
	c = start(s, dir, &now)
	if c.Newer() != nil || c.StatsOn() {
		t.Errorf("Newer = %+v, statistics on = %v", c.Newer(), c.StatsOn())
	}
	if err := c.check(t.Context()); err != nil || s.asked != 1 {
		t.Errorf("asked %d times, error %v", s.asked, err)
	}
}

func TestWithoutACheckerNothingHappens(t *testing.T) {
	var c *Checker
	c.Saw(Web)
	if c.Newer() != nil || c.StatsOn() || c.SetStats(true) != nil {
		t.Error("a nil Checker does something")
	}
	if Published("dev") || Published("1.0.0-rc1") || !Published("0.15.2") {
		t.Error("Published takes one version for another")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.16.0", "0.15.2", true}, {"0.15.10", "0.15.9", true}, {"1.0.0", "0.99.99", true},
		{"0.15.2", "0.15.2", false}, {"0.9.0", "0.15.2", false}, {"", "0.15.2", false}, {"0.16.0", "dev", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
