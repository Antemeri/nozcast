package scheduler

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// outbox is a Notifier that keeps what it was told.
type outbox struct {
	mu   sync.Mutex
	sent []string
	fail error
}

func (o *outbox) Notify(_ context.Context, text string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fail != nil {
		return o.fail
	}
	o.sent = append(o.sent, text)
	return nil
}

func (o *outbox) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.sent)
}

// days runs the checks once a day, for n days.
func (f *fixture) days(n int) {
	f.t.Helper()
	for range n {
		f.later(24*time.Hour + time.Minute)
	}
}

func TestAFeedThatIsGoneIsAnnouncedOnceAfterThreeDays(t *testing.T) {
	f := newFixture(t)
	box := &outbox{}
	f.WithAlerts(3*24*time.Hour, box)
	f.page("/a", feed("Radio Phare", "1"))
	f.add("/a")

	f.page("/a", "404")
	f.days(2)
	if box.count() != 0 {
		t.Fatalf("announced after 2 days: %v", box.sent)
	}
	f.days(3)
	if box.count() != 1 {
		t.Fatalf("announcements after 5 days = %d, want 1: %v", box.count(), box.sent)
	}
	msg := box.sent[0]
	for _, want := range []string{"Radio Phare", "no longer exists", "copies"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, f.host) {
		t.Errorf("message %q holds the address of the feed", msg)
	}
	f.days(3)
	if box.count() != 1 {
		t.Errorf("announcements after 8 days = %d, want it once", box.count())
	}

	// The feed comes back, then goes again: a new announcement.
	f.page("/a", feed("Radio Phare", "1", "2"))
	f.days(2)
	f.page("/a", "404")
	f.days(5)
	if box.count() != 2 {
		t.Errorf("announcements = %d, want a second one for the second trouble", box.count())
	}
}

func TestATroubleThatIsNotAGoneFeedIsAnnouncedAsAnswerless(t *testing.T) {
	f := newFixture(t)
	box := &outbox{}
	f.WithAlerts(24*time.Hour, box)
	f.page("/a", feed("Radio Phare", "1"))
	f.add("/a")
	f.page("/a", "garbage that is not a feed")
	f.days(3)
	if box.count() != 1 || !strings.Contains(box.sent[0], "no longer answers") {
		t.Errorf("sent = %v, want one message saying that the feed does not answer", box.sent)
	}
}

func TestAnAnnouncementThatFailsIsTriedAgainLater(t *testing.T) {
	f := newFixture(t)
	box := &outbox{fail: errors.New("notification not sent")}
	f.WithAlerts(24*time.Hour, box)
	f.page("/a", feed("Radio Phare", "1"))
	f.add("/a")
	f.page("/a", "404")
	f.days(3)
	if box.count() != 0 {
		t.Fatalf("sent = %v", box.sent)
	}
	box.fail = nil
	f.days(1)
	if box.count() != 1 {
		t.Errorf("sent = %v, want the announcement once the host answers", box.sent)
	}
}

func TestWithoutANotifierNothingIsAnnouncedAndNothingBreaks(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Radio Phare", "1"))
	f.add("/a")
	f.page("/a", "404")
	f.days(5) // must not panic
}

func TestTheLogsOfAnAnnouncementHaveNoAddress(t *testing.T) {
	f := newFixture(t)
	f.WithAlerts(24*time.Hour, &outbox{fail: errors.New("notification not sent: the address does not answer")})
	f.page("/a", feed("Radio Phare", "1"))
	f.add("/a")
	f.page("/a", "404")
	f.days(3)
	if strings.Contains(f.log.String(), f.host) {
		t.Errorf("the log holds an address:\n%s", f.log.String())
	}
}

func TestAnAnnouncementCountsTheDays(t *testing.T) {
	now := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	for days, want := range map[int]string{0: "for 1 day.", 1: "for 1 day.", 2: "for 2 days."} {
		if msg := trouble(store.Podcast{Title: "Radio Phare", FailingSince: now.AddDate(0, 0, -days)}, now); !strings.Contains(msg, want) {
			t.Errorf("after %d days: %q lacks %q", days, msg, want)
		}
	}
}
