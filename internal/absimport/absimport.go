// Package absimport copies the podcasts of an Audiobookshelf server into the downloads
// folder. It only ever reads the files and the database of Audiobookshelf.
package absimport

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/Antemeri/nozcast/internal/store"
)

// Source is an Audiobookshelf installation.
type Source struct {
	db      *sql.DB
	library string // folder of the podcasts on this machine
}

// Podcast is a podcast of Audiobookshelf with its files.
type Podcast struct {
	Podcast  store.Podcast
	Cover    string // path of the cover, empty without any
	Episodes []Episode
	Size     int64 // of the audio files found
	Missing  int   // episodes whose file is not there
}

// Episode is an episode of Audiobookshelf.
type Episode struct {
	Episode store.Episode
	File    string // path of the audio
	Size    int64  // 0 when the file is not there
}

// Open opens the database of Audiobookshelf (absdatabase.sqlite), read only,
// and the folder of its podcasts.
func Open(ctx context.Context, database, library string) (*Source, error) {
	for _, path := range []string{database, library} {
		if _, err := os.Stat(path); err != nil {
			return nil, err
		}
	}
	path, err := filepath.Abs(database)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	s := &Source{db: db, library: library}
	if _, err := s.Podcasts(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("%s: not a database of Audiobookshelf: %w", database, err), db.Close())
	}
	return s, nil
}

// Close closes the database.
func (s *Source) Close() error { return s.db.Close() }

// Podcasts returns the podcasts by title, with their episodes from the oldest to the newest.
func (s *Source) Podcasts(ctx context.Context) ([]Podcast, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT p.id, l.path, coalesce(p.title, ''), coalesce(p.author, ''), coalesce(p.feedURL, ''), coalesce(p.imageURL, ''),
       coalesce(p.description, ''), coalesce(p.language, ''), coalesce(p.coverPath, '')
FROM podcasts p JOIN libraryItems l ON l.mediaId = p.id AND l.mediaType = 'podcast'
ORDER BY p.title, p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var podcasts []Podcast
	var ids, folders []string
	for rows.Next() {
		var p Podcast
		var id, folder, cover string
		err := rows.Scan(&id, &folder, &p.Podcast.Title, &p.Podcast.Author, &p.Podcast.FeedURL, &p.Podcast.ImageURL,
			&p.Podcast.Description, &p.Podcast.Language, &cover)
		if err != nil {
			return nil, err
		}
		// Audiobookshelf writes the paths of its container: only the end means something here.
		if inside, ok := strings.CutPrefix(cover, folder+"/"); ok {
			if f, size := s.file(folder, inside); size > 0 {
				p.Cover = f
			}
		}
		podcasts, ids, folders = append(podcasts, p), append(ids, id), append(folders, folder)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range podcasts {
		if err := s.episodes(ctx, &podcasts[i], ids[i], folders[i]); err != nil {
			return nil, fmt.Errorf("%s: %w", podcasts[i].Podcast.Title, err)
		}
	}
	return podcasts, nil
}

func (s *Source) episodes(ctx context.Context, p *Podcast, id, folder string) error {
	rows, err := s.db.QueryContext(ctx, `
SELECT coalesce(json_extract(extraData, '$.guid'), ''), coalesce(title, ''), coalesce(description, ''),
       coalesce(CAST(publishedAt AS TEXT), ''), coalesce(enclosureURL, ''), coalesce(enclosureType, ''),
       coalesce(CAST(season AS TEXT), ''), coalesce(CAST(episode AS TEXT), ''), coalesce(episodeType, ''),
       coalesce(json_extract(audioFile, '$.metadata.relPath'), ''), coalesce(json_extract(audioFile, '$.duration'), 0)
FROM podcastEpisodes WHERE podcastId = ?
ORDER BY publishedAt, "index", title`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var e store.Episode
		var published, season, number, file string
		var seconds float64
		err := rows.Scan(&e.GUID, &e.Title, &e.Description, &published, &e.EnclosureURL, &e.EnclosureType,
			&season, &number, &e.Type, &file, &seconds)
		if err != nil {
			return err
		}
		if published != "" {
			if e.PublishedAt, err = time.Parse("2006-01-02 15:04:05.999 -07:00", published); err != nil {
				return fmt.Errorf("date of %q: %w", e.Title, err)
			}
		}
		e.Type = cmp.Or(strings.ToLower(e.Type), "full")
		e.DurationSeconds, e.Season, e.Number = int(seconds), parseNumber(season), parseNumber(number)

		// The identity the feed would give, so that the episode is recognised there.
		e.Identity = e.GUID
		if (e.Identity == "" || used[e.Identity]) && e.EnclosureURL != "" {
			e.Identity = store.URLIdentity(e.EnclosureURL)
		}
		if e.Identity == "" || used[e.Identity] {
			e.Identity = "audiobookshelf:" + file
		}
		used[e.Identity] = true

		found := Episode{Episode: e}
		found.File, found.Size = s.file(folder, file)
		if found.Size == 0 {
			p.Missing++
		}
		p.Size += found.Size
		p.Episodes = append(p.Episodes, found)
	}
	return rows.Err()
}

// file returns the path on this machine of a file in the folder of a podcast,
// and its size, 0 when it cannot be copied.
func (s *Source) file(folder, name string) (path string, size int64) {
	dir := filepath.Base(folder)
	if dir == "" || dir == "." || dir == ".." || !filepath.IsLocal(name) {
		return "", 0
	}
	path = filepath.Join(s.library, dir, name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", 0
	}
	return path, info.Size()
}

// parseNumber reads a season or an episode number, nil when there is none.
func parseNumber(text string) *int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return nil
	}
	return &n
}
