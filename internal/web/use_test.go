//go:build screens

package web

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Antemeri/nozcast/internal/store"
)

// TestScreensInUse does with the mouse, a finger and the keyboard what only a browser can tell about.
func TestScreensInUse(t *testing.T) {
	v := newVisitor(t)
	b := startBrowser(t)
	address := v.serve()
	v.signUp()
	v.sampleLibrary()
	b.remember(address, v.cookies)
	b.language("fr")

	views, _, err := v.lib.Episodes(v.asFirst(), store.EpisodeFilter{Queued: true})
	v.check(err)
	var start []int64
	for _, e := range views {
		start = append(start, e.Episode.ID)
	}
	if len(start) < 6 {
		t.Fatalf("only %d episodes in the queue", len(start))
	}
	order := func() (got []int64) {
		b.t.Helper()
		views, _, err := v.lib.Episodes(v.asFirst(), store.EpisodeFilter{Queued: true})
		v.check(err)
		for _, e := range views {
			got = append(got, e.Episode.ID)
		}
		return got
	}
	// moved is the queue after the episode at a place went to another.
	moved := func(from, to int) []int64 {
		all := slices.Clone(start)
		id := all[from]
		return slices.Insert(slices.Delete(all, from, from+1), to, id)
	}
	grip := func(place int) string { return fmt.Sprintf(`li[data-episode="%d"] [data-grip]`, start[place]) }
	shown := func(want []int64) string { // the page has the rows in this order
		return fmt.Sprintf(`Array.from(document.querySelectorAll("[data-sort] [data-episode]"), (e) => e.dataset.episode).join() === "%s"`, strings.Join(strings.Fields(strings.Trim(fmt.Sprint(want), "[]")), ","))
	}
	look := func(name string, use func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			b.t = t
			v.check(v.lib.DB.ReplaceQueue(v.asFirst(), start))
			use(t)
			for _, c := range b.complaints() {
				t.Error("console: " + c)
			}
		})
	}

	for _, with := range []struct {
		name          string
		width, height int
		finger        bool
	}{{"mouse", 1440, 900, false}, {"finger", 412, 915, true}} {
		look("a row is dragged up with the "+with.name, func(t *testing.T) {
			b.screen(with.width, with.height, with.finger)
			b.open(address + "/file")
			x, y := b.at(grip(3))
			_, top := b.at(grip(0))
			b.drag(with.finger, x, y, x, top-12)
			b.until(shown(moved(3, 0)))
			b.settled()
			if got := order(); !slices.Equal(got, moved(3, 0)) {
				t.Errorf("queue = %v, want %v", got, moved(3, 0))
			}
		})
		look("a row is dragged down with the "+with.name, func(t *testing.T) {
			b.screen(with.width, with.height, with.finger)
			b.open(address + "/file")
			x, y := b.at(grip(0))
			_, below := b.at(grip(2))
			b.drag(with.finger, x, y, x, below+12)
			b.until(shown(moved(0, 2)))
			b.settled()
			if got := order(); !slices.Equal(got, moved(0, 2)) {
				t.Errorf("queue = %v, want %v", got, moved(0, 2))
			}
		})
	}

	look("a row dropped where it was changes nothing", func(t *testing.T) {
		b.screen(1440, 900, false)
		b.open(address + "/file")
		x, y := b.at(grip(2))
		b.drag(false, x, y, x+60, y+9)
		b.settled()
		var left []string
		b.run(`Array.from(document.querySelectorAll("[data-sort] > li")).filter((e) => e.matches(".is-dragged") || e.style.transform).map((e) => e.outerHTML.slice(0, 120))`, &left)
		if got := order(); !slices.Equal(got, start) || len(left) > 0 {
			t.Errorf("queue = %v, want %v; still dragged: %q", got, start, left)
		}
	})

	look("a row held at the edge of the screen makes the page follow", func(t *testing.T) {
		b.screen(412, 480, true)
		b.open(address + "/file")
		x, y := b.at(grip(0))
		b.hold(true, x, y, x, 476)
		b.until(shown(moved(0, len(start)-1)))
		b.release(true, x, 476)
		b.settled()
		if got := order(); !slices.Equal(got, moved(0, len(start)-1)) {
			t.Errorf("queue = %v, want the first one last: %v", got, moved(0, len(start)-1))
		}
	})

	look("the keyboard moves a row and stays on its button", func(t *testing.T) {
		b.screen(1440, 900, false)
		b.open(address + "/file")
		button := fmt.Sprintf("down-%d", start[0])
		b.run(fmt.Sprintf(`document.getElementById("%s").focus()`, button), nil)
		for step := 1; step <= 2; step++ {
			b.press("Enter")
			b.until(shown(moved(0, step)))
			b.settled()
			var focused string
			var seen bool
			b.run(`document.activeElement.id`, &focused)
			b.run(`document.activeElement.getBoundingClientRect().width > 20`, &seen)
			if focused != button || !seen {
				t.Errorf("after %d presses, the keyboard is on %q (seen: %v), want %s", step, focused, seen, button)
			}
		}
		if got := order(); !slices.Equal(got, moved(0, 2)) {
			t.Errorf("queue = %v, want %v", got, moved(0, 2))
		}
	})

	look("the menu of a phone leads to the other places", func(t *testing.T) {
		b.screen(412, 915, true)
		b.open(address + "/")
		b.click(`#nav [data-do="menu"]`)
		b.until(`document.getElementById("menu").open`)
		b.click(`#menu [data-section="bookmarks"]`)
		b.until(`location.pathname === "/signets" && document.getElementById("section").dataset.name === "bookmarks"`)
		b.settled()
		var state struct {
			Open   bool
			Button string
			Bar    int
		}
		b.run(`({Open: document.getElementById("menu").open, Button: document.querySelector('#nav [data-do="menu"]').getAttribute("aria-current") ?? "",
			Bar: Array.from(document.querySelectorAll("#nav a[aria-current]")).filter((a) => a.getBoundingClientRect().width).length})`, &state)
		if state.Open || state.Button != "true" || state.Bar != 0 {
			t.Errorf("after the choice: %+v, want the menu closed and its button marked", state)
		}
		b.click(`#nav [data-section="library"]`)
		b.until(`location.pathname === "/bibliotheque" && !document.querySelector('#nav [data-do="menu"][aria-current]')`)
	})

	look("an episode has other actions behind one button", func(t *testing.T) {
		for _, size := range []struct{ width, height int }{{1440, 900}, {412, 915}, {320, 568}} {
			b.screen(size.width, size.height, size.width < 1000)
			b.open(fmt.Sprintf("%s/episodes/%d", address, start[0]))
			b.click(`[popovertarget="more"]`)
			b.until(`document.getElementById("more").matches(":popover-open")`)
			var out []string
			b.run(fmt.Sprintf(`Array.from(document.querySelectorAll("#more, #more button")).filter((e) => { const r = e.getBoundingClientRect(); return !r.width || r.left < 0 || r.right > %d || r.top < 0 || r.bottom > %d; }).map((e) => e.textContent.trim().slice(0, 40))`, size.width, size.height), &out)
			if len(out) > 0 {
				t.Errorf("%d px wide: out of the screen: %q", size.width, out)
			}
			b.press("Escape")
			b.until(`!document.getElementById("more").matches(":popover-open")`)
		}
		b.click(`[popovertarget="more"]`)
		b.click(`#more button[name="ecoute"]`)
		b.until(`document.querySelector('#more button[name="ecoute"]').value === "non"`)
	})

	// What stands in front of the server, or a bug, may answer with something that is not a page of Nozcast.
	look("an answer that is not a page is told and leaves the page there", func(t *testing.T) {
		for _, size := range []struct{ width, height int }{{1440, 900}, {412, 915}} {
			b.screen(size.width, size.height, size.width < 1000)
			b.open(address + "/file")
			b.run(`(() => {
				document.getElementById("player").hidden = true;
				const a = document.createElement("a");
				a.id = "broken"; a.href = "/api/v1/nothing"; a.textContent = "x"; a.style.cssText = "display:inline-block;width:80px;height:40px";
				document.getElementById("page").prepend(a);
				htmx.process(a);
			})()`, nil)
			b.click("#broken")
			b.until(`Array.from(document.querySelectorAll('[role="alert"]')).some((e) => e.textContent.includes("erreur") && e.checkVisibility() && e.getBoundingClientRect().width > 100)`)
			var rows int
			b.run(`document.querySelectorAll("#page [data-episode]").length`, &rows)
			if rows == 0 {
				t.Errorf("%d px wide: the page is gone", size.width)
			}
			b.click(`#nav [data-section="library"]`)
			b.until(`location.pathname === "/bibliotheque" && !Array.from(document.querySelectorAll('[role="alert"]')).some((e) => e.textContent && e.checkVisibility())`)
			b.events = nil // the console tells about the 404 that was wanted
		}
	})

	// The player would stop if the page was opened again, and what is being typed would be lost.
	look("the notice of a new version goes away and nothing else moves", func(t *testing.T) {
		for _, size := range []struct{ width, height int }{{1440, 900}, {412, 915}} {
			v.withUpdates(`{"latest":"9.8.7"}`)
			phone, notice := size.width < 1000, "#update"
			b.screen(size.width, size.height, phone)
			b.open(address + "/chercher")
			b.run(`document.querySelector("#page input[type=search]").value = "half a wo"; window.kept = history.length`, nil)
			if phone {
				notice = "#menu-update"
				b.click(`#nav [data-do="menu"]`)
			}
			b.until(fmt.Sprintf(`document.querySelector("%s a").checkVisibility()`, notice))
			b.click(notice + " button")
			b.until(`!document.querySelector("#update a, #menu-update a")`)
			b.settled()
			b.until(`document.querySelector("#page input[type=search]").value === "half a wo" && window.kept === history.length`)
		}
	})
	look("the notice of a new version goes away with the version check", func(t *testing.T) {
		v.withUpdates(`{"latest":"9.8.7"}`)
		b.screen(1440, 900, false)
		b.open(address + "/reglages")
		b.run(`window.kept = true`, nil)
		b.until(`document.querySelector("#update a").checkVisibility()`)
		b.click(`input[name="actif"]`)
		b.click(`[action="/reglages/statistiques"] button`)
		b.until(`!document.querySelector("#update a, #menu-update a") && !document.querySelector('input[name="actif"]').checked && window.kept`)
	})
}
