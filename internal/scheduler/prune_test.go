package scheduler

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// copies saves a followed podcast of n episodes, the first the oldest, each with an audio file downloaded
// 30 days before the clock, and returns the podcast and the paths of the audio files, oldest first.
func (f *fixture) copies(n int) (podcast int64, audio []string) {
	f.t.Helper()
	var eps []store.Episode
	for i := range n {
		eps = append(eps, store.Episode{Identity: fmt.Sprint(i), Title: fmt.Sprintf("Episode %d", i), PublishedAt: start.AddDate(0, 0, i-100), EnclosureURL: "https://x.example/a.mp3"})
	}
	res, err := f.db.SavePodcast(f.t.Context(), store.Podcast{FeedURL: f.host + "/copies", Title: "Pod"}, eps, start)
	if err != nil {
		f.t.Fatal(err)
	}
	list, err := f.db.ListEpisodes(f.t.Context(), res.PodcastID)
	if err != nil {
		f.t.Fatal(err)
	}
	for i := range list {
		e := list[len(list)-1-i] // ListEpisodes is newest first
		base, err := f.files.Reserve("pod", e)
		if err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(f.files.Path(base+".mp3"), []byte("audio"), 0o644); err != nil {
			f.t.Fatal(err)
		}
		err = f.db.SaveDownload(f.t.Context(), store.Download{Episode: e, Status: store.DownloadDone, BasePath: base, AudioPath: base + ".mp3", Size: 5, CompletedAt: start.AddDate(0, 0, -30)})
		if err != nil {
			f.t.Fatal(err)
		}
		audio = append(audio, base+".mp3")
	}
	return res.PodcastID, audio
}

func (f *fixture) keepLast(podcast int64, n int) {
	f.t.Helper()
	p := f.podcast(podcast)
	err := f.db.UpdateSettings(f.t.Context(), podcast, store.Settings{Mode: p.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, KeepLast: n})
	if err != nil {
		f.t.Fatal(err)
	}
}

func present(f *fixture, audio []string) (gone []int) {
	for i, a := range audio {
		if _, err := os.Stat(f.files.Path(a)); err != nil {
			gone = append(gone, i)
		}
	}
	return gone
}

func TestPruneRemovesTheOldestCopiesBeyondTheRule(t *testing.T) {
	f := newFixture(t)
	podcast, audio := f.copies(5)
	f.keepLast(podcast, 3)

	n, err := f.Prune(t.Context())
	if err != nil || n != 2 {
		t.Fatalf("Prune() = %d, %v, want 2 files removed", n, err)
	}
	if gone := present(f, audio); fmt.Sprint(gone) != "[0 1]" {
		t.Errorf("files gone = %v, want the two oldest", gone)
	}
	for _, e := range []int{0, 1} {
		if _, err := os.Stat(f.files.Path(strings.TrimSuffix(audio[e], ".mp3") + ".json")); err != nil {
			t.Errorf("the metadata of episode %d must stay: %v", e, err)
		}
	}
	if !strings.Contains(f.log.String(), "audio removed") || strings.Contains(f.log.String(), f.host) {
		t.Errorf("log = %s, want one line per file, without any address", f.log.String())
	}
	if n, err := f.Prune(t.Context()); err != nil || n != 0 {
		t.Errorf("a second Prune() = %d, %v, want nothing more", n, err)
	}
	eps, err := f.db.ListEpisodes(t.Context(), podcast)
	if err != nil || len(eps) != 5 {
		t.Errorf("episodes = %d, %v, want all five: only the audio goes", len(eps), err)
	}
}

func TestPruneNeedsTheDownloadsFolder(t *testing.T) {
	f := newFixture(t)
	podcast, audio := f.copies(5)
	f.keepLast(podcast, 3)
	if err := os.Remove(f.files.Path(".nozcast-downloads")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Prune(t.Context()); err == nil {
		t.Error("Prune() = nil, want an error: without the marker the disk may not be the right one")
	}
	if gone := present(f, audio); len(gone) != 0 {
		t.Errorf("files gone = %v, want none", gone)
	}
}

func TestPruneForgetsAFileThatIsAlreadyGone(t *testing.T) {
	f := newFixture(t)
	podcast, audio := f.copies(4)
	f.keepLast(podcast, 3)
	if err := os.Remove(f.files.Path(audio[0])); err != nil {
		t.Fatal(err)
	}
	if n, err := f.Prune(t.Context()); err != nil || n != 1 {
		t.Fatalf("Prune() = %d, %v, want 1", n, err)
	}
	list, err := f.db.ListEpisodes(t.Context(), podcast)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := f.db.EpisodeView(t.Context(), list[len(list)-1].ID); err != nil || v.State != store.StateMissing {
		t.Errorf("state = %v, %v, want missing", v.State, err)
	}
}

func TestPruneIsHourly(t *testing.T) {
	f := newFixture(t)
	if !f.pruneDue(start) {
		t.Fatal("the first time, it is due")
	}
	if f.pruneDue(start.Add(10 * time.Minute)) {
		t.Error("ten minutes later, it is not")
	}
	if !f.pruneDue(start.Add(time.Hour)) {
		t.Error("an hour later, it is")
	}
}

// An old episode downloaded on purpose would otherwise be gone within the hour.
func TestPruneLeavesACopyForADay(t *testing.T) {
	f := newFixture(t)
	podcast, audio := f.copies(4)
	f.keepLast(podcast, 3)
	f.clock = start.AddDate(0, 0, -30).Add(23 * time.Hour)
	if n, err := f.Prune(t.Context()); err != nil || n != 0 {
		t.Fatalf("Prune() after 23 hours = %d, %v, want 0", n, err)
	}
	f.clock = f.clock.Add(time.Hour)
	if n, err := f.Prune(t.Context()); err != nil || n != 1 {
		t.Errorf("Prune() after a day = %d, %v, want 1", n, err)
	}
	if gone := present(f, audio); fmt.Sprint(gone) != "[0]" {
		t.Errorf("files gone = %v, want the oldest", gone)
	}
}

// The disk may go away while the files are being removed: what cannot be seen any more is not forgotten.
func TestPruneStopsWhenTheDiskGoesAway(t *testing.T) {
	f := newFixture(t)
	podcast, audio := f.copies(5)
	f.keepLast(podcast, 3)
	root := f.files.Path("")
	f.now = func() time.Time { // asked for once the disk was checked
		if err := os.Rename(root, root+"-away"); err == nil {
			os.Mkdir(root, 0o755)
		}
		return f.clock
	}
	if n, err := f.Prune(t.Context()); err == nil || n != 0 {
		t.Errorf("Prune() = %d, %v, want an error and nothing counted", n, err)
	}
	list, _, err := f.db.ListEpisodeViews(t.Context(), store.EpisodeFilter{PodcastID: podcast, State: store.StateDownloaded})
	if err != nil || len(list) != len(audio) {
		t.Errorf("%d copies known, %v, want all %d", len(list), err, len(audio))
	}
}
