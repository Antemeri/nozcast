//go:build screens

package web

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/api"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/localrss"
	"github.com/Antemeri/nozcast/internal/server"
	"github.com/Antemeri/nozcast/internal/store"
)

// screen is a page to look at.
type screen struct {
	template string // the page it shows, among templates/
	path     string
	name     string // when several screens show the same page
	then     string // JavaScript to run once the page is there
}

// TestScreens opens every page in a browser, on a phone and on a computer, in each language, with a
// library that looks like a real one. It finds what no test of the HTML sees: a page wider than its
// screen, a control out of reach, a current tab that looks like the others, an error in the console.
//
// It only runs with "make screens". With SCREENS_DIR, it leaves there a picture of each screen.
func TestScreens(t *testing.T) {
	v := newVisitor(t)
	b := startBrowser(t)
	address := v.serve()
	pictures := os.Getenv("SCREENS_DIR")
	if pictures != "" {
		v.check(os.MkdirAll(pictures, 0o755))
	}

	seen := map[string]bool{}
	look := func(screens ...screen) {
		for _, size := range []struct {
			name          string
			width, height int
		}{{"small", 320, 568}, {"phone", 412, 915}, {"computer", 1440, 900}} { // small: also a phone whose owner asked for a bigger display
			b.screen(size.width, size.height, size.name != "computer")
			for _, lang := range i18n.Supported {
				b.language(lang)
				for _, s := range screens {
					seen[s.template] = true
					name := cmp.Or(s.name, s.template)
					t.Run(path.Join(size.name, lang, name), func(t *testing.T) {
						b.t = t
						status, at := b.open(address + s.path)
						if want := cmp.Or(map[string]int{"error": http.StatusNotFound}[s.template], http.StatusOK); status != want || at.RequestURI() != s.path {
							t.Fatalf("%s = %d at %s, want %d", s.path, status, at.RequestURI(), want)
						}
						if s.then != "" {
							b.run(s.then, nil)
						}
						var problems []string
						b.run(fmt.Sprintf("(%s)(%d, %d)", inspect, size.width, size.height), &problems)
						for _, c := range b.complaints() {
							if s.template != "error" || !strings.Contains(c, s.path) { // the console tells about the 404 too
								problems = append(problems, "console: "+c)
							}
						}
						for _, p := range problems {
							t.Error(p)
						}
						if pictures != "" {
							b.picture(filepath.Join(pictures, strings.Join([]string{size.name, lang, name}, "-")+".png"))
						}
					})
				}
			}
		}
		b.t = t
	}
	v.withUpdates(`{}`)
	look(screen{template: "setup", path: "/bienvenue"}, // before the first account
		screen{template: "setup", path: "/bienvenue", name: "setup-message", then: `document.querySelector("details").open = true`})
	v.signUp()
	screens := v.sampleLibrary()
	look(screen{template: "login", path: "/connexion"})
	b.remember(address, v.cookies)
	look(screens...)

	all, err := fs.Glob(templateFiles, "templates/*.html")
	v.check(err)
	for _, file := range all {
		if name := strings.TrimSuffix(path.Base(file), ".html"); !seen[name] {
			t.Errorf("no screen shows the page %q: add one to sampleLibrary", name)
		}
	}
}

// inspect is a function of the browser that returns what is wrong on a screen of a given size.
const inspect = `async (width, height) => {
  const drawn = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  const loading = (picture) => {
    const r = picture.getBoundingClientRect();
    return !picture.complete && r.right > 0 && r.left < width && r.bottom > 0 && r.top < height; // the others wait to be on the screen
  };
  await document.fonts.ready;
  for (let i = 0; i < 100 && (document.querySelector('[aria-busy="true"]') || Array.from(document.images).some(loading)); i++) await new Promise((done) => setTimeout(done, 30));
  await drawn();

  const problems = [];
  const named = (e) => {
    const text = (e.getAttribute("aria-label") || e.textContent).trim().replace(/\s+/g, " ").slice(0, 40);
    return "<" + e.tagName.toLowerCase() + (e.id && "#" + e.id) + Array.from(e.classList, (c) => "." + c).join("") + "> (" + text + ")";
  };

  // No page is wider than the screen. What is to blame is the part without which it gets narrower.
  const wide = () => Math.max(innerWidth, document.documentElement.scrollWidth);
  const found = wide();
  if (found > width) {
    let guilty = null;
    for (let parts = document.body.children; parts; ) {
      let best = null, least = found;
      for (const part of parts) {
        const before = part.style.display;
        part.style.display = "none";
        await drawn();
        if (wide() < least) [best, least] = [part, wide()];
        part.style.display = before;
      }
      await drawn();
      guilty = best || guilty;
      parts = best && best.children;
    }
    problems.push("the page is " + found + " px wide on a screen of " + width + (guilty ? ", because of " + named(guilty) : ""));
  } else {
    // Every control is within reach: the edge cuts none, unless what holds it scrolls sideways.
    const scrolls = (e) => e && ((/auto|scroll/.test(getComputedStyle(e).overflowX) && e.scrollWidth > e.clientWidth) || scrolls(e.parentElement));
    for (const e of document.querySelectorAll("a, button, select, input, textarea")) {
      const r = e.getBoundingClientRect();
      if (r.width && r.height && (r.left < -1 || r.right > width + 1) && !scrolls(e)) problems.push("the edge of the screen cuts " + named(e));
    }
    // The navigation and the player are always at hand.
    for (const e of document.querySelectorAll("#nav, #player:not([hidden])")) {
      const r = e.getBoundingClientRect();
      if (!r.width || r.left < -1 || r.top < -1 || r.right > width + 1 || r.bottom > height + 1) problems.push(named(e) + " is not all on the screen");
    }
  }

  // No text is squeezed into a column of a few letters.
  for (const e of document.querySelectorAll("#page :is(h1, h2, p, a, span, button)")) {
    const r = e.getBoundingClientRect(), letter = parseFloat(getComputedStyle(e).fontSize);
    if (r.width && r.width < 5 * letter && r.height > 4 * letter && e.innerText.trim().length > 8) problems.push("no room for the text of " + named(e));
  }

  // Nothing touches a field: its outline takes 6 px around it when it has the focus.
  const shown = (e) => { const r = e.getBoundingClientRect(); return r.width > 1 && r.height > 1 && e.checkVisibility(); };
  const others = Array.from(document.querySelectorAll("#page :is(a, button, label, input, select, textarea)")).filter(shown);
  for (const e of document.querySelectorAll("#page :is(input:not([type=checkbox], [type=radio], [type=range]), select, textarea)")) {
    if (!shown(e)) continue;
    const r = e.getBoundingClientRect();
    for (const other of others) {
      const o = other.getBoundingClientRect();
      if (other.contains(e) || e.contains(other)) continue;
      if (o.left < r.right + 6 && o.right > r.left - 6 && o.top < r.bottom + 6 && o.bottom > r.top - 6) problems.push(named(other) + " touches the field " + named(e) + (e.name && " " + e.name));
    }
  }

  // The current tab does not look like the others.
  const look = (e) => { const s = getComputedStyle(e); return [s.color, s.backgroundColor, s.fontWeight].join(); };
  for (const tabs of document.querySelectorAll("#page nav, #nav, #menu nav")) {
    const current = tabs.querySelector("a[aria-current]"), other = tabs.querySelector("a:not([aria-current], .brand)");
    if (current && other && look(current) === look(other)) problems.push("nothing shows the current tab of " + named(tabs));
  }
  // The menu shows where the page is, once.
  if (document.getElementById("section")?.dataset.name) {
    const marked = Array.from(document.querySelectorAll("#nav [aria-current]")).filter((e) => e.getBoundingClientRect().width);
    if (marked.length !== 1) problems.push("the menu marks " + marked.length + " places: " + marked.map(named).join(", "));
  }
  return problems;
}`

// serve runs the whole server for a visitor, as the pages also ask the API for the covers.
func (v *visitor) serve() (address string) {
	v.t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	address = "http://" + srv.Listener.Addr().String()
	log := slog.New(slog.NewTextHandler(v.t.Output(), &slog.HandlerOptions{Level: slog.LevelWarn}))
	h, err := server.NewHandler("1.2.3", address, server.Routes{
		LocalRSS: localrss.NewHandler(v.lib.DB, v.lib.Files, log, address),
		API:      api.NewHandler(v.lib, v.people, directory.NewAt("test", v.dir.srv.URL), log, "1.2.3"),
		Web:      v.h,
	})
	v.check(err)
	srv.Config.Handler = h
	srv.Start()
	v.t.Cleanup(srv.Close)
	return address
}

// sampleLibrary fills the library like months of use do, with podcasts and episodes in every
// state, whose names go from one word to far too long. All of them are invented. It returns the
// screens to look at with it.
func (v *visitor) sampleLibrary() []screen {
	v.t.Helper()
	v.withUpdates(`{"latest":"9.8.7"}`) // for the settings and the notice
	ctx, db, now := v.asFirst(), v.lib.DB, time.Now().UTC()

	names := []string{"L'Heure du Phare", "Les Nuits de Radio Phare", "Phare", "Carnets d'un gardien de phare qui n'en finit pas de raconter la mer",
		"Cuisine de phare", "Brumes et cornes", "La Lanterne", "#RadioPhareEnDirectDuBoutDuMonde"}
	titles := []string{"Le marché aux poissons change d'adresse", "Brume", "Ce que les archives du port racontent encore, et ce que plus personne n'ose demander aux anciens",
		"#212 : une nuit sans lune", "Hors-série : vos questions", "#LaNuitLaPlusLongueDuPhareEnUnSeulMotCle", "Le dernier facteur de l'île"}
	failures := []string{"unexpected HTTP status 404 Not Found", "received text/html; charset=utf-8 instead of audio", "no data received for too long"}

	v.check(writeSilence(v.lib.Files.Path("silence.wav")))
	var podcasts []int64
	episodes := map[int64][]int64{} // of a podcast, the newest first
	for i, name := range names {
		feed := fmt.Sprintf("https://radio.example.org/%d.xml", i)
		var list []store.Episode
		for k := range 12 {
			number := 40 - k
			list = append(list, store.Episode{
				Identity: strconv.Itoa(k), Title: titles[(i+k)%len(titles)], PublishedAt: now.AddDate(0, 0, -k*5-i), DurationSeconds: 1200 + 700*((i+k)%6), Number: &number,
				Description:  `<p>Au programme : la mer, le vent et <a href="https://radio.example.org/">tout le reste</a>.</p><p>00:00 Introduction<br>12:30 La tempête</p>`,
				EnclosureURL: fmt.Sprintf("https://radio.example.org/%d/%d.mp3", i, k),
			})
		}
		if i == 0 { // the others would ask the Internet for theirs
			list[0].ChaptersURL, list[0].TranscriptURL, list[0].TranscriptType = feed+"/chapters", feed+"/transcript", "text/vtt"
		}
		res, err := db.SavePodcast(ctx, store.Podcast{FeedURL: feed, Title: name, Author: "Radio Phare", Description: "<p>La mer, racontée par ceux qui la surveillent.</p>"}, list, now)
		v.check(err)
		slug, err := db.EnsureSlug(ctx, res.PodcastID, fmt.Sprint("phare-", i))
		v.check(err)
		v.check(os.MkdirAll(v.lib.Files.Path(slug), 0o755))
		v.check(db.MarkFetched(ctx, res.PodcastID, "", "", now))
		podcasts = append(podcasts, res.PodcastID)
		saved, err := db.ListEpisodes(ctx, res.PodcastID)
		v.check(err)
		for k, e := range saved {
			episodes[res.PodcastID] = append(episodes[res.PodcastID], e.ID)
			d := store.Download{Episode: store.Episode{ID: e.ID}, Status: store.DownloadDone, BasePath: fmt.Sprintf("%s/%d", slug, k), AudioPath: "silence.wav", Size: 48 << 20, CompletedAt: now.AddDate(0, 0, -k)}
			switch (i + k) % 8 {
			case 1:
				d = store.Download{Episode: d.Episode, Status: store.DownloadPending, Attempts: 2, LastError: failures[k%3], NextAttemptAt: now.Add(time.Hour)}
			case 2:
				d = store.Download{Episode: d.Episode, Status: store.DownloadFailed, Attempts: 6, LastError: failures[k%3]}
			case 3:
				continue // never asked for
			}
			v.check(db.SaveDownload(ctx, d))
		}
	}
	first := podcasts[0]
	newest := episodes[first][0]
	everything, err := db.ListPodcasts(ctx)
	v.check(err)
	for i, p := range everything { // those of newVisitor too
		slug, err := db.EnsureSlug(ctx, p.ID, fmt.Sprint("autre-", i))
		v.check(err)
		_, err = v.lib.Files.WriteImage(slug+"/cover", samplePicture(i))
		v.check(err)
	}

	// One episode is started in each podcast and two are over, on different days.
	for i, id := range podcasts {
		for k, played := range []bool{false, true, true} {
			start := now.AddDate(0, 0, -i-k).Add(-2 * time.Hour)
			for minutes := 0; minutes <= 15; minutes += 15 {
				_, err := db.SaveListening(ctx, store.Listening{EpisodeID: episodes[id][k+i%2], Position: float64(minutes * 60), Duration: 2400, Played: played && minutes > 0,
					UpdatedAt: start.Add(time.Duration(minutes) * time.Minute), Source: "web"})
				v.check(err)
			}
		}
		v.check(db.Enqueue(ctx, episodes[id][5], false))
	}
	v.check(db.SaveChapters(ctx, newest, store.Fetched{URL: "https://radio.example.org/0.xml/chapters", At: now,
		Body: `{"version":"1.2.0","chapters":[{"startTime":0,"title":"Introduction"},{"startTime":750,"title":"Ce que disent les archives, et tout ce qu'elles ne disent pas"}]}`}))
	v.check(db.SaveTranscript(ctx, newest, store.Fetched{URL: "https://radio.example.org/0.xml/transcript", Type: "text/vtt", At: now,
		Body: "WEBVTT\n\n00:00.000 --> 00:05.000\n<v Alice>Bonsoir à toutes et à tous.\n\n00:05.000 --> 00:09.000\nLe phare est allumé.\n"}))
	for _, note := range []string{"", "À réécouter avec un casque, le passage sur la tempête vaut le détour", "Livre conseillé"} {
		_, err := db.AddBookmark(ctx, newest, 754, note, now)
		v.check(err)
	}

	for _, id := range podcasts[:3] {
		v.check(db.SetFavorite(ctx, id, true, now))
	}
	var folder, playlist int64
	for i, name := range []string{"Mer", "Pour s'endormir", "Tout ce que je garde pour les longs trajets"} {
		f, err := db.CreateFolder(ctx, name, now)
		v.check(err)
		v.check(db.ReplaceFolderPodcasts(ctx, f.ID, podcasts[i:i+3], now))
		p, err := db.CreatePlaylist(ctx, name)
		v.check(err)
		v.check(db.ReplacePlaylist(ctx, p.ID, episodes[podcasts[i]][6:10]))
		folder, playlist = f.ID, p.ID
	}
	v.check(db.SetGroupsEnabled(ctx, first, true))
	v.check(db.MarkFetchFailed(ctx, podcasts[3], "fetch feed: unexpected HTTP status 404 Not Found", now.Add(time.Hour), now.AddDate(0, 0, -6)))
	for _, a := range []store.Activity{
		{Category: store.ActivityDownload, Level: store.LevelInfo, Event: "download.done", Summary: titles[0], PodcastID: first, EpisodeID: newest},
		{Category: store.ActivityFeed, Level: store.LevelWarn, Event: "feed.failed", Summary: names[3] + ": fetch feed: unexpected HTTP status 404 Not Found", PodcastID: podcasts[3]},
		{Category: store.ActivitySystem, Level: store.LevelWarn, Event: "check.done", Summary: "1200 files checked, 2 problem(s)"},
		{Category: store.ActivityAuth, Level: store.LevelWarn, Event: store.LoginFailed, Summary: "192.168.1.20"},
	} {
		v.check(db.LogActivity(ctx, a))
	}
	v.addMember("bob")
	_, err = db.AddAPIToken(ctx, 1, "Téléphone", "0123", now)
	v.check(err)

	of := func(format string, id int64) string { return fmt.Sprintf(format, id) }
	return []screen{
		{template: "home", path: "/"},
		{template: "home", path: "/", name: "player", then: `document.querySelector('[data-do="open"]').click()`},
		{template: "home", path: "/", name: "timer", then: `document.querySelector('[data-do="timer"]').click()`},
		{template: "home", path: "/", name: "menu", then: `if (innerWidth < 960) document.querySelector('[data-do="menu"]').click()`}, // a computer has it on its side
		{template: "podcasts", path: "/bibliotheque"},
		{template: "podcast", path: of("/podcasts/%d", first)},
		{template: "podcast", path: of("/podcasts/%d", podcasts[3]), name: "podcast-lost"},
		{template: "podcast", path: of("/podcasts/%d", podcasts[7]), name: "podcast-long"},
		{template: "episode", path: of("/episodes/%d", newest)},
		{template: "episode", path: of("/episodes/%d", newest), name: "episode-more", then: `document.querySelector('[popovertarget="more"]').click()`},
		{template: "episode", path: of("/episodes/%d", newest), name: "episode-bookmark", then: `{ const note = document.querySelector('[name="note"]'); note.scrollIntoView({ block: "center" }); note.focus(); }`},
		{template: "episode", path: of("/episodes/%d", episodes[first][2]), name: "episode-failed"},
		{template: "episode", path: of("/episodes/%d", episodes[first][5]), name: "episode-long"},
		{template: "inbox", path: "/boite"},
		{template: "queue", path: "/file"},
		{template: "history", path: "/historique"},
		{template: "bookmarks", path: "/signets"},
		{template: "playlists", path: "/playlists"},
		{template: "playlist", path: of("/playlists/%d", playlist)},
		{template: "folders", path: "/dossiers"},
		{template: "folder", path: of("/dossiers/%d", folder)},
		{template: "search", path: "/chercher"},
		{template: "search", path: "/chercher?q=phare", name: "search-results"},
		{template: "explore", path: "/explorer"},
		{template: "stats", path: "/statistiques"},
		{template: "downloads", path: "/telechargements"},
		{template: "system", path: "/systeme"},
		{template: "settings", path: "/reglages"},
		{template: "settings", path: "/reglages", name: "settings-message", then: `const sent = document.querySelector("details"); sent.open = true; sent.scrollIntoView({ block: "center" })`},
		{template: "users", path: "/utilisateurs"},
		{template: "add", path: "/podcasts/ajouter"},
		{template: "confirm", path: "/podcasts/2/confirmer"},
		{template: "edit", path: of("/podcasts/%d/modifier?onglet=details", first)},
		{template: "edit", path: of("/podcasts/%d/modifier?onglet=programmation", first), name: "edit-schedule"},
		{template: "edit", path: of("/podcasts/%d/modifier?onglet=groupes&analyser=1", first), name: "edit-groups"},
		{template: "error", path: "/nulle-part"},
	}
}

// writeSilence writes a sound file as long as the episodes: the player goes to where the listener
// was, and a shorter one would be over at once. Its samples are a hole, which takes no space.
func writeSilence(file string) error {
	const seconds, perSecond = 2400, 8000
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+seconds*perSecond))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, struct {
		Size                  uint32
		Format, Channels      uint16
		PerSecond, BytesASec  uint32
		BytesASample, BitsAll uint16
	}{16, 1, 1, perSecond, perSecond, 1, 8})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(seconds*perSecond))
	size := int64(b.Len() + seconds*perSecond)
	if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Truncate(file, size)
}

// samplePicture returns a cover, of its own color for each podcast.
func samplePicture(n int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 240, 240))
	for y := range 240 {
		for x := range 240 {
			img.Set(x, y, color.RGBA{uint8(80 + n*61%150), uint8(60 + n*37%90 + x/6), uint8(60 + n*83%110 + y/6), 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err) // it is only written to memory
	}
	return b.Bytes()
}
