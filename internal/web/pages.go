package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/extras"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/store"
)

const perPage = 40

type homeData struct {
	Resume     []store.EpisodeView
	Fresh      []store.EpisodeView
	List       string // which list of new episodes: listDownloaded or listAll
	Podcasts   []library.Podcast
	Queued     int
	InboxCount int
	Troubled   []trouble // for the administrator: the feeds that seem gone
}

// trouble is a feed that has failed for days.
// The three lists of new episodes on the home page.
const (
	listDownloaded = "telecharges" // what the server already has
	listAll        = "tous"        // every recent episode of the podcasts that are followed
	listFavorites  = "favoris"     // recent episodes of the user's favorite podcasts
)

const listCookie = "nozcast_home"

// homeList says which list of new episodes to show: the one asked for, which is kept for
// the next visits, or else the one kept, or else the downloaded episodes.
func homeList(rw http.ResponseWriter, r *http.Request) string {
	asked := r.URL.Query().Get("liste")
	if asked == listDownloaded || asked == listAll || asked == listFavorites {
		http.SetCookie(rw, &http.Cookie{
			Name: listCookie, Value: asked, Path: "/", MaxAge: 365 * 24 * 3600,
			HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode,
		})
		return asked
	}
	if c, err := r.Cookie(listCookie); err == nil && (c.Value == listAll || c.Value == listFavorites) {
		return c.Value
	}
	return listDownloaded
}

type trouble struct {
	ID    int64
	Title string
	Gone  bool // the host says that it does not exist any more
	Days  int
}

func (w *web) home(rw http.ResponseWriter, r *http.Request) (page, error) {
	var d homeData
	var err error
	list := func(f store.EpisodeFilter) (episodes []store.EpisodeView, total int) {
		if err == nil {
			episodes, total, err = w.Episodes(r.Context(), f)
		}
		return episodes, total
	}
	// What was started is resumed whether it was downloaded or streamed; what is new
	// is only what the server has already downloaded, the rest being the back catalogue.
	d.Resume, _ = list(store.EpisodeFilter{Listening: store.InProgress, ByListening: true, Limit: 8})
	d.List = homeList(rw, r)
	// Sorting the inbox does not empty the favorites: they are followed closely.
	fresh := store.EpisodeFilter{Listening: store.Unplayed, State: store.StateDownloaded, ExcludeDismissed: true, Limit: 8}
	switch d.List {
	case listAll:
		fresh = store.EpisodeFilter{Listening: store.Unplayed, Subscribed: true, ExcludeDismissed: true, Limit: 8}
	case listFavorites:
		fresh = store.EpisodeFilter{Listening: store.Unplayed, Favorite: true, Limit: 8}
	}
	d.Fresh, _ = list(fresh)
	_, d.Queued = list(store.EpisodeFilter{Queued: true, Limit: 1})
	_, d.InboxCount = list(store.EpisodeFilter{Inbox: true, PublishedSince: inboxSince(defaultInboxDays), Limit: 1})
	if err != nil {
		return page{}, err
	}
	podcasts, err := w.Podcasts(r.Context())
	for _, p := range podcasts {
		if p.Subscribed && p.Favorite && len(d.Podcasts) < 6 {
			d.Podcasts = append(d.Podcasts, p)
		}
	}
	for _, p := range podcasts {
		if p.Subscribed && !p.Favorite && len(d.Podcasts) < 6 {
			d.Podcasts = append(d.Podcasts, p)
		}
	}
	if user, _ := auth.UserFrom(r.Context()); err == nil && user.Admin {
		var troubled []store.Podcast
		troubled, err = w.Troubled(r.Context())
		for _, p := range troubled {
			d.Troubled = append(d.Troubled, trouble{p.ID, p.Title, p.FeedGone(), max(1, int(time.Since(p.FailingSince)/(24*time.Hour)))})
		}
	}
	return page{template: "home", Title: translator(r).T("nav.home"), Section: "home", Data: d}, err
}

type podcastsData struct {
	Favorites, Subscribed, Others []library.Podcast
	Folders                       []store.Folder
	ActiveFolder                  *store.Folder
}

func (w *web) podcastsPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	podcasts, err := w.Podcasts(r.Context())
	if err != nil {
		return page{}, err
	}
	folders, err := w.DB.ListFolders(r.Context())
	if err != nil {
		return page{}, err
	}
	d := podcastsData{Folders: folders}
	activeID, _ := strconv.ParseInt(r.URL.Query().Get("dossier"), 10, 64)
	var allowed map[int64]bool
	if activeID > 0 {
		for i := range folders {
			if folders[i].ID == activeID {
				d.ActiveFolder = &folders[i]
				allowed = make(map[int64]bool, len(folders[i].PodcastIDs))
				for _, pid := range folders[i].PodcastIDs {
					allowed[pid] = true
				}
				break
			}
		}
	}
	for _, p := range podcasts {
		if allowed != nil && !allowed[p.ID] {
			continue
		}
		if p.Favorite && allowed == nil {
			d.Favorites = append(d.Favorites, p)
		}
		if p.Subscribed {
			d.Subscribed = append(d.Subscribed, p)
		} else {
			d.Others = append(d.Others, p)
		}
	}
	return page{template: "podcasts", Title: translator(r).T("nav.library"), Section: "library", Data: d}, nil
}

// episodeList is a list of episodes shown part by part.
type episodeList struct {
	Episodes   []store.EpisodeView
	Total      int
	More       string // address of the next part
	Where      string // "podcast" when the name of the podcast goes without saying
	Selectable bool   // show batch checkboxes bound to #batch-form
	Triage     string // "inbox" or "dismissed" for quick triage actions on /boite
	Matches    map[int64]store.SearchMatch
}

func (w *web) episodeList(r *http.Request, f store.EpisodeFilter) (episodeList, error) {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	n = min(max(n, 1), 1_000_000)
	f.Limit, f.Offset = perPage, (n-1)*perPage
	episodes, total, err := w.Episodes(r.Context(), f)
	list := episodeList{Episodes: episodes, Total: total}
	if err == nil && strings.TrimSpace(f.Search) != "" && len(episodes) > 0 {
		ids := make([]int64, len(episodes))
		for i, e := range episodes {
			ids[i] = e.Episode.ID
		}
		if matches, mErr := w.DB.SearchMatches(r.Context(), f.Search, ids); mErr == nil {
			list.Matches = matches
		}
	}
	if n*perPage < total {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(n+1))
		list.More = r.URL.Path + "?" + q.Encode()
	}
	return list, err
}

type choice struct {
	Label, URL string
	Selected   bool
}

type folderChoice struct {
	ID      int64
	Name    string
	Checked bool
}

type podcastData struct {
	library.Podcast
	Groups        []store.Group // when the podcast sorts its episodes in groups
	Group         int64         // the group asked for, store.NoGroup for the episodes in none, 0 for any
	Ungrouped     int           // episodes in no group
	Folders       []folderChoice
	FolderSummary string
	List          episodeList
	Filters       []choice
	Search        string
	Seasons       []store.SeasonCount // given by the feed, listed only when there are several
	Season        int                 // the one chosen, 0 for all
	Filter        string              // the chosen filter, kept by the season menu
	Next          *store.EpisodeView  // what the play button starts
}

var podcastFilters = []struct {
	key, label string
	filter     store.EpisodeFilter
}{
	{"", "filter.all", store.EpisodeFilter{}},
	{"non-ecoutes", "filter.unplayed", store.EpisodeFilter{Listening: store.Unplayed, State: store.StateDownloaded}},
	{"en-cours", "filter.in_progress", store.EpisodeFilter{Listening: store.InProgress}},
	{"telecharges", "filter.downloaded", store.EpisodeFilter{State: store.StateDownloaded}},
	{"absents", "filter.missing", store.EpisodeFilter{State: store.StateMissing}},
}

func (w *web) podcastPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	d := podcastData{Search: r.URL.Query().Get("q")}
	if d.Podcast, err = w.Podcast(r.Context(), id); err != nil {
		return page{}, err
	}
	if allFolders, fErr := w.DB.ListFolders(r.Context()); fErr != nil {
		return page{}, fErr
	} else {
		var names []string
		for _, fl := range allFolders {
			checked := slices.Contains(d.Podcast.FolderIDs, fl.ID)
			d.Folders = append(d.Folders, folderChoice{ID: fl.ID, Name: fl.Name, Checked: checked})
			if checked {
				names = append(names, fl.Name)
			}
		}
		d.FolderSummary = strings.Join(names, ", ")
	}
	d.Season, _ = strconv.Atoi(r.URL.Query().Get("saison"))
	if d.Podcast.GroupsEnabled {
		if d.Groups, err = w.DB.ListGroups(r.Context(), id); err != nil {
			return page{}, err
		}
	}
	d.Ungrouped = d.Stats.Episodes
	for _, g := range d.Groups {
		d.Ungrouped -= g.Episodes
	}
	d.Group, _ = strconv.ParseInt(r.URL.Query().Get("groupe"), 10, 64)
	if !slices.ContainsFunc(d.Groups, func(g store.Group) bool { return g.ID == d.Group }) && !(d.Group == store.NoGroup && len(d.Groups) > 0) {
		d.Group = 0 // no such group here
	}
	d.Filter = r.URL.Query().Get("filtre")
	if seasons, err := w.DB.Seasons(r.Context(), id); err != nil {
		return page{}, err
	} else if len(seasons) > 1 {
		d.Seasons = seasons
	} else {
		d.Season = 0 // nothing to choose from
	}
	selected := store.EpisodeFilter{}
	for _, f := range podcastFilters {
		if f.key == "absents" && d.Stats.Missing == 0 {
			continue
		}
		q := url.Values{}
		if f.key != "" {
			q.Set("filtre", f.key)
		}
		if d.Search != "" {
			q.Set("q", d.Search)
		}
		if d.Season > 0 {
			q.Set("saison", strconv.Itoa(d.Season))
		}
		if d.Group != 0 {
			q.Set("groupe", strconv.FormatInt(d.Group, 10))
		}
		c := choice{Label: translator(r).T(f.label), URL: r.URL.Path, Selected: f.key == r.URL.Query().Get("filtre")}
		if len(q) > 0 {
			c.URL += "?" + q.Encode()
		}
		if c.Selected {
			selected = f.filter
		}
		d.Filters = append(d.Filters, c)
	}
	selected.PodcastID, selected.Search, selected.Season, selected.Group = id, d.Search, d.Season, d.Group
	if d.List, err = w.episodeList(r, selected); err != nil {
		return page{}, err
	}
	d.List.Where = "podcast"
	d.List.Selectable = true

	for _, listening := range []store.ListeningState{store.InProgress, store.Unplayed} {
		f := store.EpisodeFilter{PodcastID: id, Listening: listening, ByListening: listening == store.InProgress, Limit: 1}
		if listening == store.Unplayed {
			f.State = store.StateDownloaded // what was started comes whatever its state, what is new only if downloaded
		}
		next, _, err := w.Episodes(r.Context(), f)
		if err != nil {
			return page{}, err
		}
		if len(next) > 0 {
			d.Next = &next[0]
			break
		}
	}
	return page{template: "podcast", Title: d.Title, Section: "library", Data: d}, nil
}

func (w *web) episodePage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	e, err := w.Episode(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	d := episodeData{View: e}
	if d.Playlists, err = w.DB.ListPlaylists(r.Context()); err != nil {
		return page{}, err
	}
	// What the feed announces besides the audio is asked for to its host once the rest of the page is there.
	// Chapters embedded in a downloaded audio file are local and read immediately.
	if e.Episode.ChaptersURL != "" {
		d.Chapters.Announced = true
		if d.Chapters.Asked = r.URL.Query().Get("chapitres") != ""; d.Chapters.Asked {
			d.Chapters.List, d.Chapters.Failed = askExtra(w, r, w.Library.Chapters, id)
		}
	} else if e.AudioPath != "" || e.EmbeddedChapters {
		if list, _ := askExtra(w, r, w.Library.Chapters, id); len(list) > 0 {
			d.Chapters = extra[extras.Chapter]{Announced: true, Asked: true, List: list}
		}
	}
	if e.Episode.TranscriptURL != "" {
		d.Transcript.Announced = true
		if d.Transcript.Asked = r.URL.Query().Get("transcription") != ""; d.Transcript.Asked {
			d.Transcript.List, d.Transcript.Failed = askExtra(w, r, w.Library.Transcript, id)
			d.Transcript.Timed = len(d.Transcript.List) > 0 && d.Transcript.List[0].Start >= 0
		}
	}
	d.Bookmarks, err = w.DB.ListBookmarks(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	return page{template: "episode", Title: e.Episode.Title, Section: "library", Data: d}, nil
}

// episodeData is what the page of an episode shows.
type episodeData struct {
	View       store.EpisodeView
	Playlists  []store.Playlist // those of the person, to add the episode to one
	Bookmarks  []store.Bookmark // timestamped notes of the person on this episode
	Chapters   extra[extras.Chapter]
	Transcript extra[extras.Segment]
}

// extra is a file the feed announces for an episode: its chapters or its transcript.
type extra[T any] struct {
	Announced bool // the feed announces it: the page has a place for it
	Asked     bool // the host was asked, which the page does after it is shown
	Failed    bool
	Timed     bool // the passages say when they are said
	List      []T
}

// askExtra asks for the chapters or the transcript of an episode. A host that does not answer
// is not an error of the page: the section says so and the rest is shown.
func askExtra[T any](w *web, r *http.Request, ask func(context.Context, int64) ([]T, error), id int64) (list []T, failed bool) {
	list, err := ask(r.Context(), id)
	switch {
	case err == nil:
		return list, false
	case errors.Is(err, library.ErrNoChapters), errors.Is(err, library.ErrNoTranscript):
		return nil, false
	}
	if r.Context().Err() == nil {
		w.log.Warn("chapters or transcript not available", "episode", id, "error", err)
	}
	return nil, true
}

type searchData struct {
	Query     string
	Podcasts  []library.Podcast
	List      episodeList
	Directory directoryData
}

// directoryData is what the directory found, which is asked for once the rest of the page is there.
type directoryData struct {
	Show        bool // the words are enough to ask
	Asked       bool
	Failed      bool
	Source      string   // "apple", "fyyd" or "podcastindex"
	SourceLabel string   // display name of the selected source
	Sources     []choice // available directories, to switch between them
	Found       []directoryResult
}

type directoryResult struct {
	directory.Podcast
	Tint         int64
	Picture      string // address of the picture on this server
	InLibrary    int64  // the podcast, when it is already there
	Unsubscribed bool   // and it is not subscribed
}

func (w *web) searchPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	d := searchData{Query: r.URL.Query().Get("q")}
	p := page{template: "search", Title: translator(r).T("nav.search"), Section: "search", Data: d}
	wanted := store.Fold(d.Query)
	if wanted == "" {
		return p, nil
	}
	podcasts, err := w.Podcasts(r.Context())
	if err != nil {
		return p, err
	}
	for _, podcast := range podcasts {
		if contains(store.Fold(podcast.Title), wanted) {
			d.Podcasts = append(d.Podcasts, podcast)
		}
	}
	d.List, err = w.episodeList(r, store.EpisodeFilter{Search: d.Query})
	// The directory is for the administrator, who is the one to add podcasts.
	user, _ := auth.UserFrom(r.Context())
	if d.Directory.Show = user.Admin && utf8.RuneCountInString(strings.TrimSpace(d.Query)) >= 2; d.Directory.Show {
		source := r.URL.Query().Get("source")
		if source == "" || !w.find.HasSource(source) {
			source = directory.SourceApple
		}
		d.Directory.Source = source
		d.Directory.SourceLabel = sourceLabel(translator(r), source)
		for _, s := range w.find.Sources() {
			q := url.Values{"q": {d.Query}, "annuaire": {"1"}}
			if s != directory.SourceApple {
				q.Set("source", s)
			}
			d.Directory.Sources = append(d.Directory.Sources, choice{
				Label:    sourceLabel(translator(r), s),
				URL:      "/chercher?" + q.Encode(),
				Selected: s == source,
			})
		}
		if r.URL.Query().Get("annuaire") != "" {
			d.Directory.Asked = true
			d.Directory.Found, d.Directory.Failed = w.askDirectory(r, source, d.Query)
		}
	}
	p.Data = d
	return p, err
}

// askDirectory searches the chosen directory for podcasts to subscribe to.
func (w *web) askDirectory(r *http.Request, source, words string) (found []directoryResult, failed bool) {
	podcasts, err := w.find.SearchIn(r.Context(), source, words)
	if err != nil {
		if r.Context().Err() == nil {
			w.log.Warn("directory search failed", "source", source, "error", err)
		}
		return nil, true
	}
	for i, p := range podcasts {
		result := directoryResult{Podcast: p, Tint: int64(i)}
		if p.ImageURL != "" {
			result.Picture = "/annuaire/image?u=" + url.QueryEscape(p.ImageURL)
		}
		if known, err := w.DB.PodcastByFeedURL(r.Context(), p.FeedURL); err == nil {
			result.InLibrary, result.Unsubscribed = known.ID, !known.Subscribed
		}
		found = append(found, result)
	}
	return found, false
}

// sourceLabel returns the display name of a directory source.
func sourceLabel(tr *i18n.Translator, source string) string {
	switch source {
	case directory.SourceFyyd:
		return tr.T("search.source.fyyd")
	case directory.SourcePodcastIndex:
		return tr.T("search.source.podcastindex")
	default:
		return tr.T("search.source.apple")
	}
}

// directoryImage serves a picture of the directory: the browser only talks to this server.
func (w *web) directoryImage(rw http.ResponseWriter, r *http.Request) {
	if err := w.find.ServeImage(rw, r, r.URL.Query().Get("u")); err != nil {
		http.NotFound(rw, r) // the cover then keeps its initials
	}
}

type queueData struct {
	Episodes []store.EpisodeView
	ToHear   float64 // seconds left in all of them
	AtLeast  bool    // the length of some is not known
}

func (w *web) queuePage(rw http.ResponseWriter, r *http.Request) (page, error) {
	episodes, _, err := w.Episodes(r.Context(), store.EpisodeFilter{Queued: true})
	d := queueData{Episodes: episodes}
	for _, e := range episodes {
		if e.Length() <= 0 {
			d.AtLeast = true
			continue
		}
		d.ToHear += e.Length()
		if e.Listening() == store.InProgress {
			d.ToHear -= min(e.Position, e.Length())
		}
	}
	return page{template: "queue", Title: translator(r).T("nav.queue"), Section: "queue", Data: d}, err
}

type downloadsData struct {
	library.Overview
	Downloading []store.EpisodeView
	Next        []store.EpisodeView // the next ones only
	Failures    []store.EpisodeView
	Podcasts    []library.Podcast
}

func (w *web) downloadsPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	var d downloadsData
	var err error
	if d.Overview, err = w.Overview(r.Context()); err != nil {
		return page{}, err
	}
	pending, _, err := w.Episodes(r.Context(), store.EpisodeFilter{State: store.StatePending, Limit: 30})
	if err != nil {
		return page{}, err
	}
	for _, e := range pending {
		if e.State == library.StateDownloading {
			d.Downloading = append(d.Downloading, e)
		} else if len(d.Next) < 10 {
			d.Next = append(d.Next, e)
		}
	}
	if d.Failures, _, err = w.Episodes(r.Context(), store.EpisodeFilter{State: store.StateFailed, Limit: 100}); err != nil {
		return page{}, err
	}
	podcasts, err := w.Podcasts(r.Context())
	for _, p := range podcasts {
		if p.Subscribed || p.Stats.Episodes > 0 {
			d.Podcasts = append(d.Podcasts, p)
		}
	}
	return page{template: "downloads", Title: translator(r).T("nav.downloads"), Section: "downloads", Data: d}, err
}

func (w *web) addPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	return page{template: "add", Title: translator(r).T("add.title"), Section: "library", Data: form{}}, nil
}

// confirmData is what the administrator sees to check that a feed is the right one.
type confirmData struct {
	Podcast library.Podcast
	Latest  []store.EpisodeView
}

// confirmPage shows the podcast of an address that was just read, with its latest episodes.
func (w *web) confirmPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	p, err := w.Podcast(r.Context(), id)
	if err != nil {
		return page{}, err
	}
	if p.Subscribed { // nothing left to confirm
		http.Redirect(rw, r, fmt.Sprintf("/podcasts/%d", id), http.StatusSeeOther)
		return page{}, nil
	}
	latest, _, err := w.Episodes(r.Context(), store.EpisodeFilter{PodcastID: id, Limit: 3})
	if err != nil {
		return page{}, err
	}
	return page{template: "confirm", Title: translator(r).T("confirm.title"), Section: "library", Data: confirmData{p, latest}}, nil
}

// downloadModes are the choices of the page of settings, with their texts.
type downloadMode struct {
	Mode        store.DownloadMode
	Label, Hint string
}

func downloadModes(tr *i18n.Translator) []downloadMode {
	return []downloadMode{
		{store.ModeAuto, tr.T("mode.auto"), tr.T("mode.auto.hint")},
		{store.ModeManual, tr.T("mode.manual"), tr.T("mode.manual.hint")},
		{store.ModeStream, tr.T("mode.stream"), tr.T("mode.stream.hint")},
	}
}

// checkIntervals are the intervals between two checks of a feed that can be chosen.
type checkInterval struct {
	Minutes int
	Label   string
}

func checkIntervals(tr *i18n.Translator) []checkInterval {
	return []checkInterval{
		{0, tr.T("interval.server")}, {30, tr.T("interval.30")}, {60, tr.T("interval.60")}, {120, tr.T("interval.120")},
		{360, tr.T("interval.360")}, {720, tr.T("interval.720")}, {1440, tr.T("interval.1440")},
	}
}

type editData struct {
	library.Podcast
	Groups    []store.Group
	Analyzed  bool // the owner asked for the analysis of the titles
	Proposals []store.Proposal
	Tab       string
	Tabs      []choice
	LocalFeed string
	Max       int
	// AutoDelete tells whether this server applies the rule that limits the copies of a podcast.
	AutoDelete bool
}

var editTabs = []struct{ key, label string }{{"details", "edit.tab.details"}, {"couverture", "edit.tab.cover"}, {"programmation", "edit.tab.schedule"}, {"groupes", "edit.tab.groups"}}

func (w *web) editPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	id, err := pathID(r)
	if err != nil {
		return page{}, err
	}
	d := editData{Tab: r.URL.Query().Get("onglet"), Max: store.MaxNewPerCheckLimit, AutoDelete: w.Scheduler.AutoDelete()}
	if d.Podcast, err = w.Podcast(r.Context(), id); err != nil {
		return page{}, err
	}
	if !slices.ContainsFunc(editTabs, func(t struct{ key, label string }) bool { return t.key == d.Tab }) {
		d.Tab = "details"
	}
	for _, t := range editTabs {
		d.Tabs = append(d.Tabs, choice{Label: translator(r).T(t.label), URL: fmt.Sprintf("/podcasts/%d/modifier?onglet=%s", id, t.key), Selected: t.key == d.Tab})
	}
	if d.LocalFeed, err = w.LocalFeed(r.Context(), id, false); err != nil {
		return page{}, err
	}
	if d.Tab == "groupes" && d.GroupsEnabled {
		if d.Groups, err = w.DB.ListGroups(r.Context(), id); err != nil {
			return page{}, err
		}
		if d.Analyzed = r.URL.Query().Get("analyser") != ""; d.Analyzed {
			if d.Proposals, err = w.DB.AnalyzeGroups(r.Context(), id); err != nil {
				return page{}, err
			}
		}
	}
	return page{template: "edit", Title: translator(r).T("edit.page_title", d.Title), Section: "library", Data: d}, nil
}
