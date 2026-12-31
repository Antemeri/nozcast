package api

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/extras"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/store"
)

type counts struct {
	Episodes   int   `json:"episode_count"`
	Downloaded int   `json:"downloaded_count"`
	Pending    int   `json:"pending_count"`
	Failed     int   `json:"failed_count"`
	Missing    int   `json:"missing_count"`
	ToHear     int   `json:"to_hear_count"`
	Bytes      int64 `json:"downloaded_bytes"`
}

func countsOf(s store.Stats) counts {
	return counts{s.Episodes, s.Downloaded, s.Pending, s.Failed, s.Missing, s.ToHear, s.Bytes}
}

type statusJSON struct {
	Version      string `json:"version"`
	Podcasts     int    `json:"podcast_count"`
	Paused       int    `json:"paused_count"` // the same as unsubscribed_count, for the apps that know the old name
	Unsubscribed int    `json:"unsubscribed_count"`
	FeedErrors   int    `json:"feed_error_count"`
	counts
	FreeBytes      int64  `json:"free_bytes"`
	DownloadsError string `json:"downloads_error,omitempty"`
	// AutoDelete is always true: the apps made for the former servers read it.
	AutoDelete bool `json:"auto_delete"`
}

type podcastJSON struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Author      string `json:"author"`
	Link        string `json:"link"`
	Language    string `json:"language"`
	FeedURL     string `json:"feed_url"`
	CoverURL    string `json:"cover_url"`
	Paused      bool   `json:"paused"` // the opposite of subscribed, for the apps that know the old name
	Subscribed  bool   `json:"subscribed"`
	Discovery   bool   `json:"discovery"` // only looked at, from the charts: not in the list of the podcasts until it is subscribed to
	// How the podcast is followed: see the specification.
	DownloadMode      store.DownloadMode `json:"download_mode"`
	MaxNewPerCheck    int                `json:"max_new_per_check"`
	CheckEveryMinutes int                `json:"check_every_minutes"`
	KeepLast          int                `json:"keep_last"`          // copies kept in the automatic mode, the most recent; 0: all
	DeletePlayedOnly  bool               `json:"delete_played_only"` // beyond them, only the episodes that were played go
	GroupsEnabled     bool               `json:"groups_enabled"`
	IsFavorite        bool               `json:"is_favorite"`
	SkipIntro         int                `json:"skip_intro_seconds"`
	SkipOutro         int                `json:"skip_outro_seconds"`
	FolderIDs         []int64            `json:"folder_ids"`
	counts
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
	// FailingSince is the first failed check of a feed that was not checked well since: it may be gone.
	FailingSince *time.Time `json:"failing_since,omitempty"`
}

// podcastOf describes a podcast to who is asking: the address of a feed may hold the key of a paid subscription, so
// only an administrator sees it.
func podcastOf(ctx context.Context, p library.Podcast) podcastJSON {
	if user, _ := auth.UserFrom(ctx); !user.Admin {
		p.FeedURL = ""
	}
	fids := p.FolderIDs
	if fids == nil {
		fids = []int64{}
	}
	j := podcastJSON{
		ID: p.ID, Title: p.Title, Description: p.Description, Author: p.Author, Link: p.Link, Language: p.Language,
		FeedURL: p.FeedURL, CoverURL: fmt.Sprintf("%s/podcasts/%d/cover", prefix, p.ID), Paused: !p.Subscribed,
		Subscribed: p.Subscribed, Discovery: p.Discovery, DownloadMode: p.DownloadMode, MaxNewPerCheck: p.MaxNewPerCheck, CheckEveryMinutes: int(p.CheckEvery / time.Minute),
		KeepLast: p.KeepLast, DeletePlayedOnly: p.DeletePlayedOnly, GroupsEnabled: p.GroupsEnabled, IsFavorite: p.Favorite,
		SkipIntro: p.SkipIntro, SkipOutro: p.SkipOutro, FolderIDs: fids, counts: countsOf(p.Stats), LastError: p.LastError,
	}
	if p.Subscribed {
		j.LastCheckedAt = timeOrNil(p.LastFetchedAt)
		j.FailingSince = timeOrNil(p.FailingSince)
	}
	return j
}

type directoryResultJSON struct {
	Title      string `json:"title"`
	Author     string `json:"author,omitempty"`
	FeedURL    string `json:"feed_url"`
	ImageURL   string `json:"image_url,omitempty"`
	PodcastID  *int64 `json:"podcast_id,omitempty"` // when the podcast is already known
	Paused     *bool  `json:"paused,omitempty"`     // with podcast_id: the opposite of subscribed
	Subscribed *bool  `json:"subscribed,omitempty"` // with podcast_id
}

// exploreJSON is a podcast of a chart.
type exploreJSON struct {
	Rank   int      `json:"rank"`
	Genres []string `json:"genres,omitempty"`
	directoryResultJSON
}

// exploreEpisodeJSON is an episode of the chart of episodes; the podcast it comes from is described like a result of the directory.
type exploreEpisodeJSON struct {
	Rank    int    `json:"rank"`
	Title   string `json:"title"`
	Show    string `json:"show"`
	PageURL string `json:"page_url,omitempty"`
	directoryResultJSON
}

func directoryResultOf(p directory.Podcast) directoryResultJSON {
	j := directoryResultJSON{Title: p.Title, Author: p.Author, FeedURL: p.FeedURL}
	if p.ImageURL != "" {
		j.ImageURL = prefix + "/directory/image?u=" + url.QueryEscape(p.ImageURL)
	}
	return j
}

type episodeJSON struct {
	ID            int64                `json:"id"`
	PodcastID     int64                `json:"podcast_id"`
	PodcastTitle  string               `json:"podcast_title"`
	Title         string               `json:"title"`
	Description   string               `json:"description,omitempty"` // only for a single episode
	Link          string               `json:"link"`
	PublishedAt   *time.Time           `json:"published_at,omitempty"`
	Duration      float64              `json:"duration_seconds"`
	Type          string               `json:"type"`
	Season        *int                 `json:"season,omitempty"`
	Number        *int                 `json:"number,omitempty"`
	ImageURL      string               `json:"image_url"`
	AudioURL      string               `json:"audio_url,omitempty"` // when it can be played: downloaded, or streamed from its host
	AudioType     string               `json:"audio_type,omitempty"`
	Size          int64                `json:"size,omitempty"`
	SHA256        string               `json:"sha256,omitempty"`
	State         store.EpisodeState   `json:"state"`
	LastError     string               `json:"last_error,omitempty"`
	Listening     store.ListeningState `json:"listening"`
	Position      float64              `json:"position_seconds"`
	ListenedAt    *time.Time           `json:"listened_at,omitempty"`
	Queued        bool                 `json:"queued"`
	Group         *groupRef            `json:"group,omitempty"` // when its podcast sorts its episodes in groups
	HasChapters   bool                 `json:"has_chapters"`    // the feed announces chapters: GET /episodes/{id}/chapters
	HasTranscript bool                 `json:"has_transcript"`  // the feed announces a transcript: GET /episodes/{id}/transcript
	SkipIntro     int                  `json:"skip_intro_seconds"`
	SkipOutro     int                  `json:"skip_outro_seconds"`
	Dismissed     bool                 `json:"dismissed"`
}

type chapterJSON struct {
	Start float64 `json:"start_seconds"`
	Title string  `json:"title"`
	URL   string  `json:"url,omitempty"`
	Image string  `json:"image_url,omitempty"`
}

func chaptersOf(list []extras.Chapter) []chapterJSON {
	out := make([]chapterJSON, len(list))
	for i, c := range list {
		out[i] = chapterJSON{c.Start, c.Title, c.URL, c.Image}
	}
	return out
}

// segmentJSON is a passage of a transcript; the times are absent when the transcript has none.
type segmentJSON struct {
	Start   *float64 `json:"start_seconds,omitempty"`
	End     *float64 `json:"end_seconds,omitempty"`
	Speaker string   `json:"speaker,omitempty"`
	Text    string   `json:"text"`
}

func segmentsOf(list []extras.Segment) []segmentJSON {
	out := make([]segmentJSON, len(list))
	for i, s := range list {
		out[i] = segmentJSON{Speaker: s.Speaker, Text: s.Text}
		if s.Start >= 0 {
			start := s.Start
			out[i].Start = &start
		}
		if s.End >= 0 {
			end := s.End
			out[i].End = &end
		}
	}
	return out
}

// groupRef is the group of an episode.
type groupRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type groupJSON struct {
	ID           int64               `json:"id"`
	Name         string              `json:"name"`
	DownloadMode *store.DownloadMode `json:"download_mode"` // null: the group follows the mode of its podcast
	Episodes     int                 `json:"episodes"`
}

func groupOf(g store.Group) groupJSON {
	return groupJSON{ID: g.ID, Name: g.Name, DownloadMode: g.Mode, Episodes: g.Episodes}
}

func episodeOf(v store.EpisodeView) episodeJSON {
	e := v.Episode
	j := episodeJSON{
		ID: e.ID, PodcastID: e.PodcastID, PodcastTitle: v.PodcastTitle, Title: e.Title, Link: e.Link,
		PublishedAt: timeOrNil(e.PublishedAt), Duration: v.Length(), Type: e.Type, Season: e.Season, Number: e.Number,
		ImageURL: fmt.Sprintf("%s/episodes/%d/image", prefix, e.ID), State: v.State, LastError: v.LastError,
		Listening: v.Listening(), Position: v.Position, ListenedAt: timeOrNil(v.ListenedAt), Queued: v.Queued,
		HasChapters: v.HasChapters(), HasTranscript: e.TranscriptURL != "",
		SkipIntro: v.SkipIntro, SkipOutro: v.SkipOutro, Dismissed: v.Dismissed,
	}
	if v.GroupID != 0 {
		j.Group = &groupRef{ID: v.GroupID, Name: v.GroupName}
	}
	if v.Playable() {
		j.AudioURL = fmt.Sprintf("%s/episodes/%d/audio", prefix, e.ID)
	}
	if v.AudioPath != "" {
		j.AudioType, j.Size, j.SHA256 = library.AudioType(v.AudioPath), v.Size, v.SHA256
	}
	return j
}

type errorJSON struct {
	Error string `json:"error"`
}

type progressJSON struct {
	EpisodeID    int64      `json:"episode_id"`
	Position     float64    `json:"position_seconds"`
	Duration     float64    `json:"duration_seconds"`
	Played       bool       `json:"played"`
	Marked       bool       `json:"marked,omitempty"` // only in a request
	PlaybackRate float64    `json:"playback_rate,omitempty"`
	UpdatedAt    *time.Time `json:"updated_at"` // now when missing from a request
}

func (p progressJSON) listening() store.Listening {
	l := store.Listening{EpisodeID: p.EpisodeID, Position: p.Position, Duration: p.Duration, Played: p.Played, Marked: p.Marked, PlaybackRate: p.PlaybackRate}
	if p.UpdatedAt != nil {
		l.UpdatedAt = *p.UpdatedAt
	}
	return l
}

func progressOf(l store.Listening) progressJSON {
	return progressJSON{EpisodeID: l.EpisodeID, Position: l.Position, Duration: l.Duration, Played: l.Played, UpdatedAt: &l.UpdatedAt}
}

func progressList(all []store.Listening) []progressJSON {
	list := make([]progressJSON, len(all))
	for i, l := range all {
		list[i] = progressOf(l)
	}
	return list
}

type bookmarkJSON struct {
	ID           int64     `json:"id"`
	EpisodeID    int64     `json:"episode_id"`
	PodcastID    int64     `json:"podcast_id"`
	EpisodeTitle string    `json:"episode_title"`
	PodcastTitle string    `json:"podcast_title"`
	Position     float64   `json:"position_seconds"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

func bookmarkOf(b store.Bookmark) bookmarkJSON {
	return bookmarkJSON{
		ID: b.ID, EpisodeID: b.EpisodeID, PodcastID: b.PodcastID,
		EpisodeTitle: b.EpisodeTitle, PodcastTitle: b.PodcastTitle,
		Position: b.Position, Note: b.Note, CreatedAt: b.CreatedAt,
	}
}

// meJSON is the account that makes the request.
type meJSON struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	IsAdmin             bool   `json:"is_admin"` // only an administrator manages the library: adding podcasts, settings, downloads
	AutoCompletePercent int    `json:"auto_complete_percent"`
}

type statsPodcastJSON struct {
	PodcastID       int64   `json:"podcast_id"`
	Title           string  `json:"title"`
	ListenedSeconds float64 `json:"listened_seconds"`
	Sessions        int     `json:"sessions"`
	Completed       int     `json:"completed"`
}

type statsJSON struct {
	Period           string             `json:"period"`
	ListenedSeconds  float64            `json:"listened_seconds"`
	Sessions         int                `json:"sessions"`
	EpisodesStarted  int                `json:"episodes_started"`
	EpisodesFinished int                `json:"episodes_finished"`
	AllTimeFinished  int                `json:"all_time_finished"`
	ActiveDays       int                `json:"active_days"`
	CurrentStreak    int                `json:"current_streak_days"`
	LongestStreak    int                `json:"longest_streak_days"`
	AvgActiveDaySec  float64            `json:"avg_active_day_seconds"`
	WebSeconds       float64            `json:"web_seconds"`
	APISeconds       float64            `json:"api_seconds"`
	TopPodcasts      []statsPodcastJSON `json:"top_podcasts"`
	ByHour           []float64          `json:"by_hour_seconds"`
	ByWeekday        []float64          `json:"by_weekday_seconds"`
}

func statsOf(s store.UserListeningStats) statsJSON {
	top := make([]statsPodcastJSON, len(s.TopPodcasts))
	for i, p := range s.TopPodcasts {
		top[i] = statsPodcastJSON{
			PodcastID: p.PodcastID, Title: p.Title, ListenedSeconds: p.ListenedSeconds,
			Sessions: p.Sessions, Completed: p.Completed,
		}
	}
	hours := make([]float64, 24)
	copy(hours, s.ByHour[:])
	days := make([]float64, 7)
	copy(days, s.ByWeekday[:])
	return statsJSON{
		Period: s.Period, ListenedSeconds: s.ListenedSeconds, Sessions: s.Sessions,
		EpisodesStarted: s.EpisodesStarted, EpisodesFinished: s.EpisodesFinished,
		AllTimeFinished: s.AllTimeFinished, ActiveDays: s.ActiveDays,
		CurrentStreak: s.CurrentStreak, LongestStreak: s.LongestStreak,
		AvgActiveDaySec: s.AvgActiveDaySec, WebSeconds: s.WebSeconds, APISeconds: s.APISeconds,
		TopPodcasts: top, ByHour: hours, ByWeekday: days,
	}
}
