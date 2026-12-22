package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// querier is what a transaction and the database have in common.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// podcastIDByFeedURL finds a podcast by its address, current or former.
func podcastIDByFeedURL(ctx context.Context, q querier, feedURL string) (id int64, err error) {
	err = q.QueryRowContext(ctx, `
SELECT id FROM podcasts WHERE feed_url = ?1
UNION ALL SELECT podcast_id FROM former_feed_urls WHERE feed_url = ?1`, feedURL).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPodcastNotFound
	}
	return id, err
}

// PodcastByFeedURL returns the podcast whose feed is, or was, at feedURL.
func (s *Store) PodcastByFeedURL(ctx context.Context, feedURL string) (Podcast, error) {
	id, err := podcastIDByFeedURL(ctx, s.db, feedURL)
	if err != nil {
		return Podcast{}, err
	}
	return s.GetPodcast(ctx, id)
}

// ErrFeedAddressTaken is returned when another podcast already has a feed address.
var ErrFeedAddressTaken = errors.New("another podcast already has this feed address")

// MoveFeed gives a podcast a new feed address and remembers the previous one.
// It fails when another podcast already has the new address.
func (s *Store) MoveFeed(ctx context.Context, podcastID int64, newURL string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	owner, err := podcastIDByFeedURL(ctx, tx, newURL)
	if err != nil && !errors.Is(err, ErrPodcastNotFound) {
		return err
	}
	if err == nil && owner != podcastID {
		return fmt.Errorf("podcast %d: %w", owner, ErrFeedAddressTaken)
	}
	for _, step := range []struct {
		query string
		args  []any
	}{
		{"INSERT OR IGNORE INTO former_feed_urls SELECT feed_url, id, ? FROM podcasts WHERE id = ?", []any{formatTime(now), podcastID}},
		{"UPDATE podcasts SET feed_url = ? WHERE id = ?", []any{newURL, podcastID}},
		{"DELETE FROM former_feed_urls WHERE feed_url = ?", []any{newURL}}, // it is the current one now
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return fmt.Errorf("move feed: %w", err)
		}
	}
	return tx.Commit()
}

// RememberFeedURL records another address leading to a podcast, unless it is already known.
func (s *Store) RememberFeedURL(ctx context.Context, podcastID int64, feedURL string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR IGNORE INTO former_feed_urls
SELECT ?1, ?2, ?3 WHERE NOT EXISTS (SELECT 1 FROM podcasts WHERE feed_url = ?1)`, feedURL, podcastID, formatTime(now))
	return err
}

// MarkFetched records a successful check of the feed, with the validators the host gave.
func (s *Store) MarkFetched(ctx context.Context, podcastID int64, etag, lastModified string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE podcasts SET etag = ?, last_modified = ?, last_fetched_at = ?,
                    fetch_failures = 0, last_error = '', next_fetch_at = NULL, failing_since = NULL, alerted_at = NULL
WHERE id = ?`, etag, lastModified, formatTime(now), podcastID)
	return err
}

// MarkFetchFailed records a failed check made at now, and when to try again. The first
// failure after a good check starts the trouble that Troubled tells about.
func (s *Store) MarkFetchFailed(ctx context.Context, podcastID int64, reason string, next, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE podcasts SET fetch_failures = fetch_failures + 1, last_error = ?, next_fetch_at = ?,
                    failing_since = coalesce(failing_since, ?)
WHERE id = ?`, reason, formatTime(next), formatTime(now), podcastID)
	return err
}

// Troubled returns the subscribed podcasts whose feed has failed since before since, without a good
// check in between: the feed may be gone, and their episodes may be all that is left of them.
func (s *Store) Troubled(ctx context.Context, since time.Time) ([]Podcast, error) {
	return s.queryPodcasts(ctx, `WHERE subscribed AND failing_since <= ?1 ORDER BY failing_since, id`, formatTime(since))
}

// Unannounced is Troubled without the podcasts whose trouble was announced already.
func (s *Store) Unannounced(ctx context.Context, since time.Time) ([]Podcast, error) {
	return s.queryPodcasts(ctx, `WHERE subscribed AND failing_since <= ?1 AND alerted_at IS NULL ORDER BY failing_since, id`, formatTime(since))
}

// MarkAlerted records that the trouble of a podcast was announced: the next good check allows a new announcement.
func (s *Store) MarkAlerted(ctx context.Context, podcastID int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE podcasts SET alerted_at = ? WHERE id = ?`, formatTime(now), podcastID)
	return err
}

// DuePodcasts returns the subscribed podcasts that are due: last checked longer
// ago than their interval (every, for those that have none of their own), or
// failed last time and planned again by now.
func (s *Store) DuePodcasts(ctx context.Context, now time.Time, every time.Duration) ([]Podcast, error) {
	defaultMinutes := max(1, int64((every+time.Minute-1)/time.Minute))
	return s.queryPodcasts(ctx, `
WHERE subscribed AND (
      (next_fetch_at IS NULL AND last_fetched_at <= strftime('%Y-%m-%dT%H:%M:%SZ', ?1, '-' ||
            (CASE WHEN check_every_minutes > 0 THEN check_every_minutes ELSE ?2 END) || ' minutes'))
   OR next_fetch_at <= ?1)
ORDER BY last_fetched_at, id`, formatTime(now), defaultMinutes)
}

// SharesEpisodes tells whether some of episodes are already known in the podcast.
func (s *Store) SharesEpisodes(ctx context.Context, podcastID int64, episodes []Episode) (bool, error) {
	known, err := knownEpisodes(ctx, s.db, podcastID)
	if err != nil {
		return false, err
	}
	identities, publications := map[string]bool{}, map[publication]bool{}
	for _, k := range known {
		identities[k.Identity] = true
		publications[publicationOf(k)] = true
	}
	for _, e := range episodes {
		if p := publicationOf(e); identities[e.Identity] || (p.usable() && publications[p]) {
			return true, nil
		}
	}
	return false, nil
}

// URLIdentity is the identity of an episode without a usable GUID.
func URLIdentity(enclosureURL string) string {
	sum := sha256.Sum256([]byte(enclosureURL))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// publication recognises an episode whose identity changed. The exact second
// matters: the same title on the same day may be a new version with other audio.
type publication struct {
	title  string
	second int64
}

func publicationOf(e Episode) publication {
	if e.PublishedAt.IsZero() {
		return publication{}
	}
	return publication{e.Title, e.PublishedAt.Unix()}
}

func (p publication) usable() bool { return p.title != "" && p.second != 0 }

// knownEpisodes returns the fields of the episodes that reconcile needs.
func knownEpisodes(ctx context.Context, q querier, podcastID int64) ([]Episode, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, identity, title, published_at, enclosure_url FROM episodes WHERE podcast_id = ?", podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var known []Episode
	for rows.Next() {
		var e Episode
		if err := rows.Scan(&e.ID, &e.Identity, &e.Title, (*dbTime)(&e.PublishedAt), &e.EnclosureURL); err != nil {
			return nil, err
		}
		known = append(known, e)
	}
	return known, rows.Err()
}

// reconcile compares the episodes of a feed with the known ones where
// identities alone would mislead. It returns the episodes to save and the known
// episodes, by ID, that go by a new identity.
//
// In doubt, two episodes stay two: a file too many is better than a lost episode.
func reconcile(known, incoming []Episode) (episodes []Episode, renamed map[int64]string) {
	byIdentity := map[string]Episode{}
	for _, k := range known {
		byIdentity[k.Identity] = k
	}

	inFeed := map[string]bool{}
	newcomers := map[publication][]Episode{}
	for _, e := range incoming {
		k, found := byIdentity[e.Identity]
		if found && k.Title != e.Title && k.EnclosureURL != e.EnclosureURL && !k.PublishedAt.Equal(e.PublishedAt) {
			// Nothing in common but the GUID: the feed reused it for another episode.
			e.Identity = URLIdentity(e.EnclosureURL)
			_, found = byIdentity[e.Identity]
		}
		inFeed[e.Identity] = true
		if p := publicationOf(e); !found && p.usable() {
			newcomers[p] = append(newcomers[p], e)
		}
		episodes = append(episodes, e)
	}

	gone := map[publication][]Episode{}
	for _, k := range known {
		if !inFeed[k.Identity] {
			gone[publicationOf(k)] = append(gone[publicationOf(k)], k)
		}
	}
	renamed = map[int64]string{}
	for p, e := range newcomers {
		if len(e) == 1 && len(gone[p]) == 1 {
			renamed[gone[p][0].ID] = e[0].Identity
		}
	}
	return episodes, renamed
}

// AddUnsubscribed adds a podcast without checking its feed, unless its address is already known.
func (s *Store) AddUnsubscribed(ctx context.Context, p Podcast, now time.Time) (added bool, err error) {
	// last_fetched_at has to hold a date; it means nothing until the podcast is subscribed.
	res, err := s.db.ExecContext(ctx, `
INSERT INTO podcasts (feed_url, title, description, author, link, language, image_url,
                      created_at, updated_at, last_fetched_at, subscribed)
SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?8, ?8, 0
WHERE NOT EXISTS (SELECT 1 FROM former_feed_urls WHERE feed_url = ?1)
ON CONFLICT (feed_url) DO NOTHING`,
		p.FeedURL, p.Title, p.Description, p.Author, p.Link, p.Language, p.ImageURL, formatTime(now))
	if err != nil {
		return false, fmt.Errorf("save podcast: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// AddEpisodes adds episodes that come from elsewhere than the feed of the
// podcast, such as another downloads folder. Episodes already known keep what the feed
// said of them. It returns the stored episodes, in the order given.
func (s *Store) AddEpisodes(ctx context.Context, podcastID int64, incoming []Episode, now time.Time) ([]Episode, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	known, err := knownEpisodes(ctx, tx, podcastID)
	if err != nil {
		return nil, err
	}

	stamp := formatTime(now)
	ids := make([]int64, len(incoming))
	taken := map[int64]bool{}
	for i, e := range incoming {
		if k := findEpisode(known, taken, e); k != nil {
			ids[i] = k.ID
			taken[k.ID] = true
			continue
		}
		for _, k := range known {
			if k.Identity == e.Identity { // the same GUID for something else
				e.Identity = URLIdentity(e.EnclosureURL)
			}
		}
		err := tx.QueryRowContext(ctx, upsertEpisode+" RETURNING id", podcastID, e.Identity, e.GUID, e.Title, e.Description, e.Link,
			nullTime(e.PublishedAt), e.DurationSeconds, e.Type, e.Season, e.Number, e.ImageURL,
			e.EnclosureURL, e.EnclosureType, e.EnclosureLength, stamp,
			e.ChaptersURL, e.TranscriptURL, e.TranscriptType).Scan(&ids[i])
		if err != nil {
			return nil, fmt.Errorf("save episode %q: %w", e.Title, err)
		}
		taken[ids[i]] = true
	}
	if err := assignGroups(ctx, tx, podcastID); err != nil {
		return nil, err
	}
	if err := syncPodcastFTS(ctx, tx, podcastID, stamp); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	all, err := s.ListEpisodes(ctx, podcastID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]Episode{}
	for _, e := range all {
		byID[e.ID] = e
	}
	stored := make([]Episode, len(ids))
	for i, id := range ids {
		stored[i] = byID[id]
	}
	return stored, nil
}

// findEpisode returns the known episode that e describes, or nil: the same
// identity, else the same audio address, else the same title at the same second.
func findEpisode(known []Episode, taken map[int64]bool, e Episode) *Episode {
	same := []func(k Episode) bool{
		func(k Episode) bool {
			return k.Identity == e.Identity &&
				(k.Title == e.Title || k.EnclosureURL == e.EnclosureURL || k.PublishedAt.Equal(e.PublishedAt))
		},
		func(k Episode) bool { return e.EnclosureURL != "" && k.EnclosureURL == e.EnclosureURL },
		func(k Episode) bool { p := publicationOf(e); return p.usable() && p == publicationOf(k) },
	}
	for _, match := range same {
		for i := range known {
			if !taken[known[i].ID] && match(known[i]) {
				return &known[i]
			}
		}
	}
	return nil
}
