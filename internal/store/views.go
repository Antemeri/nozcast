package store

import (
	"context"
	"database/sql/driver"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"
)

// EpisodeState is the state of an episode seen from the downloads folder.
type EpisodeState string

const (
	StateDownloaded EpisodeState = "downloaded"
	StatePending    EpisodeState = "pending" // will be downloaded
	StateFailed     EpisodeState = "failed"
	StateMissing    EpisodeState = "missing" // not asked for
)

// ListeningState is the state of an episode seen from the listener.
type ListeningState string

const (
	Unplayed   ListeningState = "unplayed" // never started
	InProgress ListeningState = "in_progress"
	Played     ListeningState = "played"
)

// EpisodeView is an episode with all that is known around it.
type EpisodeView struct {
	Download
	State            EpisodeState
	PodcastTitle     string
	PodcastSlug      string
	Position         float64
	Measured         float64 // duration found by the player, 0 when unknown
	Played           bool
	ListenedAt       time.Time
	Queued           bool
	CanDownload      bool  // its podcast is subscribed and neither its group nor its podcast is only streamed
	GroupID          int64 // 0 when it is in no group
	GroupName        string
	EmbeddedChapters bool // cached chapters extracted from the downloaded audio file
}

// HasChapters reports whether the episode has chapters from its feed or embedded in its audio file.
func (v EpisodeView) HasChapters() bool { return v.Episode.ChaptersURL != "" || v.EmbeddedChapters }

// Length returns the duration in seconds, the measured one if possible: feeds
// do not count the advertisements their host inserts.
func (v EpisodeView) Length() float64 {
	if v.Measured > 0 {
		return v.Measured
	}
	return float64(v.Episode.DurationSeconds)
}

// Playable tells whether the episode can be played: its file is downloaded, or its host can be asked for it.
func (v EpisodeView) Playable() bool {
	address := strings.ToLower(v.Episode.EnclosureURL)
	return v.AudioPath != "" || strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://")
}

// Listening tells where the listener is.
func (v EpisodeView) Listening() ListeningState {
	switch {
	case v.Played:
		return Played
	case v.Position > 0:
		return InProgress
	default:
		return Unplayed
	}
}

// EpisodeFilter chooses episodes; its zero value means all of them, newest first.
type EpisodeFilter struct {
	EpisodeID   int64
	PodcastID   int64
	State       EpisodeState
	Listening   ListeningState
	Search      string // part of the title, without regard to case and accents
	Season      int    // the season the feed gives, 0 for any
	Group       int64  // the ID of a group, NoGroup for the episodes in none, 0 for any
	Queued      bool   // only the play queue, in its order
	Subscribed  bool   // only the podcasts that are followed
	Favorite    bool   // only the podcasts favorited by the user
	Playlist    int64  // only the episodes of this playlist of the user, in its order
	OldestFirst bool
	ByListening bool // last listened to first
	Limit       int  // 0 for no limit
	Offset      int
}

// The state follows the same rule as the download queue, see selectQueue and downloadable.
var episodeViews = `
WITH views AS (
    SELECT *, ` + downloadable("episodes") + ` AS can_download, CASE
        WHEN coalesce(audio_path, '') <> '' THEN 'downloaded'
        WHEN status = 'failed' THEN 'failed'
        WHEN status = 'pending' AND ` + downloadable("episodes") + ` THEN 'pending'
        ELSE 'missing' END AS state,
      CASE WHEN played THEN 'played' WHEN heard > 0 THEN 'in_progress' ELSE 'unplayed' END AS listening_state
    FROM episodes
    JOIN (SELECT id AS pid, coalesce(nullif(custom_title, ''), title) AS podcast_title, coalesce(slug, '') AS podcast_slug, discovery AS pdiscovery, subscribed AS psubscribed FROM podcasts) ON pid = podcast_id
    LEFT JOIN (SELECT id AS gid, name AS group_name FROM podcast_groups) ON gid = group_id
    LEFT JOIN downloads ON episode_id = id
    LEFT JOIN (SELECT episode_id AS lid, position_seconds AS heard, duration_seconds AS measured, played, updated_at AS listened_at FROM listening WHERE user_id = ?11) ON lid = id
    LEFT JOIN (SELECT episode_id AS qid, place FROM play_queue WHERE user_id = ?11) ON qid = id
    LEFT JOIN (SELECT episode_id AS iid, place AS item_place FROM playlist_items
               WHERE playlist_id = ?13 AND playlist_id IN (SELECT id FROM playlists WHERE user_id = ?11)) ON iid = id
)
SELECT ` + episodeColumns + `, ` + downloadColumns + `,
       state, podcast_title, podcast_slug, coalesce(heard, 0), coalesce(measured, 0), coalesce(played, 0), listened_at, qid IS NOT NULL,
       count(*) OVER (), can_download, coalesce(group_id, 0), coalesce(group_name, ''),
       EXISTS (SELECT 1 FROM episode_chapters ec WHERE ec.episode_id = views.id AND ec.url LIKE 'embedded:%'
               AND ec.body <> '{"version":"1.2.0","chapters":[]}' AND ec.body <> '{"chapters":[]}')
FROM views
WHERE (?1 = 0 OR id = ?1) AND (?2 = 0 OR podcast_id = ?2) AND (?3 = '' OR state = ?3) AND (?4 = '' OR listening_state = ?4)
  AND (?5 = '' OR instr(fold(title), fold(?5)) > 0 OR (?14 <> '' AND id IN (SELECT rowid FROM episodes_fts WHERE episodes_fts MATCH ?14)))
  AND (NOT ?6 OR qid IS NOT NULL) AND (?9 = 0 OR season = ?9)
  AND (?10 = 0 OR (?10 = -1 AND group_id IS NULL) OR group_id = ?10) AND (NOT ?12 OR psubscribed) AND (?13 = 0 OR iid IS NOT NULL)
  AND (NOT ?15 OR EXISTS (SELECT 1 FROM user_favorites uf WHERE uf.user_id = ?11 AND uf.podcast_id = views.podcast_id))
  AND (NOT pdiscovery OR ?1 <> 0 OR ?2 <> 0 OR coalesce(heard, 0) > 0 OR coalesce(played, 0) OR qid IS NOT NULL)`

// ListEpisodeViews returns the episodes chosen by a filter, and how many there
// are without its Limit and Offset.
func (s *Store) ListEpisodeViews(ctx context.Context, f EpisodeFilter) (views []EpisodeView, total int, err error) {
	order := " ORDER BY published_at DESC NULLS LAST, id DESC"
	switch {
	case f.Queued:
		order = " ORDER BY place"
	case f.Playlist != 0:
		order = " ORDER BY item_place"
	case f.ByListening:
		order = " ORDER BY listened_at DESC NULLS LAST, id DESC"
	case f.OldestFirst:
		order = " ORDER BY published_at ASC NULLS LAST, id ASC"
	}
	limit := f.Limit
	if limit == 0 {
		limit = -1
	}
	search := strings.TrimSpace(f.Search)
	rows, err := s.db.QueryContext(ctx, episodeViews+order+" LIMIT ?7 OFFSET ?8",
		f.EpisodeID, f.PodcastID, f.State, f.Listening, search, f.Queued, limit, f.Offset, f.Season, f.Group, UserID(ctx), f.Subscribed, f.Playlist, ftsQuery(search), f.Favorite)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var v EpisodeView
		fields := append(v.Download.fields(), &v.State, &v.PodcastTitle, &v.PodcastSlug, &v.Position, &v.Measured, &v.Played,
			(*dbTime)(&v.ListenedAt), &v.Queued, &total, &v.CanDownload, &v.GroupID, &v.GroupName, &v.EmbeddedChapters)
		if err := rows.Scan(fields...); err != nil {
			return nil, 0, err
		}
		views = append(views, v)
	}
	return views, total, rows.Err()
}

// SeasonCount is a season of a podcast and the number of its episodes.
type SeasonCount struct{ Season, Episodes int }

// Seasons lists the seasons the feed of a podcast gives, oldest first. They are the
// feed's own numbers: an episode without one, or with a zero, belongs to no season.
func (s *Store) Seasons(ctx context.Context, podcastID int64) ([]SeasonCount, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT season, count(*) FROM episodes WHERE podcast_id = ? AND season > 0 GROUP BY season ORDER BY season`, podcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var seasons []SeasonCount
	for rows.Next() {
		var c SeasonCount
		if err := rows.Scan(&c.Season, &c.Episodes); err != nil {
			return nil, err
		}
		seasons = append(seasons, c)
	}
	return seasons, rows.Err()
}

// EpisodeView returns one episode.
func (s *Store) EpisodeView(ctx context.Context, episodeID int64) (EpisodeView, error) {
	views, _, err := s.ListEpisodeViews(ctx, EpisodeFilter{EpisodeID: episodeID})
	if err != nil {
		return EpisodeView{}, err
	}
	if len(views) == 0 || episodeID == 0 {
		return EpisodeView{}, ErrEpisodeNotFound
	}
	return views[0], nil
}

// Stats counts the episodes of a podcast.
type Stats struct {
	Episodes, Downloaded, Pending, Failed, Missing int
	Bytes                                          int64 // of downloaded audio
	ToHear                                         int   // downloaded and not played
}

// PodcastStats returns the counts by podcast ID.
func (s *Store) PodcastStats(ctx context.Context) (map[int64]Stats, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT podcast_id, count(*),
       count(*) FILTER (WHERE coalesce(audio_path, '') <> ''),
       count(*) FILTER (WHERE coalesce(audio_path, '') = '' AND status = 'pending' AND `+downloadable("e")+`),
       count(*) FILTER (WHERE coalesce(audio_path, '') = '' AND status = 'failed'),
       coalesce(sum(size) FILTER (WHERE audio_path <> ''), 0),
       count(*) FILTER (WHERE coalesce(audio_path, '') <> '' AND NOT coalesce(played, 0))
FROM episodes AS e
LEFT JOIN downloads ON downloads.episode_id = e.id
LEFT JOIN listening ON listening.episode_id = e.id AND listening.user_id = ?1
GROUP BY e.podcast_id`, UserID(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stats := map[int64]Stats{}
	for rows.Next() {
		var id int64
		var st Stats
		if err := rows.Scan(&id, &st.Episodes, &st.Downloaded, &st.Pending, &st.Failed, &st.Bytes, &st.ToHear); err != nil {
			return nil, err
		}
		st.Missing = st.Episodes - st.Downloaded - st.Pending - st.Failed
		stats[id] = st
	}
	return stats, rows.Err()
}

// Fold prepares a text for a search without regard to case and accents.
func Fold(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) { // the accents, once separated from their letters
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("fold", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, _ := args[0].(string)
		return Fold(text), nil
	})
}
