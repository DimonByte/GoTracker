// GoTracker TV view: moved around with arrow keys, a TV remote or a game
// controller. Only for the /tv pages (design kit §10).
(() => {
  "use strict";
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));
  const csrf = document.body.dataset.csrf || "";

  // ---------- sounds (Settings → Appearance → Sound effects) ----------
  const vol = Math.min(100, Math.max(0, parseInt(document.body.dataset.sounds || "0", 10))) / 100;
  const sounds = new Map();
  const sound = (k) => {
    if (!vol) return;
    let a = sounds.get(k);
    if (!a) { a = new Audio(`/sounds/${encodeURIComponent(k)}`); a.preload = "auto"; sounds.set(k, a); }
    try { a.volume = vol; a.currentTime = 0; a.play().catch(() => {}); } catch (e) { /* no sound */ }
  };

  // ---------- toast ----------
  const toastEl = $("#tvToast");
  const toast = (msg) => {
    if (!toastEl) return;
    toastEl.textContent = msg; toastEl.classList.add("show");
    clearTimeout(toast.t); toast.t = setTimeout(() => toastEl.classList.remove("show"), 2200);
  };

  // ---------- requests: only ever to this site ----------
  async function post(path, data) {
    if (!/^\/entry\/\d+\/(quick|open)$/.test(path)) throw new Error("blocked request");
    const body = new URLSearchParams(data); body.set("csrf", csrf);
    const r = await fetch(path, { method: "POST", body, headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.statusText);
    return j;
  }

  // ---------- leaving TV view ----------
  $$("[data-view-set]").forEach((a) => a.addEventListener("click", () => {
    try { localStorage.setItem("gt-view", a.dataset.viewSet); } catch (e) { /* private mode */ }
  }));

  // ---------- focus movement ----------
  const FOCUSABLE = "a[href], button:not([disabled]), input:not([type=hidden]):not([disabled]), select, [tabindex]:not([tabindex='-1'])";
  const scope = () => $("dialog[open]") || document.body;
  const visible = (el) => { const r = el.getBoundingClientRect(); return r.width > 2 && r.height > 2 && getComputedStyle(el).visibility !== "hidden"; };
  const items = () => $$(FOCUSABLE, scope()).filter((el) => el.tabIndex !== -1 && visible(el));
  const first = () => $("[autofocus]") || $(".tv-tile, .tv-main .tv-btn, .tv-main a[href]");
  function focusEl(el) {
    if (!el) return;
    el.focus({ preventScroll: true });
    // tiles scroll their shelf sideways; everything else keeps the page in view
    const shelf = el.closest(".tv-shelf");
    if (shelf) {
      const r = el.getBoundingClientRect(), s = shelf.getBoundingClientRect();
      if (r.left < s.left + 40 || r.right > s.right - 40) shelf.scrollBy({ left: r.left - s.left - 48, behavior: "smooth" });
    }
    const top = el.closest(".tv-row, .tv-grid > *, .tv-page-h, .tv-track") ? el.closest(".tv-row") || el : el;
    if (el.closest(".tv-hero, .tv-detail-text") && !el.closest(".tv-track")) window.scrollTo({ top: 0, behavior: "smooth" });
    else top.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }
  function move(dir) {
    const cur = document.activeElement && document.activeElement !== document.body ? document.activeElement : null;
    if (!cur) { focusEl(first()); return; }
    const a = cur.getBoundingClientRect(), ax = a.left + a.width / 2, ay = a.top + a.height / 2;
    let best = null, bestD = Infinity;
    for (const el of items()) {
      if (el === cur || el.contains(cur) || cur.contains(el)) continue;
      const b = el.getBoundingClientRect(), bx = b.left + b.width / 2, by = b.top + b.height / 2;
      let main, side;
      if (dir === "left") { if (b.right > a.left + 2) continue; main = ax - bx; side = Math.abs(by - ay); }
      else if (dir === "right") { if (b.left < a.right - 2) continue; main = bx - ax; side = Math.abs(by - ay); }
      else if (dir === "up") { if (b.bottom > a.top + 2) continue; main = ay - by; side = Math.abs(bx - ax); }
      else { if (b.top < a.bottom - 2) continue; main = by - ay; side = Math.abs(bx - ax); }
      // rows first: going up or down lands near the same column, not far across
      const d = main + side * (dir === "up" || dir === "down" ? 0.6 : 2.5);
      if (d < bestD) { bestD = d; best = el; }
    }
    if (best) { focusEl(best); sound(best.classList.contains("tv-tile") ? "tv-hover" : "tv-move"); }
    else sound("tv-error");
  }
  const typing = (el) => el && el.tagName === "INPUT" && el.type !== "checkbox";
  function back() {
    const dlg = $("dialog[open]");
    sound("tv-back");
    if (dlg) { dlg.close(); return; }
    if (history.length > 1) history.back(); else location.href = "/tv";
  }

  // ---------- one set of actions for keys, remotes and controllers ----------
  // A page part (the player) can take an action first: playerHook returns
  // true when it handled it.
  let playerHook = null;
  function act(k, native) {
    if (playerHook && playerHook(k)) return true;
    if (native) return false; // the browser presses buttons and links itself
    const t = document.activeElement;
    if (k === "enter") { if (t && t !== document.body) t.click(); else focusEl(first()); }
    else if (k === "back") back();
    else if (k === "start") location.href = "/tv/search";
    else if (["up", "down", "left", "right"].includes(k)) move(k);
    else return false;
    return true;
  }
  const keyNames = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down", Escape: "back", BrowserBack: "back", GoBack: "back",
    " ": "play", k: "play", MediaPlayPause: "play", MediaPlay: "play", MediaPause: "play", MediaTrackNext: "next", MediaTrackPrevious: "prev",
    MediaFastForward: "ffwd", MediaRewind: "rew", f: "full", c: "subs", n: "next", Enter: "enter" };
  document.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const t = document.activeElement;
    let k = keyNames[e.key] || (e.key === "Backspace" && !typing(t) ? "back" : "");
    if (!k) return;
    if (typing(t) && (k === "left" || k === "right" || k === "play" || k === "full" || k === "subs" || k === "next" || k === "enter")) return;
    // keys only the player uses
    if (!playerHook && ["play", "full", "subs", "next", "prev", "ffwd", "rew"].includes(k)) return;
    if (k === "enter") { if (act("enter", true)) e.preventDefault(); return; }
    if (act(k)) e.preventDefault();
  });
  document.addEventListener("click", (e) => {
    const el = e.target.closest("a[href], button");
    if (!el) return;
    sound(el.matches(".tv-tile") ? "tv-open" : el.matches("[data-q]") ? "tv-toggle" : "tv-select");
  }, true);

  // ---------- game controllers (and remotes that show up as one) ----------
  // A select · B back · X play/pause · Y subtitles · LB/RB 30 s · Start search
  let polling = false, last = {}, lastAxis = 0, held = {};
  const map = { 12: "up", 13: "down", 14: "left", 15: "right", 0: "enter", 1: "back", 2: "play", 3: "subs", 4: "rew", 5: "ffwd", 9: "start" };
  const dirs = new Set(["up", "down", "left", "right"]);
  function poll() {
    if (!polling) return;
    const pads = navigator.getGamepads ? Array.from(navigator.getGamepads()).filter(Boolean) : [];
    if (!pads.length) { polling = false; return; }
    if (!document.hidden) {
      const p = pads[0], now = performance.now();
      for (const [i, k] of Object.entries(map)) {
        const down = !!p.buttons[i]?.pressed;
        if (down && !last[i]) { act(k); held[i] = now + 420; }
        else if (down && dirs.has(k) && now > held[i]) { act(k); held[i] = now + 110; } // holding the D-pad repeats
        last[i] = down;
      }
      const x = p.axes[0] || 0, y = p.axes[1] || 0;
      if ((Math.abs(x) > 0.6 || Math.abs(y) > 0.6) && now - lastAxis > 180) { lastAxis = now; act(Math.abs(x) > Math.abs(y) ? (x > 0 ? "right" : "left") : (y > 0 ? "down" : "up")); }
    }
    requestAnimationFrame(poll);
  }
  const startPads = () => { if (!polling && navigator.getGamepads && Array.from(navigator.getGamepads()).some(Boolean)) { polling = true; requestAnimationFrame(poll); } };
  window.addEventListener("gamepadconnected", startPads);
  startPads();

  const onScroll = () => document.body.classList.toggle("tv-scrolled", window.scrollY > 40);
  window.addEventListener("scroll", onScroll, { passive: true }); onScroll();

  // ---------- clock in the corner ----------
  const clock = $("#tvClock");
  if (clock) {
    const tick = () => { clock.textContent = new Date().toLocaleTimeString([], { hour: "numeric", minute: "2-digit" }); };
    tick(); setInterval(tick, 15000);
  }

  // ---------- coming back to a page puts you where you were ----------
  const spot = "gt-tv-spot:" + location.pathname + location.search;
  window.addEventListener("pagehide", () => {
    const a = document.activeElement?.closest?.("a[href]");
    try { if (a) sessionStorage.setItem(spot, a.getAttribute("href")); } catch (e) { /* private mode */ }
  });
  const restore = () => {
    let h = ""; try { h = sessionStorage.getItem(spot) || ""; } catch (e) { /* private mode */ }
    if (!h) return null;
    return $$("a[href]").find((a) => a.getAttribute("href") === h && visible(a)) || null;
  };

  // ---------- home: the big picture follows the focused title ----------
  const hero = $("[data-hero]");
  if (hero) {
    const bg = $(".tv-hero-bg", hero), out = (k) => $(`[data-h="${k}"]`, hero);
    let timer = 0;
    document.addEventListener("focusin", (e) => {
      const tile = e.target.closest(".tv-tile");
      if (!tile) return;
      clearTimeout(timer);
      timer = setTimeout(() => {
        if (tile.dataset.bg) { const img = new Image(); img.onload = () => { bg.style.backgroundImage = `url("${tile.dataset.bg.replace(/["\\]/g, "")}")`; }; img.src = tile.dataset.bg; }
        out("title").textContent = tile.dataset.title || "";
        out("meta").textContent = tile.dataset.meta || "";
        out("desc").textContent = tile.dataset.desc || "";
        out("link").href = tile.getAttribute("href");
        // Play belongs to the title the page opened with
        const play = out("play");
        if (play) { const own = tile.getAttribute("href") === hero.dataset.heroLink; play.hidden = !own; out("link").classList.toggle("lead", !own); }
        hero.classList.remove("swap"); void hero.offsetWidth; hero.classList.add("swap");
      }, 160);
    });
  }

  // ---------- the player ----------
  // Controls fade away while it plays. With them hidden, left / right jump
  // 10 seconds, select pauses, up / down bring the controls back, and back
  // leaves. The position is kept with the PC player's, so either can resume.
  const tvp = $("#tvp");
  if (tvp) {
    const v = $("#tvVideo"), seek = $("#tvpSeek"), playBtn = $("#tvpPlay"), flash = $("#tvpFlash");
    const upNext = $("#tvpUpNext"), skipBtn = $("#tvpSkip"), key = tvp.dataset.key;
    const store = { get: (k) => { try { return localStorage.getItem(k); } catch (e) { return null; } }, set: (k, x) => { try { localStorage.setItem(k, x); } catch (e) { /* private mode */ } } };
    const clockOf = (t) => {
      t = Math.max(0, Math.floor(t || 0));
      const h = Math.floor(t / 3600), m = Math.floor((t % 3600) / 60), s = String(t % 60).padStart(2, "0");
      return h ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`;
    };
    const showFlash = (txt) => { flash.textContent = txt; flash.classList.remove("show"); void flash.offsetWidth; flash.classList.add("show"); };
    const panelOpen = () => $("dialog[open]", tvp);
    const isAwake = () => tvp.classList.contains("awake");
    let hideT = 0;
    function sleep() {
      if (v.paused || panelOpen() || (upNext && !upNext.hidden)) return;
      tvp.classList.remove("awake");
    }
    function wake(to) {
      tvp.classList.add("awake");
      if (to) to.focus({ preventScroll: true });
      clearTimeout(hideT);
      hideT = setTimeout(sleep, 4000);
    }
    function leave() {
      store.set(key, String(v.currentTime || 0));
      const ref = document.referrer ? new URL(document.referrer, location.href) : null;
      if (ref && ref.origin === location.origin && ref.pathname === tvp.dataset.back && history.length > 1) history.back();
      else location.href = tvp.dataset.back;
    }
    const toggle = () => { if (v.paused || v.ended) v.play().catch(() => {}); else v.pause(); };
    const jump = (s) => {
      if (!isFinite(v.duration)) return;
      v.currentTime = Math.min(Math.max(0, v.currentTime + s), v.duration - 0.5);
      showFlash(`${s > 0 ? "+" : "−"}${Math.abs(s)} s`);
    };
    const toggleFull = () => {
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      else document.documentElement.requestFullscreen?.().catch(() => {});
    };

    // picture, time and the bar
    const done = $(".tvp-done", tvp), buf = $(".tvp-buf", tvp), knob = $(".tvp-knob", tvp);
    const paint = () => {
      const d = v.duration || 0, pct = d ? (v.currentTime / d) * 100 : 0;
      done.style.width = pct + "%"; knob.style.left = pct + "%";
      seek.setAttribute("aria-valuenow", Math.round(pct));
      seek.setAttribute("aria-valuetext", `${clockOf(v.currentTime)} of ${clockOf(d)}`);
      $("#tvpCur").textContent = clockOf(v.currentTime);
      $("#tvpLeft").textContent = "−" + clockOf(d - v.currentTime);
      try { if (v.buffered.length && d) buf.style.width = (v.buffered.end(v.buffered.length - 1) / d) * 100 + "%"; } catch (e) { /* not yet */ }
      if (skipBtn) skipBtn.hidden = !(v.currentTime < 300 && d > 600);
    };
    v.addEventListener("timeupdate", paint);
    v.addEventListener("progress", paint);
    v.addEventListener("loadedmetadata", paint);
    const paintPlay = () => { tvp.classList.toggle("paused", v.paused); if (v.paused) wake(); };
    ["play", "pause", "ended"].forEach((ev) => v.addEventListener(ev, paintPlay));
    v.addEventListener("playing", () => { tvp.classList.remove("loading"); wake(); });
    v.addEventListener("waiting", () => tvp.classList.add("loading"));
    v.addEventListener("error", () => toast("This file can't play in the browser. Try another version, or open it on the PC."));
    v.addEventListener("click", toggle);
    seek.addEventListener("pointerdown", (e) => {
      const r = $(".tvp-rail", tvp).getBoundingClientRect();
      if (isFinite(v.duration)) v.currentTime = Math.min(Math.max(0, (e.clientX - r.left) / r.width), 1) * v.duration;
    });
    paintPlay();
    // a browser can refuse to start sound by itself: then it waits for select
    v.play?.().catch(() => { tvp.classList.add("paused"); wake(playBtn); });

    // where you were (Settings → Playback → continue where I stopped), or ?t=
    const q = new URLSearchParams(location.search), startAt = parseFloat(q.get("t") || "0");
    const saved = parseFloat(store.get(key) || "0");
    v.addEventListener("loadedmetadata", () => {
      if (startAt > 0 && startAt < v.duration) v.currentTime = startAt;
      else if (tvp.dataset.resume && saved > 30 && saved < v.duration - 30) { v.currentTime = saved; toast(`Resumed at ${clockOf(saved)}`); }
    }, { once: true });
    let lastSave = 0;
    v.addEventListener("timeupdate", () => { if (Date.now() - lastSave > 5000) { lastSave = Date.now(); store.set(key, String(v.currentTime)); } });

    // counted as watched at 85%, like the PC player
    let marked = false;
    const ep = parseInt(tvp.dataset.episode, 10) || 0;
    v.addEventListener("timeupdate", async () => {
      if (marked || !v.duration || v.currentTime / v.duration < 0.85) return;
      marked = true;
      const prog = parseInt(tvp.dataset.progress, 10) || 0, id = tvp.dataset.entry;
      try {
        if (ep > prog) { await post(`/entry/${id}/quick`, { action: "progress", value: ep }); toast(`Episode ${ep} watched`); }
        else if (!ep) { await post(`/entry/${id}/quick`, { action: "inc" }); toast("Marked as watched"); }
      } catch (err) { toast(err.message); }
    });

    // the end: the next episode starts by itself unless you stay
    let countT = 0;
    v.addEventListener("ended", () => {
      try { localStorage.removeItem(key); } catch (e) { /* private mode */ }
      if (!upNext) { wake(playBtn); return; }
      upNext.hidden = false; tvp.classList.add("awake");
      const go = $("a", upNext); go.focus({ preventScroll: true });
      let n = 10; $("#tvpCount").textContent = n;
      clearInterval(countT);
      countT = setInterval(() => { n -= 1; $("#tvpCount").textContent = n; if (n <= 0) { clearInterval(countT); location.href = go.href; } }, 1000);
    });
    const stay = () => { clearInterval(countT); if (upNext) upNext.hidden = true; wake(playBtn); };

    // subtitles: the setting's choice first (Settings → Playback)
    const tracks = Array.from(v.textTracks || []);
    const subsList = $("#tvpSubsList");
    tracks.forEach((t, i) => { const b = document.createElement("button"); b.type = "button"; b.dataset.sub = i; b.textContent = t.label || `Track ${i + 1}`; subsList.append(b); });
    let subIdx = -1;
    const setSub = (i, say) => {
      subIdx = i;
      tracks.forEach((t, j) => { t.mode = j === i ? "showing" : "disabled"; });
      $$("[data-sub]", tvp).forEach((b) => b.classList.toggle("on", +b.dataset.sub === i));
      $("#tvpSubsLabel").textContent = i < 0 ? "Subtitles off" : tracks[i].label || "Subtitles";
      if (say) showFlash(i < 0 ? "Subtitles off" : tracks[i].label || "Subtitles on");
    };
    if (tracks.length && tvp.dataset.subs !== "off") {
      const lang = (tvp.dataset.sublang || "").toLowerCase();
      const pref = lang ? tracks.findIndex((t) => (t.label + " " + t.language).toLowerCase().includes(lang)) : -1;
      setSub(pref >= 0 ? pref : 0);
    } else setSub(-1);
    if (!tracks.length) $("#tvpSubsBtn").hidden = true;
    const setSize = (x) => { tvp.dataset.cue = x; $$("[data-subsize]", tvp).forEach((b) => b.classList.toggle("on", b.dataset.subsize === x)); store.set("gt-tv-subsize", x); };
    setSize(store.get("gt-tv-subsize") || "100");

    // speed and picture
    const setSpeed = (x) => { v.playbackRate = +x; $("#tvpSpeedLabel").textContent = x === "1" ? "1×" : x + "×"; $$("[data-speed]", tvp).forEach((b) => b.classList.toggle("on", b.dataset.speed === x)); };
    setSpeed("1");
    const setFit = (x) => { v.style.objectFit = x; $$("[data-fit]", tvp).forEach((b) => b.classList.toggle("on", b.dataset.fit === x)); store.set("gt-tv-fit", x); };
    setFit(store.get("gt-tv-fit") || tvp.dataset.fit || "contain");

    // panels
    let opener = null;
    $$("[data-panel]", tvp).forEach((b) => b.addEventListener("click", () => {
      const dlg = $(`#tvpPanel-${b.dataset.panel}`);
      if (!dlg) return;
      opener = b; dlg.showModal(); clearTimeout(hideT);
      const on = $(".on", dlg) || $("button, a", dlg);
      on?.focus(); on?.scrollIntoView({ block: "center" });
    }));
    $$(".tvp-panel", tvp).forEach((dlg) => {
      dlg.addEventListener("close", () => wake(opener));
      dlg.addEventListener("click", (e) => { if (e.target === dlg) dlg.close(); });
    });
    tvp.addEventListener("click", (e) => {
      const b = e.target.closest("[data-p], [data-sub], [data-subsize], [data-speed], [data-fit], [data-same-time]");
      if (!b) return;
      if (b.dataset.sameTime !== undefined) { e.preventDefault(); location.href = b.getAttribute("href") + "&t=" + Math.floor(v.currentTime); return; }
      if (b.dataset.sub !== undefined) setSub(+b.dataset.sub);
      else if (b.dataset.subsize) setSize(b.dataset.subsize);
      else if (b.dataset.speed) setSpeed(b.dataset.speed);
      else if (b.dataset.fit) setFit(b.dataset.fit);
      else {
        const p = b.dataset.p;
        if (p === "play") toggle();
        else if (p === "back") jump(-10);
        else if (p === "fwd") jump(10);
        else if (p === "full") toggleFull();
        else if (p === "stay") stay();
        else if (p === "skip") { v.currentTime = Math.min(v.duration - 1, v.currentTime + (+tvp.dataset.skip || 85)); showFlash("Skipped"); }
        wake();
        return;
      }
      $(".tvp-panel[open]")?.close();
    });
    ["mousemove", "pointerdown"].forEach((ev) => document.addEventListener(ev, () => wake()));

    playerHook = (k) => {
      if (upNext && !upNext.hidden) { if (k === "back") { stay(); return true; } return false; }
      if (panelOpen()) return false; // move inside the panel; back closes it
      switch (k) {
        case "play": toggle(); wake(); return true;
        case "ffwd": jump(30); wake(); return true;
        case "rew": jump(-30); wake(); return true;
        case "full": toggleFull(); return true;
        case "subs": if (tracks.length) setSub(subIdx + 1 >= tracks.length ? -1 : subIdx + 1, true); wake(); return true;
        case "next": { const n = $("#tvpNext"); if (n) location.href = n.href; return true; }
        case "prev": { const pv = $('a[aria-label="Previous episode"]', tvp); if (pv) location.href = pv.href; return true; }
        case "back": leave(); return true;
      }
      if (!isAwake()) {
        if (k === "left" || k === "right") { jump(k === "left" ? -10 : 10); wake(seek); return true; }
        if (k === "enter") { toggle(); wake(); return true; }
        wake(document.activeElement && document.activeElement !== document.body ? document.activeElement : playBtn);
        return true;
      }
      if (document.activeElement === seek && (k === "left" || k === "right")) { jump(k === "left" ? -10 : 10); wake(); return true; }
      wake();
      return false;
    };
  }

  // ---------- details: status, score and progress, saved right away ----------
  const det = $(".tv-detail");
  if (det) {
    const id = det.dataset.entry;
    const set = (k, v) => { const el = $(`[data-out="${k}"]`, det); if (el) el.textContent = v; };
    const apply = (j) => {
      set("score", j.score_display || "–");
      set("progress", j.progress ?? "");
      $$('[data-q="status"]', det).forEach((b) => { const on = b.dataset.v === j.status_value; b.classList.toggle("on", on); b.setAttribute("aria-pressed", on); });
      const fav = $('[data-q="favorite"]', det);
      if (fav) { fav.classList.toggle("on", !!j.favorite); fav.setAttribute("aria-pressed", !!j.favorite); $("[data-fav-label]", fav).textContent = j.favorite ? "Favourite" : "Add to favourites"; }
    };
    det.addEventListener("click", async (e) => {
      const b = e.target.closest("[data-q]");
      if (!b) return;
      const data = { action: b.dataset.q };
      if (b.dataset.v) data.value = b.dataset.v;
      if (b.dataset.q === "status") data.dates = "keep";
      try {
        const j = await post(`/entry/${id}/quick`, data);
        apply(j);
        if (b.dataset.q === "status") toast(`Moved to ${j.status_text || b.textContent.trim()}`);
        else if (b.dataset.q === "score_step") { sound("tv-rate"); toast(j.score_display ? `Score: ${j.score_display}` : "Score cleared"); }
        else if (b.dataset.q === "favorite") toast(j.favorite ? "Added to favourites" : "Removed from favourites");
        else if (j.total) toast(`${j.progress} of ${j.total}`);
      } catch (err) { sound("tv-error"); toast(err.message); }
    });
    $$("[data-open]", det).forEach((b) => b.addEventListener("click", async () => {
      try { await post(`/entry/${b.dataset.open}/open`, {}); toast("Opening…"); } catch (err) { toast(err.message); }
    }));
    const dlg = $("#tvTrailer");
    $$("[data-trailer]", det).forEach((b) => b.addEventListener("click", () => {
      const u = b.dataset.trailer;
      if (!dlg || !/^https:\/\/www\.youtube(-nocookie)?\.com\/embed\//.test(u)) return;
      $("iframe", dlg).src = u + (u.includes("?") ? "&" : "?") + "autoplay=1";
      dlg.showModal(); $("[data-close-trailer]", dlg).focus();
    }));
    if (dlg) {
      $("[data-close-trailer]", dlg).addEventListener("click", () => dlg.close());
      dlg.addEventListener("close", () => { $("iframe", dlg).src = "about:blank"; $("[data-trailer]", det)?.focus(); });
    }
  }

  // start where you left off, else on something that can be pressed
  const back2 = restore();
  if (back2) focusEl(back2);
  else if (!document.activeElement || document.activeElement === document.body) focusEl(first());
  window.addEventListener("pageshow", (e) => { if (e.persisted) { const r = restore(); if (r) focusEl(r); } });
})();
