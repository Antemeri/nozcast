package downloads

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/store"
)

var noon = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return v
	}
}

func write(t *testing.T, a *Folder, rel, content string) {
	t.Helper()
	if err := os.WriteFile(a.Path(rel), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v
}

func TestSlug(t *testing.T) {
	tests := map[string]string{
		"L'Heure du Phare":     "l-heure-du-phare",
		"  Été & Œuvre — n°1 ": "ete-oeuvre-n-1",
		"Été":                "ete", // accents written as separate characters
		"日本語 ポッド":              "日本語-ポッド",
		"../../etc":            "etc",
		"!!!":                  "podcast",
		"":                     "podcast",
	}
	for title, want := range tests {
		if got := Slug(title); got != want {
			t.Errorf("Slug(%q) = %q, want %q", title, got, want)
		}
	}
	if got := Slug(strings.Repeat("é日", 200)); len(got) > 80 || !utf8.ValidString(got) {
		t.Errorf("long slug has %d bytes, valid UTF-8: %v", len(got), utf8.ValidString(got))
	}
}

func TestBaseName(t *testing.T) {
	tests := map[string]string{
		"Ouessant : avec le gardien":    "2026-12-16 - Ouessant - avec le gardien",
		"Où en sont les négociations ?": "2026-12-16 - Où en sont les négociations",
		`AC/DC \ "live" | <2026> *`:     "2026-12-16 - AC-DC - 'live' - 2026",
		"Fin.. ":                        "2026-12-16 - Fin",
		"Ligne\nsuivante\x00\tet​fin":   "2026-12-16 - Ligne suivante etfin",
		"???":                           "2026-12-16 - Sans titre",
		"Podcast Awards 💌":              "2026-12-16 - Podcast Awards 💌",
	}
	for title, want := range tests {
		year, got := baseName(store.Episode{Title: title, PublishedAt: noon})
		if got != want || year != "2026" {
			t.Errorf("baseName(%q) = %q, %q, want 2026, %q", title, year, got, want)
		}
	}
	if year, got := baseName(store.Episode{Title: "Sans date"}); year != "sans-date" || got != "Sans date" {
		t.Errorf("undated: %q, %q", year, got)
	}
	// 255 bytes is the limit of most file systems; suffixes and extensions need some room.
	if _, got := baseName(store.Episode{Title: strings.Repeat("é💌", 100), PublishedAt: noon}); len(got) > 200 || !utf8.ValidString(got) {
		t.Errorf("long name has %d bytes, valid UTF-8: %v", len(got), utf8.ValidString(got))
	}
}

func TestReserveWritesMetadata(t *testing.T) {
	a := New(t.TempDir())
	number := 0
	base := must(a.Reserve("pod", store.Episode{
		Identity: "id1", GUID: "id1", Title: "T", Description: "<p>é & è</p>", PublishedAt: noon, Number: &number, EnclosureURL: "https://x.example/a.mp3",
	}))(t)
	if want := filepath.Join("pod", "2026", "2026-12-16 - T"); base != want {
		t.Fatalf("base = %q, want %q", base, want)
	}
	m := readJSON(t, a.Path(base+".json"))
	if m["identity"] != "id1" || m["description"] != "<p>é & è</p>" || m["audio_url"] != "https://x.example/a.mp3" || m["number"] != 0.0 {
		t.Errorf("metadata = %v", m)
	}
	if b, _ := os.ReadFile(a.Path(base + ".json")); !strings.Contains(string(b), "<p>é & è</p>") {
		t.Errorf("metadata is not readable as is:\n%s", b)
	}
}

func TestReserveTwiceGivesTheSamePlace(t *testing.T) {
	a := New(t.TempDir())
	e := store.Episode{Identity: "id1", Title: "T", PublishedAt: noon}
	first, second := must(a.Reserve("pod", e))(t), must(a.Reserve("pod", e))(t)
	if first != second {
		t.Errorf("bases = %q and %q, want the same", first, second)
	}
}

func TestReserveSeparatesHomonyms(t *testing.T) {
	a := New(t.TempDir())
	one := must(a.Reserve("pod", store.Episode{Identity: "id1", Title: "T", PublishedAt: noon}))(t)
	two := must(a.Reserve("pod", store.Episode{Identity: "id2", Title: "T", PublishedAt: noon}))(t)
	if two != one+" (2)" {
		t.Errorf("second base = %q, want %q", two, one+" (2)")
	}
	// Same name but for the case: one single file on the NAS seen from Windows.
	three := must(a.Reserve("pod", store.Episode{Identity: "id3", Title: "t", PublishedAt: noon}))(t)
	if strings.EqualFold(three, one) {
		t.Errorf("third base = %q only differs from %q by its case", three, one)
	}
}

func TestReserveAvoidsFilesItDoesNotKnow(t *testing.T) {
	a := New(t.TempDir())
	if err := os.MkdirAll(a.Path("pod/2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, a, "pod/2026/2026-12-16 - T.mp3", "precious")
	base := must(a.Reserve("pod", store.Episode{Identity: "id1", Title: "T", PublishedAt: noon}))(t)
	if want := filepath.Join("pod", "2026", "2026-12-16 - T (2)"); base != want {
		t.Errorf("base = %q, want %q", base, want)
	}
}

func TestWriteEpisodeAddsFiles(t *testing.T) {
	a := New(t.TempDir())
	e := store.Episode{Identity: "id1", Title: "T", PublishedAt: noon}
	base := must(a.Reserve("pod", e))(t)
	if err := a.WriteEpisode(base, e, &AudioFile{File: "x.mp3", Size: 3, SHA256: "abc", DownloadedAt: noon}, "x.jpg"); err != nil {
		t.Fatal(err)
	}
	m := readJSON(t, a.Path(base+".json"))
	audio, _ := m["audio"].(map[string]any)
	if audio["file"] != "x.mp3" || audio["sha256"] != "abc" || m["image_file"] != "x.jpg" {
		t.Errorf("metadata = %v", m)
	}
}

func TestWritePodcast(t *testing.T) {
	a := New(t.TempDir())
	for _, title := range []string{"Avant", "Après"} {
		if err := a.WritePodcast("pod", store.Podcast{FeedURL: "https://x.example/feed", Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	m := readJSON(t, a.Path("pod/podcast.json"))
	if m["title"] != "Après" || m["feed_url"] != "https://x.example/feed" {
		t.Errorf("metadata = %v", m)
	}
}

func TestSaveSnapshotOnlyWhenTheFeedChanges(t *testing.T) {
	a := New(t.TempDir())
	for i, step := range []struct {
		feed string
		want bool
	}{{"one", true}, {"one", false}, {"two", true}, {"one", true}} {
		saved := must(a.SaveSnapshot("pod", []byte(step.feed), noon.Add(time.Duration(i)*time.Hour)))(t)
		if saved != step.want {
			t.Errorf("step %d (%s): saved = %v, want %v", i, step.feed, saved, step.want)
		}
	}
	names, _ := filepath.Glob(a.Path("pod/feed-snapshots/*"))
	if len(names) != 3 || filepath.Base(names[0]) != "2026-12-16T120000Z.xml.gz" {
		t.Fatalf("snapshots = %v, want 3 starting with 2026-12-16T120000Z.xml.gz", names)
	}
	f, err := os.Open(names[1])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(zr); err != nil || string(b) != "two" {
		t.Errorf("second snapshot = %q, %v, want two", b, err)
	}
}

func TestSaveSnapshotIgnoresTheTimeOfTheRequest(t *testing.T) {
	a := New(t.TempDir())
	feed := func(built, title string) []byte {
		return []byte("<channel><lastBuildDate>" + built + "</lastBuildDate><title>" + title + `</title><itunes:image href="https://x.example/cover.jpg?` + built + `"/></channel>`)
	}
	must(a.SaveSnapshot("pod", feed("1797462484246", "T"), noon))(t)
	if must(a.SaveSnapshot("pod", feed("1797462511664", "T"), noon.Add(time.Hour)))(t) {
		t.Error("saved = true when only the time changed, want false")
	}
	if !must(a.SaveSnapshot("pod", feed("1797462511664", "U"), noon.Add(2*time.Hour)))(t) {
		t.Error("saved = false when the title changed, want true")
	}
}

func TestSnapshotsOfTheSameSecondAreBothKept(t *testing.T) {
	a := New(t.TempDir())
	must(a.SaveSnapshot("pod", []byte("one"), noon))(t)
	if _, err := a.SaveSnapshot("pod", []byte("two"), noon); err == nil {
		if names, _ := filepath.Glob(a.Path("pod/feed-snapshots/*")); len(names) != 2 {
			t.Errorf("snapshots = %v, want 2 or an error", names)
		}
	}
}

func TestCommitNeverReplacesAFile(t *testing.T) {
	a := New(t.TempDir())
	write(t, a, "new.part", "new")
	if err := a.Commit("new.part", "episode.mp3"); err != nil {
		t.Fatal(err)
	}
	write(t, a, "other.part", "other")
	if err := a.Commit("other.part", "episode.mp3"); err == nil {
		t.Error("Commit() over an existing file: error = nil, want an error")
	}
	if b, _ := os.ReadFile(a.Path("episode.mp3")); string(b) != "new" {
		t.Errorf("episode.mp3 = %q, want it untouched", b)
	}
	if _, err := os.Stat(a.Path("other.part")); err != nil {
		t.Errorf("other.part is gone: %v", err)
	}
}

func TestFindAudio(t *testing.T) {
	a := New(t.TempDir())
	write(t, a, "T [1].json", "{}")
	write(t, a, "T [1].jpg", "x")
	write(t, a, "T [1].mp3.part", "x")
	if got := must(a.FindAudio("T [1]"))(t); got != "" {
		t.Errorf("FindAudio() = %q, want none", got)
	}
	write(t, a, "T [1].m4a", "x")
	write(t, a, "T [1] (2).mp3", "x") // belongs to another episode
	if got := must(a.FindAudio("T [1]"))(t); got != "T [1].m4a" {
		t.Errorf("FindAudio() = %q, want the m4a", got)
	}
	if got := must(a.FindImage("T [1]"))(t); got != "T [1].jpg" {
		t.Errorf("FindImage() = %q, want the jpg", got)
	}
}

func TestWriteImage(t *testing.T) {
	a := New(t.TempDir())
	if got := must(a.WriteImage("cover", []byte("\xff\xd8\xff\xe0 jpeg")))(t); got != "cover.jpg" {
		t.Errorf("file = %q, want cover.jpg", got)
	}
	if got := must(a.WriteImage("icon", []byte("\x89PNG\r\n\x1a\n png")))(t); got != "icon.png" {
		t.Errorf("file = %q, want icon.png", got)
	}
	if _, err := a.WriteImage("page", []byte("<html></html>")); err == nil {
		t.Error("WriteImage(html) error = nil, want an error")
	}
}

func TestCheckDetectsAMissingDownloadsFolder(t *testing.T) {
	a := New(t.TempDir()) // like the empty mount point of an unmounted NAS
	if err := a.Check(); err == nil {
		t.Error("Check() of an unmarked folder: error = nil, want an error")
	}
	for range 2 {
		if err := a.Mark(); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Check(); err != nil {
		t.Errorf("Check() after Mark() error = %v", err)
	}
}

func TestAnOldMarkerIsRecognisedAndRenamed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, legacyMarkerName), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New(dir)
	if err := a.Check(); err != nil {
		t.Fatalf("Check() with the marker of an earlier version: %v", err)
	}
	if err := a.UpgradeMarker(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, legacyMarkerName)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old marker after UpgradeMarker(): stat error = %v, want it gone", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, markerName)); err != nil || string(b) != "old" {
		t.Errorf("new marker = %q, %v, want the old one renamed", b, err)
	}
	if err := a.Check(); err != nil {
		t.Errorf("Check() after UpgradeMarker(): %v", err)
	}
	if err := a.UpgradeMarker(); err != nil { // nothing left to do
		t.Errorf("second UpgradeMarker() = %v", err)
	}
}

// A new cover replaces the shown one, and the previous one is kept: nothing is deleted.
func TestReplaceImageKeepsThePreviousCover(t *testing.T) {
	a := New(t.TempDir())
	png := []byte("\x89PNG\r\n\x1a\n" + "0000000000000000")
	jpeg := []byte("\xff\xd8\xff\xe0" + "0000000000000000")

	file, err := a.ReplaceImage("pod/cover", jpeg, noon)
	if err != nil || file != "pod/cover.jpg" {
		t.Fatalf("first ReplaceImage() = %q, %v, want pod/cover.jpg", file, err)
	}
	if file, err = a.ReplaceImage("pod/cover", png, noon.Add(time.Hour)); err != nil || file != "pod/cover.png" {
		t.Fatalf("second ReplaceImage() = %q, %v, want pod/cover.png", file, err)
	}
	if found, err := a.FindImage("pod/cover"); err != nil || found != "pod/cover.png" {
		t.Errorf("FindImage() = %q, %v, want the new cover", found, err)
	}
	old, err := os.ReadFile(a.Path("pod/previous-covers/cover-20261216-130000.jpg"))
	if err != nil || string(old) != string(jpeg) {
		t.Errorf("previous cover = %q, %v, want it kept", old, err)
	}
	if _, err := a.ReplaceImage("pod/cover", []byte("not an image"), noon); err == nil {
		t.Error("ReplaceImage() with text: error = nil, want a refusal")
	}
	if found, _ := a.FindImage("pod/cover"); found != "pod/cover.png" {
		t.Errorf("after a refused image: cover = %q, want it unchanged", found)
	}
}

func TestRemoveAudioLeavesEverythingElse(t *testing.T) {
	a := New(t.TempDir())
	e := store.Episode{Identity: "id1", Title: "T", PublishedAt: noon, EnclosureURL: "https://x.example/a.mp3"}
	base := must(a.Reserve("pod", e))(t)
	write(t, a, base+".mp3", "audio")
	write(t, a, base+".jpg", "cover")
	if err := a.WriteEpisode(base, e, &AudioFile{File: filepath.Base(base) + ".mp3", Size: 5, SHA256: "abc", DownloadedAt: noon}, filepath.Base(base)+".jpg"); err != nil {
		t.Fatal(err)
	}
	write(t, a, "pod/podcast.json", "{}")

	if err := a.RemoveAudio(base, base+".mp3", noon.Add(time.Hour)); err != nil {
		t.Fatalf("RemoveAudio() error = %v", err)
	}
	if _, err := os.Stat(a.Path(base + ".mp3")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the audio file is still there: %v", err)
	}
	for _, kept := range []string{base + ".jpg", base + ".json", "pod/podcast.json"} {
		if _, err := os.Stat(a.Path(kept)); err != nil {
			t.Errorf("%s must stay: %v", kept, err)
		}
	}
	m := readJSON(t, a.Path(base+".json"))
	if m["audio"] != nil || m["audio_removed_at"] == nil || m["identity"] != "id1" || m["audio_url"] != "https://x.example/a.mp3" || m["image_file"] == nil {
		t.Errorf("metadata = %v, want the same episode without its audio, and when it was removed", m)
	}
	if err := a.RemoveAudio(base, base+".mp3", noon); err != nil {
		t.Errorf("a file already gone is not an error: %v", err)
	}
}

func TestRemoveAudioOnlyRemovesTheAudioOfThatEpisode(t *testing.T) {
	a := New(t.TempDir())
	base := must(a.Reserve("pod", store.Episode{Identity: "id1", Title: "T", PublishedAt: noon}))(t)
	other := must(a.Reserve("pod", store.Episode{Identity: "id2", Title: "U", PublishedAt: noon}))(t)
	write(t, a, other+".mp3", "audio")
	write(t, a, "pod/podcast.json", "{}")
	write(t, a, "pod/notes.txt", "mine")
	outside := filepath.Join(t.TempDir(), "outside.mp3")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{other + ".mp3", "pod/podcast.json", "pod/notes.txt", "../" + filepath.Base(outside), outside, "", base + "/../" + filepath.Base(other) + ".mp3"} {
		if err := a.RemoveAudio(base, bad, noon); err == nil {
			t.Errorf("RemoveAudio(%q) = nil, want a refusal", bad)
		}
	}
	for _, kept := range []string{other + ".mp3", "pod/podcast.json", "pod/notes.txt"} {
		if _, err := os.Stat(a.Path(kept)); err != nil {
			t.Errorf("%s must stay: %v", kept, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a file outside the downloads folder must stay: %v", err)
	}
}
