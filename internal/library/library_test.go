package library

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
)

var day = time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// newLibrary has podcast "Pod" with episodes "2" (downloaded) and "1" (pending, or downloading).
func newLibrary(t *testing.T) (l *Library, downloaded, pending int64) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	check(t, err)
	t.Cleanup(func() { db.Close() })
	files := downloads.New(t.TempDir())
	check(t, files.Mark())
	l = New(db, files, scheduler.New(db, files, slog.New(slog.DiscardHandler), "test", time.Hour).WithClient(feeds.NewClient("test")), Options{
		PublicURL: "https://noz.example", ThumbDir: filepath.Join(t.TempDir(), "thumbs"), WaveformDir: filepath.Join(t.TempDir(), "waveforms"),
	}).WithLocalClients()
	t.Cleanup(l.Close)
	l.now = func() time.Time { return day.AddDate(0, 0, 2) }
	res, err := db.SavePodcast(t.Context(), store.Podcast{FeedURL: "u", Title: "Pod"}, []store.Episode{
		{Identity: "1", Title: "Un", PublishedAt: day, EnclosureURL: "1"}, {Identity: "2", Title: "Deux", PublishedAt: day.AddDate(0, 0, 1), EnclosureURL: "2"},
	}, day)
	check(t, err)
	_, err = db.EnsureSlug(t.Context(), res.PodcastID, "pod")
	check(t, err)
	eps, err := db.ListEpisodes(t.Context(), res.PodcastID)
	check(t, err)
	downloaded, pending = eps[0].ID, eps[1].ID
	write(t, l, "pod/2.mp3", []byte("audio"))
	check(t, db.SaveDownload(t.Context(), store.Download{Episode: store.Episode{ID: downloaded}, Status: store.DownloadDone,
		BasePath: "pod/2", AudioPath: "pod/2.mp3", Size: 5, SHA256: "abc"}))
	check(t, db.QueueDownloads(t.Context(), pending))
	return l, downloaded, pending
}

func write(t *testing.T, l *Library, rel string, data []byte) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(l.Files.Path(rel)), 0o755))
	check(t, os.WriteFile(l.Files.Path(rel), data, 0o644))
}

func picture(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := range size * size {
		img.Set(i%size, i/size, color.RGBA{200, 100, 50, 255})
	}
	var buf bytes.Buffer
	check(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func get(t *testing.T, serve func(http.ResponseWriter, *http.Request) error) (*httptest.ResponseRecorder, error) {
	t.Helper()
	w := httptest.NewRecorder()
	err := serve(w, httptest.NewRequest("GET", "/", nil))
	return w, err
}

func TestDownloadingStateIsShown(t *testing.T) {
	l, downloaded, pending := newLibrary(t)
	l.Downloading = func(id int64) bool { return id == pending || id == downloaded }
	eps, _, err := l.Episodes(t.Context(), store.EpisodeFilter{})
	check(t, err)
	if eps[0].State != store.StateDownloaded || eps[1].State != StateDownloading {
		t.Errorf("states = %s, %s, want downloaded, downloading", eps[0].State, eps[1].State)
	}
}

func TestSaveProgress(t *testing.T) {
	l, downloaded, _ := newLibrary(t)
	user, err := l.DB.CreateUser(t.Context(), "alice", "hash", true, time.Now())
	check(t, err)
	ctx := store.WithUser(t.Context(), user.ID)
	check(t, l.DB.Enqueue(ctx, downloaded, false))
	future := l.now().Add(time.Hour) // a phone whose clock is wrong must not win forever
	got, err := l.SaveProgress(ctx, store.Listening{EpisodeID: downloaded, Position: 12, UpdatedAt: future})
	check(t, err)
	if got.Position != 12 || !got.UpdatedAt.Equal(l.now()) {
		t.Errorf("progress = %+v, want it dated now", got)
	}
	if v, _ := l.Episode(ctx, downloaded); !v.Queued {
		t.Error("an episode in progress left the queue")
	}
	_, err = l.SaveProgress(ctx, store.Listening{EpisodeID: downloaded, Played: true})
	check(t, err)
	if v, _ := l.Episode(ctx, downloaded); v.Queued || !v.Played {
		t.Errorf("episode = %+v, want it played and out of the queue", v)
	}
	if _, err := l.SaveProgress(ctx, store.Listening{EpisodeID: downloaded, Position: -1}); !errors.Is(err, ErrInvalidProgress) {
		t.Errorf("negative position: error = %v", err)
	}
}

func TestServeImages(t *testing.T) {
	l, downloaded, pending := newLibrary(t)
	podcast, err := l.DB.GetPodcast(t.Context(), 1)
	check(t, err)
	cover := func(small bool) func(http.ResponseWriter, *http.Request) error {
		return func(w http.ResponseWriter, r *http.Request) error { return l.ServeCover(w, r, podcast.ID, small) }
	}
	if _, err := get(t, cover(true)); !errors.Is(err, ErrNoFile) {
		t.Errorf("no cover: error = %v, want ErrNoFile", err)
	}
	write(t, l, "pod/cover.jpg", picture(t, 1000))
	w, err := get(t, cover(false))
	if check(t, err); w.Body.Len() != len(picture(t, 1000)) {
		t.Errorf("cover has %d bytes", w.Body.Len())
	}
	w, err = get(t, cover(true))
	check(t, err)
	img, err := jpeg.Decode(w.Body)
	check(t, err)
	if r, g, b, _ := img.At(100, 100).RGBA(); img.Bounds().Dx() != thumbSize || img.Bounds().Dy() != thumbSize ||
		r>>8 < 190 || r>>8 > 210 || g>>8 < 90 || g>>8 > 110 || b>>8 < 40 || b>>8 > 60 {
		t.Errorf("thumbnail: %v, colour %d %d %d", img.Bounds(), r>>8, g>>8, b>>8)
	}

	// An episode without image shows the cover, and an unreadable picture is sent as it is.
	image := func(id int64) func(http.ResponseWriter, *http.Request) error {
		return func(w http.ResponseWriter, r *http.Request) error { return l.ServeImage(w, r, id, true) }
	}
	for _, id := range []int64{downloaded, pending} {
		if w, err := get(t, image(id)); err != nil || w.Body.Len() == 0 {
			t.Errorf("image of episode %d: %v", id, err)
		}
	}
	write(t, l, "pod/2.webp", []byte("RIFF"))
	if w, err := get(t, image(downloaded)); err != nil || w.Body.String() != "RIFF" {
		t.Errorf("odd image: %q, %v", w.Body, err)
	}
}

func TestServeAudio(t *testing.T) {
	l, downloaded, pending := newLibrary(t)
	audio := func(id int64) func(http.ResponseWriter, *http.Request) error {
		return func(w http.ResponseWriter, r *http.Request) error { return l.ServeAudio(w, r, id) }
	}
	if w, err := get(t, audio(downloaded)); err != nil || w.Body.String() != "audio" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("audio = %q, %v", w.Body, err)
	}
	if _, err := get(t, audio(pending)); !errors.Is(err, ErrNoFile) {
		t.Errorf("not downloaded: error = %v, want ErrNoFile", err)
	}
	if _, err := get(t, audio(99)); !errors.Is(err, store.ErrEpisodeNotFound) {
		t.Errorf("unknown: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestImportUnsubscribedPodcasts(t *testing.T) {
	l, _, _ := newLibrary(t)
	opml := []byte(`<opml version="2.0"><body><outline type="rss" text="Pod" xmlUrl="u"/><outline type="rss" text="Neuf" xmlUrl="https://n.example/rss" htmlUrl="https://n.example/"/></body></opml>`)
	added, known, err := l.ImportUnsubscribed(t.Context(), opml)
	if err != nil || added != 1 || known != 1 {
		t.Errorf("ImportUnsubscribed() = %d, %d, %v, want 1, 1", added, known, err)
	}
	podcasts, err := l.Podcasts(t.Context())
	check(t, err)
	if len(podcasts) != 2 || podcasts[0].Stats.Downloaded != 1 || podcasts[1].Subscribed || podcasts[1].Link != "https://n.example/" {
		t.Errorf("Podcasts() = %+v", podcasts)
	}
}

func TestOverview(t *testing.T) {
	l, _, _ := newLibrary(t)
	o, err := l.Overview(t.Context())
	if err != nil || o.Podcasts != 1 || o.Unsubscribed != 0 || o.Downloaded != 1 || o.Pending != 1 || o.Bytes != 5 || o.FreeBytes <= 0 || o.DownloadsError != "" {
		t.Errorf("Overview() = %+v, %v", o, err)
	}
	check(t, os.Remove(l.Files.Path(".nozcast-downloads")))
	if o, err := l.Overview(t.Context()); err != nil || o.DownloadsError == "" {
		t.Errorf("downloads gone: %+v, %v, want it reported", o, err)
	}
}

func TestRequestDownload(t *testing.T) {
	l, downloaded, _ := newLibrary(t)
	eps, err := l.DB.ListEpisodes(t.Context(), 1)
	check(t, err)
	_ = downloaded
	check(t, l.DB.SaveDownload(t.Context(), store.Download{Episode: store.Episode{ID: eps[1].ID}, Status: store.DownloadFailed, LastError: "boom"}))

	if err := l.RequestDownload(t.Context(), eps[1].ID); err != nil {
		t.Fatalf("RequestDownload() error = %v", err)
	}
	if e, _ := l.Episode(t.Context(), eps[1].ID); e.State != store.StatePending {
		t.Errorf("a failed download asked for again is %s, want pending", e.State)
	}

	check(t, l.DB.UpdateSettings(t.Context(), 1, store.Settings{Mode: store.ModeStream, MaxNewPerCheck: 3}))
	if err := l.RequestDownload(t.Context(), eps[1].ID); !errors.Is(err, ErrStreamOnly) {
		t.Errorf("streamed podcast: error = %v, want ErrStreamOnly", err)
	}
	check(t, l.DB.UpdateSettings(t.Context(), 1, store.Settings{Mode: store.ModeManual, MaxNewPerCheck: 3}))
	check(t, l.DB.Unsubscribe(t.Context(), 1))
	if err := l.RequestDownload(t.Context(), eps[1].ID); !errors.Is(err, ErrNotSubscribed) {
		t.Errorf("unsubscribed podcast: error = %v, want ErrNotSubscribed", err)
	}
	if err := l.RequestDownload(t.Context(), 999); !errors.Is(err, store.ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestDownloadAllAsksForTheMissingEpisodesOnly(t *testing.T) {
	l, _, _ := newLibrary(t)
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u", Title: "Pod"}, []store.Episode{
		{Identity: "1", Title: "Un", PublishedAt: day, EnclosureURL: "1"}, {Identity: "2", Title: "Deux", PublishedAt: day.AddDate(0, 0, 1), EnclosureURL: "2"},
		{Identity: "3", Title: "Trois", PublishedAt: day.AddDate(0, 0, 2), EnclosureURL: "3"}, {Identity: "4", Title: "Quatre", PublishedAt: day.AddDate(0, 0, 3), EnclosureURL: "4"},
	}, day)
	check(t, err)

	n, err := l.DownloadAll(t.Context(), res.PodcastID, 0)
	if err != nil || n != 2 { // "3" and "4": "2" is downloaded and "1" already asked for
		t.Errorf("DownloadAll() = %d, %v, want 2", n, err)
	}
	stats, err := l.DB.PodcastStats(t.Context())
	check(t, err)
	if st := stats[res.PodcastID]; st.Pending != 3 || st.Downloaded != 1 || st.Missing != 0 {
		t.Errorf("stats = %+v, want 3 pending and 1 downloaded", st)
	}
	if n, err := l.DownloadAll(t.Context(), res.PodcastID, 0); err != nil || n != 0 {
		t.Errorf("DownloadAll() again = %d, %v, want 0", n, err)
	}
	check(t, l.DB.UpdateSettings(t.Context(), res.PodcastID, store.Settings{Mode: store.ModeStream, MaxNewPerCheck: 3}))
	if _, err := l.DownloadAll(t.Context(), res.PodcastID, 0); !errors.Is(err, ErrStreamOnly) {
		t.Errorf("streamed podcast: error = %v, want ErrStreamOnly", err)
	}
}

// groupedPodcast has "Bonus :" episodes in a group of their own, and others in none.
func groupedPodcast(t *testing.T, l *Library) (podcastID, bonus int64) {
	t.Helper()
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "grouped", Title: "Grouped"}, []store.Episode{
		{Identity: "b1", Title: "Bonus : un", PublishedAt: day, EnclosureURL: "b1"}, {Identity: "b2", Title: "Bonus : deux", PublishedAt: day.AddDate(0, 0, 1), EnclosureURL: "b2"},
		{Identity: "n1", Title: "Normal un", PublishedAt: day.AddDate(0, 0, 2), EnclosureURL: "n1"},
	}, day)
	check(t, err)
	check(t, l.DB.SetGroupsEnabled(t.Context(), res.PodcastID, true))
	groups, err := l.DB.AddGroups(t.Context(), res.PodcastID, store.NewGroup{Name: "Bonus", Rule: store.Rule{Kind: store.RuleBefore, Value: "Bonus"}})
	check(t, err)
	return res.PodcastID, groups[0].ID
}

func TestRequestDownloadRefusesAStreamedGroup(t *testing.T) {
	l, _, _ := newLibrary(t)
	podcastID, bonus := groupedPodcast(t, l)
	stream := store.ModeStream
	check(t, l.DB.SetGroupMode(t.Context(), bonus, &stream))
	views, _, err := l.DB.ListEpisodeViews(t.Context(), store.EpisodeFilter{PodcastID: podcastID})
	check(t, err)
	for _, v := range views {
		err := l.RequestDownload(t.Context(), v.Episode.ID)
		switch inGroup := v.GroupID == bonus; {
		case inGroup && !errors.Is(err, ErrStreamOnly):
			t.Errorf("episode %q of the streamed group: error = %v, want ErrStreamOnly", v.Episode.Title, err)
		case !inGroup && err != nil:
			t.Errorf("episode %q out of the group: error = %v, want none", v.Episode.Title, err)
		}
	}
}

func TestDownloadAllSkipsAStreamedGroupAndCanTargetAGroup(t *testing.T) {
	l, _, _ := newLibrary(t)
	podcastID, bonus := groupedPodcast(t, l)

	// Only the episodes of the group.
	if n, err := l.DownloadAll(t.Context(), podcastID, bonus); err != nil || n != 2 {
		t.Fatalf("DownloadAll(group) = %d, %v, want its 2 episodes", n, err)
	}
	if n, err := l.DownloadAll(t.Context(), podcastID, bonus); err != nil || n != 0 {
		t.Errorf("DownloadAll(group) again = %d, %v, want 0", n, err)
	}
	// Then what is in no group.
	if n, err := l.DownloadAll(t.Context(), podcastID, store.NoGroup); err != nil || n != 1 {
		t.Errorf("DownloadAll(no group) = %d, %v, want 1", n, err)
	}

	// With a streamed group, the whole podcast is asked for without it.
	podcastID, bonus = func() (int64, int64) {
		res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "grouped2", Title: "Grouped 2"}, []store.Episode{
			{Identity: "b1", Title: "Bonus : un", PublishedAt: day, EnclosureURL: "b1"}, {Identity: "n1", Title: "Normal un", PublishedAt: day, EnclosureURL: "n1"},
		}, day)
		check(t, err)
		check(t, l.DB.SetGroupsEnabled(t.Context(), res.PodcastID, true))
		groups, err := l.DB.AddGroups(t.Context(), res.PodcastID, store.NewGroup{Name: "Bonus", Rule: store.Rule{Kind: store.RuleBefore, Value: "Bonus"}})
		check(t, err)
		return res.PodcastID, groups[0].ID
	}()
	stream := store.ModeStream
	check(t, l.DB.SetGroupMode(t.Context(), bonus, &stream))
	if n, err := l.DownloadAll(t.Context(), podcastID, 0); err != nil || n != 1 {
		t.Errorf("DownloadAll(podcast) = %d, %v, want only the episode out of the streamed group", n, err)
	}
	if _, err := l.DownloadAll(t.Context(), podcastID, bonus); !errors.Is(err, ErrStreamOnly) {
		t.Errorf("DownloadAll(streamed group) error = %v, want ErrStreamOnly", err)
	}
}
