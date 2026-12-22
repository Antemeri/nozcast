//go:build screens

package web

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// browser is a tab of a Chrome without a window, driven through its debugging pipe: messages in
// JSON, each ended by a zero byte. That needs no library, unlike the WebSocket of the same protocol.
type browser struct {
	t       *testing.T
	to      *os.File
	from    *os.File
	in      *bufio.Reader // reads from
	log     string        // file of what Chrome says for itself
	wait    time.Duration // for an answer, at most
	session string        // of the tab
	last    int           // number of the last command
	events  []message     // what the page told since it was opened
}

type message struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// startBrowser runs the Chrome named by CHROME, or else the one installed.
func startBrowser(t *testing.T) *browser {
	t.Helper()
	path := os.Getenv("CHROME")
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "chrome-headless-shell"} {
		if path == "" {
			path, _ = exec.LookPath(name)
		}
	}
	if path == "" {
		t.Fatal("no browser: install Chrome or Chromium, or give the path of one in CHROME")
	}
	commands, to, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	from, answers, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Only pages of this test are opened, so the sandbox, which root and containers often lack, is not needed.
	cmd := exec.Command(path, "--headless", "--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--no-first-run",
		"--remote-debugging-pipe", "--user-data-dir="+t.TempDir(), "about:blank")
	cmd.ExtraFiles = []*os.File{commands, answers} // descriptors 3 and 4, where Chrome expects them
	log, err := os.Create(filepath.Join(t.TempDir(), "chrome.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	commands.Close()
	answers.Close()
	log.Close()
	b := &browser{t: t, to: to, from: from, in: bufio.NewReader(from), log: log.Name(), wait: time.Minute} // it starts slowly
	t.Cleanup(func() {
		to.Close() // Chrome stops by itself when nobody drives it any more
		stuck := time.AfterFunc(5*time.Second, func() { cmd.Process.Kill() })
		cmd.Wait()
		stuck.Stop()
		from.Close()
	})

	var tab struct{ TargetID, SessionID string }
	b.call("Target.createTarget", map[string]any{"url": "about:blank"}, &tab)
	b.wait = 20 * time.Second
	b.call("Target.attachToTarget", map[string]any{"targetId": tab.TargetID, "flatten": true}, &tab)
	b.session = tab.SessionID
	for _, domain := range []string{"Page", "Network", "Runtime", "Log"} {
		b.call(domain+".enable", nil, nil)
	}
	// The pages move slowly for ever; still, they look the same at each run.
	b.call("Emulation.setEmulatedMedia", map[string]any{"features": []any{map[string]any{"name": "prefers-reduced-motion", "value": "reduce"}}}, nil)
	return b
}

// call sends a command and waits for its answer.
func (b *browser) call(method string, params, result any) {
	b.t.Helper()
	b.last++
	command := map[string]any{"id": b.last, "method": method}
	if params != nil {
		command["params"] = params
	}
	if b.session != "" {
		command["sessionId"] = b.session
	}
	data, err := json.Marshal(command)
	if err != nil {
		b.t.Fatal(err)
	}
	if _, err := b.to.Write(append(data, 0)); err != nil {
		b.t.Fatalf("%s: %v", method, err)
	}
	for {
		m := b.next(method)
		if m.ID != b.last {
			b.events = append(b.events, m)
			continue
		}
		if m.Error != nil {
			b.t.Fatalf("%s: %s", method, m.Error.Message)
		}
		if result != nil {
			if err := json.Unmarshal(m.Result, result); err != nil {
				b.t.Fatalf("%s: %v", method, err)
			}
		}
		return
	}
}

// next returns the next message of Chrome, which must not take for ever.
func (b *browser) next(waitingFor string) (m message) {
	b.t.Helper()
	b.from.SetReadDeadline(time.Now().Add(b.wait))
	data, err := b.in.ReadBytes(0)
	if err == nil {
		err = json.Unmarshal(data[:len(data)-1], &m)
	}
	if err != nil {
		said, _ := os.ReadFile(b.log)
		b.t.Fatalf("the browser does not answer to %s: %v\n%s", waitingFor, err, said)
	}
	return m
}

// open loads a page, and returns its status and the address it ended at.
func (b *browser) open(address string) (status int, at *url.URL) {
	b.t.Helper()
	b.events = nil
	b.call("Page.navigate", map[string]any{"url": address}, nil)
	loaded := func(m message) bool { return m.Method == "Page.loadEventFired" }
	for !slices.ContainsFunc(b.events, loaded) {
		b.events = append(b.events, b.next(address))
	}
	for _, e := range b.events {
		var p struct {
			Type     string
			Response struct {
				URL    string
				Status int
			}
		}
		if e.Method != "Network.responseReceived" || json.Unmarshal(e.Params, &p) != nil || p.Type != "Document" {
			continue
		}
		status = p.Response.Status
		at, _ = url.Parse(p.Response.URL)
	}
	if at == nil {
		b.t.Fatalf("%s did not load", address)
	}
	return status, at
}

// run evaluates JavaScript in the page and reads what it returns.
func (b *browser) run(script string, result any) {
	b.t.Helper()
	var answer struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails *struct{ Exception struct{ Description string } }
	}
	b.call("Runtime.evaluate", map[string]any{"expression": script, "awaitPromise": true, "returnByValue": true}, &answer)
	if answer.ExceptionDetails != nil {
		b.t.Fatalf("script of the test: %s", answer.ExceptionDetails.Exception.Description)
	}
	if result != nil {
		if err := json.Unmarshal(answer.Result.Value, result); err != nil {
			b.t.Fatalf("script of the test: %v", err)
		}
	}
}

// complaints returns the errors of the console since the page was opened: a script that fails,
// a file that is missing, something the content policy refuses.
func (b *browser) complaints() (all []string) {
	for _, e := range b.events {
		var p struct {
			Entry            struct{ Level, Text, URL string }
			ExceptionDetails struct{ Exception struct{ Description string } }
		}
		if json.Unmarshal(e.Params, &p) != nil {
			continue
		}
		switch {
		case e.Method == "Runtime.exceptionThrown":
			all = append(all, p.ExceptionDetails.Exception.Description)
		case e.Method == "Log.entryAdded" && p.Entry.Level == "error":
			all = append(all, p.Entry.Text+" "+p.Entry.URL)
		}
	}
	return all
}

// screen gives the page the size of a screen. A phone lays out a page that is too wide on a wider
// one, which pushes away what is fixed at the bottom: only its emulation shows it.
func (b *browser) screen(width, height int, phone bool) {
	b.t.Helper()
	scale := 1
	if phone {
		scale = 2
	}
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": height, "deviceScaleFactor": scale, "mobile": phone}, nil)
}

// language is the one the browser asks the pages for.
func (b *browser) language(lang string) {
	b.t.Helper()
	b.call("Network.setExtraHTTPHeaders", map[string]any{"headers": map[string]string{"Accept-Language": lang}}, nil)
}

// remember gives the browser the cookies of a session.
func (b *browser) remember(address string, cookies map[string]*http.Cookie) {
	b.t.Helper()
	for _, c := range cookies {
		b.call("Network.setCookie", map[string]any{"name": c.Name, "value": c.Value, "url": address, "httpOnly": true}, nil)
	}
}

// picture saves what the screen shows.
func (b *browser) picture(file string) {
	b.t.Helper()
	var shot struct{ Data string }
	b.call("Page.captureScreenshot", map[string]any{"format": "png"}, &shot)
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err == nil {
		err = os.WriteFile(file, data, 0o644)
	}
	if err != nil {
		b.t.Fatal(err)
	}
}

// until waits for a condition of the page, in JavaScript.
func (b *browser) until(condition string) {
	b.t.Helper()
	var met bool
	for range 60 {
		if b.run(condition, &met); met {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.t.Fatalf("this never became true: %s", condition)
}

// settled waits for the page to be the one the server answered.
func (b *browser) settled() {
	b.t.Helper()
	b.until(`!document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling")`)
}

// at returns where the middle of an element is on the screen.
func (b *browser) at(selector string) (x, y float64) {
	b.t.Helper()
	var p []float64
	b.run(fmt.Sprintf(`(() => { const r = document.querySelector(%q)?.getBoundingClientRect(); return r && r.width ? [r.x + r.width / 2, r.y + r.height / 2] : []; })()`, selector), &p)
	if len(p) != 2 {
		b.t.Fatalf("%s is not on the page", selector)
	}
	return p[0], p[1]
}

// hold takes what is somewhere on the screen and brings it elsewhere, without letting it go.
func (b *browser) hold(finger bool, fromX, fromY, toX, toY float64) {
	b.t.Helper()
	b.touch(finger, "Start", fromX, fromY)
	const steps = 8
	for i := 1.0; i <= steps; i++ {
		b.touch(finger, "Move", fromX+(toX-fromX)*i/steps, fromY+(toY-fromY)*i/steps)
	}
}

func (b *browser) release(finger bool, x, y float64) {
	b.t.Helper()
	b.touch(finger, "End", x, y)
}

func (b *browser) drag(finger bool, fromX, fromY, toX, toY float64) {
	b.t.Helper()
	b.hold(finger, fromX, fromY, toX, toY)
	b.release(finger, toX, toY)
}

// touch sends one event of a finger, or of the left button of the mouse.
func (b *browser) touch(finger bool, event string, x, y float64) {
	b.t.Helper()
	if finger {
		points := []any{map[string]any{"x": x, "y": y}}
		if event == "End" {
			points = []any{}
		}
		b.call("Input.dispatchTouchEvent", map[string]any{"type": "touch" + event, "touchPoints": points}, nil)
		return
	}
	mouse := map[string]string{"Start": "mousePressed", "Move": "mouseMoved", "End": "mouseReleased"}
	params := map[string]any{"type": mouse[event], "x": x, "y": y, "button": "left", "buttons": 1}
	if event != "Move" {
		params["clickCount"] = 1
	}
	b.call("Input.dispatchMouseEvent", params, nil)
}

// click clicks in the middle of an element, which must be what is there.
func (b *browser) click(selector string) {
	b.t.Helper()
	b.run(fmt.Sprintf(`document.querySelector(%q)?.scrollIntoView({block: "nearest"})`, selector), nil)
	x, y := b.at(selector)
	var hidden string // by what
	b.run(fmt.Sprintf(`(() => { const e = document.elementFromPoint(%f, %f); return e?.closest(%q) ? "" : e?.outerHTML.slice(0, 200) ?? "the edge of the screen"; })()`, x, y, selector), &hidden)
	if hidden != "" {
		b.t.Fatalf("%s at %.0f, %.0f is hidden by %s", selector, x, y, hidden)
	}
	b.touch(false, "Start", x, y)
	b.touch(false, "End", x, y)
}

// press types a key that writes nothing, except that Enter also needs its character to press a button.
func (b *browser) press(key string) {
	b.t.Helper()
	code := map[string]int{"Enter": 13, "Escape": 27}[key]
	down := map[string]any{"type": "keyDown", "key": key, "code": key, "windowsVirtualKeyCode": code}
	if key == "Enter" {
		down["text"] = "\r"
	}
	b.call("Input.dispatchKeyEvent", down, nil)
	b.call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key, "code": key, "windowsVirtualKeyCode": code}, nil)
}
