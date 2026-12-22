package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"time"
)

const sessionGap = 10 * time.Minute // contiguous listening updates within this gap merge into one session

// ListeningSession is a continuous listening stretch recorded for an account.
type ListeningSession struct {
	ID              int64
	EpisodeID       int64
	PodcastID       int64
	EpisodeTitle    string
	PodcastTitle    string
	StartedAt       time.Time
	EndedAt         time.Time
	FromSeconds     float64
	ToSeconds       float64
	ListenedSeconds float64
	Completed       bool
	Source          string
	PlaybackRate    float64
}

// PodcastListening sums listening activity for one podcast.
type PodcastListening struct {
	PodcastID       int64
	Title           string
	ListenedSeconds float64
	Sessions        int
	Completed       int
}

// DayListening sums listening activity for one calendar day (YYYY-MM-DD in UTC).
type DayListening struct {
	Day             string
	ListenedSeconds float64
	Sessions        int
	Completed       int
}

// UserListeningStats aggregates rich listening analytics for one user over a window.
type UserListeningStats struct {
	Period           string  // "7d", "30d", "year", "all"
	ListenedSeconds  float64 // real listening time recorded in sessions
	Sessions         int
	EpisodesStarted  int
	EpisodesFinished int // completed during the period
	AllTimeFinished  int // episodes listened to and played (includes pre-0018 history)
	ActiveDays       int
	CurrentStreak    int // consecutive days ending today or yesterday
	LongestStreak    int
	AvgActiveDaySec  float64
	WebSeconds       float64
	APISeconds       float64
	TopPodcasts      []PodcastListening
	ByHour           [24]float64 // listened seconds per local hour 0..23
	ByWeekday        [7]float64  // listened seconds Mon(0)..Sun(6)
	RecentDays       []DayListening
	RecentSessions   []ListeningSession
}

// recordListeningSession updates or inserts a session row inside SaveListening's transaction.
func recordListeningSession(ctx context.Context, tx *sql.Tx, userID, podcastID int64, l Listening, hadPrev bool, prevPos float64, prevPlayed bool, prevAt time.Time) error {
	rate := l.PlaybackRate
	if rate <= 0 || math.IsNaN(rate) || rate > 4 {
		rate = 1.0
	}
	src := l.Source
	if src != "web" && src != "api" {
		src = ""
	}

	delta := 0.0
	if !hadPrev {
		if l.Position > 0 && l.Position <= 120 {
			delta = l.Position
		}
	} else if d := l.Position - prevPos; d > 0 {
		wall := l.UpdatedAt.Sub(prevAt).Seconds()
		maxPlausible := wall*max(rate, 3.5) + 15
		if wall >= 0 && d <= maxPlausible {
			delta = d
		}
	}
	newlyCompleted := l.Played && !prevPlayed
	if delta < 1 && !newlyCompleted {
		return nil
	}

	from := prevPos
	if !hadPrev || from < 0 || from > l.Position {
		from = max(l.Position-delta, 0)
	}

	// Merge into the latest session for this episode if still active within sessionGap.
	var lastID int64
	var lastEnd dbTime
	var lastSrc string
	var lastCompleted bool
	err := tx.QueryRowContext(ctx, `
SELECT id, ended_at, source, completed
FROM listening_sessions
WHERE user_id = ? AND episode_id = ?
ORDER BY ended_at DESC, id DESC LIMIT 1`, userID, l.EpisodeID).Scan(&lastID, &lastEnd, &lastSrc, &lastCompleted)
	if err == nil && !lastCompleted && lastSrc == src && l.UpdatedAt.Sub(time.Time(lastEnd)) >= 0 && l.UpdatedAt.Sub(time.Time(lastEnd)) <= sessionGap {
		_, err = tx.ExecContext(ctx, `
UPDATE listening_sessions
SET ended_at = ?, to_seconds = ?, listened_seconds = listened_seconds + ?,
    completed = CASE WHEN ? THEN 1 ELSE completed END, playback_rate = ?
WHERE id = ?`, formatTime(l.UpdatedAt), l.Position, delta, newlyCompleted, rate, lastID)
		return err
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	started := l.UpdatedAt
	if delta > 0 {
		started = l.UpdatedAt.Add(-time.Duration(delta/rate) * time.Second)
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO listening_sessions (user_id, episode_id, podcast_id, started_at, ended_at,
                                from_seconds, to_seconds, listened_seconds, completed, source, playback_rate)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, l.EpisodeID, podcastID, formatTime(started), formatTime(l.UpdatedAt),
		from, l.Position, delta, newlyCompleted, src, rate)
	return err
}

// ListeningStats computes rich listening statistics for the authenticated user.
// period is one of "7d", "30d", "year", or "all" (default).
func (s *Store) ListeningStats(ctx context.Context, period string, now time.Time) (UserListeningStats, error) {
	user := UserID(ctx)
	if user == 0 {
		return UserListeningStats{}, ErrNoUser
	}
	var since time.Time
	switch period {
	case "7d":
		since = now.AddDate(0, 0, -7)
	case "30d":
		since = now.AddDate(0, 0, -30)
	case "year":
		since = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location()).UTC()
	default:
		period = "all"
	}
	stats := UserListeningStats{Period: period}

	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM listening l WHERE l.user_id = ? AND l.played = 1 AND "+heardExpr, user).Scan(&stats.AllTimeFinished); err != nil {
		return stats, err
	}

	sinceStr := ""
	if !since.IsZero() {
		sinceStr = formatTime(since)
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT s.id, s.episode_id, s.podcast_id, e.title, coalesce(nullif(p.custom_title, ''), p.title),
       s.started_at, s.ended_at, s.from_seconds, s.to_seconds, s.listened_seconds, s.completed, s.source, s.playback_rate
FROM listening_sessions s
JOIN episodes e ON e.id = s.episode_id
JOIN podcasts p ON p.id = s.podcast_id
WHERE s.user_id = ?1 AND (?2 = '' OR s.ended_at >= ?2)
ORDER BY s.ended_at DESC, s.id DESC`, user, sinceStr)
	if err != nil {
		return stats, err
	}
	defer rows.Close()

	episodes := map[int64]bool{}
	byPodcast := map[int64]*PodcastListening{}
	byDay := map[string]*DayListening{}

	for rows.Next() {
		var sess ListeningSession
		if err := rows.Scan(&sess.ID, &sess.EpisodeID, &sess.PodcastID, &sess.EpisodeTitle, &sess.PodcastTitle,
			(*dbTime)(&sess.StartedAt), (*dbTime)(&sess.EndedAt), &sess.FromSeconds, &sess.ToSeconds,
			&sess.ListenedSeconds, &sess.Completed, &sess.Source, &sess.PlaybackRate); err != nil {
			return stats, err
		}
		stats.Sessions++
		stats.ListenedSeconds += sess.ListenedSeconds
		episodes[sess.EpisodeID] = true
		if sess.Completed {
			stats.EpisodesFinished++
		}
		switch sess.Source {
		case "web":
			stats.WebSeconds += sess.ListenedSeconds
		case "api":
			stats.APISeconds += sess.ListenedSeconds
		}

		local := sess.EndedAt.Local()
		stats.ByHour[local.Hour()] += sess.ListenedSeconds
		wd := (int(local.Weekday()) + 6) % 7 // Monday = 0 .. Sunday = 6
		stats.ByWeekday[wd] += sess.ListenedSeconds

		dayKey := local.Format("2006-01-02")
		dl := byDay[dayKey]
		if dl == nil {
			dl = &DayListening{Day: dayKey}
			byDay[dayKey] = dl
		}
		dl.ListenedSeconds += sess.ListenedSeconds
		dl.Sessions++
		if sess.Completed {
			dl.Completed++
		}

		pl := byPodcast[sess.PodcastID]
		if pl == nil {
			pl = &PodcastListening{PodcastID: sess.PodcastID, Title: sess.PodcastTitle}
			byPodcast[sess.PodcastID] = pl
		}
		pl.ListenedSeconds += sess.ListenedSeconds
		pl.Sessions++
		if sess.Completed {
			pl.Completed++
		}

		if len(stats.RecentSessions) < 25 {
			stats.RecentSessions = append(stats.RecentSessions, sess)
		}
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	stats.EpisodesStarted = len(episodes)
	stats.ActiveDays = len(byDay)
	if stats.ActiveDays > 0 {
		stats.AvgActiveDaySec = stats.ListenedSeconds / float64(stats.ActiveDays)
	}

	for _, pl := range byPodcast {
		stats.TopPodcasts = append(stats.TopPodcasts, *pl)
	}
	slices.SortFunc(stats.TopPodcasts, func(a, b PodcastListening) int {
		if a.ListenedSeconds > b.ListenedSeconds {
			return -1
		}
		if a.ListenedSeconds < b.ListenedSeconds {
			return 1
		}
		return a.Completed - b.Completed
	})
	if len(stats.TopPodcasts) > 10 {
		stats.TopPodcasts = stats.TopPodcasts[:10]
	}

	var days []DayListening
	for _, dl := range byDay {
		days = append(days, *dl)
	}
	slices.SortFunc(days, func(a, b DayListening) int {
		if a.Day < b.Day {
			return -1
		}
		if a.Day > b.Day {
			return 1
		}
		return 0
	})
	stats.RecentDays = days

	// Streaks are computed across all active days of the user so they stay meaningful even in the 7d view.
	allDays, err := s.activeDays(ctx, user)
	if err != nil {
		return stats, err
	}
	stats.CurrentStreak, stats.LongestStreak = computeStreaks(allDays, now.Local())
	return stats, nil
}

func (s *Store) activeDays(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT ended_at FROM listening_sessions WHERE user_id = ? ORDER BY ended_at", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var days []string
	for rows.Next() {
		var t dbTime
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		d := time.Time(t).Local().Format("2006-01-02")
		if !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	slices.Sort(days)
	return days, rows.Err()
}

func computeStreaks(sortedDays []string, now time.Time) (current, longest int) {
	if len(sortedDays) == 0 {
		return 0, 0
	}
	var dates []time.Time
	for _, s := range sortedDays {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			dates = append(dates, t)
		}
	}
	if len(dates) == 0 {
		return 0, 0
	}
	run := 1
	longest = 1
	for i := 1; i < len(dates); i++ {
		diff := int(math.Round(dates[i].Sub(dates[i-1]).Hours() / 24))
		if diff == 1 {
			run++
			if run > longest {
				longest = run
			}
		} else if diff > 1 {
			run = 1
		}
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	last := dates[len(dates)-1]
	gap := int(math.Round(today.Sub(last).Hours() / 24))
	if gap <= 1 {
		current = run
	}
	return current, longest
}
