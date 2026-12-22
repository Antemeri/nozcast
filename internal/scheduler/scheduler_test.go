package scheduler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

var start = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// fixture is a Scheduler with a fake podcast host and a fake clock.
type fixture struct {
	*Scheduler
	t     *testing.T
	host  string
	log   bytes.Buffer
	clock time.Time

	mu       sync.Mutex
	pages    map[string]string // content by path; "301 <path>" and "404" are special
	requests int
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t, clock: start, pages: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests++
		page := f.pages[r.URL.Path]
		if to, moved := strings.CutPrefix(page, "301 "); moved {
			http.Redirect(w, r, to, http.StatusMovedPermanently)
			return
		}
		etag := fmt.Sprintf(`"%x"`, page)
		switch {
		case page == "" || page == "404":
			http.NotFound(w, r)
		case r.Header.Get("If-None-Match") == etag:
			w.WriteHeader(http.StatusNotModified)
		default:
			w.Header().Set("ETag", etag)
			w.Write([]byte(page))
		}
	}))
	t.Cleanup(srv.Close)
	f.host = srv.URL

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	files := downloads.New(t.TempDir())
	if err := files.Mark(); err != nil {
		t.Fatal(err)
	}
	f.Scheduler = New(db, files, slog.New(slog.NewTextHandler(&f.log, nil)), "test", time.Hour).WithClient(feeds.NewClient("test"))
	f.now = func() time.Time { return f.clock }
	return f
}

func (f *fixture) page(path, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pages[path] = content
}

// feed writes a feed with one episode per GUID, each with its own title and date.
func feed(title string, guids ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<rss version="2.0"><channel><title>%s</title>`, title)
	for _, g := range guids {
		fmt.Fprintf(&b, `<item><title>Episode %s</title><guid>%s</guid><pubDate>%s</pubDate><enclosure url="https://x.example/%s.mp3" type="audio/mpeg"/></item>`,
			g, g, start.AddDate(0, 0, -len(g)-int(g[0])).Format(time.RFC1123Z), g)
	}
	return b.String() + `</channel></rss>`
}

func (f *fixture) add(path string) Result {
	f.t.Helper()
	res, err := f.Add(f.t.Context(), f.host+path)
	if err != nil {
		f.t.Fatalf("Add(%s) error = %v", path, err)
	}
	return res
}

// later advances the clock and runs the due checks.
func (f *fixture) later(d time.Duration) int {
	f.t.Helper()
	f.clock = f.clock.Add(d)
	n, err := f.RunOnce(f.t.Context())
	if err != nil {
		f.t.Fatalf("RunOnce() error = %v", err)
	}
	return n
}

func (f *fixture) podcast(id int64) store.Podcast {
	f.t.Helper()
	p, err := f.db.GetPodcast(f.t.Context(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) snapshots(slug string) int {
	names, _ := filepath.Glob(f.files.Path(slug + "/feed-snapshots/*"))
	return len(names)
}

func TestAddSavesAndDownloadsThePodcast(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1", "2"))

	res := f.add("/a")
	if !res.New || res.Added != 2 || res.Podcast.Title != "Pod" || res.Podcast.ID != 1 || res.Podcast.EpisodeCount != 2 {
		t.Errorf("Add() = %+v, want the new podcast 1 with 2 episodes", res)
	}
	if _, err := os.Stat(f.files.Path("pod/podcast.json")); err != nil {
		t.Error(err)
	}
	if n := f.snapshots("pod"); n != 1 {
		t.Errorf("%d snapshots, want 1", n)
	}
	if res := f.add("/a"); res.New || !res.NotModified || res.Podcast.ID != 1 {
		t.Errorf("second Add() = %+v, want podcast 1, not modified", res)
	}
}

func TestAddFollowsAMove(t *testing.T) {
	f := newFixture(t)
	f.page("/old", "301 /new")
	f.page("/older", "301 /old")
	f.page("/new", feed("Pod", "1"))

	if got := f.add("/old").Podcast.FeedURL; got != f.host+"/new" {
		t.Errorf("feed address = %q, want the new one", got)
	}
	for _, path := range []string{"/old", "/new", "/older", "/older"} {
		if res := f.add(path); res.New || res.Podcast.ID != 1 {
			t.Errorf("Add(%s) = %+v, want podcast 1", path, res)
		}
	}
}

func TestAddSavesNothingOnError(t *testing.T) {
	f := newFixture(t)
	f.page("/html", "<html></html>")
	for _, path := range []string{"/missing", "/html"} {
		if _, err := f.Add(t.Context(), f.host+path); err == nil {
			t.Errorf("Add(%s) error = nil, want an error", path)
		}
	}
	if ps, err := f.db.ListPodcasts(t.Context()); err != nil || len(ps) != 0 {
		t.Errorf("podcasts = %v, %v, want none", ps, err)
	}
}

func TestRefreshFindsNewEpisodes(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1", "2"))
	f.add("/a")

	if n := f.later(59 * time.Minute); n != 0 {
		t.Errorf("%d checks before one hour, want none", n)
	}
	if n := f.later(time.Minute); n != 1 {
		t.Errorf("%d checks after one hour, want 1", n)
	}
	if f.snapshots("pod") != 1 || !f.podcast(1).LastFetchedAt.Equal(f.clock) {
		t.Errorf("unchanged feed: %d snapshots, checked at %v", f.snapshots("pod"), f.podcast(1).LastFetchedAt)
	}

	f.page("/a", feed("Pod", "2", "3")) // the host dropped the first episode
	f.later(time.Hour)
	if n := f.podcast(1).EpisodeCount; n != 3 {
		t.Errorf("%d episodes, want 3: the dropped one stays", n)
	}
	if n := f.snapshots("pod"); n != 2 {
		t.Errorf("%d snapshots, want 2", n)
	}
	if !strings.Contains(f.log.String(), "added=1") {
		t.Errorf("log = %s, want the new episode", f.log.String())
	}
}

func TestRefreshSpacesOutFailures(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1"))
	f.add("/a")
	f.page("/a", "404")

	for i, hours := range []time.Duration{1, 1, 2, 4, 8, 16, 24, 24} { // the first hour is the usual interval
		if n := f.later(hours*time.Hour - time.Second); n != 0 {
			t.Errorf("step %d: checked too early", i)
		}
		if n := f.later(time.Second); n != 1 {
			t.Errorf("step %d: not checked after %d h", i, hours)
		}
	}
	p := f.podcast(1)
	if p.EpisodeCount != 1 || !strings.Contains(p.LastError, "404") || p.FetchFailures != 8 {
		t.Errorf("podcast = %+v, want its episode kept and the error recorded", p)
	}

	f.page("/a", feed("Pod", "1", "2"))
	f.later(24 * time.Hour)
	if p := f.podcast(1); p.EpisodeCount != 2 || p.LastError != "" || p.FetchFailures != 0 {
		t.Errorf("back to normal: %+v", p)
	}
}

func TestRefreshAdoptsANewAddress(t *testing.T) {
	f := newFixture(t)
	f.page("/old", feed("Pod", "1", "2"))
	f.add("/old")
	f.page("/old", "301 /new")
	f.page("/new", feed("Pod", "2", "3"))
	f.later(time.Hour)

	p := f.podcast(1)
	if p.FeedURL != f.host+"/new" || p.EpisodeCount != 3 {
		t.Errorf("podcast at %q with %d episodes, want the new address and 3", p.FeedURL, p.EpisodeCount)
	}
	if b, _ := os.ReadFile(f.files.Path("pod/podcast.json")); !strings.Contains(string(b), f.host+"/new") {
		t.Errorf("podcast.json = %s, want the new address", b)
	}
	if res := f.add("/old"); res.New {
		t.Error("the former address adds a second podcast")
	}
}

func TestRefreshRefusesAnUnrelatedAddress(t *testing.T) {
	f := newFixture(t)
	f.page("/old", feed("Pod", "1"))
	f.add("/old")
	f.page("/old", "301 /ads")
	f.page("/ads", feed("Casino", "8", "9"))
	f.later(time.Hour)

	p := f.podcast(1)
	if p.FeedURL != f.host+"/old" || p.Title != "Pod" || p.EpisodeCount != 1 || p.LastError == "" {
		t.Errorf("podcast = %+v, want it untouched, with an error", p)
	}
	if n := f.snapshots("pod"); n != 1 {
		t.Errorf("%d snapshots, want 1", n)
	}
}

func TestRefreshKeepsTwoPodcastsApart(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod A", "1"))
	f.page("/b", feed("Pod B", "1", "2"))
	f.add("/a")
	f.add("/b")
	f.page("/a", "301 /b") // now the same feed
	f.later(time.Hour)
	if a, b := f.podcast(1), f.podcast(2); a.FeedURL != f.host+"/a" || b.FeedURL != f.host+"/b" || a.LastError != "" || a.EpisodeCount != 2 {
		t.Errorf("podcasts = %+v and %+v, want both to keep their address and work", a, b)
	}
}

func TestRunOnceNeedsTheDownloadsFolder(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1"))
	f.add("/a")
	if err := os.Remove(f.files.Path(".nozcast-downloads")); err != nil {
		t.Fatal(err)
	}
	f.requests = 0
	f.clock = f.clock.Add(time.Hour)
	if _, err := f.RunOnce(t.Context()); err == nil || f.requests != 0 {
		t.Errorf("error = %v after %d requests, want an error and none", err, f.requests)
	}
	if p := f.podcast(1); p.FetchFailures != 0 {
		t.Error("the missing disk counts as a failure of the feed")
	}
}

func TestStoppingIsNotAFailure(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1"))
	p := f.add("/a").Podcast
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Refresh(ctx, p); err == nil {
		t.Error("error = nil, want an error")
	}
	if p := f.podcast(1); p.FetchFailures != 0 {
		t.Error("stopping the server counts as a failure of the feed")
	}
}

func TestLogsHaveNoFeedAddress(t *testing.T) {
	f := newFixture(t)
	f.page("/secret", feed("Pod", "1"))
	f.add("/secret")
	f.page("/secret", "301 /secret-too")
	f.page("/secret-too", feed("Pod", "1", "2"))
	f.later(time.Hour)
	f.page("/secret-too", "404")
	f.later(time.Hour)
	if strings.Contains(f.log.String(), "secret") || !strings.Contains(f.log.String(), "404") {
		t.Errorf("log = %s, want the failure without any address", f.log.String())
	}
}

func TestSubscribe(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.AddUnsubscribed(t.Context(), store.Podcast{FeedURL: f.host + "/a", Title: "Old title"}, start); err != nil {
		t.Fatal(err)
	}
	if f.later(48*time.Hour) != 0 || f.requests != 0 {
		t.Errorf("unsubscribed podcast: %d requests, want none", f.requests)
	}

	if _, err := f.Subscribe(t.Context(), f.podcast(1)); err == nil { // the page does not exist yet
		t.Error("Subscribe() with a dead feed: error = nil, want an error")
	}
	if p := f.podcast(1); p.Subscribed || p.EpisodeCount != 0 {
		t.Errorf("podcast = %+v, want it still unsubscribed", p)
	}

	f.page("/a", feed("Pod", "1", "2"))
	res, err := f.Subscribe(t.Context(), f.podcast(1))
	if err != nil || res.Added != 2 {
		t.Fatalf("Subscribe() = %+v, %v, want 2 episodes", res, err)
	}
	if p := f.podcast(1); !p.Subscribed || p.Title != "Pod" || f.snapshots("pod") != 1 {
		t.Errorf("podcast = %+v with %d snapshots, want it subscribed and saved", p, f.snapshots("pod"))
	}
	if got := f.queued(); len(got) != 0 {
		t.Errorf("queued = %v after subscribing, want nothing: the episodes already there are not downloaded on their own", got)
	}
	if stored, _, err := f.files.Read(); err != nil || len(stored) != 1 || !stored[0].Podcast.Subscribed {
		t.Errorf("downloads folder: %d podcasts, %v, want one that is subscribed", len(stored), err)
	}
	if n := f.later(time.Hour); n != 1 {
		t.Errorf("%d checks one hour later, want 1", n)
	}
}

func TestAddSubscribesAPodcastThatIsKnownButNot(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.AddUnsubscribed(t.Context(), store.Podcast{FeedURL: f.host + "/a", Title: "Old"}, start); err != nil {
		t.Fatal(err)
	}
	f.page("/a", feed("Pod", "1"))
	if res := f.add("/a"); res.New || !res.Podcast.Subscribed || res.Added != 1 {
		t.Errorf("Add() = %+v, want the known podcast subscribed with its episode", res)
	}
}

// queued lists the episodes waiting to be downloaded, by GUID.
func (f *fixture) queued() []string {
	f.t.Helper()
	ds, err := f.db.DueDownloads(f.t.Context(), 100, f.clock)
	if err != nil {
		f.t.Fatal(err)
	}
	var got []string
	for _, d := range ds {
		got = append(got, d.Episode.GUID)
	}
	return got
}

func TestFirstSubscriptionDownloadsNothing(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1", "2", "3"))
	if res := f.add("/a"); res.Queued != 0 || len(f.queued()) != 0 {
		t.Errorf("Add() queued %d (%v), want no download of the existing episodes", res.Queued, f.queued())
	}
}

func TestNewEpisodesAreDownloadedInAutomaticMode(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "2", "3"))
	f.add("/a")

	f.page("/a", feed("Pod", "1", "2", "3"))
	f.later(time.Hour)
	if got := f.queued(); len(got) != 1 || got[0] != "1" {
		t.Errorf("queued = %v, want only the new episode 1", got)
	}
	f.later(time.Hour)
	if got := f.queued(); len(got) != 1 {
		t.Errorf("queued = %v after another check, want the same single episode", got)
	}
}

func TestAtMostTheNewestEpisodesOfACheckAreDownloaded(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "9"))
	id := f.add("/a").Podcast.ID
	if err := f.db.UpdateSettings(t.Context(), id, store.Settings{Mode: store.ModeAuto, MaxNewPerCheck: 2}); err != nil {
		t.Fatal(err)
	}

	f.page("/a", feed("Pod", "1", "2", "3", "4", "9"))
	f.later(time.Hour)
	// The guids give the dates: the smaller the character, the newer the episode.
	if got := f.queued(); len(got) != 2 || got[0] != "1" || got[1] != "2" {
		t.Errorf("queued = %v, want the two newest of the four new episodes: 1 and 2", got)
	}
	eps, err := f.db.ListEpisodes(t.Context(), id)
	if err != nil || len(eps) != 5 {
		t.Errorf("%d episodes, %v, want all five kept", len(eps), err)
	}
}

func TestOtherModesDownloadNothingOnTheirOwn(t *testing.T) {
	for _, mode := range []store.DownloadMode{store.ModeManual, store.ModeStream} {
		t.Run(string(mode), func(t *testing.T) {
			f := newFixture(t)
			f.page("/a", feed("Pod", "9"))
			id := f.add("/a").Podcast.ID
			if err := f.db.UpdateSettings(t.Context(), id, store.Settings{Mode: mode, MaxNewPerCheck: 3}); err != nil {
				t.Fatal(err)
			}
			f.page("/a", feed("Pod", "1", "9"))
			f.later(time.Hour)
			if got := f.queued(); len(got) != 0 {
				t.Errorf("queued = %v, want nothing", got)
			}
			if eps, _ := f.db.ListEpisodes(t.Context(), id); len(eps) != 2 {
				t.Errorf("%d episodes, want the new one listed all the same", len(eps))
			}
		})
	}
}

func TestEachPodcastHasItsOwnInterval(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Fast", "1"))
	f.page("/b", feed("Slow", "2"))
	fast, slow := f.add("/a").Podcast.ID, f.add("/b").Podcast.ID
	for id, every := range map[int64]time.Duration{fast: 30 * time.Minute, slow: 24 * time.Hour} {
		if err := f.db.UpdateSettings(t.Context(), id, store.Settings{Mode: store.ModeAuto, MaxNewPerCheck: 3, CheckEvery: every}); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.later(30 * time.Minute); n != 1 {
		t.Errorf("%d checks after 30 minutes, want only the fast podcast", n)
	}
	if n := f.later(30 * time.Minute); n != 1 {
		t.Errorf("%d checks after an hour, want the fast podcast again", n)
	}
	if n := f.later(23 * time.Hour); n != 2 {
		t.Errorf("%d checks after a day, want both", n)
	}
}

func TestFailuresAreSpacedOutFromThePodcastInterval(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1"))
	id := f.add("/a").Podcast.ID
	if err := f.db.UpdateSettings(t.Context(), id, store.Settings{Mode: store.ModeAuto, MaxNewPerCheck: 3, CheckEvery: 6 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	f.page("/a", "404")
	f.later(6 * time.Hour)
	if p := f.podcast(id); p.FetchFailures != 1 || !p.NextFetchAt.Equal(f.clock.Add(6*time.Hour)) {
		t.Errorf("after a failure: %d failures, next check %v, want one failure and a retry in 6 hours (now %v)", p.FetchFailures, p.NextFetchAt, f.clock)
	}
}

// item is an episode of a feed written with its own title.
type item struct{ guid, title string }

// feedOf writes a feed whose episodes are listed newest first.
func feedOf(title string, items ...item) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<rss version="2.0"><channel><title>%s</title>`, title)
	for i, it := range items {
		fmt.Fprintf(&b, `<item><title>%s</title><guid>%s</guid><pubDate>%s</pubDate><enclosure url="https://x.example/%s.mp3" type="audio/mpeg"/></item>`,
			it.title, it.guid, start.Add(-time.Duration(i)*time.Hour).Format(time.RFC1123Z), it.guid)
	}
	return b.String() + `</channel></rss>`
}

// withGroups follows a podcast whose "Bonus :" episodes make a group with the given mode (nil: the podcast's).
func (f *fixture) withGroups(path string, podcast store.Settings, group *store.DownloadMode) int64 {
	f.t.Helper()
	f.page(path, feedOf("Pod", item{"o1", "Normal old"}))
	id := f.add(path).Podcast.ID
	ctx := f.t.Context()
	for _, err := range []error{
		f.db.UpdateSettings(ctx, id, podcast),
		f.db.SetGroupsEnabled(ctx, id, true),
	} {
		if err != nil {
			f.t.Fatal(err)
		}
	}
	// "Bonus :" must make a group by itself: the rule is given, as the owner does after the analysis.
	created, err := f.db.AddGroups(ctx, id, store.NewGroup{Name: "Bonus", Rule: store.Rule{Kind: store.RuleBefore, Value: "Bonus"}})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.SetGroupMode(ctx, created[0].ID, group); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func TestAGroupInAutomaticModeDownloadsInAManualPodcast(t *testing.T) {
	f := newFixture(t)
	auto := store.ModeAuto
	f.withGroups("/a", store.Settings{Mode: store.ModeManual, MaxNewPerCheck: 3}, &auto)

	f.page("/a", feedOf("Pod", item{"b1", "Bonus : coulisses"}, item{"n1", "Normal new"}, item{"o1", "Normal old"}))
	f.later(time.Hour)
	if got := f.queued(); len(got) != 1 || got[0] != "b1" {
		t.Errorf("queued = %v, want only the episode of the group that downloads by itself", got)
	}
}

func TestAStreamedGroupIsNotDownloadedInAnAutomaticPodcast(t *testing.T) {
	f := newFixture(t)
	stream := store.ModeStream
	f.withGroups("/a", store.Settings{Mode: store.ModeAuto, MaxNewPerCheck: 3}, &stream)

	f.page("/a", feedOf("Pod", item{"b1", "Bonus : coulisses"}, item{"n1", "Normal new"}, item{"o1", "Normal old"}))
	f.later(time.Hour)
	if got := f.queued(); len(got) != 1 || got[0] != "n1" {
		t.Errorf("queued = %v, want only the episode out of the streamed group", got)
	}
}

func TestOnlyDownloadedEpisodesCountAgainstTheLimitOfACheck(t *testing.T) {
	f := newFixture(t)
	stream := store.ModeStream
	f.withGroups("/a", store.Settings{Mode: store.ModeAuto, MaxNewPerCheck: 1}, &stream)

	f.page("/a", feedOf("Pod", item{"b1", "Bonus : un"}, item{"b2", "Bonus : deux"}, item{"n1", "Normal un"}, item{"n2", "Normal deux"}, item{"o1", "Normal old"}))
	f.later(time.Hour)
	if got := f.queued(); len(got) != 1 || got[0] != "n1" {
		t.Errorf("queued = %v, want the newest episode that is downloaded, n1: the streamed ones take no place", got)
	}
}

func TestPreviewListsTheEpisodesButKeepsThePodcastOutOfTheLibrary(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1", "2"))

	p, err := f.Preview(t.Context(), f.host+"/a")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Discovery || p.Subscribed || p.Title != "Pod" || p.EpisodeCount != 2 {
		t.Errorf("Preview() = %+v, want a discovery with its 2 episodes, not subscribed", p)
	}
	if got := f.queued(); len(got) != 0 {
		t.Errorf("queued downloads = %v: looking at a podcast downloads nothing", got)
	}
	if n := f.snapshots("pod"); n != 1 {
		t.Errorf("snapshots = %d, want a copy of the feed like any podcast", n)
	}
	// The scheduler leaves it alone.
	if n := f.later(48 * time.Hour); n != 0 {
		t.Errorf("RunOnce checked %d feeds: a preview is not checked", n)
	}
}

func TestPreviewOfAPodcastThatIsKnownAsksNoOne(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1"))
	res := f.add("/a")
	before := f.requests
	p, err := f.Preview(t.Context(), f.host+"/a")
	if err != nil || p.ID != res.Podcast.ID || !p.Subscribed || p.Discovery {
		t.Errorf("Preview() = %+v, %v, want the podcast of the library as it is", p, err)
	}
	if f.requests != before {
		t.Errorf("the host was asked %d more times", f.requests-before)
	}
}

func TestSubscribingToAPreviewBringsItIntoTheLibrary(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1", "2"))
	if _, err := f.Preview(t.Context(), f.host+"/a"); err != nil {
		t.Fatal(err)
	}
	res := f.add("/a")
	if res.New || !res.Podcast.Subscribed || res.Podcast.Discovery {
		t.Errorf("Add() = %+v, want the preview subscribed and in the library", res.Podcast)
	}
	if got := f.queued(); len(got) != 0 {
		t.Errorf("queued = %v: the first subscription downloads nothing", got)
	}
}

func TestPreviewSavesNothingOnError(t *testing.T) {
	f := newFixture(t)
	f.page("/a", "404")
	if _, err := f.Preview(t.Context(), f.host+"/a"); err == nil {
		t.Fatal("Preview() of a missing feed worked")
	}
	if all, _ := f.db.ListPodcasts(t.Context()); len(all) != 0 {
		t.Errorf("podcasts = %v, want none", all)
	}
}

// A feed that never changes is never saved again: without this, its podcast.json would stay the one of the first
// versions, which did not say that the podcast is subscribed.
func TestTheStartCompletesTheFilesOfTheFirstVersions(t *testing.T) {
	f := newFixture(t)
	f.page("/a", feed("Pod", "1"))
	f.add("/a")
	if err := os.WriteFile(f.files.Path("pod/podcast.json"), []byte(`{"title":"Pod","feed_url":"`+f.host+`/a"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for range 200 {
		if stored, _, err := f.files.Read(); err == nil && len(stored) == 1 && stored[0].Podcast.Subscribed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("podcast.json still does not say that the podcast is subscribed")
}

// webPage writes the page of a site that announces feeds.
func webPage(feeds ...string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><title>Un site</title>")
	for _, address := range feeds {
		fmt.Fprintf(&b, `<link rel="alternate" type="application/rss+xml" href="%s">`, address)
	}
	return b.String() + "</head><body><p>Bonjour</p></body></html>"
}

const articles = `<rss version="2.0"><channel><title>Le blog</title><item><title>Un article</title><guid>1</guid></item></channel></rss>`

func TestAddReadsTheFeedThatAPageAnnounces(t *testing.T) {
	f := newFixture(t)
	f.page("/site", webPage("/gone", "/articles", "/pod", "/other"))
	f.page("/articles", articles)
	f.page("/pod", feed("Pod", "1", "2"))
	f.page("/other", feed("Autre", "3"))

	res := f.add("/site")
	if !res.New || res.Podcast.Title != "Pod" || res.Podcast.FeedURL != f.host+"/pod" || !res.Podcast.Subscribed || res.Added != 2 {
		t.Errorf("Add() = %+v, want the first feed that has episodes, at its own address", res)
	}
	// The page is only a way to find it: a site may announce something else tomorrow.
	f.page("/site", webPage("/other"))
	if other := f.add("/site"); !other.New || other.Podcast.Title != "Autre" {
		t.Errorf("Add() of the page that changed = %+v, want the other podcast", other)
	}
	if all, _ := f.db.ListPodcasts(t.Context()); len(all) != 2 {
		t.Errorf("podcasts = %d, want 2", len(all))
	}
}

func TestAPageLeadsToThePodcastThatIsKnown(t *testing.T) {
	f := newFixture(t)
	f.page("/pod", feed("Pod", "1"))
	known := f.add("/pod").Podcast
	f.page("/site", webPage("/pod"))

	if res := f.add("/site"); res.New || res.Podcast.ID != known.ID {
		t.Errorf("Add() = %+v, want the podcast that is known", res)
	}
	f.page("/pod", "404") // its host is not asked
	if p, err := f.Preview(t.Context(), f.host+"/site"); err != nil || p.ID != known.ID {
		t.Errorf("Preview() = %+v, %v, want the podcast that is known", p, err)
	}
}

func TestPreviewReadsTheFeedThatAPageAnnounces(t *testing.T) {
	f := newFixture(t)
	f.page("/site", webPage("/pod"))
	f.page("/pod", feed("Pod", "1"))
	p, err := f.Preview(t.Context(), f.host+"/site")
	if err != nil || p.FeedURL != f.host+"/pod" || !p.Discovery || p.Subscribed {
		t.Errorf("Preview() = %+v, %v, want a preview of the feed", p, err)
	}
}

func TestAPageWithoutAPodcastIsRefused(t *testing.T) {
	for name, page := range map[string]string{
		"no feed": webPage(), "only articles": webPage("/articles"), "itself": webPage("/site"), "another page": webPage("/site2"), "a feed that is gone": webPage("/gone"),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.page("/site", page)
			f.page("/site2", webPage("/pod"))
			f.page("/articles", articles)
			f.page("/pod", feed("Pod", "1"))
			_, err := f.Add(t.Context(), f.host+"/site")
			var feedErr FeedError
			if !errors.As(err, &feedErr) || !strings.HasPrefix(err.Error(), "read feed: ") {
				t.Errorf("Add() error = %v, want the one of an address that is not a feed", err)
			}
			if all, _ := f.db.ListPodcasts(t.Context()); len(all) != 0 {
				t.Errorf("podcasts = %v, want none", all)
			}
		})
	}
}

// pages is a directory: the feeds by the address of the page. Those that have none fail.
type pages map[string]string

func (d pages) FeedOf(_ context.Context, page string) (string, bool, error) {
	feed, ok := d[page]
	if ok && feed == "" {
		return "", true, errors.New("no feed")
	}
	return feed, ok, nil
}

func TestThePageOfADirectoryLeadsToTheFeed(t *testing.T) {
	f := newFixture(t)
	f.page("/pod", feed("Pod", "1"))
	f.page("/other", feed("Autre", "2"))
	f.WithDirectory(pages{"https://directory.example/pod": f.host + "/pod", "https://directory.example/other": f.host + "/other", "https://directory.example/none": ""})

	res, err := f.Add(t.Context(), "https://directory.example/pod")
	if err != nil || !res.New || res.Podcast.FeedURL != f.host+"/pod" {
		t.Fatalf("Add() = %+v, %v, want the podcast of the page, at the address of its feed", res, err)
	}
	if again, err := f.Add(t.Context(), "https://directory.example/pod"); err != nil || again.New || again.Podcast.ID != res.Podcast.ID {
		t.Errorf("second Add() = %+v, %v, want the same podcast", again, err)
	}
	if p, err := f.Preview(t.Context(), "https://directory.example/other"); err != nil || p.FeedURL != f.host+"/other" || !p.Discovery {
		t.Errorf("Preview() = %+v, %v, want a preview of the feed", p, err)
	}
	_, err = f.Add(t.Context(), "https://directory.example/none")
	var feedErr FeedError
	if !errors.As(err, &feedErr) || !strings.Contains(err.Error(), "no feed") {
		t.Errorf("Add() of a podcast without a feed = %v, want the reason, as the fault of the feed", err)
	}
	if f.add("/pod").Podcast.ID != res.Podcast.ID { // the other addresses go on as before
		t.Error("the address of the feed no longer leads to the podcast")
	}
}
