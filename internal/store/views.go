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
	SkipIntro        int  // per-user podcast skip intro seconds
	SkipOutro        int  // per-user podcast skip outro seconds
	Dismissed        bool // ignored by the signed-in user during triage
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
	EpisodeID        int64
	PodcastID        int64
	State            EpisodeState
	Listening        ListeningState
	Search           string    // part of the title, without regard to case and accents
	Season           int       // the season the feed gives, 0 for any
	Group            int64     // the ID of a group, NoGroup for the episodes in none, 0 for any
	Queued           bool      // only the play queue, in its order
	Subscribed       bool      // only the podcasts that are followed
	Favorite         bool      // only the podcasts favorited by the user
	Inbox            bool      // unplayed, non-queued, non-dismissed episodes from subscribed podcasts
	Dismissed        bool      // only episodes dismissed by the user (most recently dismissed first)
	ExcludeDismissed bool      // omit episodes dismissed by the user
	Playlist         int64     // only the episodes of this playlist of the user, in its order
	Folder           int64     // only episodes from podcasts in this folder of the user
	PublishedSince   time.Time // only episodes published at or after this UTC timestamp
	OldestFirst      bool
	ByListening      bool // last listened to first
	Limit            int  // 0 for no limit
	Offset           int
}

const episodeViewColumns = `e.id, e.podcast_id, e.identity, e.guid, e.title, e.description, e.link, e.published_at,
       e.duration_seconds, e.episode_type, e.season, e.number, e.image_url,
       e.enclosure_url, e.enclosure_type, e.enclosure_length, e.chapters_url, e.transcript_url, e.transcript_type, e.created_at, e.updated_at`

const downloadViewColumns = `coalesce(d.status, 'pending'), coalesce(d.attempts, 0), d.next_attempt_at, coalesce(d.last_error, ''),
       coalesce(d.base_path, ''), coalesce(d.audio_path, ''), coalesce(d.size, 0), coalesce(d.sha256, ''), d.completed_at`

// canDownloadExpr matches downloadable("e") using the already-joined podcasts (p) and podcast_groups (g) rows.
const canDownloadExpr = `(p.subscribed AND coalesce(g.download_mode, p.download_mode) <> 'stream')`

// ListEpisodeViews returns the episodes chosen by a filter, and how many there
// are without its Limit and Offset.
func (s *Store) ListEpisodeViews(ctx context.Context, f EpisodeFilter) (views []EpisodeView, total int, err error) {
	uid := UserID(ctx)
	var b strings.Builder
	args := make([]any, 0, 12)
	addArg := func(v any) string {
		args = append(args, v)
		return "?"
	}

	b.WriteString(`SELECT ` + episodeViewColumns + `, ` + downloadViewColumns + `,
       CASE
           WHEN coalesce(d.audio_path, '') <> '' THEN 'downloaded'
           WHEN d.status = 'failed' THEN 'failed'
           WHEN d.status = 'pending' AND ` + canDownloadExpr + ` THEN 'pending'
           ELSE 'missing' END,
       coalesce(nullif(p.custom_title, ''), p.title), coalesce(p.slug, ''),
       coalesce(l.position_seconds, 0), coalesce(l.duration_seconds, 0), coalesce(l.played, 0), l.updated_at,
       pq.episode_id IS NOT NULL,
       count(*) OVER (), ` + canDownloadExpr + `, coalesce(e.group_id, 0), coalesce(g.name, ''),
       EXISTS (SELECT 1 FROM episode_chapters ec WHERE ec.episode_id = e.id AND ec.url LIKE 'embedded:%'
               AND ec.body <> '{"version":"1.2.0","chapters":[]}' AND ec.body <> '{"chapters":[]}'),
       coalesce(upp.skip_intro_seconds, 0), coalesce(upp.skip_outro_seconds, 0),
       dm.episode_id IS NOT NULL
FROM episodes e
JOIN podcasts p ON p.id = e.podcast_id
LEFT JOIN podcast_groups g ON g.id = e.group_id
LEFT JOIN user_podcast_prefs upp ON upp.user_id = ` + addArg(uid) + ` AND upp.podcast_id = e.podcast_id`)

	if f.Dismissed {
		b.WriteString("\nJOIN dismissed_episodes dm ON dm.episode_id = e.id AND dm.user_id = " + addArg(uid))
	} else {
		b.WriteString("\nLEFT JOIN dismissed_episodes dm ON dm.episode_id = e.id AND dm.user_id = " + addArg(uid))
	}

	switch f.State {
	case StateDownloaded:
		b.WriteString("\nJOIN downloads d ON d.episode_id = e.id AND coalesce(d.audio_path, '') <> ''")
	case StateFailed:
		b.WriteString("\nJOIN downloads d ON d.episode_id = e.id AND coalesce(d.audio_path, '') = '' AND d.status = 'failed'")
	case StatePending:
		b.WriteString("\nJOIN downloads d ON d.episode_id = e.id AND coalesce(d.audio_path, '') = '' AND d.status = 'pending'")
	default:
		b.WriteString("\nLEFT JOIN downloads d ON d.episode_id = e.id")
	}

	switch f.Listening {
	case Played:
		b.WriteString("\nJOIN listening l ON l.episode_id = e.id AND l.user_id = " + addArg(uid) + " AND l.played = 1")
	case InProgress:
		b.WriteString("\nJOIN listening l ON l.episode_id = e.id AND l.user_id = " + addArg(uid) + " AND l.played = 0 AND l.position_seconds > 0")
	default:
		b.WriteString("\nLEFT JOIN listening l ON l.episode_id = e.id AND l.user_id = " + addArg(uid))
	}

	if f.Queued {
		b.WriteString("\nJOIN play_queue pq ON pq.episode_id = e.id AND pq.user_id = " + addArg(uid))
	} else {
		b.WriteString("\nLEFT JOIN play_queue pq ON pq.episode_id = e.id AND pq.user_id = " + addArg(uid))
	}

	if f.Playlist != 0 {
		b.WriteString("\nJOIN playlist_items pi ON pi.episode_id = e.id AND pi.playlist_id = " + addArg(f.Playlist) +
			" AND pi.playlist_id IN (SELECT id FROM playlists WHERE user_id = " + addArg(uid) + ")")
	}

	if f.Favorite {
		b.WriteString("\nJOIN user_favorites uf ON uf.user_id = " + addArg(uid) + " AND uf.podcast_id = e.podcast_id")
	}

	if f.Folder != 0 {
		b.WriteString("\nJOIN podcast_folder_items pfi ON pfi.podcast_id = e.podcast_id AND pfi.folder_id = " + addArg(f.Folder) +
			" AND pfi.folder_id IN (SELECT id FROM podcast_folders WHERE user_id = " + addArg(uid) + ")")
	}

	var conds []string
	if f.EpisodeID != 0 {
		conds = append(conds, "e.id = "+addArg(f.EpisodeID))
	}
	if f.PodcastID != 0 {
		conds = append(conds, "e.podcast_id = "+addArg(f.PodcastID))
	}
	switch f.State {
	case StatePending:
		conds = append(conds, canDownloadExpr)
	case StateMissing:
		conds = append(conds, "coalesce(d.audio_path, '') = '' AND coalesce(d.status, '') <> 'failed' AND NOT (coalesce(d.status, '') = 'pending' AND "+canDownloadExpr+")")
	}
	if f.Listening == Unplayed {
		conds = append(conds, "(l.episode_id IS NULL OR (NOT l.played AND l.position_seconds <= 0))")
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		if fts := ftsQuery(search); fts != "" {
			conds = append(conds, "e.id IN (SELECT rowid FROM episodes_fts WHERE episodes_fts MATCH "+addArg(fts)+")")
		} else {
			conds = append(conds, "instr(fold(e.title), fold("+addArg(search)+")) > 0")
		}
	}
	if f.Season != 0 {
		conds = append(conds, "e.season = "+addArg(f.Season))
	}
	switch {
	case f.Group == NoGroup:
		conds = append(conds, "e.group_id IS NULL")
	case f.Group > 0:
		conds = append(conds, "e.group_id = "+addArg(f.Group))
	}
	if f.Subscribed || f.Inbox {
		conds = append(conds, "p.subscribed = 1")
	}
	if !f.PublishedSince.IsZero() {
		conds = append(conds, "e.published_at >= "+addArg(formatTime(f.PublishedSince)))
	}
	if f.Inbox {
		conds = append(conds, "(l.episode_id IS NULL OR (NOT l.played AND l.position_seconds <= 0))")
		conds = append(conds, "pq.episode_id IS NULL")
		conds = append(conds, "dm.episode_id IS NULL")
		conds = append(conds, "NOT EXISTS (SELECT 1 FROM playlist_items pi2 JOIN playlists pl2 ON pl2.id = pi2.playlist_id WHERE pl2.user_id = "+addArg(uid)+" AND pi2.episode_id = e.id)")
	} else if f.ExcludeDismissed && !f.Dismissed {
		conds = append(conds, "dm.episode_id IS NULL")
	}
	if f.Listening == Played && f.ByListening {
		conds = append(conds, heardExpr)
	}
	if f.EpisodeID == 0 && f.PodcastID == 0 && f.Playlist == 0 {
		conds = append(conds, "(NOT p.discovery OR coalesce(l.position_seconds, 0) > 0 OR coalesce(l.played, 0) OR pq.episode_id IS NOT NULL)")
	}
	if len(conds) > 0 {
		b.WriteString("\nWHERE ")
		b.WriteString(strings.Join(conds, " AND "))
	}

	switch {
	case f.Queued:
		b.WriteString(" ORDER BY pq.place")
	case f.Playlist != 0:
		b.WriteString(" ORDER BY pi.place")
	case f.ByListening:
		b.WriteString(" ORDER BY l.updated_at DESC NULLS LAST, e.id DESC")
	case f.Dismissed && !f.OldestFirst:
		b.WriteString(" ORDER BY dm.dismissed_at DESC, e.id DESC")
	case f.OldestFirst:
		b.WriteString(" ORDER BY e.published_at ASC NULLS LAST, e.id ASC")
	default:
		b.WriteString(" ORDER BY e.published_at DESC NULLS LAST, e.id DESC")
	}
	limit := f.Limit
	if limit == 0 {
		limit = -1
	}
	b.WriteString(" LIMIT " + addArg(limit) + " OFFSET " + addArg(f.Offset))

	rows, err := s.db.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var v EpisodeView
		fields := append(v.Download.fields(), &v.State, &v.PodcastTitle, &v.PodcastSlug, &v.Position, &v.Measured, &v.Played,
			(*dbTime)(&v.ListenedAt), &v.Queued, &total, &v.CanDownload, &v.GroupID, &v.GroupName, &v.EmbeddedChapters,
			&v.SkipIntro, &v.SkipOutro, &v.Dismissed)
		if err := rows.Scan(fields...); err != nil {
			return nil, 0, err
		}
		views = append(views, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(views) == 0 && f.Offset > 0 { // past the last one: no row was there to tell how many there are
		rows.Close()
		f.Limit, f.Offset = 1, 0
		_, total, err = s.ListEpisodeViews(ctx, f)
	}
	return views, total, err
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
SELECT e.podcast_id, count(*),
       count(*) FILTER (WHERE coalesce(d.audio_path, '') <> ''),
       count(*) FILTER (WHERE coalesce(d.audio_path, '') = '' AND d.status = 'pending' AND `+downloadable("e")+`),
       count(*) FILTER (WHERE coalesce(d.audio_path, '') = '' AND d.status = 'failed'),
       coalesce(sum(d.size) FILTER (WHERE d.audio_path <> ''), 0),
       count(*) FILTER (WHERE coalesce(d.audio_path, '') <> '' AND NOT coalesce(l.played, 0))
FROM episodes AS e
LEFT JOIN downloads AS d ON d.episode_id = e.id
LEFT JOIN listening AS l ON l.episode_id = e.id AND l.user_id = ?1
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
