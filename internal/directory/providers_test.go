package directory

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFyydSearchParsesResultsAndHandlesNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/podcast" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("title") == "vide" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"status":200,"data":[
		  {"title":"L'Heure du Phare","author":"Radio Phare","xmlURL":"https://example.org/phare.xml","smallImageURL":"https://cdn.example.org/phare.jpg","url_fyyd":"https://fyyd.de/p/1","episode_count":42,"lastpub":"2026-12-17 08:30:00"},
		  {"title":"Sans flux","xmlURL":""}
		]}`)
	}))
	defer srv.Close()

	c := NewAt("Nozcast/test", srv.URL).WithFyydRoot(srv.URL)
	got, err := c.SearchIn(t.Context(), SourceFyyd, "phare")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "L'Heure du Phare" || got[0].FeedURL != "https://example.org/phare.xml" || got[0].Episodes != 42 {
		t.Fatalf("fyyd results = %+v", got)
	}
	if empty, err := c.SearchIn(t.Context(), SourceFyyd, "vide"); err != nil || len(empty) != 0 {
		t.Fatalf("fyyd 404 = %+v, %v, want empty list without error", empty, err)
	}
}

func TestPodcastIndexSearchSendsValidAuthAndRequiresConfig(t *testing.T) {
	fixed := time.Unix(1766200000, 0).UTC()
	var gotKey, gotDate, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Auth-Key")
		gotDate = r.Header.Get("X-Auth-Date")
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"feeds":[
		  {"title":"L'Heure du Phare","author":"Alice","url":"https://example.org/pi.xml","artwork":"https://cdn.example.org/pi.jpg","episodeCount":12,"newestItemPubdate":1766100000,"categories":{"1":"News"}}
		]}`)
	}))
	defer srv.Close()

	unconfigured := NewAt("Nozcast/test", srv.URL).WithPodcastIndexRoot(srv.URL)
	if _, err := unconfigured.SearchIn(t.Context(), SourcePodcastIndex, "phare"); err != ErrUnknownSource {
		t.Fatalf("unconfigured podcastindex err = %v, want ErrUnknownSource", err)
	}

	c := NewAt("Nozcast/test", srv.URL).WithPodcastIndexRoot(srv.URL).WithPodcastIndex("demo-key", "demo-secret")
	c.now = func() time.Time { return fixed }
	got, err := c.SearchIn(t.Context(), SourcePodcastIndex, "phare")
	if err != nil {
		t.Fatal(err)
	}
	wantSum := sha1.Sum([]byte("demo-key" + "demo-secret" + "1766200000"))
	if gotKey != "demo-key" || gotDate != "1766200000" || gotAuth != hex.EncodeToString(wantSum[:]) {
		t.Fatalf("headers = (%q, %q, %q)", gotKey, gotDate, gotAuth)
	}
	if len(got) != 1 || got[0].Title != "L'Heure du Phare" || got[0].Genre != "News" || got[0].Episodes != 12 {
		t.Fatalf("podcastindex results = %+v", got)
	}
}
