package store

import (
	"testing"
	"time"
)

func TestAFeedThatKeepsFailingIsInTroubleFromItsFirstFailure(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "P"}, day1).PodcastID
	other := save(t, s, Podcast{FeedURL: feedB, Title: "Q"}, day1).PodcastID
	check(t, s.MarkFetchFailed(t.Context(), id, "unexpected HTTP status 404 Not Found", day1.Add(2*time.Hour), day1.Add(time.Hour)))
	check(t, s.MarkFetchFailed(t.Context(), id, "unexpected HTTP status 404 Not Found", day1.Add(9*time.Hour), day1.Add(8*time.Hour)))
	check(t, s.MarkFetchFailed(t.Context(), other, "timeout", day1.Add(2*time.Hour), day1.Add(60*time.Hour)))

	if p, _ := s.GetPodcast(t.Context(), id); !p.FailingSince.Equal(day1.Add(time.Hour)) {
		t.Errorf("failing since %v, want the first failure, %v", p.FailingSince, day1.Add(time.Hour))
	}
	// Three days later, only the one that fails for more than three days.
	troubled, err := s.Troubled(t.Context(), day1.Add(30*time.Hour))
	check(t, err)
	if len(troubled) != 1 || troubled[0].ID != id {
		t.Errorf("troubled = %+v, want only the podcast that failed first", troubled)
	}
	if !troubled[0].FeedGone() {
		t.Errorf("a 404 is a feed that is gone")
	}
	if other, _ := s.GetPodcast(t.Context(), other); other.FeedGone() {
		t.Errorf("a timeout is not a feed that is gone")
	}
}

func TestACheckThatWorksEndsTheTrouble(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "P"}, day1).PodcastID
	check(t, s.MarkFetchFailed(t.Context(), id, "boom", day1.Add(time.Hour), day1))
	check(t, s.MarkAlerted(t.Context(), id, day1.AddDate(0, 0, 4)))
	check(t, s.MarkFetched(t.Context(), id, "", "", day2.AddDate(0, 0, 5)))
	p, _ := s.GetPodcast(t.Context(), id)
	if !p.FailingSince.IsZero() {
		t.Errorf("failing since %v after a good check", p.FailingSince)
	}
	if troubled, _ := s.Troubled(t.Context(), day2.AddDate(1, 0, 0)); len(troubled) != 0 {
		t.Errorf("troubled = %+v", troubled)
	}
	// A new trouble is announced again.
	check(t, s.MarkFetchFailed(t.Context(), id, "boom", day2.AddDate(0, 0, 6), day2.AddDate(0, 0, 6)))
	if due, _ := s.Unannounced(t.Context(), day2.AddDate(1, 0, 0)); len(due) != 1 {
		t.Errorf("unannounced = %+v, want the new trouble", due)
	}
}

func TestATroubleIsAnnouncedOnce(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "P"}, day1).PodcastID
	check(t, s.MarkFetchFailed(t.Context(), id, "boom", day1.Add(time.Hour), day1))
	later := day1.AddDate(0, 0, 4)
	if due, _ := s.Unannounced(t.Context(), later.AddDate(0, 0, -3)); len(due) != 1 {
		t.Fatalf("unannounced = %+v, want the podcast", due)
	}
	check(t, s.MarkAlerted(t.Context(), id, later))
	if due, _ := s.Unannounced(t.Context(), later.AddDate(0, 0, -3)); len(due) != 0 {
		t.Errorf("unannounced = %+v after the announcement", due)
	}
	// Still in trouble, for the banner.
	if troubled, _ := s.Troubled(t.Context(), later.AddDate(0, 0, -3)); len(troubled) != 1 {
		t.Errorf("troubled = %+v, want it to stay", troubled)
	}
}

func TestOnlyASubscribedPodcastIsInTrouble(t *testing.T) {
	s := openTemp(t)
	id := save(t, s, Podcast{FeedURL: feedA, Title: "P"}, day1).PodcastID
	check(t, s.MarkFetchFailed(t.Context(), id, "boom", day1.Add(time.Hour), day1))
	check(t, s.Unsubscribe(t.Context(), id))
	if troubled, _ := s.Troubled(t.Context(), day1.AddDate(1, 0, 0)); len(troubled) != 0 {
		t.Errorf("troubled = %+v: a podcast that is not followed is not worth an alert", troubled)
	}
}
