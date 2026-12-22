package store

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

// library saves podcast A with episodes "Épisode 1" to "Épisode 4" (1 the oldest), 4 and 3 downloaded, 2 failed, 1 untouched.
func library(t *testing.T) (s *Store, podcastID int64, ids []int64) {
	t.Helper()
	s = openTemp(t)
	var eps []Episode
	for i := range 4 {
		n := string(rune('1' + i))
		eps = append(eps, Episode{Identity: n, Title: "Épisode " + n, PublishedAt: day1.AddDate(0, 0, i), DurationSeconds: 100, EnclosureURL: "u" + n})
	}
	podcastID = save(t, s, Podcast{FeedURL: feedA, Title: "Été"}, day1, eps...).PodcastID
	ids = make([]int64, 5)
	for _, e := range episodes(t, s, podcastID) {
		ids[e.Identity[0]-'0'] = e.ID
	}
	for _, n := range []int{3, 4} {
		check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: ids[n]}, Status: DownloadDone, AudioPath: "x.mp3", Size: 10}))
	}
	check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: ids[2]}, Status: DownloadFailed, LastError: "boom"}))
	check(t, s.QueueDownloads(t.Context(), ids[1])) // asked for, not started
	return s, podcastID, ids
}

func TestListeningKeepsTheLatestAction(t *testing.T) {
	s, _, ids := library(t)
	_, ctx := newUser(t, s, "alice", true)
	put := func(position float64, played bool, at time.Time) Listening {
		t.Helper()
		l, err := s.SaveListening(ctx, Listening{EpisodeID: ids[4], Position: position, Duration: 120, Played: played, UpdatedAt: at})
		check(t, err)
		return l
	}
	if l := put(30, false, day1); l.Position != 30 || l.Revision != 1 {
		t.Errorf("first = %+v", l)
	}
	if l := put(60, false, day2); l.Position != 60 || l.Revision != 2 {
		t.Errorf("second = %+v", l)
	}
	// A phone that was offline sends an older position: the newer one wins.
	if l := put(10, false, day1); l.Position != 60 || l.Revision != 2 || !l.UpdatedAt.Equal(day2) {
		t.Errorf("older action = %+v, want the newer one kept", l)
	}
	_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[3], Position: 5, UpdatedAt: day1})
	check(t, err)

	all, err := s.ListeningSince(ctx, 0)
	if err != nil || len(all) != 2 || all[0].EpisodeID != ids[4] || all[1].EpisodeID != ids[3] {
		t.Errorf("ListeningSince(0) = %+v, %v", all, err)
	}
	if recent, err := s.ListeningSince(ctx, 2); err != nil || len(recent) != 1 || recent[0].EpisodeID != ids[3] {
		t.Errorf("ListeningSince(2) = %+v, %v, want the last change", recent, err)
	}
	if _, err := s.SaveListening(ctx, Listening{EpisodeID: 999, UpdatedAt: day1}); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestPlayQueue(t *testing.T) {
	s, _, ids := library(t)
	_, ctx := newUser(t, s, "alice", true)
	queue := func() (got []int64) {
		t.Helper()
		views, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Queued: true})
		check(t, err)
		for _, v := range views {
			got = append(got, v.Episode.ID)
		}
		return got
	}
	expect := func(step string, want ...int64) {
		t.Helper()
		if got := queue(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: queue = %v, want %v", step, got, want)
		}
	}
	check(t, s.Enqueue(ctx, ids[4], false))
	check(t, s.Enqueue(ctx, ids[3], false))
	expect("added", ids[4], ids[3])
	check(t, s.Enqueue(ctx, ids[3], true))
	expect("moved first", ids[3], ids[4])
	check(t, s.Dequeue(ctx, ids[3]))
	expect("removed", ids[4])
	check(t, s.ReplaceQueue(ctx, []int64{ids[2], ids[4], ids[2]}))
	expect("replaced", ids[2], ids[4])
	if err := s.ReplaceQueue(ctx, []int64{ids[1], 999}); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
	expect("after an error", ids[2], ids[4])
	if err := s.Enqueue(ctx, 999, false); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestAnEpisodeMovesInTheQueue(t *testing.T) {
	s, _, ids := library(t)
	_, ctx := newUser(t, s, "alice", true)
	_, bob := newUser(t, s, "bob", false)
	check(t, s.ReplaceQueue(bob, []int64{ids[1], ids[2]}))
	a, b, c, d := ids[1], ids[2], ids[3], ids[4]
	for name, tt := range map[string]struct {
		id, before int64
		want       []int64
	}{
		"up":                       {d, b, []int64{a, d, b, c}},
		"to the start":             {c, a, []int64{c, a, b, d}},
		"down":                     {a, d, []int64{b, c, a, d}},
		"to the end":               {a, 0, []int64{b, c, d, a}},
		"where it is":              {b, c, []int64{a, b, c, d}},
		"before itself":            {b, b, []int64{a, b, c, d}},
		"one that left meanwhile":  {999, b, []int64{a, b, c, d}},
		"before one that left too": {d, 999, []int64{a, b, c, d}},
	} {
		check(t, s.ReplaceQueue(ctx, []int64{a, b, c, d}))
		check(t, s.MoveInQueue(ctx, tt.id, tt.before))
		views, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{Queued: true})
		check(t, err)
		var got []int64
		for _, v := range views {
			got = append(got, v.Episode.ID)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: queue = %v, want %v", name, got, tt.want)
		}
	}
	if others, _, err := s.ListEpisodeViews(bob, EpisodeFilter{Queued: true}); err != nil || len(others) != 2 || others[0].Episode.ID != a {
		t.Errorf("the queue of bob changed: %v, %v", others, err)
	}
	if err := s.MoveInQueue(t.Context(), a, b); !errors.Is(err, ErrNoUser) {
		t.Errorf("without a user: %v", err)
	}
}

func TestListEpisodeViews(t *testing.T) {
	s, pod, ids := library(t)
	_, ctx := newUser(t, s, "alice", true)
	other := save(t, s, Podcast{FeedURL: feedB, Title: "Autre"}, day1, Episode{Identity: "x", Title: "Hiver", EnclosureURL: "x"}).PodcastID
	hiver := episodes(t, s, other)[0].ID // never asked for
	for _, l := range []Listening{{EpisodeID: ids[4], Position: 40, Duration: 120}, {EpisodeID: ids[3], Played: true}} {
		l.UpdatedAt = day1
		_, err := s.SaveListening(ctx, l)
		check(t, err)
	}
	for name, tt := range map[string]struct {
		f     EpisodeFilter
		want  []int64
		total int
	}{
		"podcast":     {EpisodeFilter{PodcastID: pod}, []int64{ids[4], ids[3], ids[2], ids[1]}, 4},
		"oldest":      {EpisodeFilter{PodcastID: pod, OldestFirst: true}, []int64{ids[1], ids[2], ids[3], ids[4]}, 4},
		"page":        {EpisodeFilter{PodcastID: pod, Limit: 2, Offset: 1}, []int64{ids[3], ids[2]}, 4},
		"downloaded":  {EpisodeFilter{State: StateDownloaded}, []int64{ids[4], ids[3]}, 2},
		"failed":      {EpisodeFilter{State: StateFailed}, []int64{ids[2]}, 1},
		"missing":     {EpisodeFilter{State: StateMissing}, []int64{hiver}, 1},
		"pending":     {EpisodeFilter{PodcastID: pod, State: StatePending}, []int64{ids[1]}, 1},
		"in progress": {EpisodeFilter{Listening: InProgress}, []int64{ids[4]}, 1},
		"unplayed":    {EpisodeFilter{PodcastID: pod, Listening: Unplayed}, []int64{ids[2], ids[1]}, 2},
		"played":      {EpisodeFilter{Listening: Played}, []int64{ids[3]}, 1},
		"search":      {EpisodeFilter{Search: "EPISODE 3"}, []int64{ids[3]}, 1}, // neither case nor accents matter
		"one":         {EpisodeFilter{EpisodeID: ids[2]}, []int64{ids[2]}, 1},
		"none":        {EpisodeFilter{Search: "%"}, nil, 0},
	} {
		views, total, err := s.ListEpisodeViews(ctx, tt.f)
		var got []int64
		for _, v := range views {
			got = append(got, v.Episode.ID)
		}
		if err != nil || !reflect.DeepEqual(got, tt.want) || total != tt.total {
			t.Errorf("%s: %v (total %d), %v, want %v (total %d)", name, got, total, err, tt.want, tt.total)
		}
	}
	v, err := s.EpisodeView(ctx, ids[4])
	if err != nil || v.PodcastTitle != "Été" || v.State != StateDownloaded || v.Position != 40 || v.Length() != 120 || v.Played || v.Queued {
		t.Errorf("EpisodeView() = %+v, %v", v, err)
	}
	if _, err := s.EpisodeView(ctx, 999); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestPodcastStats(t *testing.T) {
	s, pod, ids := library(t)
	_, ctx := newUser(t, s, "alice", true)
	if _, err := s.AddUnsubscribed(ctx, Podcast{FeedURL: feedB, Title: "Pause"}, day1); err != nil {
		t.Fatal(err)
	}
	_, err := s.SaveListening(ctx, Listening{EpisodeID: ids[4], Played: true, UpdatedAt: day1})
	check(t, err)
	stats, err := s.PodcastStats(ctx)
	if want := (Stats{Episodes: 4, Downloaded: 2, Pending: 1, Failed: 1, Bytes: 20, ToHear: 1}); err != nil || stats[pod] != want {
		t.Errorf("PodcastStats() = %+v, %v, want %+v", stats[pod], err, want)
	}
	check(t, s.Unsubscribe(ctx, pod))
	stats, err = s.PodcastStats(ctx)
	if want := (Stats{Episodes: 4, Downloaded: 2, Missing: 1, Failed: 1, Bytes: 20, ToHear: 1}); err != nil || stats[pod] != want {
		t.Errorf("unsubscribed: %+v, %v, want %+v", stats[pod], err, want)
	}
}
