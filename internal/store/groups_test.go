package store

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// groupsFixture saves a podcast whose episodes follow the patterns of pharesTitles, newest first
// in the order of the list.
func groupsFixture(t *testing.T, s *Store) int64 {
	t.Helper()
	var eps []Episode
	for i, title := range pharesTitles() {
		eps = append(eps, Episode{Identity: title, Title: title, EnclosureURL: "https://radio.example/" + title,
			PublishedAt: day2.Add(-time.Duration(i) * time.Hour)})
	}
	return save(t, s, Podcast{FeedURL: "https://radio.example/rss", Title: "L'Heure du Phare"}, day2, eps...).PodcastID
}

// acceptAll turns what the analysis proposes into groups, as the owner does by ticking every box.
func acceptAll(t *testing.T, s *Store, podcastID int64) []Group {
	t.Helper()
	proposals, err := s.AnalyzeGroups(t.Context(), podcastID)
	if err != nil {
		t.Fatalf("AnalyzeGroups() error = %v", err)
	}
	var wanted []NewGroup
	for _, p := range proposals {
		wanted = append(wanted, NewGroup{Name: p.Name, Rule: p.Rule})
	}
	if _, err := s.AddGroups(t.Context(), podcastID, wanted...); err != nil {
		t.Fatalf("AddGroups() error = %v", err)
	}
	groups, err := s.ListGroups(t.Context(), podcastID)
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

func groupNamed(t *testing.T, groups []Group, name string) Group {
	t.Helper()
	for _, g := range groups {
		if g.Name == name {
			return g
		}
	}
	t.Fatalf("no group named %q in %v", name, groups)
	return Group{}
}

func TestGroupsAreOffUntilTheOwnerTurnsThemOn(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	p, err := s.GetPodcast(t.Context(), id)
	if err != nil || p.GroupsEnabled {
		t.Fatalf("a new podcast: GroupsEnabled = %v, %v, want false", p.GroupsEnabled, err)
	}
	// Groups made while the option is off do not sort anything.
	acceptAll(t, s, id)
	views, _, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id})
	for _, v := range views {
		if v.GroupID != 0 {
			t.Fatalf("episode %q is in group %d while the option is off", v.Episode.Title, v.GroupID)
		}
	}
	if err := s.SetGroupsEnabled(t.Context(), id, true); err != nil {
		t.Fatal(err)
	}
	if p, _ = s.GetPodcast(t.Context(), id); !p.GroupsEnabled {
		t.Error("GroupsEnabled = false after turning it on")
	}
	if err := s.SetGroupsEnabled(t.Context(), 999, true); !errors.Is(err, ErrPodcastNotFound) {
		t.Errorf("SetGroupsEnabled() of an unknown podcast = %v, want ErrPodcastNotFound", err)
	}
}

func TestGroupsSortTheEpisodes(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	if err := s.SetGroupsEnabled(t.Context(), id, true); err != nil {
		t.Fatal(err)
	}
	groups := acceptAll(t, s, id)

	veillee := groupNamed(t, groups, "Veillée")
	if veillee.Episodes != 7 {
		t.Errorf("Veillée has %d episodes, want 7", veillee.Episodes)
	}
	views, total, err := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: veillee.ID})
	if err != nil || total != 7 {
		t.Fatalf("the group's episodes: %d, %v, want 7", total, err)
	}
	for _, v := range views {
		if v.GroupID != veillee.ID || v.GroupName != "Veillée" {
			t.Errorf("episode %q is in group %d %q, want Veillée", v.Episode.Title, v.GroupID, v.GroupName)
		}
	}
	// The other group of the same podcast does not leak in.
	others, total, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: NoGroup})
	if total != 8 { // the two series of 4 that make no group
		t.Errorf("episodes in no group = %d (%v), want 8", total, titles(others))
	}
	if all, total, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id}); total != len(pharesTitles()) || len(all) != total {
		t.Errorf("without a group asked: %d episodes, want all %d", total, len(pharesTitles()))
	}
}

func TestTheFirstGroupThatMatchesTakesTheEpisode(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	_ = s.SetGroupsEnabled(t.Context(), id, true)
	_, err := s.AddGroups(t.Context(), id,
		NewGroup{Name: "Veillées", Rule: Rule{RuleBefore, "Veillée"}},
		NewGroup{Name: "Tout ce qui commence par Veillée", Rule: Rule{RuleStarts, "Veillée"}})
	if err != nil {
		t.Fatal(err)
	}
	groups, _ := s.ListGroups(t.Context(), id)
	if got := groupNamed(t, groups, "Veillées").Episodes; got != 7 {
		t.Errorf("first group has %d episodes, want 7", got)
	}
	if got := groupNamed(t, groups, "Tout ce qui commence par Veillée").Episodes; got != 0 {
		t.Errorf("second group has %d episodes, want 0: an episode is in one group only", got)
	}
}

func TestTurningGroupsOffUngroupsTheEpisodesAndKeepsTheGroups(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	_ = s.SetGroupsEnabled(t.Context(), id, true)
	acceptAll(t, s, id)

	if err := s.SetGroupsEnabled(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}
	groups, _ := s.ListGroups(t.Context(), id)
	if len(groups) != 4 {
		t.Fatalf("%d groups after turning the option off, want the 4 kept", len(groups))
	}
	if _, total, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: groups[0].ID}); total != 0 {
		t.Errorf("%d episodes in a group while the option is off", total)
	}
	if err := s.SetGroupsEnabled(t.Context(), id, true); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: groups[0].ID}); total == 0 {
		t.Error("turning the option on again does not sort the episodes")
	}
}

func TestDeletingAGroupDeletesNoEpisode(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	_ = s.SetGroupsEnabled(t.Context(), id, true)
	veillee := groupNamed(t, acceptAll(t, s, id), "Veillée")

	if err := s.DeleteGroup(t.Context(), veillee.ID); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id}); total != len(pharesTitles()) {
		t.Errorf("%d episodes after deleting a group, want all %d", total, len(pharesTitles()))
	}
	if _, total, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: NoGroup}); total != 8+7 {
		t.Errorf("%d episodes in no group, want the 7 of the deleted group and the 8 others", total)
	}
	if err := s.DeleteGroup(t.Context(), veillee.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Errorf("DeleteGroup() twice = %v, want ErrGroupNotFound", err)
	}
	// The analysis proposes it again, as nothing covers it any more.
	proposals, _ := s.AnalyzeGroups(t.Context(), id)
	if _, ok := proposalFor(proposals, RuleBefore); !ok {
		t.Errorf("AnalyzeGroups() = %v, want Veillée proposed again", proposals)
	}
}

func TestGroupNamesAndRulesAreChecked(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	rule := Rule{RuleBefore, "Veillée"}
	if _, err := s.AddGroups(t.Context(), id, NewGroup{Name: "Veillées", Rule: rule}); err != nil {
		t.Fatal(err)
	}
	for name, g := range map[string]NewGroup{
		"empty name":   {Name: "  ", Rule: Rule{RuleBracket, "Marée"}},
		"taken name":   {Name: "VEILLÉES", Rule: Rule{RuleBracket, "Marée"}},
		"same rule":    {Name: "Autre nom", Rule: Rule{RuleBefore, "veillee"}},
		"invalid rule": {Name: "Vide", Rule: Rule{RuleBracket, ""}},
	} {
		if _, err := s.AddGroups(t.Context(), id, g); !errors.Is(err, ErrInvalidGroup) {
			t.Errorf("%s: AddGroups() = %v, want ErrInvalidGroup", name, err)
		}
	}
	if groups, _ := s.ListGroups(t.Context(), id); len(groups) != 1 {
		t.Errorf("%d groups after refused ones, want 1", len(groups))
	}

	// All or nothing: a bad group in the list creates none of the others.
	_, err := s.AddGroups(t.Context(), id, NewGroup{Name: "Bon", Rule: Rule{RuleBracket, "Marée"}}, NewGroup{Name: "", Rule: Rule{RuleBracket, "Autre"}})
	if !errors.Is(err, ErrInvalidGroup) {
		t.Fatalf("AddGroups() = %v, want ErrInvalidGroup", err)
	}
	if groups, _ := s.ListGroups(t.Context(), id); len(groups) != 1 {
		t.Errorf("%d groups after a refused list, want 1", len(groups))
	}

	g := groupNamed(t, mustGroups(t, s, id), "Veillées")
	if err := s.RenameGroup(t.Context(), g.ID, "Les veillées"); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameGroup(t.Context(), g.ID, " "); !errors.Is(err, ErrInvalidGroup) {
		t.Errorf("RenameGroup(empty) = %v, want ErrInvalidGroup", err)
	}
	if err := s.RenameGroup(t.Context(), 999, "x"); !errors.Is(err, ErrGroupNotFound) {
		t.Errorf("RenameGroup(unknown) = %v, want ErrGroupNotFound", err)
	}
	got, err := s.GetGroup(t.Context(), g.ID)
	if err != nil || got.Name != "Les veillées" || got.PodcastID != id {
		t.Errorf("GetGroup() = %+v, %v, want the renamed group", got, err)
	}
}

func mustGroups(t *testing.T, s *Store, podcastID int64) []Group {
	t.Helper()
	groups, err := s.ListGroups(t.Context(), podcastID)
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

func TestNewEpisodesJoinTheirGroup(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	_ = s.SetGroupsEnabled(t.Context(), id, true)
	acceptAll(t, s, id)

	res := save(t, s, Podcast{FeedURL: "https://radio.example/rss", Title: "L'Heure du Phare"}, day2.Add(time.Hour),
		Episode{Identity: "new1", Title: "Veillée : un nouveau sujet", EnclosureURL: "https://radio.example/n1", PublishedAt: day2.Add(time.Hour)},
		Episode{Identity: "new2", Title: "Rien à voir", EnclosureURL: "https://radio.example/n2", PublishedAt: day2.Add(time.Hour)})
	if len(res.AddedIDs) != 2 {
		t.Fatalf("AddedIDs = %v, want 2 new episodes", res.AddedIDs)
	}
	groupOf := map[string]string{}
	for _, id := range res.AddedIDs {
		v, err := s.EpisodeView(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		groupOf[v.Episode.Title] = v.GroupName
	}
	if groupOf["Veillée : un nouveau sujet"] != "Veillée" || groupOf["Rien à voir"] != "" {
		t.Errorf("groups of the new episodes = %v, want the first in Veillée and the second in none", groupOf)
	}
}

func TestGroupModeOverridesTheModeOfThePodcast(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	_ = s.SetGroupsEnabled(t.Context(), id, true)
	groups := acceptAll(t, s, id)
	veillee, maree := groupNamed(t, groups, "Veillée"), groupNamed(t, groups, "Marée")

	// A group that follows its podcast changes nothing.
	if veillee.Mode != nil {
		t.Fatalf("a new group has the mode %v, want to follow the podcast", *veillee.Mode)
	}
	idsOf := func(groupID int64) []int64 {
		views, _, err := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: groupID})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, v := range views {
			ids = append(ids, v.Episode.ID)
		}
		return ids
	}
	canDownload := func(groupID int64) bool {
		views, _, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: groupID})
		return views[0].CanDownload
	}
	veilleeIDs, mareeIDs, otherIDs := idsOf(veillee.ID), idsOf(maree.ID), idsOf(NoGroup)
	everyID := slices.Concat(veilleeIDs, mareeIDs, otherIDs)

	// A podcast in manual mode, with one group that downloads by itself.
	settings := Settings{Mode: ModeManual, MaxNewPerCheck: 3}
	if err := s.UpdateSettings(t.Context(), id, settings); err != nil {
		t.Fatal(err)
	}
	auto := ModeAuto
	if err := s.SetGroupMode(t.Context(), veillee.ID, &auto); err != nil {
		t.Fatal(err)
	}
	got, err := s.AutoEpisodes(t.Context(), everyID)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Compare(sorted(got), sorted(veilleeIDs)) != 0 {
		t.Errorf("AutoEpisodes() = %v, want only the episodes of the automatic group %v", got, veilleeIDs)
	}
	if !canDownload(veillee.ID) || !canDownload(NoGroup) {
		t.Error("in a manual podcast, every episode can be downloaded")
	}

	// A podcast in automatic mode, with one group that is only streamed.
	settings.Mode = ModeAuto
	if err := s.UpdateSettings(t.Context(), id, settings); err != nil {
		t.Fatal(err)
	}
	stream := ModeStream
	if err := s.SetGroupMode(t.Context(), veillee.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGroupMode(t.Context(), maree.ID, &stream); err != nil {
		t.Fatal(err)
	}
	got, _ = s.AutoEpisodes(t.Context(), everyID)
	if want := slices.Concat(veilleeIDs, otherIDs); slices.Compare(sorted(got), sorted(want)) != 0 {
		t.Errorf("AutoEpisodes() = %v, want all but the streamed group", got)
	}
	if canDownload(maree.ID) || !canDownload(veillee.ID) {
		t.Error("an episode of a streamed group can be downloaded, or another one cannot")
	}

	// What was queued before stays in the queue but is not due, and is not counted as waiting.
	if err := s.QueueDownloads(t.Context(), slices.Concat(mareeIDs, veilleeIDs)...); err != nil {
		t.Fatal(err)
	}
	due, err := s.DueDownloads(t.Context(), 100, day2.Add(time.Hour))
	if err != nil || len(due) != len(veilleeIDs) {
		t.Errorf("DueDownloads() = %d, %v, want only the %d episodes of the group that downloads", len(due), err, len(veilleeIDs))
	}
	stats, _ := s.PodcastStats(t.Context())
	if got := stats[id].Pending; got != len(veilleeIDs) {
		t.Errorf("Pending = %d, want %d", got, len(veilleeIDs))
	}
	views, _, _ := s.ListEpisodeViews(t.Context(), EpisodeFilter{PodcastID: id, Group: maree.ID})
	if views[0].State != StateMissing {
		t.Errorf("an episode of the streamed group is %s, want missing", views[0].State)
	}

	if err := s.SetGroupMode(t.Context(), maree.ID, new(DownloadMode("bizarre"))); !errors.Is(err, ErrInvalidSettings) {
		t.Errorf("SetGroupMode(bizarre) = %v, want ErrInvalidSettings", err)
	}
	if err := s.SetGroupMode(t.Context(), 999, nil); !errors.Is(err, ErrGroupNotFound) {
		t.Errorf("SetGroupMode(unknown) = %v, want ErrGroupNotFound", err)
	}
}

func sorted(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}

func TestMigrationLeavesEveryPodcastWithoutGroups(t *testing.T) {
	s := openTemp(t)
	id := groupsFixture(t, s)
	if groups, err := s.ListGroups(t.Context(), id); err != nil || len(groups) != 0 {
		t.Errorf("ListGroups() = %v, %v, want none", groups, err)
	}
	if got, err := s.AutoEpisodes(t.Context(), nil); err != nil || len(got) != 0 {
		t.Errorf("AutoEpisodes(nothing) = %v, %v", got, err)
	}
}
