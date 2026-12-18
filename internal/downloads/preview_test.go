package downloads

import (
	"os"
	"path/filepath"
	"testing"
)

func putFile(t *testing.T, a *Folder, rel string) {
	t.Helper()
	path := a.Path(rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(a *Folder, rel string) bool {
	_, err := os.Stat(a.Path(rel))
	return err == nil
}

func TestRemovePreviewRemovesWhatTheServerWroteForAPodcast(t *testing.T) {
	a := New(t.TempDir())
	putFile(t, a, "phare/podcast.json")
	putFile(t, a, "phare/cover.jpg")
	putFile(t, a, "phare/feed-snapshots/2026-12-16T10-00-00Z.xml.gz")
	putFile(t, a, "autre/2026/2026-12-16 - Episode.mp3") // another podcast, untouched

	removed, err := a.RemovePreview("phare")
	if err != nil || !removed {
		t.Fatalf("RemovePreview() = %v, %v, want removed", removed, err)
	}
	if exists(a, "phare") {
		t.Error("the folder is still there")
	}
	if !exists(a, "autre/2026/2026-12-16 - Episode.mp3") {
		t.Error("another podcast was touched")
	}
}

// An audio file is never removed, nor anything that the server did not write itself:
// the folder is kept whole, not emptied bit by bit.
func TestRemovePreviewKeepsAFolderThatHoldsAnythingElse(t *testing.T) {
	for _, other := range []string{
		"2026/2026-12-16 - Episode.mp3",
		"2026/2026-12-16 - Episode.json",
		"notes.txt",
		"feed-snapshots/mine.txt",
		"cover.jpg.mp3",
	} {
		a := New(t.TempDir())
		putFile(t, a, "phare/podcast.json")
		putFile(t, a, "phare/cover.jpg")
		putFile(t, a, "phare/"+other)

		removed, err := a.RemovePreview("phare")
		if err != nil || removed {
			t.Errorf("with %q: RemovePreview() = %v, %v, want the folder kept", other, removed, err)
		}
		for _, kept := range []string{"podcast.json", "cover.jpg", other} {
			if !exists(a, "phare/"+kept) {
				t.Errorf("with %q: %s was removed", other, kept)
			}
		}
	}
}

func TestRemovePreviewRefusesWhatIsNotAPodcastFolder(t *testing.T) {
	a := New(t.TempDir())
	putFile(t, a, "phare/podcast.json")
	for _, slug := range []string{"", ".", "..", "../phare", "phare/..", "/", "a/b"} {
		if removed, err := a.RemovePreview(slug); removed || err == nil {
			t.Errorf("RemovePreview(%q) = %v, %v, want an error", slug, removed, err)
		}
	}
	if removed, err := a.RemovePreview("absent"); removed || err != nil {
		t.Errorf("RemovePreview() of a missing folder = %v, %v, want nothing to do", removed, err)
	}
	if !exists(a, "phare/podcast.json") {
		t.Error("a folder was touched")
	}
}
