package downloads

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// RemovePreview removes the folder of a podcast that was only looked at, when it holds nothing but what
// the server writes for any podcast: podcast.json, the cover and the copies of the feed. Anything else,
// above all an audio file, keeps the whole folder in place: it is checked first, never emptied bit by bit.
// It tells whether the folder was removed.
func (a *Folder) RemovePreview(slug string) (bool, error) {
	if slug == "" || strings.ContainsAny(slug, `/\`) || slug == "." || slug == ".." {
		return false, errors.New("not the name of a podcast folder")
	}
	dir := a.Path(slug)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var files []string
	for _, e := range entries {
		switch name := e.Name(); {
		case e.Type().IsRegular() && (name == "podcast.json" || isCover(name)):
			files = append(files, filepath.Join(dir, name))
		case e.IsDir() && name == "feed-snapshots":
			inner, err := os.ReadDir(filepath.Join(dir, name))
			if err != nil {
				return false, err
			}
			for _, s := range inner {
				if !s.Type().IsRegular() || !strings.HasSuffix(s.Name(), snapshotSuffix) {
					return false, nil
				}
				files = append(files, filepath.Join(dir, name, s.Name()))
			}
			files = append(files, filepath.Join(dir, name))
		default:
			return false, nil
		}
	}
	// Files first, then the folders, which Remove refuses to delete if anything is left in them.
	for _, f := range files {
		if err := os.Remove(f); err != nil {
			return false, err
		}
	}
	if err := os.Remove(dir); err != nil {
		return false, err
	}
	return true, nil
}

// isCover tells whether a name is that of the picture of a podcast: cover.jpg, cover.png…
func isCover(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return strings.TrimSuffix(name, filepath.Ext(name)) == "cover" && (ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" || ext == ".gif")
}
