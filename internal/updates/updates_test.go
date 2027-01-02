package updates

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// site stands for the service of Nozcast and for the releases on GitHub.
type site struct {
	*httptest.Server
	status         int
	answer, github string
	said           []string // messages that the service got
	asked          int      // times GitHub was asked for the latest version
	got            chan string
}

func newSite(t *testing.T) *site {
	s := &site{status: http.StatusOK, answer: `{"latest":"0.19.0"}`, github: "0.19.0\n", got: make(chan string, 100)}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "Nozcast/0.18.0" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("the request says more than the version: %v %v", r.URL, r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "POST /service/v1/check":
			s.said = append(s.said, string(body))
			w.WriteHeader(s.status)
			_, _ = io.WriteString(w, s.answer)
			s.got <- string(body)
		case "GET /releases/download/server-latest/version.txt":
			s.asked++
			_, _ = io.WriteString(w, s.github)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// start is what a start of the server does with the files of dir.
func start(s *site, dir string, now *time.Time) *Checker {
	c := New("0.18.0", "Nozcast/0.18.0", dir, slog.New(slog.DiscardHandler))
	c.service, c.releases, c.now = s.URL+"/service", s.URL+"/releases", func() time.Time { return *now }
	return c
}

// look fails the test when there is an error, and returns what was said to the service.
func look(t *testing.T, s *site, c *Checker) []string {
	t.Helper()
	s.said = nil
	if err := c.look(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s.said
}

// monday is in the first week of 2027, and the last day of no month.
func monday() time.Time { return time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC) }

func TestOneMessageForEachDayOfTheCalendar(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	if err := start(s, dir, &now).Welcome(true); err != nil {
		t.Fatal(err)
	}
	for day := range 10 {
		// Each look is a start of the server. The hour moves, and the day may end before 24 hours have passed.
		sent := 0
		for _, hour := range []int{1, 13 - day, 22} {
			now = time.Date(2027, 1, 4+day, hour, 0, 0, 0, time.UTC)
			c := start(s, dir, &now)
			sent += len(look(t, s, c))
			if got := c.Newer(); got == nil || got.Version != "0.19.0" || got.URL != "https://github.com/Antemeri/nozcast/releases/tag/server-v0.19.0" {
				t.Fatalf("Newer = %+v", got)
			}
		}
		if sent != 1 {
			t.Errorf("day %d: %d messages, want 1", day, sent)
		}
	}
	if s.asked != 0 {
		t.Errorf("GitHub was asked %d times although the service answered", s.asked)
	}
}

func TestAnUpdatedServerLeavesADayToTurnItOff(t *testing.T) {
	for name, kept := range map[string]string{
		"without a file":               "",
		"that counted through GitHub":  `{"asked_at":"2027-01-03T10:00:00Z","latest":"0.18.0","counted_at":"2027-01-03T10:00:00Z","used":["web"]}`,
		"that only asked for versions": `{"asked_at":"2027-01-03T10:00:00Z","counted_at":"0001-01-01T00:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, dir, now := newSite(t), t.TempDir(), monday()
			if kept != "" {
				if err := os.WriteFile(filepath.Join(dir, "update-check.json"), []byte(kept), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if said := look(t, s, start(s, dir, &now)); len(said) != 0 || s.asked != 0 {
				t.Fatalf("said %q at once", said)
			}
			now = now.AddDate(0, 0, 1)
			said := look(t, s, start(s, dir, &now))
			if len(said) != 1 || strings.Contains(said[0], `"first_ever":true`) || strings.Contains(said[0], "install_week") {
				t.Fatalf("said %q, want one message that is not the one of a new server", said)
			}
		})
	}
}

func TestWhatTheMessagesSay(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	c := start(s, dir, &now)
	if err := c.Welcome(true); err != nil {
		t.Fatal(err)
	}
	says := func(day time.Time, want string) {
		t.Helper()
		now = day
		next := strings.NewReplacer("\n", "", " ", "").Replace(c.Message(false))
		if said := look(t, s, c); !slices.Equal(said, []string{want}) {
			t.Errorf("%s: said %q, want %q", day.Format(time.DateOnly), said, want)
		}
		if next != want {
			t.Errorf("%s: the settings showed %s", day.Format(time.DateOnly), next)
		}
	}
	day := monday()
	says(day, `{"version":"0.18.0","used":[],"first_ever":true,"first_of_week":true,"first_of_month":true,"install_week":"2027-W01"}`)
	for _, kind := range []string{Android, Web, Android, "../../x"} {
		c.Saw(kind)
	}
	says(day.AddDate(0, 0, 1), `{"version":"0.18.0","used":["android","web"],"first_ever":false,"first_of_week":false,"first_of_month":false}`)
	says(day.AddDate(0, 0, 7), `{"version":"0.18.0","used":[],"first_ever":false,"first_of_week":true,"first_of_month":false,"install_week":"2027-W01"}`)
	says(day.AddDate(0, 0, 28), `{"version":"0.18.0","used":[],"first_ever":false,"first_of_week":true,"first_of_month":true,"install_week":"2027-W01"}`)
	says(day.AddDate(0, 0, 12*7), `{"version":"0.18.0","used":[],"first_ever":false,"first_of_week":true,"first_of_month":true,"install_week":"2027-W01"}`)
	says(day.AddDate(0, 0, 13*7), `{"version":"0.18.0","used":[],"first_ever":false,"first_of_week":true,"first_of_month":true}`)
	// A year later, in the week and the month of the same number.
	says(day.AddDate(0, 0, 52*7), `{"version":"0.18.0","used":[],"first_ever":false,"first_of_week":true,"first_of_month":true}`)
}

func TestTheNewServerSeesItsFirstMessageBeforeTheAccount(t *testing.T) {
	s, now := newSite(t), monday()
	if got := start(s, t.TempDir(), &now).Message(true); !strings.Contains(got, `"first_ever": true`) || !strings.Contains(got, `"install_week": "2027-W01"`) {
		t.Errorf("Message = %s", got)
	}
}

func TestTurnedOffNothingIsSentToAnybody(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	c := start(s, dir, &now)
	if !c.On() {
		t.Fatal("off by default")
	}
	if err := c.Welcome(true); err != nil {
		t.Fatal(err)
	}
	look(t, s, c)
	c.Saw(Web)
	if err := c.SetOn(false); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		now = now.AddDate(0, 0, 1)
		c = start(s, dir, &now)
		c.Saw(Android)
		if said := look(t, s, c); len(said) != 0 || s.asked != 0 || c.On() || len(c.state.Used) != 0 || c.Newer() != nil {
			t.Fatalf("said %q, asked %d times, on = %v, noted %q, newer %+v", said, s.asked, c.On(), c.state.Used, c.Newer())
		}
	}
	// On again: it is not a new server.
	if err := c.SetOn(true); err != nil {
		t.Fatal(err)
	}
	if said := look(t, s, c); len(said) != 1 || !strings.Contains(said[0], `"first_ever":false`) {
		t.Errorf("said %q", said)
	}
}

func TestStatisticsTurnedOffBeforeTheUpdateStayOff(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	if err := os.WriteFile(filepath.Join(dir, "update-check.json"), []byte(`{"asked_at":"2027-01-03T10:00:00Z","latest":"0.19.0","stats_off":true,"counted_at":"2027-01-02T10:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		c := start(s, dir, &now)
		if said := look(t, s, c); len(said) != 0 || s.asked != 0 || c.On() || c.Newer() != nil {
			t.Fatalf("said %q, asked %d times, on = %v, newer %+v", said, s.asked, c.On(), c.Newer())
		}
		now = now.AddDate(0, 0, 1)
	}
}

func TestAnAccountCreatedWithTheBoxUntickedSendsNothing(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	if err := start(s, dir, &now).Welcome(false); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 3)
	c := start(s, dir, &now)
	if said := look(t, s, c); len(said) != 0 || s.asked != 0 || c.On() {
		t.Errorf("said %q, asked %d times, on = %v", said, s.asked, c.On())
	}
}

func TestWithoutTheServiceGitHubGivesTheVersionAndTheMessageIsSaidAgain(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	s.status, s.github = http.StatusInternalServerError, "0.20.0"
	c := start(s, dir, &now)
	if err := c.Welcome(true); err != nil {
		t.Fatal(err)
	}
	c.Saw(Web)
	if err := c.look(t.Context()); err == nil {
		t.Error("no error")
	}
	if got := c.Newer(); got == nil || got.Version != "0.20.0" || s.asked != 1 {
		t.Errorf("Newer = %+v, GitHub asked %d times", got, s.asked)
	}
	first := s.said[0]
	if again := look(t, s, c); len(again) != 0 {
		t.Errorf("said %q the same day", again)
	}
	s.status, now = http.StatusOK, now.AddDate(0, 0, 1)
	if said := look(t, s, c); !slices.Equal(said, []string{first}) {
		t.Errorf("said %q the next day, want %q", said, first)
	}
	if got := c.Newer(); got == nil || got.Version != "0.19.0" || s.asked != 1 {
		t.Errorf("Newer = %+v, GitHub asked %d times", got, s.asked)
	}
}

func TestAnAnswerWithoutAVersionCountsAndGitHubIsAsked(t *testing.T) {
	for _, answer := range []string{`{"latest":""}`, `{"latest":"<b>9.9.9</b>"}`, `<html>`, ``} {
		s, now := newSite(t), monday()
		s.answer = answer
		c := start(s, t.TempDir(), &now)
		if err := c.Welcome(true); err != nil {
			t.Fatal(err)
		}
		look(t, s, c)
		if got := c.Newer(); got == nil || got.Version != "0.19.0" || s.asked != 1 {
			t.Errorf("%q: Newer = %+v, GitHub asked %d times", answer, got, s.asked)
		}
		now = now.AddDate(0, 0, 1)
		if said := look(t, s, c); len(said) != 1 || !strings.Contains(said[0], `"first_ever":false`) {
			t.Errorf("%q: said %q the next day", answer, said)
		}
	}
}

func TestWhenNobodyAnswersTheLastVersionStays(t *testing.T) {
	s, now := newSite(t), monday()
	c := start(s, t.TempDir(), &now)
	if err := c.Welcome(true); err != nil {
		t.Fatal(err)
	}
	look(t, s, c)
	s.status, s.github, now = http.StatusBadGateway, "<html>0.21.0</html>", now.AddDate(0, 0, 1)
	if err := c.look(t.Context()); err == nil {
		t.Error("no error")
	}
	if got := c.Newer(); got == nil || got.Version != "0.19.0" {
		t.Errorf("Newer = %+v, want the last good answer", got)
	}
}

func TestANoticeIsHiddenUntilTheNextVersion(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	c := start(s, dir, &now)
	if err := c.Welcome(true); err != nil {
		t.Fatal(err)
	}
	look(t, s, c)
	if got := c.Notice(); got == nil || got.Version != "0.19.0" {
		t.Fatalf("Notice = %+v", got)
	}
	if err := c.Hide(); err != nil {
		t.Fatal(err)
	}
	c = start(s, dir, &now)
	if c.Notice() != nil || c.Newer() == nil {
		t.Errorf("Notice = %+v, Newer = %+v, want only the second", c.Notice(), c.Newer())
	}
	s.answer, now = `{"latest":"0.19.1"}`, now.AddDate(0, 0, 1)
	look(t, s, c)
	if got := c.Notice(); got == nil || got.Version != "0.19.1" {
		t.Errorf("Notice = %+v after the next version", got)
	}
}

func TestNothingIsSentBeforeTheFirstAccountThenAtOnce(t *testing.T) {
	s, now := newSite(t), monday()
	c := start(s, t.TempDir(), &now)
	accounts := make(chan bool, 1)
	accounts <- false
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx, func(context.Context) (bool, error) {
			ready := <-accounts
			return ready, nil
		})
	}()
	select {
	case said := <-s.got:
		t.Fatalf("said %q before the account", said)
	case <-time.After(50 * time.Millisecond):
	}
	accounts <- true
	if err := c.Welcome(true); err != nil {
		t.Fatal(err)
	}
	select {
	case said := <-s.got:
		if !strings.Contains(said, `"first_ever":true`) {
			t.Errorf("said %q", said)
		}
	case <-time.After(10 * time.Second):
		t.Error("said nothing once the account was there")
	}
	stop()
	<-done
}

func TestADamagedFileSendsNothing(t *testing.T) {
	s, dir, now := newSite(t), t.TempDir(), monday()
	if err := os.WriteFile(filepath.Join(dir, "update-check.json"), []byte(`{"stats_off":true,"latest":"9.9.9","looked_at":`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := start(s, dir, &now)
	if said := look(t, s, c); len(said) != 0 || s.asked != 0 || c.On() || c.Newer() != nil {
		t.Errorf("said %q, asked %d times, on = %v, newer %+v", said, s.asked, c.On(), c.Newer())
	}
}

func TestWithoutACheckerNothingHappens(t *testing.T) {
	var c *Checker
	c.Saw(Web)
	if c.Newer() != nil || c.Notice() != nil || c.On() || c.Message(true) != "" || c.SetOn(true) != nil || c.Welcome(true) != nil || c.Hide() != nil {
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
