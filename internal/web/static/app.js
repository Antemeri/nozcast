// The player lives outside of #page, the only part that htmx replaces: the
// sound goes on from page to page.
"use strict";
(() => {
  const player = document.getElementById("player");
  const full = document.getElementById("full");
  const timerDialog = document.getElementById("timer");
  const menu = document.getElementById("menu"); // of a phone: a computer has room for all of it
  const audio = new Audio();
  audio.preload = "metadata";

  let episode = null; // {id, title, podcast, podcastId, duration, skipIntro, skipOutro}
  let startAt = 0; // where to start once the file is open
  let savedAt = 0; // position last sent
  let seeking = false;
  let outroHandled = false;
  let timer = null; // {end: ms} or {atEnd: true}
  let volume = 1; // where the slider is, from 0 to 1
  let muted = false;
  let fade = 1; // the sleep timer lowers the sound before it stops
  const heard = new Map(); // positions since this page was opened: the buttons only know older ones

  // say writes a message of the page, in its language: the server puts them in data-text.
  // %s, or %[1]s, stands for an argument.
  let messages = null;
  const say = (key, ...args) => {
    if (!messages) {
      try { messages = JSON.parse(document.body.dataset.text || "{}"); } catch { messages = {}; }
    }
    let next = 0;
    return (messages[key] ?? key).replace(/%(?:\[(\d+)\])?s/g, (_, n) => String(args[n ? n - 1 : next++] ?? ""));
  };
  const all = (selector, root = document) => root.querySelectorAll(selector);
  const show = (name, text) => all(`[data-show="${name}"]`, player).forEach((el) => { if (el.textContent !== text) el.textContent = text; });
  // The errors have their own place: the player is hidden until an episode is chosen.
  const showError = (text) => { document.getElementById("error").textContent = text; };
  const storage = { // may be refused by the browser
    get: (key) => { try { return localStorage.getItem(key); } catch { return null; } },
    set: (key, value) => { try { localStorage.setItem(key, value); } catch { /* not essential */ } },
  };

  // The slider is not linear: the ear hears a halved amplitude as a small drop.
  const loudness = () => (muted ? 0 : volume * volume * fade);
  const applyVolume = () => { audio.volume = Math.min(1, loudness()); };
  const volumeSettable = (() => { // iPhones keep the sound to their buttons
    audio.volume = 0.5;
    const settable = audio.volume === 0.5;
    audio.volume = 1;
    return settable;
  })();

  const clock = (seconds) => {
    const s = Math.max(0, Math.floor(seconds || 0));
    const two = (n) => String(n).padStart(2, "0");
    return s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}` : `${Math.floor(s / 60)}:${two(s % 60)}`;
  };
  const length = () => (Number.isFinite(audio.duration) && audio.duration > 0 ? audio.duration : episode?.duration || 0);
  const position = () => (audio.readyState > 0 ? audio.currentTime : startAt);

  // Episodes

  const fromButton = (button) => ({
    id: Number(button.dataset.play), title: button.dataset.title, podcast: button.dataset.podcast,
    podcastId: Number(button.dataset.podcastId), position: Number(button.dataset.position), duration: Number(button.dataset.duration),
    downloaded: button.dataset.downloaded !== "false",
    skipIntro: Number(button.dataset.skipIntro || 0), skipOutro: Number(button.dataset.skipOutro || 0),
  });
  const fromAPI = (e) => ({
    id: e.id, title: e.title, podcast: e.podcast_title, podcastId: e.podcast_id,
    position: e.listening === "played" ? 0 : e.position_seconds, duration: e.duration_seconds,
    downloaded: e.state === "downloaded",
    skipIntro: Number(e.skip_intro_seconds || 0), skipOutro: Number(e.skip_outro_seconds || 0),
  });

  function load(e, play) {
    if (episode && episode.id !== e.id) save();
    episode = e;
    outroHandled = false;
    startAt = heard.get(e.id) ?? e.position;
    if (e.duration && startAt > e.duration - 5) startAt = 0;
    if (startAt <= 0 && e.skipIntro > 0 && (!e.duration || e.skipIntro < e.duration - 5)) startAt = e.skipIntro;
    savedAt = startAt;
    audio.src = `/api/v1/episodes/${e.id}/audio`;
    audio.playbackRate = audio.defaultPlaybackRate = speedFor(e);
    showSpeed();
    showError("");
    all("[data-seal]", player).forEach((seal) => { seal.hidden = (seal.dataset.seal === "downloaded") !== e.downloaded; });
    show("title", e.title);
    show("podcast", e.podcast);
    link("episode", `/episodes/${e.id}`);
    link("podcast", `/podcasts/${e.podcastId}`);
    all("[data-cover]", player).forEach((cover) => {
      cover.className = cover.className.replace(/ ?tint-\d/, "") + ` tint-${e.podcastId % 6}`;
      cover.querySelector(".initials").textContent = e.podcast.slice(0, 2);
      cover.querySelector("img")?.remove();
      const img = new Image();
      img.alt = "";
      img.src = `/api/v1/episodes/${e.id}/image?size=small`;
      cover.append(img);
    });
    player.hidden = false;
    if ("mediaSession" in navigator) {
      navigator.mediaSession.metadata = new MediaMetadata({
        title: e.title, artist: e.podcast,
        artwork: [{ src: `/api/v1/episodes/${e.id}/image?size=small`, sizes: "480x480" }],
      });
    }
    refresh();
    if (play) start();
  }

  function link(name, href) {
    const a = player.querySelector(`[data-link="${name}"]`);
    a.href = href;
    htmx.process(a); // it remembers the address it saw first
  }

  function start() {
    audio.play().catch((err) => {
      if (err.name === "AbortError") return; // another episode was chosen meanwhile
      if (err.name === "NotAllowedError") { refresh(); return; } // the browser wants a click first
      fail();
    });
  }

  function fail() {
    showError(episode?.downloaded === false
      ? say("stream_failed")
      : say("play_failed"));
    refresh();
  }

  function toggle() {
    if (!episode) return;
    if (!audio.paused) { audio.pause(); return; }
    showError("");
    if (audio.error) { // try again from the same place
      startAt = savedAt;
      audio.load();
    }
    start();
  }

  // playAt plays an episode from a given time, whether or not it is the one that is open.
  function playAt(e, at) {
    if (episode?.id !== e.id) load(e, true);
    seek(at);
    if (audio.paused) start();
  }

  function seek(to) {
    if (!episode) return;
    to = Math.min(Math.max(to, 0), length() || to);
    if (audio.readyState > 0) audio.currentTime = to;
    else startAt = to;
    refresh();
  }

  // Progress

  function save(played = false, leaving = false) {
    if (!episode) return;
    const at = position();
    if (!played && Math.abs(at - savedAt) < 1) return;
    savedAt = at;
    heard.set(episode.id, played ? 0 : at);
    fetch(`/api/v1/episodes/${episode.id}/progress`, {
      method: "PUT", headers: { "Content-Type": "application/json" }, keepalive: leaving,
      body: JSON.stringify({ position_seconds: at, duration_seconds: Number.isFinite(audio.duration) ? audio.duration : 0, played, playback_rate: audio.playbackRate || 1 }),
    }).then((r) => {
      if (r.status === 401) location.href = "/connexion";
    }).catch(() => { savedAt = -10; }); // sent again at the next occasion
  }

  async function queue() {
    const r = await fetch("/api/v1/queue");
    if (!r.ok) return [];
    return (await r.json()).episodes.filter((e) => e.audio_url && e.id !== episode?.id).map(fromAPI);
  }

  async function next() {
    const [first] = await queue().catch(() => []);
    if (!first) return false;
    load(first, true);
    if (full.open) showNext();
    return true;
  }

  async function showNext() {
    const list = player.querySelector("[data-next]");
    const episodes = await queue().catch(() => []);
    list.replaceChildren(...episodes.slice(0, 6).map((e) => {
      const li = document.createElement("li"), button = document.createElement("button");
      const title = document.createElement("span"), time = document.createElement("span");
      title.textContent = e.title;
      time.textContent = e.duration ? clock(e.duration) : "";
      button.type = "button";
      button.append(title, time);
      button.addEventListener("click", () => { load(e, true); showNext(); });
      li.append(button);
      return li;
    }));
    if (!episodes.length) {
      const li = document.createElement("li");
      li.textContent = say("queue_empty");
      list.append(li);
    }
  }

  // Volume

  function setVolume(to, remember = true) {
    volume = Math.min(1, Math.max(0, to));
    muted = volume === 0 ? muted : false; // moving the slider brings the sound back
    applyVolume();
    if (remember) { storage.set("volume", String(volume)); storage.set("muted", muted ? "1" : "0"); }
    refresh();
  }

  function mute() {
    if (muted || volume === 0) { // what the button then offers is to bring the sound back
      muted = false;
      if (volume === 0) volume = 0.5;
    } else {
      muted = true;
    }
    applyVolume();
    storage.set("volume", String(volume));
    storage.set("muted", muted ? "1" : "0");
    refresh();
  }

  // Sleep timer

  function setTimer(value) {
    timer = value === "0" ? null : value === "end" ? { atEnd: true } : { end: Date.now() + Number(value) * 60000 };
    all("[data-timer]", timerDialog).forEach((b) => b.setAttribute("aria-pressed", String(timer !== null && b.dataset.timer === value)));
    fade = 1;
    applyVolume();
    refresh();
  }

  function checkTimer() {
    if (!timer?.end) return;
    const left = (timer.end - Date.now()) / 1000;
    if (left <= 0) {
      audio.pause();
      setTimer("0");
    } else {
      fade = audio.paused ? 1 : Math.min(1, Math.max(0.05, left / 30)); // fades out over 30 s
      applyVolume();
    }
  }

  // Display

  function refresh() {
    const total = length(), at = Math.min(seeking || position(), total || Infinity);
    const share = total ? (at / total) * 100 : 0;
    const playing = !audio.paused;
    player.classList.toggle("is-playing", playing);
    show("position", clock(at));
    show("left", total ? `−${clock(total - at)}` : "");
    all(".wave", player).forEach((w) => w.style.setProperty("--at", `${share}%`));
    all("[data-seek]", player).forEach((input) => {
      input.max = Math.max(1, Math.round(total));
      input.value = Math.round(at);
      input.setAttribute("aria-valuetext", say("position", clock(at), clock(total)));
    });
    all('[data-do="toggle"]', player).forEach((b) => b.setAttribute("aria-label", playing ? say("pause") : say("play_toggle")));
    showVolume();
    all("#page [data-play]").forEach((b) => showPlaying(b, playing && Number(b.dataset.play) === episode?.id));
    const left = timer?.end ? clock((timer.end - Date.now()) / 1000) : timer ? say("timer.short_end") : "";
    show("timer", left);
    show("timer-label", timer?.end ? say("timer.label", left) : timer ? say("timer.end") : say("timer.pill"));
    show("timer-state", timer?.end ? say("timer.stops_in", left) : timer ? say("timer.stops_at_end") : say("timer.none"));
    if (playing && "mediaSession" in navigator && total) {
      try { navigator.mediaSession.setPositionState({ duration: total, position: Math.min(at, total), playbackRate: audio.playbackRate }); } catch { /* not supported */ }
    }
  }

  function showVolume() {
    const silent = muted || volume === 0;
    const percent = Math.round(volume * 100);
    all("[data-volume]", player).forEach((input) => {
      input.value = String(percent);
      input.style.setProperty("--at", `${muted ? 0 : percent}%`);
      input.setAttribute("aria-valuetext", muted ? say("muted") : say("percent", percent));
    });
    all('[data-do="mute"]', player).forEach((b) => {
      const label = silent ? say("unmute") : say("mute");
      b.setAttribute("aria-label", label);
      b.title = `${label} (M)`;
      b.querySelector("use").setAttribute("href", b.querySelector("use").getAttribute("href").replace(/#.*/, silent ? "#volume-off" : percent < 50 ? "#volume-low" : "#volume"));
    });
  }

  // showPlaying turns a play button into a pause button, and back.
  function showPlaying(button, now) {
    const use = button.querySelector("use");
    if (!use || button.classList.contains("is-playing") === now) return;
    button.classList.toggle("is-playing", now);
    use.setAttribute("href", use.getAttribute("href").replace(/#.*/, now ? "#pause" : "#play"));
    const label = button.querySelector("span");
    if (label) label.textContent = now ? say("pause") : say("resume");
    else button.setAttribute("aria-label", `${now ? say("pause_label") : say("play_label")} ${button.dataset.title}`);
  }

  audio.addEventListener("loadedmetadata", () => {
    if (startAt <= 0 && episode?.skipIntro > 0 && length() > episode.skipIntro + 5) startAt = episode.skipIntro;
    if (startAt > 0) audio.currentTime = Math.min(startAt, Math.max(0, length() - 1));
    refresh();
  });
  audio.addEventListener("play", refresh);
  audio.addEventListener("pause", () => { if (!audio.ended) save(); refresh(); });
  audio.addEventListener("seeked", () => { if (audio.paused) save(); refresh(); });
  audio.addEventListener("error", () => { if (episode && audio.getAttribute("src")) fail(); });
  audio.addEventListener("timeupdate", () => {
    if (!outroHandled && !audio.paused && episode?.skipOutro > 0) {
      const total = length();
      if (total > (episode.skipIntro || 0) + episode.skipOutro + 5 && audio.currentTime >= total - episode.skipOutro) {
        outroHandled = true;
        audio.pause();
        save(true);
        if (timer?.atEnd) setTimer("0");
        else next();
        refresh();
        return;
      }
    }
    if (Math.abs(audio.currentTime - savedAt) >= 10) save();
    checkTimer();
    refresh();
  });
  audio.addEventListener("ended", () => {
    save(true);
    if (timer?.atEnd) setTimer("0");
    else next();
    refresh();
  });
  setInterval(() => { if (timer) { checkTimer(); refresh(); } }, 1000);
  addEventListener("pagehide", () => save(false, true));
  document.addEventListener("visibilitychange", () => { if (document.visibilityState === "hidden") save(false, true); });

  const actions = {
    toggle,
    back: () => seek(position() - 15),
    forward: () => seek(position() + 30),
    next: () => { next(); },
    open: () => { full.showModal(); showNext(); },
    timer: () => timerDialog.showModal(),
    menu: () => menu.showModal(),
    bookmark: async () => {
      if (!episode) return;
      const at = Math.floor(position());
      const note = window.prompt(say("bookmark_prompt", clock(at)), "");
      if (note === null) return;
      try {
        const r = await fetch(`/api/v1/episodes/${episode.id}/bookmarks`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ position_seconds: at, note: note.trim() }),
        });
        if (!r.ok) showError(say("bookmark_failed"));
      } catch {
        showError(say("offline"));
      }
    },
    close: (button) => button.closest("dialog").close(),
    mute,
  };

  document.addEventListener("click", (event) => {
    const target = event.target.closest("[data-play],[data-do],[data-timer],[data-copy]");
    if (!target || target === player) {
      if (event.target instanceof HTMLDialogElement) event.target.close(); // a click beside the sheet
      return;
    }
    if (target.dataset.do === "leave") { // htmx follows the link
      target.closest("dialog").close();
    } else if (target.dataset.do) {
      actions[target.dataset.do]?.(target);
    } else if (target.dataset.timer) {
      setTimer(target.dataset.timer);
      timerDialog.close();
    } else if ("copy" in target.dataset) {
      copy(target);
    } else if ("at" in target.dataset) { // a chapter, or a passage of the transcript
      playAt(fromButton(target), Number(target.dataset.at));
    } else if (Number(target.dataset.play) === episode?.id) {
      toggle();
    } else {
      load(fromButton(target), true);
    }
  });

  async function copy(button) {
    const input = button.parentElement.querySelector("input");
    try {
      await navigator.clipboard.writeText(input.value);
    } catch { // not available without HTTPS
      input.focus();
      input.select();
      document.execCommand("copy");
    }
    button.textContent = say("copied");
    setTimeout(() => { button.textContent = say("copy"); }, 2000);
  }

  player.addEventListener("input", (event) => {
    if ("seek" in event.target.dataset) { seeking = Number(event.target.value) || 0.001; refresh(); }
    if ("volume" in event.target.dataset) setVolume(Number(event.target.value) / 100);
  });
  player.addEventListener("change", (event) => {
    if ("seek" in event.target.dataset) { seeking = false; seek(Number(event.target.value)); }
    if ("speed" in event.target.dataset) {
      // Kept for this podcast, and as the speed of the podcasts that have none yet.
      if (episode) storage.set(`speed:${episode.podcastId}`, event.target.value);
      storage.set("speed", event.target.value);
      audio.playbackRate = audio.defaultPlaybackRate = Number(event.target.value);
      showSpeed();
    }
  });
  // Each podcast keeps its own speed: a talk show is not heard like a news bulletin.
  const speedFor = (e) => Number(storage.get(`speed:${e.podcastId}`)) || Number(storage.get("speed")) || 1;
  const showSpeed = () => all("[data-speed]", player).forEach((s) => { s.value = String(episode ? speedFor(episode) : Number(storage.get("speed")) || 1); });

  document.addEventListener("keydown", (event) => {
    if (!episode || event.ctrlKey || event.metaKey || event.altKey || event.target.closest("input,select,textarea,button,a,summary")) return;
    const louder = (by) => () => setVolume(Math.round((volume + by) * 20) / 20); // by steps of 5 %
    const action = {
      " ": toggle, k: toggle, ArrowLeft: actions.back, ArrowRight: actions.forward, m: mute, M: mute,
      ...(event.shiftKey && volumeSettable ? { ArrowUp: louder(0.05), ArrowDown: louder(-0.05) } : {}),
    }[event.key];
    if (action) { event.preventDefault(); action(); }
  });

  if ("mediaSession" in navigator) {
    for (const [name, action] of Object.entries({
      play: toggle, pause: toggle, seekbackward: actions.back, seekforward: actions.forward,
      nexttrack: actions.next, seekto: (d) => seek(d.seekTime),
    })) {
      try { navigator.mediaSession.setActionHandler(name, action); } catch { /* not supported */ }
    }
  }

  // Pages

  // An image that is missing leaves the initials behind it.
  document.addEventListener("error", (event) => { if (event.target.matches?.(".cover img")) event.target.remove(); }, true);

  // Lists that have an order: a row is dragged by its grip. Its siblings make room for it, and the row
  // itself stays where it is in the document: a finger would lose hold of it otherwise.
  let drag = null; // {row, list, next: what it was above, hold: where in the row, pointer, y: on the screen, frame}

  function follow() {
    const { row, list } = drag;
    const to = Math.min(Math.max(drag.y + scrollY - drag.hold, list.offsetTop), list.offsetTop + list.offsetHeight - row.offsetHeight);
    const middle = (el) => el.offsetTop + el.offsetHeight / 2;
    for (let above; (above = row.previousElementSibling) && to < middle(above);) row.after(above);
    for (let below; (below = row.nextElementSibling) && to + row.offsetHeight > middle(below);) row.before(below);
    row.style.transform = `translateY(${to - row.offsetTop}px)`;
  }

  // Near the edges of what the bars leave visible, the page scrolls under the row.
  function creep() {
    const edge = 72;
    const bar = (player.hidden ? document.getElementById("nav") : player).getBoundingClientRect().top;
    const bottom = bar > 0 ? bar : innerHeight; // the menu of a computer is on the side
    const by = Math.min(0, drag.y - edge) + Math.max(0, drag.y - bottom + edge);
    if (by) {
      scrollBy(0, Math.max(-24, Math.min(24, by / 4)));
      follow();
    }
    drag.frame = requestAnimationFrame(creep);
  }

  function drop(kept) {
    const { row, list, next, frame } = drag;
    const putBack = () => { if (row.isConnected) list.insertBefore(row, next); };
    cancelAnimationFrame(frame);
    drag = null;
    row.classList.remove("is-dragged");
    row.style.transform = "";
    const now = row.nextElementSibling;
    if (now === next) return;
    if (!kept) { putBack(); return; }
    htmx.ajax("POST", list.dataset.sort, {
      target: "#page", select: "#page", swap: "outerHTML show:none",
      values: { action: "deplacer", episode: row.dataset.episode, avant: now?.dataset.episode ?? "" },
    }).catch(putBack);
  }

  document.addEventListener("pointerdown", (event) => {
    const grip = event.target.closest("[data-grip]");
    if (!grip || drag || event.button !== 0) return;
    event.preventDefault();
    grip.setPointerCapture(event.pointerId);
    const row = grip.closest("[data-episode]");
    row.classList.add("is-dragged");
    drag = { row, list: row.parentElement, next: row.nextElementSibling, hold: event.clientY + scrollY - row.offsetTop, pointer: event.pointerId, y: event.clientY };
    drag.frame = requestAnimationFrame(creep);
  });
  document.addEventListener("pointermove", (event) => {
    if (event.pointerId !== drag?.pointer) return;
    drag.y = event.clientY;
    follow();
  });
  document.addEventListener("pointerup", (event) => { if (event.pointerId === drag?.pointer) drop(true); });
  document.addEventListener("pointercancel", (event) => { if (event.pointerId === drag?.pointer) drop(false); });
  document.addEventListener("keydown", (event) => { if (drag && event.key === "Escape") drop(false); });

  // Batch selection on episode lists
  function syncBatch() {
    const form = document.getElementById("batch-form");
    if (!form) return;
    const checks = Array.from(all("[data-batch-check]"));
    const selected = checks.filter((c) => c.checked).length;
    const count = form.querySelector("[data-batch-count]");
    if (count) count.textContent = selected > 0 ? String(selected) : "";
    const submit = form.querySelector('button[type="submit"], button:not([type])');
    if (submit) submit.disabled = selected === 0;
    const allBox = form.querySelector("[data-batch-all]");
    if (allBox) {
      allBox.checked = checks.length > 0 && selected === checks.length;
      allBox.indeterminate = selected > 0 && selected < checks.length;
    }
  }
  document.addEventListener("change", (event) => {
    if ("batchAll" in event.target.dataset) {
      all("[data-batch-check]").forEach((c) => { c.checked = event.target.checked; });
      syncBatch();
    } else if ("batchCheck" in event.target.dataset) {
      syncBatch();
    }
  });

  function mark() {
    const section = document.getElementById("section")?.dataset.name; // inside the page, hence replaced with it
    all("#nav [data-section], #menu [data-section]").forEach((a) => {
      if (a.dataset.section === section) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    });
    // On a phone, the button of the menu stands for the places the bar has no room for.
    const button = document.querySelector('#nav [data-do="menu"]');
    if (document.querySelector('#nav .wide-only[aria-current]')) button.setAttribute("aria-current", "true");
    else button.removeAttribute("aria-current");
    syncBatch();
    refresh();
  }
  document.addEventListener("htmx:afterSettle", () => {
    mark();
    if (document.activeElement === document.body) document.getElementById("page").focus({ preventScroll: true });
  });
  document.addEventListener("htmx:historyRestore", mark);

  // A page that does not come is told, and the one that is there stays.
  let pageFailed = false;
  const failPage = (message) => { pageFailed = true; showError(say(message)); };
  document.addEventListener("htmx:sendError", () => failPage("offline"));
  document.addEventListener("htmx:historyCacheMissLoadError", () => failPage("page_failed"));
  document.addEventListener("htmx:beforeSwap", (event) => {
    const { target, xhr, serverResponse } = event.detail;
    // The errors of Nozcast are whole pages. What stands in front of it answers with something else, which would
    // leave nothing on the screen.
    const usable = target?.id === "page" ? serverResponse.includes('id="page"') : xhr.status < 400;
    if (!usable && event.detail.shouldSwap) {
      event.detail.shouldSwap = false;
      failPage("page_failed");
    } else if (pageFailed) {
      pageFailed = false;
      showError("");
    }
  });

  showSpeed();
  if (volumeSettable) {
    const saved = storage.get("volume");
    if (saved !== null && Number.isFinite(Number(saved))) volume = Math.min(1, Math.max(0, Number(saved)));
    muted = storage.get("muted") === "1";
    applyVolume();
  } else {
    document.documentElement.classList.add("no-volume");
  }
  if (player.dataset.play) load(fromButton(player), false);
  mark();

  // For the anonymous statistics, when they are on: a browser, or the app installed from it.
  // An installed app can stay open for days, so it says so again when it comes back.
  if ("usage" in document.body.dataset) {
    let told = 0;
    const tell = () => {
      if (document.hidden || Date.now() - told < 6 * 3600e3) return;
      told = Date.now();
      const installed = navigator.standalone === true || matchMedia("(display-mode: standalone)").matches;
      fetch("/usage", { method: "POST", body: new URLSearchParams({ mode: installed ? "pwa" : "web" }) }).catch(() => { /* not essential */ });
    };
    document.addEventListener("visibilitychange", tell);
    tell();
  }
})();
