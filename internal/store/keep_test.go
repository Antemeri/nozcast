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
	list, err := s.RemovableAudio(t.Context(), now, 7*24*time.Hour)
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
	list, err := s.RemovableAudio(t.Context(), now, 7*24*time.Hour)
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

func TestAFileJustDownloadedStays(t *testing.T) {
	s, _, podcast, id, now := keeping(t)
	keep(t, s, podcast, 3, false)
	check(t, s.SaveDownload(t.Context(), Download{Episode: Episode{ID: id[1]}, Status: DownloadDone, BasePath: "p/1", AudioPath: "p/1.mp3", Size: 1000, CompletedAt: now.Add(-24 * time.Hour)}))
	if got := removable(t, s, now); slices.Contains(got, id[1]) {
		t.Errorf("removable = %v, want an episode downloaded yesterday to stay", got)
	}
	if got := removable(t, s, now.AddDate(0, 0, 7)); !slices.Contains(got, id[1]) {
		t.Errorf("removable = %v, want it once it is a week old", got)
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

func TestOnlyAFollowedPodcastInAutomaticModeWithAWorkingFeedLosesFiles(t *testing.T) {
	s, _, podcast, _, now := keeping(t)
	keep(t, s, podcast, 3, false)
	if len(removable(t, s, now)) == 0 {
		t.Fatal("the starting point must have something to remove")
	}

	check(t, s.MarkFetchFailed(t.Context(), podcast, "gone", now, day1))
	if got := removable(t, s, now); len(got) != 0 {
		t.Errorf("removable = %v, want none while the feed fails: the copies may be all that is left", got)
	}
	check(t, s.MarkFetched(t.Context(), podcast, "", "", now))
	if len(removable(t, s, now)) == 0 {
		t.Fatal("a good check must lift the protection")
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

func TestTheEffectOfARuleCanBeSeenBeforeItIsChosen(t *testing.T) {
	s, ctx, podcast, id, now := keeping(t)
	if _, err := s.SaveListening(ctx, Listening{EpisodeID: id[1], Played: true, UpdatedAt: day1}); err != nil {
		t.Fatal(err)
	}
	count, size, err := s.WouldRemove(t.Context(), podcast, 2, false, now)
	check(t, err)
	if count != 4 || size != 4000 {
		t.Errorf("WouldRemove(keep 2) = %d files, %d bytes, want 4 and 4000", count, size)
	}
	if count, size, err = s.WouldRemove(t.Context(), podcast, 2, true, now); err != nil || count != 1 || size != 1000 {
		t.Errorf("WouldRemove(keep 2, played only) = %d, %d, %v, want 1 and 1000", count, size, err)
	}
	if count, _, err = s.WouldRemove(t.Context(), podcast, 0, false, now); err != nil || count != 0 {
		t.Errorf("WouldRemove(keep all) = %d, %v, want 0", count, err)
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
