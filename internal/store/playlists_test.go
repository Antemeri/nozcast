package store

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func ids(views []EpisodeView) []int64 {
	var got []int64
	for _, v := range views {
		got = append(got, v.Episode.ID)
	}
	return got
}

func TestAPlaylistHasANameOfItsOwner(t *testing.T) {
	s := openTemp(t)
	_, alice := newUser(t, s, "alice", true)
	_, bob := newUser(t, s, "bob", false)

	p, err := s.CreatePlaylist(alice, "  Route des vacances ")
	check(t, err)
	if p.Name != "Route des vacances" || p.ID == 0 {
		t.Fatalf("playlist = %+v, want a trimmed name and an ID", p)
	}
	for _, bad := range []string{"", "   ", string(make([]rune, 61))} {
		if _, err := s.CreatePlaylist(alice, bad); !errors.Is(err, ErrPlaylistName) {
			t.Errorf("CreatePlaylist(%q) error = %v, want ErrPlaylistName", bad, err)
		}
	}
	if _, err := s.CreatePlaylist(alice, "route des VACANCES"); !errors.Is(err, ErrPlaylistName) {
		t.Errorf("same name with another case: error = %v, want ErrPlaylistName", err)
	}
	if _, err := s.CreatePlaylist(bob, "Route des vacances"); err != nil {
		t.Errorf("another person may use the same name: %v", err)
	}
	if _, err := s.CreatePlaylist(t.Context(), "Sans compte"); !errors.Is(err, ErrNoUser) {
		t.Errorf("no user: error = %v, want ErrNoUser", err)
	}

	mine, err := s.ListPlaylists(alice)
	check(t, err)
	if len(mine) != 1 || mine[0].Name != "Route des vacances" {
		t.Errorf("alice sees %+v, want only her own", mine)
	}
	if _, err := s.GetPlaylist(bob, p.ID); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("bob opens alice's playlist: error = %v, want ErrPlaylistNotFound", err)
	}
}

func TestEpisodesStayInTheOrderTheyWereAdded(t *testing.T) {
	s, _, eps := library(t)
	_, alice := newUser(t, s, "alice", true)
	p, err := s.CreatePlaylist(alice, "Soirée")
	check(t, err)

	for _, id := range []int64{eps[3], eps[1], eps[4], eps[1]} { // the last one is already there
		check(t, s.AddToPlaylist(alice, p.ID, id))
	}
	views, total, err := s.ListEpisodeViews(alice, EpisodeFilter{Playlist: p.ID})
	check(t, err)
	if want := []int64{eps[3], eps[1], eps[4]}; !slices.Equal(ids(views), want) || total != 3 {
		t.Errorf("playlist = %v (%d), want %v", ids(views), total, want)
	}
	if err := s.AddToPlaylist(alice, p.ID, 9999); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
	if err := s.AddToPlaylist(alice, 9999, eps[1]); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("unknown playlist: error = %v, want ErrPlaylistNotFound", err)
	}
	list, err := s.ListPlaylists(alice)
	check(t, err)
	if len(list) != 1 || list[0].Episodes != 3 {
		t.Errorf("list = %+v, want one playlist of 3 episodes", list)
	}
}

func TestAPlaylistIsReorderedAndEmptied(t *testing.T) {
	s, _, eps := library(t)
	_, alice := newUser(t, s, "alice", true)
	p, err := s.CreatePlaylist(alice, "Ordre")
	check(t, err)
	for _, id := range []int64{eps[1], eps[2], eps[3]} {
		check(t, s.AddToPlaylist(alice, p.ID, id))
	}

	check(t, s.ReplacePlaylist(alice, p.ID, []int64{eps[3], eps[1]})) // reorders and drops eps[2]
	views, _, err := s.ListEpisodeViews(alice, EpisodeFilter{Playlist: p.ID})
	check(t, err)
	if want := []int64{eps[3], eps[1]}; !slices.Equal(ids(views), want) {
		t.Errorf("after replace = %v, want %v", ids(views), want)
	}
	if err := s.ReplacePlaylist(alice, p.ID, []int64{eps[1], 9999}); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("replace with an unknown episode: error = %v", err)
	}
	views, _, _ = s.ListEpisodeViews(alice, EpisodeFilter{Playlist: p.ID})
	if len(views) != 2 {
		t.Errorf("a refused replace changed the playlist: %v", ids(views))
	}

	check(t, s.RemoveFromPlaylist(alice, p.ID, eps[3]))
	views, _, _ = s.ListEpisodeViews(alice, EpisodeFilter{Playlist: p.ID})
	if want := []int64{eps[1]}; !slices.Equal(ids(views), want) {
		t.Errorf("after remove = %v, want %v", ids(views), want)
	}
}

func TestAnEpisodeMovesInAPlaylist(t *testing.T) {
	s, _, eps := library(t)
	_, alice := newUser(t, s, "alice", true)
	_, bob := newUser(t, s, "bob", false)
	p, err := s.CreatePlaylist(alice, "Soirée")
	check(t, err)
	other, err := s.CreatePlaylist(alice, "Matin")
	check(t, err)
	order := []int64{eps[1], eps[2], eps[3]}
	check(t, s.ReplacePlaylist(alice, p.ID, order))
	check(t, s.ReplacePlaylist(alice, other.ID, order))
	expect := func(step string, playlist int64, want ...int64) {
		t.Helper()
		views, _, err := s.ListEpisodeViews(alice, EpisodeFilter{Playlist: playlist})
		check(t, err)
		if got := ids(views); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", step, got, want)
		}
	}
	check(t, s.MoveInPlaylist(alice, p.ID, eps[3], eps[1]))
	expect("to the start", p.ID, eps[3], eps[1], eps[2])
	check(t, s.MoveInPlaylist(alice, p.ID, eps[3], 0))
	expect("to the end", p.ID, eps[1], eps[2], eps[3])
	expect("the other playlist", other.ID, order...)
	if err := s.MoveInPlaylist(bob, p.ID, eps[3], eps[1]); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("bob moves an episode of alice: error = %v, want ErrPlaylistNotFound", err)
	}
	expect("after bob", p.ID, eps[1], eps[2], eps[3])
}

func TestSomeoneElsesPlaylistShowsNothing(t *testing.T) {
	s, _, eps := library(t)
	_, alice := newUser(t, s, "alice", true)
	_, bob := newUser(t, s, "bob", false)
	p, err := s.CreatePlaylist(alice, "Privée")
	check(t, err)
	check(t, s.AddToPlaylist(alice, p.ID, eps[1]))

	views, _, err := s.ListEpisodeViews(bob, EpisodeFilter{Playlist: p.ID})
	if err != nil || len(views) != 0 {
		t.Errorf("bob lists alice's playlist: %v, %v, want nothing", ids(views), err)
	}
	if err := s.AddToPlaylist(bob, p.ID, eps[2]); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("bob adds to alice's playlist: error = %v", err)
	}
	if err := s.DeletePlaylist(bob, p.ID); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("bob deletes alice's playlist: error = %v", err)
	}
	if err := s.RenamePlaylist(bob, p.ID, "Volée"); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("bob renames alice's playlist: error = %v", err)
	}
}

func TestRenamingAndDeletingAPlaylistKeepsTheEpisodes(t *testing.T) {
	s, _, eps := library(t)
	_, alice := newUser(t, s, "alice", true)
	p, err := s.CreatePlaylist(alice, "Avant")
	check(t, err)
	other, err := s.CreatePlaylist(alice, "Autre")
	check(t, err)
	check(t, s.AddToPlaylist(alice, p.ID, eps[1]))

	check(t, s.RenamePlaylist(alice, p.ID, "Après"))
	if got, err := s.GetPlaylist(alice, p.ID); err != nil || got.Name != "Après" {
		t.Errorf("renamed = %+v, %v", got, err)
	}
	if err := s.RenamePlaylist(alice, p.ID, "autre"); !errors.Is(err, ErrPlaylistName) {
		t.Errorf("rename to a name in use: error = %v, want ErrPlaylistName", err)
	}
	if err := s.RenamePlaylist(alice, p.ID, "Après"); err != nil {
		t.Errorf("rename to its own name: %v", err)
	}

	check(t, s.DeletePlaylist(alice, p.ID))
	if _, err := s.GetPlaylist(alice, p.ID); !errors.Is(err, ErrPlaylistNotFound) {
		t.Errorf("deleted playlist: error = %v", err)
	}
	if _, err := s.EpisodeView(alice, eps[1]); err != nil {
		t.Errorf("the episode is gone with its playlist: %v", err)
	}
	if _, err := s.GetPlaylist(alice, other.ID); err != nil {
		t.Errorf("another playlist was deleted too: %v", err)
	}
}

func TestAPreviewInAPlaylistIsNotAbandoned(t *testing.T) {
	s, _, _ := library(t)
	_, alice := newUser(t, s, "alice", true)
	idle, _ := openedAt(t, s, "https://idle.example", day1)
	kept, keptEp := openedAt(t, s, "https://kept.example", day1)
	p, err := s.CreatePlaylist(alice, "À garder")
	check(t, err)
	check(t, s.AddToPlaylist(alice, p.ID, keptEp))

	got, err := s.AbandonedPreviews(t.Context(), day1.AddDate(0, 0, 1))
	check(t, err)
	if len(got) != 1 || got[0].ID != idle {
		t.Errorf("abandoned = %v, want only %d, not %d which is in a playlist", got, idle, kept)
	}
}

// The library hides the podcasts that are only a preview, but not the episodes chosen for a playlist: one that is
// hidden would be lost as soon as the playlist is saved in another order.
func TestAPlaylistShowsTheEpisodesOfAPreview(t *testing.T) {
	s := openTemp(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	_, ctx := newUser(t, s, "alice", true)
	a := save(t, s, Podcast{FeedURL: "https://e.org/a", Title: "Followed"}, now, Episode{Identity: "a", Title: "A", PublishedAt: now, EnclosureURL: "https://e.org/a.mp3"})
	b := save(t, s, Podcast{FeedURL: "https://e.org/b", Title: "Preview", Discovery: true}, now, Episode{Identity: "b", Title: "B", PublishedAt: now, EnclosureURL: "https://e.org/b.mp3"})
	want := []int64{episodes(t, s, a.PodcastID)[0].ID, episodes(t, s, b.PodcastID)[0].ID}
	list, err := s.CreatePlaylist(ctx, "Evening")
	check(t, err)
	for _, id := range want {
		check(t, s.AddToPlaylist(ctx, list.ID, id))
	}
	views, total, err := s.ListEpisodeViews(ctx, EpisodeFilter{Playlist: list.ID})
	check(t, err)
	if got := ids(views); !slices.Equal(got, want) || total != 2 {
		t.Errorf("episodes = %v (total %d), want %v", got, total, want)
	}
}
