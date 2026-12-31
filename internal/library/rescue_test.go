package library

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/store"
)

const snapshot = `<rss version="2.0"><channel><title>Pod</title>
<item><title>Deux</title><guid>2</guid><pubDate>Thu, 17 Dec 2026 05:00:00 +0000</pubDate><enclosure url="https://h/2.mp3" type="audio/mpeg"/></item>
<item><title>Jamais archivé</title><guid>3</guid><enclosure url="https://h/3.mp3" type="audio/mpeg"/></item></channel></rss>`

// downloaded fills a downloads folder: episode 2 whole, 1 (gone from the feed) whole, 4 reserved without audio.
func downloaded(t *testing.T) *Library {
	t.Helper()
	l, _, _ := newLibrary(t)
	check(t, os.RemoveAll(l.Files.Path("pod")))
	check(t, l.Files.WritePodcast("pod-2", store.Podcast{Title: "Pod", FeedURL: "https://h/rss", Author: "A", Subscribed: true}))
	_, err := l.Files.SaveSnapshot("pod-2", []byte(snapshot), day)
	check(t, err)
	for _, id := range []string{"1", "2", "4"} {
		e := store.Episode{Identity: id, GUID: id, Title: "Épisode " + id, PublishedAt: day, EnclosureURL: "https://h/" + id + ".mp3", Description: "notes"}
		base, err := l.Files.Reserve("pod-2", e)
		check(t, err)
		if id != "4" {
			write(t, l, base+".mp3", []byte("audio"))
			check(t, l.Files.WriteEpisode(base, e, &downloads.AudioFile{File: filepath.Base(base) + ".mp3", Size: 5,
				SHA256: "6ed8919ce20490a5e3ad8630a4fab69475297abd07db73918dd5f36fcfaeb11b", DownloadedAt: day}, ""))
		}
	}
	return l
}

func emptyStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "new.db"))
	check(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRebuildFromTheDownloadsFolder(t *testing.T) {
	files := downloaded(t).Files
	write(t, &Library{Files: files}, "autre chose/notes.txt", []byte("x")) // not ours
	db := emptyStore(t)
	res, err := Rebuild(t.Context(), db, files, day)
	if err != nil || res.Podcasts != 1 || res.Downloaded != 2 || len(res.Problems) != 0 {
		t.Fatalf("Rebuild() = %+v, %v", res, err)
	}
	podcasts, err := db.ListPodcasts(t.Context())
	check(t, err)
	if len(podcasts) != 1 || podcasts[0].Slug != "pod-2" || podcasts[0].FeedURL != "https://h/rss" || podcasts[0].EpisodeCount != 4 {
		t.Fatalf("podcasts = %+v", podcasts)
	}
	episodes, _, err := db.ListEpisodeViews(t.Context(), store.EpisodeFilter{})
	check(t, err)
	states := map[string]store.EpisodeView{}
	for _, e := range episodes {
		states[e.Episode.Identity] = e
	}
	for id, want := range map[string]store.EpisodeState{"1": store.StateDownloaded, "2": store.StateDownloaded, "3": store.StateMissing, "4": store.StatePending} {
		if states[id].State != want {
			t.Errorf("episode %s is %s, want %s", id, states[id].State, want)
		}
	}
	if e := states["1"]; e.Episode.Description != "notes" || e.Size != 5 || e.SHA256 == "" || !e.CompletedAt.Equal(day) {
		t.Errorf("episode 1 = %+v", e)
	}
	if states["4"].BasePath == "" {
		t.Error("the place reserved for episode 4 is forgotten")
	}
	if _, err := Rebuild(t.Context(), db, files, day); err == nil {
		t.Error("a database in use was rebuilt")
	}
}

func TestRebuildDoesNotRequeuePurgedEpisodes(t *testing.T) {
	files := downloaded(t).Files
	// Purge episode 1 via RemoveAudio so its metadata records AudioRemovedAt.
	if err := files.RemoveAudio("pod-2/2026/2026-12-16 - Épisode 1", "pod-2/2026/2026-12-16 - Épisode 1.mp3", day); err != nil {
		t.Fatal(err)
	}
	db := emptyStore(t)
	res, err := Rebuild(t.Context(), db, files, day)
	if err != nil || res.Downloaded != 1 || len(res.Problems) != 0 {
		t.Fatalf("Rebuild() = %+v, %v", res, err)
	}
	episodes, _, err := db.ListEpisodeViews(t.Context(), store.EpisodeFilter{})
	check(t, err)
	for _, e := range episodes {
		if e.Episode.Identity == "1" && e.State != store.StateMissing {
			t.Errorf("purged episode 1 state = %s, want missing (not pending)", e.State)
		}
	}
}

func TestRebuildReportsWhatItCannotRead(t *testing.T) {
	l := downloaded(t)
	write(t, l, "pod-2/2026/casse.json", []byte("{"))
	write(t, l, "vide/podcast.json", []byte("{"))
	check(t, os.Remove(l.Files.Path("pod-2/2026/2026-12-16 - Épisode 1.mp3")))
	res, err := Rebuild(t.Context(), emptyStore(t), l.Files, day)
	if err != nil || res.Podcasts != 1 || res.Downloaded != 1 || len(res.Problems) != 3 {
		t.Errorf("Rebuild() = %+v, %v, want 3 problems", res, err)
	}
}

func TestCheckDownloads(t *testing.T) {
	files := downloaded(t).Files
	db := emptyStore(t)
	_, err := Rebuild(t.Context(), db, files, day)
	check(t, err)
	verify := func() (checked int, problems []Problem) {
		t.Helper()
		checked, problems, err := CheckDownloads(t.Context(), db, files, nil)
		check(t, err)
		return checked, problems
	}
	if checked, problems := verify(); checked != 2 || len(problems) != 0 {
		t.Errorf("sound downloads: %d, %v", checked, problems)
	}
	check(t, os.WriteFile(files.Path("pod-2/2026/2026-12-16 - Épisode 1.mp3"), []byte("audix"), 0o644))
	check(t, os.Remove(files.Path("pod-2/2026/2026-12-16 - Épisode 2.mp3")))
	_, problems := verify()
	if len(problems) != 2 || !strings.Contains(problems[0].Reason+problems[1].Reason, "missing") || !strings.Contains(problems[0].Reason+problems[1].Reason, "damaged") {
		t.Errorf("damaged downloads: %v", problems)
	}
}

func TestRebuildGivesBackHowEachPodcastIsFollowed(t *testing.T) {
	l, _, _ := newLibrary(t)
	check(t, os.RemoveAll(l.Files.Path("pod")))
	for slug, p := range map[string]store.Podcast{
		"followed": {Subscribed: true, DownloadMode: store.ModeManual},
		"left":     {Subscribed: false, DownloadMode: store.ModeAuto},
		"preview":  {Discovery: true, DownloadMode: store.ModeAuto},
	} {
		p.Title, p.FeedURL = slug, "https://h/"+slug
		check(t, l.Files.WritePodcast(slug, p))
	}
	// Written by an earlier version, which did not say: better not to download a whole podcast by mistake.
	write(t, l, "unknown/podcast.json", []byte(`{"title":"unknown","feed_url":"https://h/unknown"}`))

	db := emptyStore(t)
	if res, err := Rebuild(t.Context(), db, l.Files, day); err != nil || res.Podcasts != 4 || len(res.Problems) != 0 {
		t.Fatalf("Rebuild() = %+v, %v", res, err)
	}
	podcasts, err := db.ListPodcasts(t.Context())
	check(t, err)
	type followed struct {
		subscribed, preview bool
		mode                store.DownloadMode
	}
	got := map[string]followed{}
	for _, p := range podcasts {
		got[p.Title] = followed{p.Subscribed, p.Discovery, p.DownloadMode}
	}
	want := map[string]followed{
		"followed": {true, false, store.ModeManual},
		"left":     {false, false, store.ModeAuto},
		"preview":  {false, true, store.ModeAuto},
		"unknown":  {false, false, store.ModeAuto},
	}
	if !maps.Equal(got, want) {
		t.Errorf("podcasts = %+v, want %+v", got, want)
	}
}

func TestRebuildUsesTheLastFeedCopyThatCanBeRead(t *testing.T) {
	files := downloaded(t).Files
	write(t, &Library{Files: files}, "pod-2/feed-snapshots/2099-01-01T000000Z.xml.gz", []byte("cut short"))
	db := emptyStore(t)
	if _, err := Rebuild(t.Context(), db, files, day); err != nil {
		t.Fatal(err)
	}
	podcasts, err := db.ListPodcasts(t.Context())
	check(t, err)
	if podcasts[0].EpisodeCount != 4 {
		t.Errorf("%d episodes, want 4: one of them is only in the feed", podcasts[0].EpisodeCount)
	}
}

// podcast.json is only read again by Rebuild: it must follow what is chosen in the interface.
func TestTheDownloadsFolderFollowsTheChoicesOfTheOwner(t *testing.T) {
	l, _, _ := newLibrary(t)
	stored := func() store.Podcast {
		t.Helper()
		podcasts, problems, err := l.Files.Read()
		check(t, err)
		if len(podcasts) != 1 || len(problems) != 0 {
			t.Fatalf("%d podcasts in the folder, problems %v", len(podcasts), problems)
		}
		return podcasts[0].Podcast
	}
	p, err := l.DB.PodcastByFeedURL(t.Context(), "u")
	check(t, err)
	check(t, l.UpdateSettings(t.Context(), p.ID, store.Settings{Mode: store.ModeManual, MaxNewPerCheck: 3}))
	if got := stored(); !got.Subscribed || got.DownloadMode != store.ModeManual {
		t.Errorf("after the settings: subscribed %v, mode %s", got.Subscribed, got.DownloadMode)
	}
	check(t, l.Unsubscribe(t.Context(), p.ID))
	if got := stored(); got.Subscribed || got.DownloadMode != store.ModeManual {
		t.Errorf("after unsubscribing: subscribed %v, mode %s", got.Subscribed, got.DownloadMode)
	}

	// Without the disk of the downloads, the choice is still made.
	check(t, os.RemoveAll(l.Files.Path("")))
	check(t, l.UpdateSettings(t.Context(), p.ID, store.Settings{Mode: store.ModeStream, MaxNewPerCheck: 3}))
	if _, err := os.Stat(l.Files.Path("pod")); err == nil {
		t.Error("a folder was made where the downloads disk is not mounted")
	}
}

// addCopy writes an episode with its audio in the folder of the podcast of downloaded.
func addCopy(t *testing.T, l *Library, e store.Episode) (audio string) {
	t.Helper()
	base, err := l.Files.Reserve("pod-2", e)
	check(t, err)
	write(t, l, base+".mp3", []byte("audio"))
	check(t, l.Files.WriteEpisode(base, e, &downloads.AudioFile{File: filepath.Base(base) + ".mp3", Size: 5, SHA256: "x", DownloadedAt: day}, ""))
	return base + ".mp3"
}

// The file on the disk keeps the GUID the episode had when it was downloaded; the feed may have given it another one since.
func TestRebuildRecognisesAnEpisodeWhoseGUIDChanged(t *testing.T) {
	l, _, _ := newLibrary(t)
	check(t, os.RemoveAll(l.Files.Path("pod")))
	check(t, l.Files.WritePodcast("pod-2", store.Podcast{Title: "Pod", FeedURL: "https://h/rss", Subscribed: true}))
	_, err := l.Files.SaveSnapshot("pod-2", []byte(snapshot), day)
	check(t, err)
	published := time.Date(2026, 12, 17, 5, 0, 0, 0, time.UTC)
	audio := addCopy(t, l, store.Episode{Identity: "old", GUID: "old", Title: "Deux", PublishedAt: published, EnclosureURL: "https://h/2.mp3"})

	db := emptyStore(t)
	res, err := Rebuild(t.Context(), db, l.Files, day)
	if err != nil || res.Episodes != 2 || res.Downloaded != 1 || len(res.Problems) != 0 {
		t.Fatalf("Rebuild() = %+v, %v, want the two episodes of the feed, one of them downloaded", res, err)
	}
	episodes, _, err := db.ListEpisodeViews(t.Context(), store.EpisodeFilter{State: store.StateDownloaded})
	check(t, err)
	if len(episodes) != 1 || episodes[0].Episode.Identity != "2" || episodes[0].AudioPath != audio {
		t.Errorf("downloaded = %+v, want episode 2 with the file on the disk", episodes)
	}
}

// A feed that gives the GUID of an old episode to a new one must not give it its file too.
func TestRebuildDoesNotMixTwoEpisodesOfTheSameGUID(t *testing.T) {
	l, _, _ := newLibrary(t)
	check(t, os.RemoveAll(l.Files.Path("pod")))
	check(t, l.Files.WritePodcast("pod-2", store.Podcast{Title: "Pod", FeedURL: "https://h/rss", Subscribed: true}))
	_, err := l.Files.SaveSnapshot("pod-2", []byte(snapshot), day)
	check(t, err)
	addCopy(t, l, store.Episode{Identity: "2", GUID: "2", Title: "Tout autre chose", PublishedAt: day.AddDate(-1, 0, 0), EnclosureURL: "https://h/autre.mp3"})

	db := emptyStore(t)
	if _, err := Rebuild(t.Context(), db, l.Files, day); err != nil {
		t.Fatal(err)
	}
	episodes, _, err := db.ListEpisodeViews(t.Context(), store.EpisodeFilter{State: store.StateDownloaded})
	check(t, err)
	if len(episodes) != 1 || episodes[0].Episode.Title != "Tout autre chose" {
		t.Errorf("downloaded = %+v, want the old episode only", episodes)
	}
}
