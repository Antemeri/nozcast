package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

// TestMain allows httptest.NewServer on loopback for CLI and server integration tests.
func TestMain(m *testing.M) {
	testLocalHTTP = true
	os.Exit(m.Run())
}

// nozcast runs a command and returns what it wrote.
func nozcast(t *testing.T, env func(string) string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	// A command that started the server by mistake would never return.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var out, errOut bytes.Buffer
	err = run(ctx, args, env, &out, &errOut)
	return out.String(), errOut.String(), err
}

// feedServer serves the fixture of package feeds, or any other body.
func feedServer(t *testing.T, body string) string {
	t.Helper()
	if body == "" {
		b, err := os.ReadFile("../../internal/feeds/testdata/phare.xml")
		if err != nil {
			t.Fatal(err)
		}
		body = string(b)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

func contains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
}

func TestAddThenList(t *testing.T) {
	env, url := testEnv(t, nil), feedServer(t, "")

	out, _, err := nozcast(t, env, "add", url)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	contains(t, out, "Podcast 1", "L'Heure du Phare", "Episodes added: 4, updated: 0")

	out, _, err = nozcast(t, env, "add", url)
	if err != nil {
		t.Fatalf("second add: %v", err)
	}
	contains(t, out, "Podcast 1", "Episodes added: 0, updated: 0")

	out, _, err = nozcast(t, env, "podcasts")
	if err != nil {
		t.Fatalf("podcasts: %v", err)
	}
	contains(t, out, "1", "4", "L'Heure du Phare")

	out, _, err = nozcast(t, env, "episodes", "1")
	if err != nil {
		t.Fatalf("episodes: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want a header and 4 episodes:\n%s", len(lines), out)
	}
	contains(t, lines[1], "2026-12-16", "23:54", "Ouessant")
	contains(t, lines[4], "2022-08-17", "Éloïse")
}

func TestAddLogsSkippedEntries(t *testing.T) {
	url := feedServer(t, `<rss version="2.0"><channel><title>T</title><item><title>Article</title></item></channel></rss>`)
	out, logs, err := nozcast(t, testEnv(t, nil), "add", url)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "Episodes added: 0")
	contains(t, logs, "Article", "no audio file")
}

func TestAddSavesNothingWhenFeedIsInvalid(t *testing.T) {
	env := testEnv(t, nil)
	if _, _, err := nozcast(t, env, "add", feedServer(t, "<html></html>")); err == nil {
		t.Error("add: error = nil, want an error")
	}
	out, _, err := nozcast(t, env, "podcasts")
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "No podcast")
}

func TestCommandErrors(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"unknown"}, "unknown"},
		{[]string{"add"}, "nozcast add <url>"},
		{[]string{"podcasts", "extra"}, "nozcast podcasts"},
		{[]string{"episodes"}, "nozcast episodes <id>"},
		{[]string{"episodes", "abc"}, "abc"},
		{[]string{"episodes", "42"}, "podcast not found"},
		{[]string{"downloads", "extra"}, "nozcast downloads"},
		{[]string{"retry"}, "nozcast retry <id>"},
		{[]string{"retry", "abc"}, "abc"},
		{[]string{"retry", "42"}, "episode not found"},
		{[]string{"import"}, "nozcast import [--unsubscribed] <file.opml>"},
		{[]string{"import", "--unsubscribed"}, "nozcast import [--unsubscribed] <file.opml>"},
		{[]string{"import", "--other", "x"}, "nozcast import [--unsubscribed] <file.opml>"},
		{[]string{"subscribe"}, "nozcast subscribe <id>"},
		{[]string{"feed"}, "nozcast feed [--new] <id>"},
		{[]string{"feed", "--other", "1"}, "nozcast feed [--new] <id>"},
		{[]string{"feed", "abc"}, "abc"},
		{[]string{"feed", "42"}, "podcast not found"},
		{[]string{"subscribe", "abc"}, "abc"},
		{[]string{"subscribe", "42"}, "podcast not found"},
		{[]string{"refresh", "abc"}, "abc"},
		{[]string{"refresh", "1", "2"}, "nozcast refresh [id]"},
		{[]string{"refresh", "42"}, "podcast not found"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			_, _, err := nozcast(t, testEnv(t, nil), tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestHelpNeedsNoConfiguration(t *testing.T) {
	out, _, err := nozcast(t, func(string) string { return "" }, "help")
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "add <url>", "podcasts", "episodes <id>", "downloads", "retry <id>", "import [--unsubscribed] <file.opml>", "refresh [id]", "subscribe <id>", "feed [--new] <id>")
}

func TestServerCreatesDatabaseAtStartup(t *testing.T) {
	env := testEnv(t, nil)
	startAndStop(t, env)
	if _, err := os.Stat(filepath.Join(env("NOZCAST_DATA_DIR"), "nozcast.db")); err != nil {
		t.Errorf("database not created: %v", err)
	}
}

func TestAddDownloadsTheFeed(t *testing.T) {
	env, url := testEnv(t, nil), feedServer(t, "")
	for range 2 {
		if _, _, err := nozcast(t, env, "add", url); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(env("NOZCAST_DOWNLOADS_DIR"), "l-heure-du-phare")
	if _, err := os.Stat(filepath.Join(dir, "podcast.json")); err != nil {
		t.Error(err)
	}
	if got, _ := filepath.Glob(filepath.Join(dir, "feed-snapshots", "*.xml.gz")); len(got) != 1 {
		t.Errorf("snapshots = %v, want one for two identical feeds", got)
	}
}

func TestDownloadsListsOnlyWhatWasAskedFor(t *testing.T) {
	env := testEnv(t, nil)
	if _, _, err := nozcast(t, env, "add", feedServer(t, "")); err != nil {
		t.Fatal(err)
	}
	list := func() []string {
		t.Helper()
		out, _, err := nozcast(t, env, "downloads")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(out), "\n")
	}
	// Adding a podcast downloads none of the episodes the feed already has.
	if lines := list(); len(lines) != 1 {
		t.Fatalf("got %d lines, want only the header: %q", len(lines), lines)
	}

	// Asking for an episode adds it to the queue.
	out, _, err := nozcast(t, env, "episodes", "1")
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Split(strings.TrimSpace(out), "\n")
	newest := strings.Fields(all[1])[0]
	if _, _, err := nozcast(t, env, "retry", newest); err != nil {
		t.Fatal(err)
	}
	lines := list()
	if len(lines) != 2 {
		t.Fatalf("after retry: %q, want the header and 1 episode", lines)
	}
	contains(t, lines[1], "pending", "2026-12-16", "Ouessant")
}

func TestServerDownloadsEpisodes(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/a.mp3", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ID3 audio")) })
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<rss version="2.0"><channel><title>Pod</title><item><title>E</title><guid>1</guid>
<pubDate>Wed, 16 Dec 2026 12:00:00 GMT</pubDate><enclosure url="` + srv.URL + `/a.mp3" type="audio/mpeg"/></item></channel></rss>`))
	})
	env := testEnv(t, nil)
	env = override(env, "NOZCAST_MIN_FREE_GB", "0")
	if _, _, err := nozcast(t, env, "add", srv.URL+"/feed"); err != nil {
		t.Fatal(err)
	}
	// Nothing is downloaded by itself for the episodes of a new subscription: this one is asked for.
	if _, _, err := nozcast(t, env, "retry", "1"); err != nil {
		t.Fatal(err)
	}
	runUntil(t, env, "episode downloaded")

	b, err := os.ReadFile(filepath.Join(env("NOZCAST_DOWNLOADS_DIR"), "pod", "2026", "2026-12-16 - E.mp3"))
	if err != nil || string(b) != "ID3 audio" {
		t.Errorf("downloaded audio = %q, %v", b, err)
	}
}

func override(env func(string) string, key, value string) func(string) string {
	return func(k string) string {
		if k == key {
			return value
		}
		return env(k)
	}
}

func TestRefusesADownloadsFolderThatDisappeared(t *testing.T) {
	env, url := testEnv(t, nil), feedServer(t, "")
	if _, _, err := nozcast(t, env, "add", url); err != nil {
		t.Fatal(err)
	}
	unmounted := override(env, "NOZCAST_DOWNLOADS_DIR", t.TempDir())
	for _, args := range [][]string{{"add", url}, nil} {
		if _, _, err := nozcast(t, unmounted, args...); err == nil || !strings.Contains(err.Error(), "mounted") {
			t.Errorf("%v: error = %v, want it to mention the mount", args, err)
		}
	}
}

// changingFeed serves feeds by path, which the test can replace. An unknown path is a 404.
func changingFeed(t *testing.T) (base string, set func(path, body string)) {
	t.Helper()
	var pages sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages.Load(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body.(string)))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func(path, body string) {
		if body == "" {
			pages.Delete(path)
			return
		}
		pages.Store(path, body)
	}
}

// smallFeed has one episode per title.
func smallFeed(title string, episodes ...string) string {
	body := `<rss version="2.0"><channel><title>` + title + `</title>`
	for _, e := range episodes {
		body += `<item><title>` + e + `</title><guid>` + e + `</guid><enclosure url="http://127.0.0.1:1/` + e + `.mp3" type="audio/mpeg"/></item>`
	}
	return body + `</channel></rss>`
}

func TestImportContinuesAfterADeadFeed(t *testing.T) {
	env := testEnv(t, nil)
	base, set := changingFeed(t)
	set("/a", smallFeed("Pod A", "1"))
	set("/b", smallFeed("Pod B", "1", "2"))
	if _, _, err := nozcast(t, env, "add", base+"/a"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "abs.opml")
	opml := `<opml version="1.0"><body><outline title="Pod A" xmlUrl="` + base + `/a"/>` +
		`<outline title="Flux mort" xmlUrl="` + base + `/dead"/><outline title="Pod B" xmlUrl="` + base + `/b"/></body></opml>`
	if err := os.WriteFile(file, []byte(opml), 0o600); err != nil {
		t.Fatal(err)
	}

	out, _, err := nozcast(t, env, "import", file)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	contains(t, out, "[1/3] already there", "[2/3] failed", "Flux mort", "404", "[3/3] added", "Pod B (2 episodes)",
		"Added: 1, already there: 1, failed: 1")
}

func TestImportRejectsOtherFiles(t *testing.T) {
	if _, _, err := nozcast(t, testEnv(t, nil), "import", "/nonexistent.opml"); err == nil {
		t.Error("missing file: error = nil, want an error")
	}
	file := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(file, []byte("not XML"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := nozcast(t, testEnv(t, nil), "import", file); err == nil || !strings.Contains(err.Error(), "OPML") {
		t.Errorf("error = %v, want it to mention OPML", err)
	}
}

func TestRefreshCommand(t *testing.T) {
	env := testEnv(t, nil)
	base, set := changingFeed(t)
	set("/a", smallFeed("Pod A", "1"))
	set("/b", smallFeed("Pod B", "1"))
	for _, path := range []string{"/a", "/b"} {
		if _, _, err := nozcast(t, env, "add", base+path); err != nil {
			t.Fatal(err)
		}
	}
	set("/a", smallFeed("Pod A", "1", "2"))
	set("/b", "")

	out, _, err := nozcast(t, env, "refresh")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	contains(t, out, "Pod A: episodes added: 1, updated: 0", "Pod B: failed", "404")

	out, _, err = nozcast(t, env, "podcasts")
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "CHECKED", "404", "next try")

	if _, _, err := nozcast(t, env, "refresh", "2"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("refresh of a dead feed: error = %v, want it to mention 404", err)
	}
	out, _, err = nozcast(t, env, "refresh", "1")
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "Pod A: episodes added: 0")
}

func TestServerRefreshesFeeds(t *testing.T) {
	env := testEnv(t, nil)
	base, set := changingFeed(t)
	set("/a", smallFeed("Pod A", "1"))
	if _, _, err := nozcast(t, env, "add", base+"/a"); err != nil {
		t.Fatal(err)
	}
	set("/a", smallFeed("Pod A", "1", "2"))

	db, err := store.Open(t.Context(), filepath.Join(env("NOZCAST_DATA_DIR"), "nozcast.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkFetched(t.Context(), 1, "", "", time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	runUntil(t, env, "new episodes")
}

func TestImportUnsubscribedThenSubscribe(t *testing.T) {
	env := testEnv(t, nil)
	base, set := changingFeed(t) // serves nothing yet: an unsubscribed import must not need the feeds
	file := filepath.Join(t.TempDir(), "abs.opml")
	opml := `<opml version="1.0"><body><outline title="Pod A" xmlUrl="` + base + `/a"/><outline title="Pod B" xmlUrl="` + base + `/b"/></body></opml>`
	if err := os.WriteFile(file, []byte(opml), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Added: 2, already there: 0, failed: 0", "Added: 0, already there: 2, failed: 0"} {
		out, _, err := nozcast(t, env, "import", "--unsubscribed", file)
		if err != nil {
			t.Fatal(err)
		}
		contains(t, out, want)
	}
	if entries, err := os.ReadDir(env("NOZCAST_DOWNLOADS_DIR")); err != nil || len(entries) != 0 {
		t.Errorf("downloads folder = %v, %v, want it empty", entries, err)
	}
	// A normal import asks to subscribe, and the feeds are not there yet: they stay unsubscribed.
	// A refresh alone does not subscribe by surprise.
	out, _, _ := nozcast(t, env, "import", file)
	contains(t, out, "failed: 2")
	out, _, err := nozcast(t, env, "refresh")
	if err != nil || strings.Contains(out, "Pod") {
		t.Errorf("refresh = %q, %v, want nothing", out, err)
	}
	if _, _, err := nozcast(t, env, "refresh", "1"); err == nil || !strings.Contains(err.Error(), "nozcast subscribe 1") {
		t.Errorf("refresh 1: error = %v, want it to point to subscribe", err)
	}

	// Adding the address of a podcast that is known subscribes to it.
	set("/a", smallFeed("Pod A", "1", "2"))
	out, _, err = nozcast(t, env, "subscribe", "1")
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out, "Pod A", "Episodes added: 2")
	if out, _, err = nozcast(t, env, "podcasts"); err != nil || strings.Count(out, "unsubscribed") != 1 {
		t.Errorf("podcasts = %s, %v, want only Pod B unsubscribed", out, err)
	}
	if out, _, err = nozcast(t, env, "downloads"); err != nil || strings.Count(out, "\n") != 1 {
		t.Errorf("downloads = %q, %v, want nothing queued for a new subscription", out, err)
	}
}

func TestFeedCommandGivesAWorkingAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") // finds a free port for the server
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	env := testEnv(t, map[string]string{"NOZCAST_ADDR": addr, "NOZCAST_PUBLIC_URL": "http://" + addr})
	if _, _, err := nozcast(t, env, "add", feedServer(t, "")); err != nil {
		t.Fatal(err)
	}
	feed := func(args ...string) string {
		t.Helper()
		out, _, err := nozcast(t, env, append([]string{"feed"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out[strings.Index(out, "http"):])
	}
	old := feed("1")
	if again := feed("1"); again != old {
		t.Errorf("address = %q then %q, want the same", old, again)
	}
	address := feed("--new", "1")

	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	started := &stopOnLog{text: "server started", stop: func() {
		go func() { // the server answers as soon as this line is written
			defer stop()
			for url, want := range map[string]int{address: 200, old: 404} {
				resp, err := http.Get(url)
				if err != nil {
					t.Error(err)
					continue
				}
				resp.Body.Close()
				if resp.StatusCode != want {
					t.Errorf("GET %s = %d, want %d", url, resp.StatusCode, want)
				}
			}
		}()
	}}
	if err := run(ctx, nil, env, started, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestFeedCommandOnAnUnsubscribedPodcast(t *testing.T) {
	env := testEnv(t, nil)
	file := filepath.Join(t.TempDir(), "x.opml")
	if err := os.WriteFile(file, []byte(`<opml><body><outline text="P" xmlUrl="http://127.0.0.1:1/p"/></body></opml>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := nozcast(t, env, "import", "--unsubscribed", file); err != nil {
		t.Fatal(err)
	}
	// An unsubscribed podcast keeps its files, so it keeps its local feed.
	if out, _, err := nozcast(t, env, "feed", "1"); err != nil || !strings.Contains(out, "http") {
		t.Errorf("feed = %q, %v, want an address", out, err)
	}
}

func TestPasswordCreatesThenResetsTheAccount(t *testing.T) {
	env := testEnv(t, nil)
	first, _, err := nozcast(t, env, "password", "alice")
	if err != nil || !strings.Contains(first, "Name: alice\nPassword: ") {
		t.Fatalf("password = %q, %v", first, err)
	}
	// Without a name, the first administrator gets the new password.
	second, _, err := nozcast(t, env, "password")
	if err != nil || !strings.Contains(second, "Name: alice\n") || second == first {
		t.Errorf("password again = %q, %v, want the same account and another password", second, err)
	}
}

func TestPasswordResetsTheAccountOfTheNameGiven(t *testing.T) {
	env := testEnv(t, nil)
	if _, _, err := nozcast(t, env, "password", "alice"); err != nil {
		t.Fatal(err)
	}
	// A member of the household, created by the administrator in the web interface.
	db, err := store.Open(t.Context(), filepath.Join(env("NOZCAST_DATA_DIR"), "nozcast.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateUser(t.Context(), "Bob", "hash", false, time.Now()); err != nil {
		t.Fatal(err)
	}
	db.Close()

	out, _, err := nozcast(t, env, "password", "bob")
	if err != nil || !strings.Contains(out, "Name: Bob\nPassword: ") {
		t.Errorf("password bob = %q, %v", out, err)
	}
	if _, _, err := nozcast(t, env, "password", "personne"); err == nil {
		t.Error("an unknown name created an account or was accepted")
	}
}

func TestBackupCheckAndRebuild(t *testing.T) {
	env := testEnv(t, nil)
	if _, _, err := nozcast(t, env, "add", feedServer(t, smallFeed("Petit", "Un"))); err != nil {
		t.Fatal(err)
	}
	if out, _, err := nozcast(t, env, "check"); err != nil || !strings.Contains(out, "Files checked: 0") {
		t.Errorf("check = %q, %v", out, err)
	}
	file := filepath.Join(t.TempDir(), "copie.db")
	if out, _, err := nozcast(t, env, "backup", file); err != nil || !strings.Contains(out, file) {
		t.Errorf("backup = %q, %v", out, err)
	}
	if _, _, err := nozcast(t, env, "rebuild"); err == nil {
		t.Error("rebuild replaced a database in use")
	}
	fresh := override(env, "NOZCAST_DATA_DIR", t.TempDir())
	if out, _, err := nozcast(t, fresh, "rebuild"); err != nil || !strings.Contains(out, "Recovered: 1 podcasts") {
		t.Errorf("rebuild = %q, %v", out, err)
	}
	for _, bad := range [][]string{{"abs", "x"}, {"abs", "--copy", "x", "y"}, {"abs", "--copi", "x"}, {"check", "x"}, {"rebuild", "x"}, {"backup"}} {
		if _, _, err := nozcast(t, env, bad...); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: error = %v, want the usage", bad, err)
		}
	}
}

func TestHealth(t *testing.T) {
	healthy := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" || !healthy {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	// No directory is set: the check must not open the database of the running server.
	env := func(key string) string { return map[string]string{"NOZCAST_ADDR": ":" + port}[key] }
	if _, _, err := nozcast(t, env, "health"); err != nil {
		t.Errorf("a healthy server: %v", err)
	}
	healthy = false
	if _, _, err := nozcast(t, env, "health"); err == nil {
		t.Error("a failing server passed")
	}
	srv.Close()
	if _, _, err := nozcast(t, env, "health"); err == nil {
		t.Error("a stopped server passed")
	}
}
