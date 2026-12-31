package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
)

const feedXML = `<rss version="2.0"><channel><title>Neuf</title><description>d</description>
<item><title>Un</title><guid>g1</guid><pubDate>Wed, 16 Dec 2026 05:00:00 +0000</pubDate><enclosure url="https://h.example/1.mp3" type="audio/mpeg" length="5"/></item>
</channel></rss>`

type fixture struct {
	t     *testing.T
	h     http.Handler
	lib   *library.Library
	feeds *httptest.Server
	deny  bool
	dir   *fakeDirectory
	ep    int64 // the downloaded episode of podcast 1; ep+1 is not downloaded

	admin, member store.User
	user          store.User // who the requests come from: the administrator unless a test says otherwise
}

// Authenticate makes the fixture the Authenticator of the API.
func (f *fixture) Authenticate(http.ResponseWriter, *http.Request) (store.User, bool, error) {
	return f.user, !f.deny, nil
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	check(err)
	t.Cleanup(func() { db.Close() })
	f.admin, err = db.CreateUser(t.Context(), "alice", "hash", true, time.Now())
	check(err)
	f.member, err = db.CreateUser(t.Context(), "bob", "hash", false, time.Now())
	check(err)
	f.user = f.admin
	root := t.TempDir()
	files := downloads.New(root)
	check(files.Mark())
	log := slog.New(slog.DiscardHandler)
	f.dir = newFakeDirectory(t)
	find := directory.NewAt("test", f.dir.srv.URL)
	f.lib = library.New(db, files, scheduler.New(db, files, log, "test", time.Hour).WithClient(feeds.NewClient("test")).WithDirectory(find), library.Options{PublicURL: "https://noz.example", ThumbDir: t.TempDir(), WaveformDir: t.TempDir()}).WithLocalClients()
	t.Cleanup(f.lib.Close)
	f.h = NewHandler(f.lib, f, find, log, "1.2.3")
	f.feeds = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/site" {
			io.WriteString(w, `<!doctype html><link rel="alternate" type="application/rss+xml" href="/feed">`)
			return
		}
		if r.URL.Path != "/feed" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, feedXML)
	}))
	t.Cleanup(f.feeds.Close)

	res, err := db.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod", Description: "<p>d</p>"}, []store.Episode{
		{Identity: "a", Title: "Archivé", Description: "<p>notes</p>", PublishedAt: time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC), DurationSeconds: 100, EnclosureURL: "a"},
		{Identity: "b", Title: "Absent", EnclosureURL: "b"},
	}, time.Now())
	check(err)
	_, err = db.EnsureSlug(t.Context(), res.PodcastID, "pod")
	check(err)
	eps, err := db.ListEpisodes(t.Context(), res.PodcastID)
	check(err)
	f.ep = eps[0].ID
	check(os.MkdirAll(filepath.Join(root, "pod"), 0o755))
	check(os.WriteFile(filepath.Join(root, "pod", "a.mp3"), []byte("0123456789"), 0o644))
	check(db.SaveDownload(t.Context(), store.Download{Episode: eps[0], Status: store.DownloadDone, BasePath: "pod/a", AudioPath: "pod/a.mp3", Size: 10, SHA256: "abc"}))
	return f
}

// call sends a request and returns the JSON object of the answer, which must have the given status.
func (f *fixture) call(method, path, body string, status int) map[string]any {
	f.t.Helper()
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)))
	if w.Code != status {
		f.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, status)
	}
	if status == http.StatusNoContent {
		return nil
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Header().Get("Content-Type") != "application/json" {
		f.t.Fatalf("%s %s = %q (%s), want a JSON object", method, path, w.Body, w.Header().Get("Content-Type"))
	}
	if _, isError := got["error"]; isError != (status >= 400) {
		f.t.Errorf("%s %s = %v, want an error only for a failure", method, path, got)
	}
	return got
}

func (f *fixture) path(format string, id int64) string { return fmt.Sprintf(format, id) }

func titles(list any) string {
	var all []string
	for _, e := range list.([]any) {
		all = append(all, e.(map[string]any)["title"].(string))
	}
	return strings.Join(all, ",")
}

func TestAccessIsRefusedWithoutToken(t *testing.T) {
	f := newFixture(t)
	f.deny = true
	for _, path := range []string{"/status", "/openapi.yaml", "/nothing", f.path("/episodes/%d/audio", f.ep), "/directory?q=pod", "/directory/image?u=" + f.dir.srv.URL + "/cover.jpg"} {
		f.call("GET", path, "", 401)
	}
	if f.dir.hits.Load() != 0 {
		t.Errorf("the directory was asked %d times for a request without token", f.dir.hits.Load())
	}
	f.call("POST", "/podcasts", "{}", 401)
}

func TestPodcasts(t *testing.T) {
	f := newFixture(t)
	list := f.call("GET", "/podcasts", "", 200)["podcasts"].([]any)
	p := list[0].(map[string]any)
	if len(list) != 1 || p["title"] != "Pod" || p["downloaded_count"] != 1.0 || p["episode_count"] != 2.0 || p["paused"] != false || p["subscribed"] != true {
		t.Errorf("podcasts = %v", list)
	}

	added := f.call("POST", "/podcasts", `{"feed_url":"`+f.feeds.URL+`/feed"}`, 201)
	if added["title"] != "Neuf" || added["episode_count"] != 1.0 {
		t.Errorf("added = %v", added)
	}
	id := int64(added["id"].(float64))
	f.call("POST", "/podcasts", `{"feed_url":"`+f.feeds.URL+`/feed"}`, 200) // known already
	f.call("POST", "/podcasts", `{"feed_url":"`+f.feeds.URL+`/nothing"}`, 422)
	f.call("POST", "/podcasts", `{"feed_url":"not a url"}`, 400)

	// The pages that people share lead to the feed, and to the podcast that is known.
	f.dir.knows(f.feeds.URL + "/feed")
	for _, page := range []string{f.feeds.URL + "/site", "https://podcasts.apple.com/fr/podcast/l-heure-du-phare/id77?i=1000"} {
		for _, path := range []string{"/podcasts", "/explore/preview"} {
			if got := f.call("POST", path, fmt.Sprintf(`{"feed_url":%q}`, page), 200); got["id"] != added["id"] || got["feed_url"] != f.feeds.URL+"/feed" {
				t.Errorf("POST %s of %s = %v, want the podcast of the feed", path, page, got)
			}
		}
	}
	f.dir.knows("")
	if got := f.call("POST", "/podcasts", `{"feed_url":"https://podcasts.apple.com/fr/podcast/x/id78"}`, 422); got["error"] != "look up the podcast: the podcast directory has no feed for this podcast" {
		t.Errorf("POST /podcasts of a podcast without a feed = %v", got)
	}
	f.call("POST", "/podcasts", `{`, 400)

	if got := f.call("POST", f.path("/podcasts/%d/pause", id), "", 200); got["paused"] != true {
		t.Errorf("paused = %v", got)
	}
	f.call("POST", f.path("/podcasts/%d/refresh", id), "", 409)
	if got := f.call("POST", f.path("/podcasts/%d/activate", id), "", 200); got["paused"] != false {
		t.Errorf("activated = %v", got)
	}
	f.call("POST", f.path("/podcasts/%d/refresh", id), "", 200)
	f.call("GET", "/podcasts/99", "", 404)
	f.call("GET", "/podcasts/x", "", 404)
}

func TestEpisodes(t *testing.T) {
	f := newFixture(t)
	got := f.call("GET", "/episodes?podcast_id=1", "", 200)
	if titles(got["episodes"]) != "Archivé,Absent" || got["total"] != 2.0 {
		t.Errorf("episodes = %v", got)
	}
	if _, found := got["episodes"].([]any)[0].(map[string]any)["description"]; found {
		t.Error("the list holds the descriptions, which makes it heavy")
	}
	for query, want := range map[string]string{
		"state=downloaded": "Archivé", "state=missing": "Absent", "search=archive": "Archivé", "order=oldest&limit=1": "Archivé",
		"limit=1&offset=1": "Absent", "listening=unplayed": "Archivé,Absent",
	} {
		if got := titles(f.call("GET", "/episodes?"+query, "", 200)["episodes"]); got != want {
			t.Errorf("%s = %s, want %s", query, got, want)
		}
	}
	for _, bad := range []string{"state=x", "listening=x", "order=x", "limit=0", "limit=1001", "offset=-1", "podcast_id=x"} {
		f.call("GET", "/episodes?"+bad, "", 400)
	}

	e := f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if e["description"] != "<p>notes</p>" || e["state"] != "downloaded" || e["duration_seconds"] != 100.0 || e["podcast_title"] != "Pod" || e["size"] != 10.0 ||
		e["published_at"] != "2026-12-16T05:00:00Z" || e["audio_url"] != f.path("/api/v1/episodes/%d/audio", f.ep) {
		t.Errorf("episode = %v", e)
	}
	if e := f.call("GET", f.path("/episodes/%d", f.ep+1), "", 200); e["audio_url"] != nil || e["published_at"] != nil {
		t.Errorf("episode not downloaded = %v", e)
	}
	f.call("GET", "/episodes/99", "", 404)
	f.call("POST", f.path("/episodes/%d/download", f.ep+1), "", 202)
	f.call("POST", "/episodes/99/download", "", 404)
}

func TestFiles(t *testing.T) {
	f := newFixture(t)
	r := httptest.NewRequest("GET", f.path("/api/v1/episodes/%d/audio", f.ep), nil)
	r.Header.Set("Range", "bytes=2-4")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != http.StatusPartialContent || w.Body.String() != "234" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("audio = %d %q %v", w.Code, w.Body, w.Header())
	}
	f.call("GET", f.path("/episodes/%d/audio", f.ep+1), "", 404)
	f.call("GET", f.path("/episodes/%d/image", f.ep), "", 404)
	f.call("GET", "/podcasts/1/cover", "", 404)
}

func TestProgress(t *testing.T) {
	f := newFixture(t)
	path := f.path("/episodes/%d/progress", f.ep)
	got := f.call("PUT", path, `{"position_seconds":40.5,"duration_seconds":120,"updated_at":"2026-12-16T10:00:00Z"}`, 200)
	if got["position_seconds"] != 40.5 || got["played"] != false {
		t.Errorf("progress = %v", got)
	}
	got = f.call("PUT", path, `{"position_seconds":1,"updated_at":"2026-12-16T09:00:00Z"}`, 200)
	if got["position_seconds"] != 40.5 {
		t.Errorf("after an older action: %v, want the recent one", got)
	}
	e := f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if e["position_seconds"] != 40.5 || e["duration_seconds"] != 120.0 || e["listening"] != "in_progress" {
		t.Errorf("episode = %v", e)
	}

	all := f.call("GET", "/progress", "", 200)
	if all["revision"] != 1.0 || len(all["progress"].([]any)) != 1 {
		t.Errorf("progress list = %v", all)
	}
	sent := f.call("POST", "/progress", fmt.Sprintf(`{"progress":[{"episode_id":%d,"played":true},{"episode_id":%d,"position_seconds":3}]}`, f.ep, f.ep+1), 200)
	if len(sent["progress"].([]any)) != 2 {
		t.Errorf("sent = %v", sent)
	}
	recent := f.call("GET", "/progress?since=2", "", 200)
	if list := recent["progress"].([]any); len(list) != 1 || recent["revision"] != 3.0 {
		t.Errorf("since 2 = %v", recent)
	}
	if none := f.call("GET", "/progress?since=3", "", 200); none["revision"] != 3.0 || len(none["progress"].([]any)) != 0 {
		t.Errorf("since 3 = %v, want nothing, and the same revision", none)
	}
	f.call("PUT", path, `{"position_seconds":-1}`, 400)
	f.call("PUT", path, `{"position_seconds":"x"}`, 400)
	f.call("PUT", "/episodes/99/progress", `{}`, 404)
	f.call("GET", "/progress?since=x", "", 400)
}

func TestQueue(t *testing.T) {
	f := newFixture(t)
	a, b := f.ep, f.ep+1
	queue := func() string { return titles(f.call("GET", "/queue", "", 200)["episodes"]) }
	f.call("POST", "/queue", fmt.Sprintf(`{"episode_id":%d}`, a), 204)
	f.call("POST", "/queue", fmt.Sprintf(`{"episode_id":%d,"first":true}`, b), 204)
	if got := queue(); got != "Absent,Archivé" {
		t.Errorf("queue = %s", got)
	}
	f.call("PUT", "/queue", fmt.Sprintf(`{"episode_ids":[%d,%d]}`, a, b), 204)
	f.call("DELETE", f.path("/queue/%d", b), "", 204)
	if got := queue(); got != "Archivé" {
		t.Errorf("queue = %s", got)
	}
	f.call("POST", "/queue", `{"episode_id":99}`, 404)
	f.call("PUT", "/queue", `{}`, 400) // a mistake must not empty the queue
	f.call("PUT", "/queue", `{"episode_ids":[]}`, 204)
}

func TestStatusAndErrors(t *testing.T) {
	f := newFixture(t)
	if s := f.call("GET", "/status", "", 200); s["version"] != "1.2.3" || s["downloaded_count"] != 1.0 || s["pending_count"] != 0.0 || s["missing_count"] != 1.0 || s["downloads_error"] != nil {
		t.Errorf("status = %v", s)
	}
	f.call("GET", "/nothing", "", 404)
	f.call("DELETE", "/podcasts", "", 405)
}

// The specification must follow the routes: an app relies on it.
func TestSpecificationCoversTheRoutes(t *testing.T) {
	f := newFixture(t)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/openapi.yaml", nil))
	spec := w.Body.String()
	documented := map[string]bool{}
	path := ""
	for line := range strings.Lines(spec) {
		if m := regexp.MustCompile(`^  (/\S+):\s*$`).FindStringSubmatch(line); m != nil {
			path = m[1]
		} else if m := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`).FindStringSubmatch(line); m != nil && path != "" {
			documented[strings.ToUpper(m[1])+" "+path] = true
		}
	}
	for route := range (&api{}).routes() {
		if !documented[route] {
			t.Errorf("%s is not in the specification", route)
		}
		delete(documented, route)
	}
	for route := range documented {
		t.Errorf("%s is only in the specification", route)
	}
}

func TestAnEpisodeThatIsNotDownloadedCanBeStreamed(t *testing.T) {
	f := newFixture(t)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ep.mp3" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader("abcdefghij"))
	}))
	t.Cleanup(host.Close)
	_, err := f.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, []store.Episode{
		{Identity: "b", Title: "Absent", EnclosureURL: host.URL + "/ep.mp3"},
		{Identity: "c", Title: "Perdu", EnclosureURL: host.URL + "/gone.mp3"},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, c := f.ep+1, f.ep+2

	// The episode says where to play it, but not what it would be as a file.
	got := f.call("GET", f.path("/episodes/%d", b), "", 200)
	if got["audio_url"] != f.path("/api/v1/episodes/%d/audio", b) || got["state"] == "downloaded" || got["size"] != nil || got["sha256"] != nil {
		t.Errorf("episode = %v", got)
	}
	r := httptest.NewRequest("GET", f.path("/api/v1/episodes/%d/audio", b), nil)
	r.Header.Set("Range", "bytes=2-4")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != http.StatusPartialContent || w.Body.String() != "cde" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("streamed audio = %d %q %v", w.Code, w.Body, w.Header())
	}

	// A host that fails is not a failure of this server.
	f.call("GET", f.path("/episodes/%d/audio", c), "", http.StatusBadGateway)

	// What is not a web address cannot be played, and a downloaded episode still tells its file.
	_, err = f.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, []store.Episode{{Identity: "d", Title: "Sans adresse", EnclosureURL: "d"}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := f.call("GET", f.path("/episodes/%d", c+1), "", 200); got["audio_url"] != nil {
		t.Errorf("an episode with no web address has audio_url %v", got["audio_url"])
	}
	f.call("GET", f.path("/episodes/%d/audio", c+1), "", 404)
	if got := f.call("GET", f.path("/episodes/%d", f.ep), "", 200); got["audio_url"] == nil || got["size"] != float64(10) {
		t.Errorf("downloaded episode = %v", got)
	}
}

func podcast(feed, title string) store.Podcast { return store.Podcast{FeedURL: feed, Title: title} }

// The old app only knows paused, activate and pause: they keep working.
func TestSubscribingAndUnsubscribing(t *testing.T) {
	f := newFixture(t)
	added := f.call("POST", "/podcasts", `{"feed_url":"`+f.feeds.URL+`/feed"}`, 201)
	if added["subscribed"] != true || added["download_mode"] != "auto" || added["max_new_per_check"] != 3.0 || added["check_every_minutes"] != 0.0 {
		t.Errorf("a new podcast = %v, want it subscribed, automatic, 3 per check, default interval", added)
	}
	id := int64(added["id"].(float64))

	got := f.call("POST", f.path("/podcasts/%d/unsubscribe", id), "", 200)
	if got["subscribed"] != false || got["paused"] != true || got["last_checked_at"] != nil {
		t.Errorf("unsubscribed = %v", got)
	}
	f.call("POST", f.path("/podcasts/%d/refresh", id), "", 409)
	if got := f.call("GET", "/status", "", 200); got["unsubscribed_count"] != 1.0 || got["paused_count"] != 1.0 {
		t.Errorf("status = %v, want one unsubscribed podcast", got)
	}
	if got := f.call("POST", f.path("/podcasts/%d/subscribe", id), "", 200); got["subscribed"] != true || got["paused"] != false {
		t.Errorf("subscribed = %v", got)
	}
	f.call("POST", f.path("/podcasts/%d/unsubscribe", id), "", 200)
	if got := f.call("POST", f.path("/podcasts/%d/activate", id), "", 200); got["subscribed"] != true {
		t.Errorf("activate = %v, want the old name to subscribe", got)
	}
	if got := f.call("POST", f.path("/podcasts/%d/pause", id), "", 200); got["subscribed"] != false {
		t.Errorf("pause = %v, want the old name to unsubscribe", got)
	}
	f.call("POST", "/podcasts/99/subscribe", "", 404)
}

func TestPodcastSettings(t *testing.T) {
	f := newFixture(t)
	path := f.path("/podcasts/%d/settings", 1)

	got := f.call("PATCH", path, `{"download_mode":"manual","max_new_per_check":5,"check_every_minutes":360}`, 200)
	if got["download_mode"] != "manual" || got["max_new_per_check"] != 5.0 || got["check_every_minutes"] != 360.0 {
		t.Errorf("settings = %v", got)
	}
	// What is not sent is not changed.
	got = f.call("PATCH", path, `{"download_mode":"stream"}`, 200)
	if got["download_mode"] != "stream" || got["max_new_per_check"] != 5.0 || got["check_every_minutes"] != 360.0 {
		t.Errorf("after a partial change = %v", got)
	}
	for name, body := range map[string]string{
		"unknown mode":      `{"download_mode":"sometimes"}`,
		"no episode":        `{"max_new_per_check":0}`,
		"too many":          `{"max_new_per_check":500}`,
		"unsupported delay": `{"check_every_minutes":7}`,
		"not json":          `{`,
		"unknown field":     `{"paused":true}`,
	} {
		if got := f.call("PATCH", path, body, 400); got["error"] == "" {
			t.Errorf("%s: no reason given", name)
		}
	}
	if got := f.call("GET", "/podcasts/1", "", 200); got["download_mode"] != "stream" {
		t.Errorf("after refused changes = %v, want the last good settings", got)
	}
	f.call("PATCH", "/podcasts/99/settings", `{"download_mode":"auto"}`, 404)
}

func TestDownloadsFollowTheModeOfThePodcast(t *testing.T) {
	f := newFixture(t)
	missing := f.ep + 1
	f.call("PATCH", f.path("/podcasts/%d/settings", 1), `{"download_mode":"stream"}`, 200)
	f.call("POST", f.path("/episodes/%d/download", missing), "", 409)
	f.call("POST", f.path("/podcasts/%d/download-all", 1), "", 409)

	f.call("PATCH", f.path("/podcasts/%d/settings", 1), `{"download_mode":"manual"}`, 200)
	f.call("POST", f.path("/episodes/%d/download", missing), "", 202)
	if got := f.call("GET", f.path("/episodes/%d", missing), "", 200); got["state"] != "pending" {
		t.Errorf("episode = %v, want it pending after the request", got)
	}

	f.call("POST", "/podcasts/1/unsubscribe", "", 200)
	f.call("POST", f.path("/episodes/%d/download", missing), "", 409)
}

func TestDownloadAll(t *testing.T) {
	f := newFixture(t)
	// Of the two episodes, one is downloaded and the other is missing.
	if got := f.call("POST", f.path("/podcasts/%d/download-all", 1), "", 200); got["queued"] != 1.0 {
		t.Errorf("download-all = %v, want 1 queued", got)
	}
	if got := f.call("POST", f.path("/podcasts/%d/download-all", 1), "", 200); got["queued"] != 0.0 {
		t.Errorf("download-all again = %v, want nothing more", got)
	}
	f.call("POST", "/podcasts/99/download-all", "", 404)
}

func TestGroupsInTheAPI(t *testing.T) {
	f := newFixture(t)
	res, err := f.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://g.example/rss", Title: "Groupé"}, []store.Episode{
		{Identity: "b1", Title: "Bonus : un", EnclosureURL: "b1", PublishedAt: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
		{Identity: "b2", Title: "Bonus : deux", EnclosureURL: "b2", PublishedAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
		{Identity: "n1", Title: "Normal", EnclosureURL: "n1", PublishedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	podcast := res.PodcastID

	// Off: nothing about groups, and what exists before is unchanged.
	if p := f.call("GET", f.path("/podcasts/%d", podcast), "", 200); p["groups_enabled"] != false {
		t.Errorf("podcast = %v, want groups_enabled false", p)
	}
	if got := f.call("GET", f.path("/podcasts/%d/groups", podcast), "", 200); len(got["groups"].([]any)) != 0 {
		t.Errorf("groups of a podcast without groups = %v, want none", got)
	}
	f.call("GET", "/podcasts/999/groups", "", 404)

	if err := f.lib.DB.SetGroupsEnabled(t.Context(), podcast, true); err != nil {
		t.Fatal(err)
	}
	groups, err := f.lib.DB.AddGroups(t.Context(), podcast, store.NewGroup{Name: "Bonus", Rule: store.Rule{Kind: store.RuleBefore, Value: "Bonus"}})
	if err != nil {
		t.Fatal(err)
	}
	stream := store.ModeStream
	if err := f.lib.DB.SetGroupMode(t.Context(), groups[0].ID, &stream); err != nil {
		t.Fatal(err)
	}

	if p := f.call("GET", f.path("/podcasts/%d", podcast), "", 200); p["groups_enabled"] != true {
		t.Errorf("podcast = %v, want groups_enabled true", p)
	}
	got := f.call("GET", f.path("/podcasts/%d/groups", podcast), "", 200)["groups"].([]any)
	if len(got) != 1 {
		t.Fatalf("groups = %v, want one", got)
	}
	g := got[0].(map[string]any)
	if g["id"] != float64(groups[0].ID) || g["name"] != "Bonus" || g["episodes"] != 2.0 || g["download_mode"] != "stream" {
		t.Errorf("group = %v", g)
	}

	// The episodes tell their group, and can be asked by group.
	list := f.call("GET", fmt.Sprintf("/episodes?podcast_id=%d&group_id=%d", podcast, groups[0].ID), "", 200)
	if got := titles(list["episodes"]); got != "Bonus : un,Bonus : deux" {
		t.Errorf("episodes of the group = %s", got)
	}
	first := list["episodes"].([]any)[0].(map[string]any)
	if group, _ := first["group"].(map[string]any); group["id"] != float64(groups[0].ID) || group["name"] != "Bonus" {
		t.Errorf("group of an episode = %v, want its group", first["group"])
	}
	none := f.call("GET", fmt.Sprintf("/episodes?podcast_id=%d&group_id=-1", podcast), "", 200)
	if got := titles(none["episodes"]); got != "Normal" {
		t.Errorf("episodes in no group = %s", got)
	}
	if _, has := none["episodes"].([]any)[0].(map[string]any)["group"]; has {
		t.Error("an episode in no group has a group")
	}
	f.call("GET", "/episodes?group_id=abc", "", 400)

	// Its episodes cannot be downloaded: the group is only streamed.
	streamed := int64(first["id"].(float64))
	f.call("POST", f.path("/episodes/%d/download", streamed), "", 409)
}

// Who is asking decides what the answers hold about listening, and whether the library can change.

func TestEachUserHasTheirOwnProgressAndQueue(t *testing.T) {
	f := newFixture(t)
	f.call("PUT", f.path("/episodes/%d/progress", f.ep), `{"position_seconds":40,"duration_seconds":120,"updated_at":"2026-12-16T10:00:00Z"}`, 200)
	f.call("POST", "/queue", fmt.Sprintf(`{"episode_id":%d}`, f.ep), 204)

	f.user = f.member
	if e := f.call("GET", f.path("/episodes/%d", f.ep), "", 200); e["position_seconds"] != 0.0 || e["listening"] != "unplayed" || e["queued"] != false {
		t.Errorf("the member sees the listening of the administrator: %v", e)
	}
	if got := titles(f.call("GET", "/queue", "", 200)["episodes"]); got != "" {
		t.Errorf("queue of the member = %q, want empty", got)
	}
	if all := f.call("GET", "/progress", "", 200); len(all["progress"].([]any)) != 0 {
		t.Errorf("progress of the member = %v, want none", all)
	}
	f.call("PUT", f.path("/episodes/%d/progress", f.ep), `{"position_seconds":7,"updated_at":"2026-12-16T11:00:00Z"}`, 200)

	f.user = f.admin
	if e := f.call("GET", f.path("/episodes/%d", f.ep), "", 200); e["position_seconds"] != 40.0 || e["queued"] != true {
		t.Errorf("the member changed the listening of the administrator: %v", e)
	}
}

func TestMembersListenButDoNotChangeTheLibrary(t *testing.T) {
	f := newFixture(t)
	f.user = f.member
	for _, path := range []string{"/podcasts", "/podcasts/1", "/podcasts/1/groups", "/episodes", f.path("/episodes/%d", f.ep), "/status", "/queue", "/progress"} {
		f.call("GET", path, "", 200)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+f.path("/episodes/%d/audio", f.ep), nil))
	if w.Code != 200 || w.Body.String() != "0123456789" {
		t.Errorf("a member cannot listen: %d %q", w.Code, w.Body)
	}
	for _, r := range []struct{ method, path, body string }{
		{"POST", "/podcasts", `{"feed_url":"` + f.feeds.URL + `/feed"}`},
		{"POST", "/podcasts/1/refresh", ""},
		{"POST", "/podcasts/1/subscribe", ""},
		{"POST", "/podcasts/1/unsubscribe", ""},
		{"POST", "/podcasts/1/activate", ""},
		{"POST", "/podcasts/1/pause", ""},
		{"PATCH", "/podcasts/1/settings", `{"download_mode":"manual"}`},
		{"POST", "/podcasts/1/download-all", ""},
		{"POST", f.path("/episodes/%d/download", f.ep+1), ""},
		{"GET", "/directory?q=pod", ""},
		{"GET", "/directory/image?u=" + f.dir.srv.URL + "/cover.jpg", ""},
	} {
		got := f.call(r.method, r.path, r.body, 403)
		if got["error"] == "" {
			t.Errorf("%s %s: no explanation", r.method, r.path)
		}
	}
	if f.dir.hits.Load() != 0 {
		t.Errorf("the directory was asked %d times for a member", f.dir.hits.Load())
	}
	// The administrator still can.
	f.user = f.admin
	f.call("PATCH", "/podcasts/1/settings", `{"download_mode":"manual"}`, 200)
}

func TestMeTellsWhoIsAsking(t *testing.T) {
	f := newFixture(t)
	if me := f.call("GET", "/me", "", 200); me["name"] != "alice" || me["is_admin"] != true || me["id"] != float64(f.admin.ID) {
		t.Errorf("me = %v", me)
	}
	f.user = f.member
	if me := f.call("GET", "/me", "", 200); me["name"] != "bob" || me["is_admin"] != false {
		t.Errorf("me = %v", me)
	}
}

func TestChaptersAndTranscriptAreOnlyThereWhenTheFeedGivesThem(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	plain := f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if plain["has_chapters"] != false || plain["has_transcript"] != false {
		t.Errorf("an episode without them says %v / %v", plain["has_chapters"], plain["has_transcript"])
	}
	f.call("GET", f.path("/episodes/%d/chapters", f.ep), "", 404)
	f.call("GET", f.path("/episodes/%d/transcript", f.ep), "", 404)
	f.call("GET", "/episodes/999/chapters", "", 404)

	// The feed now announces them, and the files were already asked for (so that no host is needed).
	_, err := f.lib.DB.SavePodcast(ctx, store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, []store.Episode{{
		Identity: "a", Title: "Archivé", PublishedAt: time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC), DurationSeconds: 100, EnclosureURL: "a",
		ChaptersURL: "https://h.example/c.json", TranscriptURL: "https://h.example/t.vtt", TranscriptType: "text/vtt",
	}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := f.lib.DB.SaveChapters(ctx, f.ep, store.Fetched{URL: "https://h.example/c.json", At: now,
		Body: `{"chapters":[{"startTime":30,"title":"Deux"},{"startTime":0,"title":"Un","url":"https://example.org/un"}]}`}); err != nil {
		t.Fatal(err)
	}
	if err := f.lib.DB.SaveTranscript(ctx, f.ep, store.Fetched{URL: "https://h.example/t.vtt", Type: "text/vtt", At: now,
		Body: "WEBVTT\n\n00:01.000 --> 00:03.000\n<v Alice>Bonsoir.</v>\n"}); err != nil {
		t.Fatal(err)
	}

	got := f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if got["has_chapters"] != true || got["has_transcript"] != true {
		t.Errorf("episode = %v, want has_chapters and has_transcript", got)
	}
	list := f.call("GET", "/episodes", "", 200)["episodes"].([]any)
	for _, e := range list {
		if m := e.(map[string]any); m["id"] == float64(f.ep) && m["has_chapters"] != true {
			t.Errorf("the list does not say that the episode has chapters: %v", m)
		}
	}

	chapters := f.call("GET", f.path("/episodes/%d/chapters", f.ep), "", 200)["chapters"].([]any)
	if len(chapters) != 2 {
		t.Fatalf("chapters = %v", chapters)
	}
	first := chapters[0].(map[string]any)
	if first["title"] != "Un" || first["start_seconds"] != float64(0) || first["url"] != "https://example.org/un" {
		t.Errorf("first chapter = %v", first)
	}
	if second := chapters[1].(map[string]any); second["title"] != "Deux" || second["start_seconds"] != float64(30) {
		t.Errorf("second chapter = %v", second)
	} else if _, has := second["url"]; has {
		t.Errorf("a chapter without link has one: %v", second)
	}

	tr := f.call("GET", f.path("/episodes/%d/transcript", f.ep), "", 200)
	segments := tr["segments"].([]any)
	if len(segments) != 1 {
		t.Fatalf("transcript = %v", tr)
	}
	if s := segments[0].(map[string]any); s["text"] != "Bonsoir." || s["speaker"] != "Alice" || s["start_seconds"] != float64(1) || s["end_seconds"] != float64(3) {
		t.Errorf("segment = %v", s)
	}
}

func TestAnEpisodeWhoseHostDoesNotAnswerIsAGatewayProblem(t *testing.T) {
	f := newFixture(t)
	// The address is on the local network: the server refuses to go there, as it would for a host that is down.
	_, err := f.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "https://h.example/rss", Title: "Pod"}, []store.Episode{{
		Identity: "a", Title: "Archivé", EnclosureURL: "a", ChaptersURL: "http://127.0.0.1:9/c.json"}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.call("GET", f.path("/episodes/%d/chapters", f.ep), "", 502)
	f.call("GET", f.path("/episodes/%d/transcript", f.ep), "", 404) // the feed announces none
}

func TestWaveform(t *testing.T) {
	f := newFixture(t)
	f.user = f.member // it is part of listening
	path := f.path("/episodes/%d/waveform", f.ep)
	for name, path := range map[string]string{ // the audio of the fixture is ten digits
		"another format": path, "not downloaded": f.path("/episodes/%d/waveform", f.ep+1),
	} {
		if got := f.call("GET", path, "", 404); !strings.Contains(got["error"].(string), "MP3") {
			t.Errorf("%s: error = %v, want a clear reason", name, got)
		}
	}
	f.call("GET", "/episodes/999/waveform", "", 404)

	silence := append([]byte{0xff, 0xfb, 0x90, 0}, make([]byte, 413)...) // a whole frame: MPEG 1, layer III, 128 kb/s, 44.1 kHz
	if err := os.WriteFile(f.lib.Files.Path("pod/a.mp3"), bytes.Repeat(silence, 400), 0o644); err != nil {
		t.Fatal(err)
	}
	levels := f.call("GET", path, "", 200)["levels"].([]any)
	if len(levels) != 240 {
		t.Errorf("%d levels, want the 240 of the specification", len(levels))
	}
	for _, v := range levels {
		if n, ok := v.(float64); !ok || n < 0 || n > 100 || n != float64(int(n)) {
			t.Fatalf("level = %v, want an integer from 0 to 100", v)
		}
	}
}

func TestMembersReadChaptersToo(t *testing.T) {
	f := newFixture(t)
	f.user = f.member
	f.call("GET", f.path("/episodes/%d/chapters", f.ep), "", 404) // not 403: it is part of listening
}

func TestMarkingAsPlayedThroughTheAPIIsNotListening(t *testing.T) {
	f := newFixture(t)
	path := f.path("/episodes/%d/progress", f.ep)
	f.call("PUT", path, `{"played":true,"position_seconds":1800,"duration_seconds":1800,"marked":true}`, 200)
	if e := f.call("GET", f.path("/episodes/%d", f.ep), "", 200); e["listening"] != "played" {
		t.Errorf("listening = %v, want played", e["listening"])
	}
	if got := f.call("GET", "/episodes?listening=played&order=listened", "", 200); got["total"] != 0.0 {
		t.Errorf("history = %v, want nothing", got["total"])
	}
	if got := f.call("GET", "/stats", "", 200); got["episodes_finished"] != 0.0 || got["listened_seconds"] != 0.0 {
		t.Errorf("stats = %v", got)
	}
}

// The reason holds the path of the downloads folder on the server.
func TestOnlyAnAdministratorSeesWhyTheDownloadsFolderFails(t *testing.T) {
	f := newFixture(t)
	if err := os.RemoveAll(f.lib.Files.Path("")); err != nil {
		t.Fatal(err)
	}
	if s := f.call("GET", "/status", "", 200); !strings.Contains(s["downloads_error"].(string), f.lib.Files.Path("")) {
		t.Errorf("administrator: %v", s["downloads_error"])
	}
	f.user = f.member
	if s := f.call("GET", "/status", "", 200); s["downloads_error"] != "the downloads folder is unavailable" {
		t.Errorf("member: %v", s["downloads_error"])
	}
}

// The address of a feed may hold the key of a paid subscription.
func TestOnlyAnAdministratorSeesTheAddressesOfTheFeeds(t *testing.T) {
	f := newFixture(t)
	addresses := func() (all []any) {
		all = append(all, f.call("GET", "/podcasts/1", "", 200)["feed_url"])
		for _, p := range f.call("GET", "/podcasts", "", 200)["podcasts"].([]any) {
			all = append(all, p.(map[string]any)["feed_url"])
		}
		return all
	}
	for _, a := range addresses() {
		if a != "https://h.example/rss" {
			t.Errorf("feed_url for the administrator = %v", a)
		}
	}
	f.user = f.member
	for _, a := range addresses() {
		if a != "" {
			t.Errorf("feed_url for a member = %v, want it empty", a)
		}
	}
	if got := f.call("POST", "/podcasts/1/favorite", "", 200); got["feed_url"] != "" {
		t.Errorf("feed_url after an action of a member = %v, want it empty", got["feed_url"])
	}
}
