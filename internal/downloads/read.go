package downloads

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// StoredPodcast is a podcast as the files of the downloads folder describe it.
type StoredPodcast struct {
	Slug     string
	Podcast  store.Podcast
	Feed     []byte // last snapshot that can be read, nil when there is none
	Episodes []StoredEpisode
}

// StoredEpisode is an episode with its files.
type StoredEpisode struct {
	Episode        store.Episode
	BasePath       string
	AudioPath      string // empty without audio
	Size           int64
	SHA256         string
	DownloadedAt   time.Time
	AudioRemovedAt *time.Time // non-nil when the audio was intentionally purged by keep_last
}

// Read returns what the downloads folder holds, without the help of a database. What
// cannot be understood is skipped and reported in problems.
func (a *Folder) Read() (podcasts []StoredPodcast, problems []error, err error) {
	folders, err := a.readDir("")
	if err != nil {
		return nil, nil, err
	}
	for _, folder := range folders {
		if !folder.IsDir() {
			continue
		}
		var meta podcastFile
		file := filepath.Join(folder.Name(), "podcast.json")
		if err := a.readJSON(file, &meta); errors.Is(err, fs.ErrNotExist) {
			continue // not a podcast
		} else if err != nil {
			problems = append(problems, err)
			continue
		}
		p := StoredPodcast{Slug: folder.Name(), Podcast: store.Podcast{
			Title: meta.Title, FeedURL: meta.FeedURL, Description: meta.Description, Author: meta.Author,
			Link: meta.Link, Language: meta.Language, ImageURL: meta.ImageURL,
			Subscribed: meta.Follow == followSubscribed, Discovery: meta.Follow == followPreview, DownloadMode: meta.DownloadMode,
		}}
		if p.Feed, err = a.lastReadableSnapshot(filepath.Join(p.Slug, "feed-snapshots")); err != nil {
			return nil, nil, err
		}
		years, err := a.readDir(p.Slug)
		if err != nil {
			return nil, nil, err
		}
		for _, year := range years {
			if !year.IsDir() || year.Name() == "feed-snapshots" || year.Name() == "previous-covers" {
				continue
			}
			episodes, bad, err := a.readEpisodes(filepath.Join(p.Slug, year.Name()))
			if err != nil {
				return nil, nil, err
			}
			p.Episodes = append(p.Episodes, episodes...)
			problems = append(problems, bad...)
		}
		podcasts = append(podcasts, p)
	}
	return podcasts, problems, nil
}

func (a *Folder) readEpisodes(dir string) (episodes []StoredEpisode, problems []error, err error) {
	entries, err := a.readDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range entries {
		base, isMeta := strings.CutSuffix(entry.Name(), ".json")
		if !isMeta {
			continue
		}
		var meta episodeFile
		file := filepath.Join(dir, entry.Name())
		if err := a.readJSON(file, &meta); err != nil {
			problems = append(problems, err)
			continue
		}
		if meta.Identity == "" {
			problems = append(problems, fmt.Errorf("%s: not the metadata of an episode", file))
			continue
		}
		e := StoredEpisode{BasePath: filepath.Join(dir, base), AudioRemovedAt: meta.AudioRemovedAt, Episode: store.Episode{
			Identity: meta.Identity, GUID: meta.GUID, Title: meta.Title, PublishedAt: meta.PublishedAt, Description: meta.Description,
			Link: meta.Link, DurationSeconds: meta.DurationSeconds, Type: meta.Type, Season: meta.Season, Number: meta.Number,
			EnclosureURL: meta.AudioURL, ImageURL: meta.ImageURL,
		}}
		if meta.Audio != nil {
			name := filepath.Base(meta.Audio.File)
			if name == "" || name == "." || name == ".." {
				problems = append(problems, fmt.Errorf("%s: invalid audio file name", file))
			} else {
				path := filepath.Join(dir, name)
				info, err := os.Stat(a.Path(path))
				switch {
				case err == nil && info.Mode().IsRegular():
					e.AudioPath, e.Size, e.SHA256, e.DownloadedAt = path, meta.Audio.Size, meta.Audio.SHA256, meta.Audio.DownloadedAt
				case errors.Is(err, fs.ErrNotExist):
					problems = append(problems, fmt.Errorf("%s: audio file missing", path))
				case err == nil:
					problems = append(problems, fmt.Errorf("%s: not a regular audio file", path))
				default:
					return nil, nil, err
				}
			}
		}
		episodes = append(episodes, e)
	}
	return episodes, problems, nil
}

func (a *Folder) readJSON(rel string, v any) error {
	b, err := os.ReadFile(a.Path(rel))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	return nil
}
