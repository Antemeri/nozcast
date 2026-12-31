package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// keeping makes a subscribed podcast of six episodes, the first the oldest, all downloaded long before now, and
// returns the store, a user, the podcast and the episodes by number (1 to 6).
func keeping(t *testing.T) (s *Store, ctx context.Context, podcast int64, id []int64, now time.Time) {
	t.Helper()
	s = openTemp(t)
	_, ctx = newUser(t, s, "alice", true)
	var eps []Episode
	for i := range 6 {
		n := fmt.Sprint(i + 1)
		eps = append(eps, Episode{Identity: n, Title: "Épisode " + n, PublishedAt: day1.AddDate(0, 0, i), EnclosureURL: "u" + n})
	}
	podcast = save(t, s, Podcast{FeedURL: feedA, Title: "Été"}, day1, eps...).PodcastID
	id = make([]int64, 7)
	for _, e := range episodes(t, s, podcast) {
		id[e.Identity[0]-'0'] = e.ID
	}
	now = day1.AddDate(0, 3, 0)
	for n := 1; n <= 6; n++ {
		check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: id[n]}, Status: DownloadDone, BasePath: fmt.Sprintf("p/%d", n),
			AudioPath: fmt.Sprintf("p/%d.mp3", n), Size: 1000, CompletedAt: day1.AddDate(0, 0, 10)}))
	}
	return s, ctx, podcast, id, now
}

func keep(t *testing.T, s *Store, podcast int64, last int, playedOnly bool) {
	t.Helper()
	p, err := s.GetPodcast(t.Context(), podcast)
	check(t, err)
	check(t, s.UpdateSettings(t.Context(), podcast, Settings{Mode: p.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, CheckEvery: p.CheckEvery, KeepLast: last, DeletePlayedOnly: playedOnly}))
}

func removable(t *testing.T, s *Store, now time.Time) []int64 {
	t.Helper()
	list, err := s.RemovableAudio(t.Context(), now, 24*time.Hour)
	check(t, err)
	var got []int64
	for _, r := range list {
		got = append(got, r.EpisodeID)
	}
	return got
}

func TestNothingIsRemovedUnlessAPodcastAsksForIt(t *testing.T) {
	s, _, _, _, now := keeping(t)
	if got := removable(t, s, now); len(got) != 0 {
		t.Errorf("removable = %v, want none: keeping everything is the default", got)
	}
}

func TestTheOldestBeyondTheLimitGo(t *testing.T) {
	s, _, podcast, id, now := keeping(t)
	keep(t, s, podcast, 3, false)
	got := removable(t, s, now)
	if want := []int64{id[1], id[2], id[3]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want the three oldest %v", got, want)
	}
	list, err := s.RemovableAudio(t.Context(), now, 24*time.Hour)
	check(t, err)
	if list[0].AudioPath != "p/1.mp3" || list[0].BasePath != "p/1" || list[0].Size != 1000 || list[0].Title != "Épisode 1" {
		t.Errorf("first = %+v, want what is needed to remove the file and tell about it", list[0])
	}
}

func TestOnlyDownloadedEpisodesCount(t *testing.T) {
	s, _, podcast, id, now := keeping(t)
	// The newest two were never downloaded: three kept means the three newest copies.
	for _, n := range []int{5, 6} {
		_, err := s.db.ExecContext(t.Context(), "DELETE FROM downloads WHERE episode_id = ?", id[n])
		check(t, err)
	}
	keep(t, s, podcast, 3, false)
	if got, want := removable(t, s, now), []int64{id[1]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want %v", got, want)
	}
}

func TestWhatIsBeingUsedIsNeverRemoved(t *testing.T) {
	s, ctx, podcast, id, now := keeping(t)
	bob, bobCtx := newUser(t, s, "bob", false)
	_ = bob
	keep(t, s, podcast, 3, false) // the three oldest could go

	check(t, s.Enqueue(ctx, id[1], false))
	if _, err := s.SaveListening(bobCtx, Listening{EpisodeID: id[2], Position: 60, Duration: 600, UpdatedAt: day1}); err != nil {
		t.Fatal(err)
	}
	if got, want := removable(t, s, now), []int64{id[3]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want %v: queued and in progress (for anyone) are kept", got, want)
	}
	list, err := s.CreatePlaylist(ctx, "Route")
	check(t, err)
	check(t, s.AddToPlaylist(ctx, list.ID, id[3]))
	if got := removable(t, s, now); len(got) != 0 {
		t.Errorf("removable = %v, want none: an episode in a playlist is kept too", got)
	}
}

func TestOnlyPlayedEpisodesGoWhenAsked(t *testing.T) {
	s, ctx, podcast, id, now := keeping(t)
	for _, n := range []int{2, 4} {
		if _, err := s.SaveListening(ctx, Listening{EpisodeID: id[n], Played: true, UpdatedAt: day1}); err != nil {
			t.Fatal(err)
		}
	}
	keep(t, s, podcast, 3, true)
	if got, want := removable(t, s, now), []int64{id[2]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want %v: episode 4 is played but is among the newest three, 1 and 3 are not played", got, want)
	}
	keep(t, s, podcast, 3, false)
	if got := removable(t, s, now); len(got) != 3 {
		t.Errorf("removable = %v, want the three oldest whether played or not", got)
	}
}

func TestOnlyAFollowedPodcastInAutomaticModeLosesFiles(t *testing.T) {
	s, _, podcast, _, now := keeping(t)
	keep(t, s, podcast, 3, false)
	if len(removable(t, s, now)) == 0 {
		t.Fatal("the starting point must have something to remove")
	}

	p, err := s.GetPodcast(t.Context(), podcast)
	check(t, err)
	check(t, s.UpdateSettings(t.Context(), podcast, Settings{Mode: ModeManual, MaxNewPerCheck: p.MaxNewPerCheck, KeepLast: 3}))
	if got := removable(t, s, now); len(got) != 0 {
		t.Errorf("removable = %v, want none outside the automatic mode", got)
	}
	check(t, s.UpdateSettings(t.Context(), podcast, Settings{Mode: ModeAuto, MaxNewPerCheck: p.MaxNewPerCheck, KeepLast: 3}))
	check(t, s.Unsubscribe(t.Context(), podcast))
	if got := removable(t, s, now); len(got) != 0 {
		t.Errorf("removable = %v, want none once unsubscribed", got)
	}
}

func TestRemovingAnAudioFileLeavesTheEpisodeToDownloadAgain(t *testing.T) {
	s, ctx, _, id, _ := keeping(t)
	ok, err := s.AudioRemoved(t.Context(), id[1], "p/1.mp3")
	check(t, err)
	if !ok {
		t.Fatal("AudioRemoved() = false, want true")
	}
	if ok, err := s.AudioRemoved(t.Context(), id[2], "another.mp3"); err != nil || ok {
		t.Errorf("AudioRemoved() with another path = %v, %v, want false: the file is not the one that was decided on", ok, err)
	}
	v, err := s.EpisodeView(ctx, id[1])
	check(t, err)
	if v.State != StateMissing {
		t.Errorf("state = %s, want missing", v.State)
	}
	if v.Episode.Title != "Épisode 1" {
		t.Errorf("the episode itself must stay")
	}
	check(t, s.RetryDownload(t.Context(), id[1]))
	if v, err = s.EpisodeView(ctx, id[1]); err != nil || v.State != StatePending {
		t.Errorf("state = %s, %v, want pending after a new request", v.State, err)
	}
}

func TestTheRuleIsAmongTheSettingsAndIsChecked(t *testing.T) {
	s, _, podcast, _, _ := keeping(t)
	keep(t, s, podcast, 10, true)
	p, err := s.GetPodcast(t.Context(), podcast)
	check(t, err)
	if p.KeepLast != 10 || !p.DeletePlayedOnly {
		t.Errorf("podcast = keep %d, played only %v, want 10 and true", p.KeepLast, p.DeletePlayedOnly)
	}
	for _, bad := range []int{-1, 1, 7, 1000} {
		if err := s.UpdateSettings(t.Context(), podcast, Settings{Mode: ModeAuto, MaxNewPerCheck: 3, KeepLast: bad}); !errors.Is(err, ErrInvalidSettings) {
			t.Errorf("KeepLast %d: error = %v, want ErrInvalidSettings", bad, err)
		}
	}
}

// The rule means what it says: a feed that no longer answers does not put it on hold.
func TestAFailingFeedDoesNotStopTheRule(t *testing.T) {
	s, _, podcast, id, now := keeping(t)
	keep(t, s, podcast, 3, false)
	check(t, s.MarkFetchFailed(t.Context(), podcast, "gone", now, day1))
	if got, want := removable(t, s, now), []int64{id[1], id[2], id[3]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want %v", got, want)
	}
	if ok, err := s.StillRemovable(t.Context(), id[1], "p/1.mp3", now, 24*time.Hour); err != nil || !ok {
		t.Errorf("StillRemovable() = %v, %v, want true", ok, err)
	}
}

// The episodes of a group that is not automatic are outside the rule: they do not go, and do not take the place of
// the copies the podcast keeps.
func TestAManualGroupDoesNotCountAmongTheCopiesKept(t *testing.T) {
	s, ctx, podcast, id, now := keeping(t)
	check(t, s.SetGroupsEnabled(ctx, podcast, true))
	groups, err := s.AddGroups(ctx, podcast, NewGroup{Name: "Six", Rule: Rule{Kind: RuleStarts, Value: "Épisode 6"}})
	check(t, err)
	manual := ModeManual
	check(t, s.SetGroupMode(ctx, groups[0].ID, &manual))
	keep(t, s, podcast, 3, false) // 5, 4 and 3
	if got, want := removable(t, s, now), []int64{id[1], id[2]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want %v", got, want)
	}
	for n, want := range map[int]bool{2: true, 3: false, 6: false} {
		if ok, err := s.StillRemovable(ctx, id[n], fmt.Sprintf("p/%d.mp3", n), now, 24*time.Hour); err != nil || ok != want {
			t.Errorf("StillRemovable(episode %d) = %v, %v, want %v", n, ok, err, want)
		}
	}
}

// Marking an episode as played by hand is a way to say that it can go.
func TestAnEpisodeMarkedAsPlayedByHandGoes(t *testing.T) {
	s, ctx, podcast, id, now := keeping(t)
	keep(t, s, podcast, 3, true)
	if _, err := s.BatchEpisodes(ctx, []int64{id[1]}, "mark_played", now); err != nil {
		t.Fatal(err)
	}
	if got, want := removable(t, s, now), []int64{id[1]}; !slices.Equal(got, want) {
		t.Errorf("removable = %v, want %v", got, want)
	}
}

// A page past the last one is empty, but there are still as many episodes.
func TestThePagePastTheLastOneTellsHowManyThereAre(t *testing.T) {
	s, ctx, podcast, _, _ := keeping(t)
	views, total, err := s.ListEpisodeViews(ctx, EpisodeFilter{PodcastID: podcast, Limit: 5, Offset: 100})
	if err != nil || len(views) != 0 || total != 6 {
		t.Errorf("ListEpisodeViews() = %d episodes, total %d, %v, want none and 6", len(views), total, err)
	}
}
