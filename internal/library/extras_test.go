package library

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

const chaptersFile = `{"version":"1.2.0","chapters":[{"startTime":0,"title":"Ouverture"},{"startTime":95,"title":"Le phare de nuit","url":"https://example.org/phare"}]}`
const captions = "1\n00:00:01,000 --> 00:00:03,500\nBonsoir.\n\n2\n00:00:04,000 --> 00:00:06,000\nBienvenue au phare.\n"

// host is a fake host of chapters and transcripts that counts what it is asked.
type host struct {
	srv                 *httptest.Server
	chapters, captions  atomic.Int32
	chaptersBody, fails atomic.Value // string, bool
}

func newHost(t *testing.T) *host {
	t.Helper()
	h := &host{}
	h.chaptersBody.Store(chaptersFile)
	h.fails.Store(false)
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/c.json", "/c2.json":
			h.chapters.Add(1)
			if h.fails.Load().(bool) {
				http.Error(w, "boum", http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, h.chaptersBody.Load().(string))
		case "/t.srt":
			h.captions.Add(1)
			fmt.Fprint(w, captions)
		case "/page.html":
			fmt.Fprint(w, "<html><body>Pas des chapitres</body></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(h.srv.Close)
	return h
}

// withExtras gives the library an episode whose feed announces chapters and a transcript.
func withExtras(t *testing.T, h *host, chapters, transcript, mime string) (*Library, int64) {
	t.Helper()
	l, _, _ := newLibrary(t)
	l.extras.client = feeds.NewClient("test") // the fake host listens on the loopback address, which the real client refuses
	l.extras.now = func() time.Time { return day }
	res, err := l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "extras", Title: "Avec"}, []store.Episode{{
		Identity: "x", Title: "Épisode riche", PublishedAt: day, EnclosureURL: "x",
		ChaptersURL: pick(chapters, h.srv.URL), TranscriptURL: pick(transcript, h.srv.URL), TranscriptType: mime,
	}}, day)
	check(t, err)
	eps, err := l.DB.ListEpisodes(t.Context(), res.PodcastID)
	check(t, err)
	return l, eps[0].ID
}

func pick(path, base string) string {
	if path == "" {
		return ""
	}
	return base + path
}

func TestChaptersAreAskedForOnceThenKept(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "/c.json", "", "")
	for range 2 {
		got, err := l.Chapters(t.Context(), id)
		check(t, err)
		if len(got) != 2 || got[0].Title != "Ouverture" || got[1].Start != 95 || got[1].URL != "https://example.org/phare" {
			t.Fatalf("chapters = %+v", got)
		}
	}
	if n := h.chapters.Load(); n != 1 {
		t.Errorf("the host was asked %d times, want once", n)
	}
	if kept, err := l.DB.Chapters(t.Context(), id); err != nil || kept.Body != chaptersFile {
		t.Errorf("kept = %+v, %v, want the file as it was sent", kept, err)
	}
}

func TestChaptersAreAskedForAgainWhenTheFeedMovesThem(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "/c.json", "", "")
	_, err := l.Chapters(t.Context(), id)
	check(t, err)
	h.chaptersBody.Store(`{"chapters":[{"startTime":5,"title":"Nouveau"}]}`)
	_, err = l.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "extras", Title: "Avec"}, []store.Episode{{
		Identity: "x", Title: "Épisode riche", PublishedAt: day, EnclosureURL: "x", ChaptersURL: h.srv.URL + "/c2.json"}}, day)
	check(t, err)
	got, err := l.Chapters(t.Context(), id)
	check(t, err)
	if len(got) != 1 || got[0].Title != "Nouveau" {
		t.Errorf("chapters = %+v, want the new file", got)
	}
}

func TestAnEpisodeWithoutThemShowsNoneAndAsksNobody(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "", "", "")
	if _, err := l.Chapters(t.Context(), id); !errors.Is(err, ErrNoChapters) {
		t.Errorf("chapters: error = %v, want ErrNoChapters", err)
	}
	if _, err := l.Transcript(t.Context(), id); !errors.Is(err, ErrNoTranscript) {
		t.Errorf("transcript: error = %v, want ErrNoTranscript", err)
	}
	if h.chapters.Load()+h.captions.Load() != 0 {
		t.Error("a host was asked for something the feed never announced")
	}
	if _, err := l.Chapters(t.Context(), 999); !errors.Is(err, store.ErrEpisodeNotFound) {
		t.Errorf("unknown episode: error = %v, want ErrEpisodeNotFound", err)
	}
}

func TestAHostThatFailsIsLeftAloneForAWhile(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "/c.json", "", "")
	h.fails.Store(true)
	if _, err := l.Chapters(t.Context(), id); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
	if _, err := l.Chapters(t.Context(), id); !errors.Is(err, ErrUnavailable) || h.chapters.Load() != 1 {
		t.Errorf("a second try at once: error = %v after %d requests, want the same error without asking again", err, h.chapters.Load())
	}
	h.fails.Store(false)
	l.extras.now = func() time.Time { return day.Add(2 * time.Hour) }
	got, err := l.Chapters(t.Context(), id)
	if err != nil || len(got) != 2 {
		t.Errorf("later: %+v, %v, want the chapters", got, err)
	}
	if _, err := l.DB.Chapters(t.Context(), id); err != nil {
		t.Errorf("not kept: %v", err)
	}
}

func TestSomethingThatIsNotAChaptersFileIsNotKept(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "/page.html", "", "")
	if _, err := l.Chapters(t.Context(), id); !errors.Is(err, ErrUnavailable) {
		t.Errorf("error = %v, want ErrUnavailable", err)
	}
	if _, err := l.DB.Chapters(t.Context(), id); !errors.Is(err, store.ErrNotFetched) {
		t.Errorf("a page was kept as chapters: %v", err)
	}
}

func TestTranscriptIsAskedForOnceThenKept(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "", "/t.srt", "application/srt")
	for range 2 {
		got, err := l.Transcript(t.Context(), id)
		check(t, err)
		if len(got) != 2 || got[0].Text != "Bonsoir." || got[1].Start != 4 {
			t.Fatalf("transcript = %+v", got)
		}
	}
	if n := h.captions.Load(); n != 1 {
		t.Errorf("the host was asked %d times, want once", n)
	}
}

func TestWhatTheFeedAnnouncesIsKnownWithoutAskingTheHost(t *testing.T) {
	h := newHost(t)
	l, id := withExtras(t, h, "/c.json", "/t.srt", "application/srt")
	e, err := l.Episode(t.Context(), id)
	check(t, err)
	if e.Episode.ChaptersURL == "" || e.Episode.TranscriptURL == "" {
		t.Errorf("episode = %+v", e.Episode)
	}
	if h.chapters.Load()+h.captions.Load() != 0 {
		t.Error("looking at an episode asked the host")
	}
}
