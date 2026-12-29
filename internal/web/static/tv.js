// animations off (TV): GoTracker's switch, or the system's reduced motion unless
// "show animations anyway" is ticked; scrolls jump instead of glide then
window.gtSmooth = () => { const b = document.body.classList; return b.contains("no-anim") || (matchMedia("(prefers-reduced-motion: reduce)").matches && !b.contains("force-motion")) ? "auto" : "smooth"; };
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
  // inside the full-screen TV frame (switched from the PC view): the PC page
  // plays the sounds, so changing page here doesn't cut them off
  let shell = null;
  try { if (window.parent !== window && window.parent.location.origin === location.origin && window.parent.document.querySelector(".tv-shell")) shell = window.parent; } catch (e) { shell = null; }
  const sound = (k) => {
    if (!vol) return;
    if (shell) { shell.postMessage({ gt: "sound", name: k, vol }, location.origin); return; }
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
    if (!/^\/entry\/\d+\/(quick|open)$|^\/settings\/player-auto-(skip|next)$/.test(path)) throw new Error(T("blocked request"));
    const body = new URLSearchParams(data); body.set("csrf", csrf);
    const r = await fetch(path, { method: "POST", body, headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.statusText);
    return j;
  }

  // ---------- leaving TV view ----------
  if (shell) document.addEventListener("click", (e) => {
    const a = e.target.closest("a[data-view-set='pc']");
    if (!a) return;
    e.preventDefault(); e.stopImmediatePropagation();
    shell.postMessage({ gt: "leave-tv", url: a.getAttribute("href") || "/" }, location.origin);
  }, true);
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
      if (r.left < s.left + 40 || r.right > s.right - 40) shelf.scrollBy({ left: r.left - s.left - 48, behavior: gtSmooth() });
    }
    if (el.closest(".tv-sidemenu, dialog")) { el.scrollIntoView({ block: "nearest", behavior: gtSmooth() }); return; } // the menu and panels scroll themselves
    if (el.closest(".tv-top, #tvp")) return; // the bar doesn't scroll the page
    // the page header (title, filters, search box) and the hero: the very top of the page
    if (el.closest(".tv-page-h, .tv-search, .tv-hero, .tv-empty") || (el.closest(".tv-detail-text") && !el.closest(".tv-track"))) {
      window.scrollTo({ top: 0, behavior: gtSmooth() });
      return;
    }
    // everything else stays clear of the glass bar at the top and of the bottom edge
    const box = (el.closest(".tv-row, .tv-track") || el).getBoundingClientRect();
    const bar = $(".tv-top"), topLimit = (bar ? bar.getBoundingClientRect().bottom : 0) + 18, bottomLimit = innerHeight - 28;
    if (box.top < topLimit) window.scrollBy({ top: box.top - topLimit, behavior: gtSmooth() });
    else if (box.bottom > bottomLimit) window.scrollBy({ top: Math.min(box.bottom - bottomLimit, box.top - topLimit), behavior: gtSmooth() });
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
    // nothing above in the page: up goes to the glass bar at the top
    if (!best && dir === "up" && !cur.closest(".tv-top") && !$("dialog[open]")) best = $(".tv-nav a.on") || $(".tv-nav a");
    if (best) { if (best.closest(".tv-top")) window.scrollTo({ top: 0, behavior: gtSmooth() }); focusEl(best); sound(best.classList.contains("tv-tile") ? "tv-hover" : "tv-move"); }
    else sound("tv-error");
  }
  const typing = (el) => el && el.tagName === "INPUT" && el.type !== "checkbox";
  // where Back goes: player → its title, a title → the list you came from,
  // a list → home. Never the browser history, which could bounce between a
  // title and its player.
  const pageKind = document.body.dataset.nav || "";
  const isList = ["tv-home", "tv-library", "tv-search", "tv-playnow"].includes(pageKind);
  if (isList) { try { sessionStorage.setItem("gt-tv-list", location.pathname + location.search); } catch (e) { /* private mode */ } }
  function upTarget() {
    if (pageKind === "tv-entry") { let l = ""; try { l = sessionStorage.getItem("gt-tv-list") || ""; } catch (e) { /* private mode */ } return /^\/tv(\/|$)/.test(l) ? l : "/tv"; }
    if (pageKind === "tv-home") return "";
    return "/tv";
  }
  function back() {
    const dlg = $("dialog[open]");
    sound("tv-back");
    if (dlg) { dlg.close(); return; }
    const to = upTarget();
    if (to) go(to, true);
  }

  // ---------- one set of actions for keys, remotes and controllers ----------
  // A page part (the player) can take an action first: playerHook returns
  // true when it handled it.
  let playerHook = null;
  // ---------- the side menu (Home button), like a console's ----------
  const menu = $("#tvMenu");
  function toggleMenu() {
    if (!menu) return;
    if (menu.open) { menu.close(); return; }
    $("dialog[open]")?.close();
    const here = location.pathname + location.search;
    $$("a", menu).forEach((a) => a.classList.toggle("on", a.getAttribute("href") === here));
    menu.showModal();
    sound("tv-menu");
    const on = $("a.on", menu) || $("a", menu);
    on.focus({ preventScroll: true }); on.scrollIntoView({ block: "nearest" });
  }
  if (menu) {
    $$("[data-tv-menu]").forEach((b) => b.addEventListener("click", toggleMenu));
    menu.addEventListener("click", (e) => { if (e.target === menu) menu.close(); });
    menu.addEventListener("close", () => { const b = $("[data-tv-menu]"); if (b && !$("#tvp")) b.focus({ preventScroll: true }); });
  }

  function act(k, native) {
    if (k === "menu") { toggleMenu(); return true; }
    if (menu && menu.open) {
      if (native) return false;
      if (k === "enter") { document.activeElement?.click(); return true; }
      if (k === "back") { menu.close(); sound("tv-back"); return true; }
      if (k === "up" || k === "down") { move(k); return true; }
      return true; // left / right and player keys do nothing while the menu is open
    }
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
    MediaFastForward: "ffwd", MediaRewind: "rew", j: "back10", l: "fwd10", J: "back10", L: "fwd10", K: "play", f: "full", c: "subs", n: "next", Enter: "enter", m: "menu", M: "menu", ContextMenu: "menu", GoHome: "menu" };
  document.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const t = document.activeElement;
    let k = keyNames[e.key] || (e.key === "Backspace" && !typing(t) ? "back" : "");
    if (!k) return;
    if (typing(t) && (k === "left" || k === "right" || k === "play" || k === "full" || k === "subs" || k === "next" || k === "enter" || k === "menu" || k === "back10" || k === "fwd10")) return;
    // keys only the player uses
    if (!playerHook && ["play", "full", "subs", "next", "prev", "ffwd", "rew", "back10", "fwd10"].includes(k)) return;
    if (k === "enter") { if (act("enter", true)) e.preventDefault(); return; }
    if (act(k)) e.preventDefault();
  });
  // a sound and then a new page: wait a moment, or the page change cuts it off
  const go = (url, replace) => {
    const later = () => { if (replace) location.replace(url); else location.href = url; };
    if (vol && !shell) setTimeout(later, 350); else later();
  };
  document.addEventListener("click", (e) => {
    const a = e.target.closest("a[href]");
    if (vol && a && !e.defaultPrevented && !e.ctrlKey && !e.metaKey && !e.shiftKey && e.button === 0 && !a.target
        && a.origin === location.origin && !a.getAttribute("href").startsWith("#")) {
      e.preventDefault();
      setTimeout(() => go(a.href), 0); // after the sound below has started
    }
  });
  document.addEventListener("click", (e) => {
    const el = e.target.closest("a[href], button");
    if (!el) return;
    sound(el.matches(".tv-tile") ? "tv-open" : el.matches("[data-key]") ? "tv-key" : el.matches("[data-panel]") ? "tv-panel"
      : el.matches("[data-q]") ? "tv-toggle" : "tv-select");
  }, true);

  // ---------- game controllers (and remotes that show up as one) ----------
  // A select · B back · X play/pause · Y subtitles · LB/RB 30 s · Start search
  // Read every connected controller together: on Windows one pad often shows
  // up twice (XInput and HID) and the first copy may never change.
  const padState = () => {
    const pads = navigator.getGamepads ? Array.from(navigator.getGamepads()).filter((p) => p && p.connected) : [];
    const use = pads.some((p) => p.mapping === "standard") ? pads.filter((p) => p.mapping === "standard") : pads;
    const b = {}; let x = 0, y = 0;
    for (const p of use) {
      p.buttons.forEach((bt, i) => { if (bt.pressed) b[i] = true; });
      const px = p.axes[0] || 0, py = p.axes[1] || 0;
      if (Math.abs(px) > Math.abs(x)) x = px;
      if (Math.abs(py) > Math.abs(y)) y = py;
    }
    return { n: pads.length, b, x, y };
  };
  // A button still held from the page before (the press that opened this
  // one) must not count again here: it has to be let go first. Only a press
  // well after the page opened counts straight away (Chrome shows a pad to a
  // page on its first press).
  const born = performance.now();
  const wasUp = (last, i, now) => last[i] === false || (last[i] === undefined && now - born > 600);
  let polling = false, last = {}, lastAxis = 0, held = {}, stickFree = false;
  const map = { 12: "up", 13: "down", 14: "left", 15: "right", 0: "enter", 1: "back", 2: "play", 3: "subs", 4: "rew", 5: "ffwd", 9: "start", 8: "menu", 16: "menu" };
  const dirs = new Set(["up", "down", "left", "right"]);
  function poll() {
    if (!polling) return;
    const st = padState(), now = performance.now();
    if (!document.hidden && st.n) {
      for (const [i, k] of Object.entries(map)) {
        const down = !!st.b[i];
        if (down && wasUp(last, i, now)) { act(k); held[i] = now + 420; }
        else if (down && last[i] === true && dirs.has(k) && now > held[i]) { act(k); held[i] = now + 110; } // holding the D-pad repeats
        last[i] = down;
      }
      const mag = Math.max(Math.abs(st.x), Math.abs(st.y));
      if (mag < 0.3) stickFree = true;
      if (stickFree && mag > 0.6 && now - lastAxis > 180) { lastAxis = now; act(Math.abs(st.x) > Math.abs(st.y) ? (st.x > 0 ? "right" : "left") : (st.y > 0 ? "down" : "up")); }
    }
    requestAnimationFrame(poll);
  }
  const startPads = () => { if (!polling && navigator.getGamepads) { polling = true; requestAnimationFrame(poll); } };
  window.addEventListener("gamepaddisconnected", () => { if (!padState().n) { polling = false; last = {}; } });
  window.addEventListener("gamepadconnected", startPads);
  if (navigator.getGamepads && Array.from(navigator.getGamepads()).some(Boolean)) startPads();

  const onScroll = () => document.body.classList.toggle("tv-scrolled", window.scrollY > 40);
  window.addEventListener("scroll", onScroll, { passive: true }); onScroll();

  // ---------- clock in the corner ----------
  const clocks = $$("#tvClock, [data-clock]");
  if (clocks.length) {
    const tick = () => { const t = new Date().toLocaleTimeString([], { hour: "numeric", minute: "2-digit" }); clocks.forEach((c) => { c.textContent = t; }); };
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
    let hideT = 0, idleT = 0;
    // a cover that fails to load leaves the card without one, not a broken picture
    { const c = $(".tvp-paused .vp-cover", tvp); if (c) { if (c.complete && !c.naturalWidth) c.remove(); else c.addEventListener("error", () => c.remove()); } }
    // paused a while with nothing pressed: the controls make way for a card of
    // what you're watching (as in the PC player); any button brings them back
    function armIdle() {
      clearTimeout(idleT);
      tvp.classList.remove("paused-idle");
      if (!v.paused || v.ended) return;
      idleT = setTimeout(() => {
        if (!v.paused || v.ended || panelOpen() || (upNext && !upNext.hidden)) return;
        tvp.classList.add("paused-idle"); sleep(true);
      }, 8000);
    }
    // seeking from the bar shows the frame there at once, from the picture
    // strips made ahead of time (Admin → Streaming)
    let strips = null, stripHideT = 0;
    {
      const src = v.getAttribute("src") || "";
      if (/^\/media\/\d+\/\d+$/.test(src)) {
        const load = (tries) => fetch(`${src}/strips`, { credentials: "same-origin" }).then((r) => {
          if (r.status === 202 && tries < 20) { setTimeout(() => load(tries + 1), 15000); return null; }
          return r.status === 200 ? r.json() : null;
        }).then((j) => { if (j && j.sheets > 0 && j.cols > 0 && j.rows > 0) strips = j; }).catch(() => {});
        load(0);
      }
    }
    function stripAt(t) {
      const el = $(".tvp-strip", tvp);
      if (!strips || !el || !(v.duration > 0)) return;
      const per = strips.cols * strips.rows, k = Math.max(0, Math.round(t / strips.interval));
      const sheet = Math.min(strips.sheets, Math.floor(k / per) + 1), cell = Math.min(k - (sheet - 1) * per, per - 1);
      const c = cell % strips.cols, r = Math.floor(cell / strips.cols), im = $("i", el);
      im.style.backgroundImage = `url("${strips.base}${sheet}")`;
      im.style.backgroundSize = `${strips.cols * 100}% ${strips.rows * 100}%`;
      im.style.backgroundPosition = `${strips.cols > 1 ? (c / (strips.cols - 1)) * 100 : 0}% ${strips.rows > 1 ? (r / (strips.rows - 1)) * 100 : 0}%`;
      $("span", el).textContent = clockOf(t);
      el.style.left = `${Math.min(92, Math.max(8, (t / v.duration) * 100))}%`;
      el.hidden = false;
      clearTimeout(stripHideT); stripHideT = setTimeout(() => { el.hidden = true; }, 1600);
    }
    // subtitles move up above the controls while they show, and back down after
    const placeCues = () => {
      const up = tvp.classList.contains("awake");
      for (const t of Array.from(v.textTracks || [])) {
        if (t.mode !== "showing" || !t.cues) continue;
        const pos = tvp.dataset.subpos || "bottom";
        const line = pos === "top" ? 1 : pos === "higher" ? (up ? -6 : -4) : (up ? -5 : "auto");
        for (const c of Array.from(t.cues)) { try {
          c.snapToLines = true; c.line = line;
          // the box a line wraps in stays inside the picture (a cue moved sideways by
          // the file would otherwise run off the screen instead of wrapping)
          const p = typeof c.position === "number" ? c.position : 50;
          const room = c.align === "start" || c.align === "left" ? 100 - p : c.align === "end" || c.align === "right" ? p : 2 * Math.min(p, 100 - p);
          c.size = Math.max(20, Math.min(96, c.size || 96, room - 2));
        } catch (e) { /* read-only cue */ } }
      }
    };
    Array.from(v.textTracks || []).forEach((t) => t.addEventListener("cuechange", placeCues));
    // a line said twice at once shows once, as in the PC player (its "Show a
    // repeated line once", on unless turned off there)
    {
      let on = true; try { on = (JSON.parse(localStorage.getItem("gt-subs") || "{}") || {}).dedupe !== false; } catch (e) {}
      const norm = (x) => x.replace(/[<>]/g, "").replace(/\s+/g, " ").trim().toLowerCase();
      const seen = new Map();
      const tidy = (t) => {
        if (!on || !t.cues || seen.get(t) === t.cues.length) return;
        let prev = null;
        Array.from(t.cues).sort((a, b) => a.startTime - b.startTime).forEach((c) => {
          if (typeof c.text !== "string") return;
          const keys = new Set(), txt = c.text.split("\n").filter((l) => { const k = norm(l); if (!k) return true; if (keys.has(k)) return false; keys.add(k); return true; }).join("\n");
          if (txt !== c.text) { try { c.text = txt; } catch (e) {} }
          if (prev && c.startTime < prev.endTime + 0.05 && norm(c.text) === norm(prev.text)) { try { prev.endTime = Math.max(prev.endTime, c.endTime); t.removeCue(c); return; } catch (e) {} }
          prev = c;
        });
        seen.set(t, t.cues.length);
      };
      Array.from(v.textTracks || []).forEach((t) => t.addEventListener("cuechange", () => tidy(t)));
    }
    function sleep(force) {
      if (!force && (v.paused || panelOpen() || (upNext && !upNext.hidden))) return;
      clearTimeout(hideT);
      tvp.classList.remove("awake");
      placeCues();
    }
    function wake(to) {
      const was = tvp.classList.contains("awake");
      tvp.classList.add("awake");
      if (!was) placeCues();
      if (to) to.focus({ preventScroll: true });
      clearTimeout(hideT);
      hideT = setTimeout(sleep, 4000);
      armIdle();
    }
    function leave() {
      store.set(key, String(v.currentTime || 0));
      go(tvp.dataset.back, true);
    }
    const toggle = () => { if (v.paused || v.ended) v.play().catch(() => {}); else v.pause(); };
    const jump = (s) => {
      if (!isFinite(v.duration)) return;
      v.currentTime = Math.min(Math.max(0, v.currentTime + s), v.duration - 0.5);
      showFlash(`${s > 0 ? "+" : "−"}${Math.abs(s)} s`);
      // the controls are hidden: only the +5 / −5, no picture of the place
      if (!isAwake()) { const el = $(".tvp-strip", tvp); if (el) el.hidden = true; }
    };
    // the row of buttons is scaled down when the picture is too narrow for it
    const fitRow = (row) => {
      if (!row || !window.ResizeObserver) return;
      let last = "";
      const fit = () => {
        const z = parseFloat(row.style.zoom) || 1, gap = parseFloat(getComputedStyle(row).columnGap) || 0;
        const kids = [...row.children].filter((x) => !x.classList.contains("vov-grow"));
        const need = kids.reduce((n, x) => n + x.offsetWidth, 0) + gap * (row.children.length - 1), have = row.parentElement.clientWidth - parseFloat(getComputedStyle(row.parentElement).paddingLeft) * 2;
        const k = `${Math.round(need / (row.currentCSSZoom ? 1 : z))}|${Math.round(have)}`;
        if (!need || have <= 0 || k === last) return;
        last = k; row.style.zoom = need > have ? Math.max(0.45, Math.floor((have / need) * 1000) / 1000) : "";
      };
      const ro = new ResizeObserver(fit); [row.parentElement, ...row.children].forEach((x) => ro.observe(x)); fit();
    };
    fitRow($(".tvp-row", tvp));
    // ---- rate this episode ----
    const rateDlg = $("#tvpPanel-rate");
    if (rateDlg) {
      const max = +rateDlg.dataset.max || 10, step = +rateDlg.dataset.step || 1;
      let score = +rateDlg.dataset.score || 0, saveT = 0;
      const tidyN = (x) => Math.round(x * 100) / 100;
      const paintRate = () => {
        $("#tvpRateOut").textContent = score ? tidyN(score) : "–"; $("#tvpRateLabel").textContent = score ? tidyN(score) : T("Rate");
        $$("[data-rate]", rateDlg).forEach((b) => b.classList.toggle("on", score > 0 && +b.dataset.rate === tidyN(score)));
      };
      const saveRate = () => { clearTimeout(saveT); saveT = setTimeout(() => post(`/entry/${tvp.dataset.entry}/episode`, { episode: rateDlg.dataset.episode, score: score || "" }).catch((err) => toast(err.message)), 400); };
      rateDlg.addEventListener("click", (e) => {
        const b = e.target.closest("[data-rate], [data-rate-by]"); if (!b) return;
        if (b.dataset.rate !== undefined) score = +b.dataset.rate;
        else score = Math.max(0, Math.min(max, score ? tidyN(score + step * +b.dataset.rateBy) : Math.round((max * 0.7) / step) * step));
        paintRate(); saveRate();
      });
      paintRate();
    }
    const toggleFull = () => {
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      else document.documentElement.requestFullscreen?.().catch(() => {});
    };

    // picture, time and the bar
    const done = $(".tvp-done", tvp), buf = $(".tvp-buf", tvp), knob = $(".tvp-knob", tvp);
    // intro and credits found by listening to the season (intro_marks.go); else the fixed jump
    let marks = null, autoDone = false, creditsShown = false, introFocused = false;
    // "Skipping intro in 5 s" on the skip button: OK skips now, Back cancels
    let skipCount = null;
    const skipLabel = (txt) => { const l = skipBtn && $("[data-l]", skipBtn); if (l) l.textContent = txt; };
    const noSkip = $("#tvpNoSkip");
    // the Cancel button beside a counting Skip: this part plays on
    const dontSkip = () => { if (!skipCount) return; const credits = skipCount.what === "credits"; cancelCount(); if (skipBtn) { skipBtn.hidden = credits; if (!credits) skipBtn.focus({ preventScroll: true }); } showFlash(T("Not skipping")); };
    const cancelCount = () => {
      if (!skipCount) return;
      clearInterval(skipCount.t); skipCount = null;
      if (noSkip) noSkip.hidden = true;
      if (skipBtn) { skipBtn.classList.remove("counting"); skipBtn.style.removeProperty("--count"); skipLabel(T("Skip intro")); }
    };
    const countSkip = (what, done) => {
      if (!skipBtn || skipCount) return;
      let n = 5;
      skipBtn.hidden = false; skipBtn.classList.add("counting");
      if (noSkip) noSkip.hidden = false;
      const paintN = () => { skipLabel(T("Skipping %s in %s s", what, n)); skipBtn.style.setProperty("--count", `${((5 - n) / 5) * 100}%`); };
      paintN(); wake(skipBtn);
      skipCount = { what, done, t: setInterval(() => {
        if (v.paused) return; // paused: the count waits
        n -= 1; paintN();
        if (n <= 0) { const f = skipCount.done; cancelCount(); f(); }
      }, 1000) };
    };
    const introTick = () => {
      const t = v.currentTime, d = v.duration || 0;
      if (marks && marks.intro_start >= 0) {
        const lead = Math.max(1, Math.min(30, parseInt(tvp.dataset.skipLead ?? "3", 10) || 0)); // seconds early
        const inIntro = t >= marks.intro_start - lead && t < marks.intro_end - 2;
        if (inIntro && tvp.dataset.autoSkip && !autoDone) {
          autoDone = true;
          countSkip("intro", () => { if (v.currentTime < marks.intro_end) { v.currentTime = marks.intro_end; showFlash(T("Intro skipped")); } if (skipBtn) skipBtn.hidden = true; });
          return;
        }
        if (skipCount) return;
        if (skipBtn) skipBtn.hidden = !inIntro;
        // the intro started: Skip intro takes the focus, so OK / A skips it
        if (inIntro && !introFocused && skipBtn && !panelOpen()) { introFocused = true; skipBtn.focus({ preventScroll: true }); }
        if (!inIntro) introFocused = false;
      } else if (skipBtn && !skipCount) skipBtn.hidden = skipBtn.dataset.off === "1" || !(t < 300 && d > 600);
      if (marks && marks.credits > 0 && !creditsShown && t >= marks.credits - Math.max(0, parseInt(tvp.dataset.skipLead ?? "3", 10) || 0) && t < d - 1) {
        creditsShown = true;
        if (tvp.dataset.autoCredits) {
          // skip the credits on their own: to the next episode, or to the end
          if (upNext) countDown(5); else countSkip("credits", () => { v.currentTime = Math.max(0, d - 0.5); if (skipBtn) skipBtn.hidden = true; });
        } else if (upNext) {
          // "Next episode" at the credits; with "Next episode on its own" it counts down from here
          if (tvp.dataset.autoNext) countDown(); else { upNext.hidden = false; tvp.classList.add("awake"); }
        }
      }
    };
    // the intro and the credits on the seek bar
    const paintMarks = () => {
      const d = v.duration;
      if (!marks || !(d > 0)) return;
      const pct = (x) => Math.max(0, Math.min(100, (x / d) * 100));
      const mi = $(".tvp-mark-intro", tvp), mc = $(".tvp-mark-credits", tvp);
      if (mi && marks.intro_start >= 0 && marks.intro_end > marks.intro_start) { mi.style.left = pct(marks.intro_start) + "%"; mi.style.width = pct(marks.intro_end) - pct(marks.intro_start) + "%"; mi.hidden = false; }
      if (mc && marks.credits > 0) { mc.style.left = pct(marks.credits) + "%"; mc.style.width = 100 - pct(marks.credits) + "%"; mc.hidden = false; }
    };
    v.addEventListener("loadedmetadata", paintMarks);
    {
      let tries = 0;
      const [, , fi] = (tvp.dataset.key || "").split("-");
      const ask = () => fetch(`/play/${tvp.dataset.entry}/intro?f=${fi}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)).then((j) => {
        if (!j) return;
        if (j.found) { marks = j; paintMarks(); } else if (j.pending && ++tries < 120) setTimeout(ask, tries < 12 ? 5000 : 15000); // a long season takes minutes
        else if (j.error && !sessionStorage.getItem("gt-intro-err")) { sessionStorage.setItem("gt-intro-err", "1"); showFlash(j.error); }
      }).catch(() => {});
      ask();
    }
    // the skip button shows with the controls hidden too, and steps aside
    // after 10 s without a button pressed (not while it counts down)
    if (skipBtn) {
      let pressed = Date.now(), since = 0;
      ["keydown", "pointermove"].forEach((ev) => document.addEventListener(ev, () => { pressed = Date.now(); skipBtn.classList.remove("shy"); }, true));
      setInterval(() => {
        if (skipBtn.hidden) { since = 0; skipBtn.classList.remove("shy"); return; }
        if (!since) since = Date.now();
        skipBtn.classList.toggle("shy", !skipCount && !isAwake() && Date.now() - Math.max(pressed, since) > 10000);
      }, 500);
    }
    window.gtTvSkip = () => {
      if (skipCount) { const f = skipCount.done; cancelCount(); f(); return; }
      if (marks && marks.intro_end > 0 && v.currentTime < marks.intro_end) { v.currentTime = marks.intro_end; showFlash(T("Intro skipped")); }
      else v.currentTime = Math.min(v.duration - 1, v.currentTime + (+tvp.dataset.skip || 85));
      if (skipBtn) skipBtn.hidden = true;
    };
    // every stretch that is loaded, where it is: after a jump there can be
    // several, and the last of them may lie behind the one playing
    const paintBuf = () => {
      const d = v.duration;
      if (!d || !isFinite(d)) return;
      const st = [];
      try { for (let i = 0; i < v.buffered.length; i++) { const a = v.buffered.start(i) / d * 100, b = Math.max(a + 0.4, v.buffered.end(i) / d * 100); st.push(`transparent ${a}%, var(--buf) ${a}%, var(--buf) ${b}%, transparent ${b}%`); } } catch (e) { /* not yet */ }
      buf.style.background = st.length ? `linear-gradient(90deg, ${st.join(", ")})` : "none";
    };
    const paint = () => {
      const d = v.duration || 0, pct = d ? (v.currentTime / d) * 100 : 0;
      done.style.width = pct + "%"; knob.style.left = pct + "%";
      seek.setAttribute("aria-valuenow", Math.round(pct));
      seek.setAttribute("aria-valuetext", `${clockOf(v.currentTime)} of ${clockOf(d)}`);
      $("#tvpCur").textContent = clockOf(v.currentTime);
      $("#tvpLeft").textContent = "−" + clockOf(d - v.currentTime);
      paintBuf();
      introTick();
    };
    v.addEventListener("timeupdate", paint);
    ["progress", "seeking", "seeked", "loadeddata", "canplay", "canplaythrough", "suspend"].forEach((ev) => v.addEventListener(ev, paintBuf));
    v.addEventListener("progress", paint);
    v.addEventListener("loadedmetadata", paint);
    const paintPlay = () => { tvp.classList.toggle("paused", v.paused); if (v.paused) wake(); else armIdle(); };
    v.addEventListener("loadedmetadata", () => { const l = $("[data-vlen]", tvp); if (l && isFinite(v.duration) && v.duration > 0) { l.textContent = clockOf(v.duration); l.hidden = false; } });
    ["play", "pause", "ended"].forEach((ev) => v.addEventListener(ev, paintPlay));
    let startedSound = false;
    // only the first start shows the controls; playing on after a jump (the stick, ← →) leaves them hidden
    v.addEventListener("playing", () => { tvp.classList.remove("loading"); if (!startedSound) { startedSound = true; sound("tv-play"); wake(); } });
    v.addEventListener("waiting", () => tvp.classList.add("loading"));
    // a damaged part of the file: step over it as the PC player does (see app.js)
    let lastT = -1, still = 0, hop = 2, skips = 0, hopAt = -1, played = false;
    v.addEventListener("playing", () => { played = true; });
    const fmtS = (t) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, "0")}`;
    const ahead = () => { try { for (let i = 0; i < v.buffered.length; i++) if (v.buffered.start(i) <= v.currentTime + 0.1 && v.buffered.end(i) > v.currentTime + 1) return true; } catch (e) {} return false; };
    const skipFrom = (t, reload) => {
      if (skips >= 12 || !isFinite(v.duration) || t + hop >= v.duration - 0.5) return false;
      if (Math.abs(t - hopAt) > 20) hop = 2;
      const to = Math.min(v.duration - 0.5, t + hop); hopAt = t; hop = Math.min(hop * 2, 16); skips++;
      const go = () => { v.currentTime = to; v.play().catch(() => {}); };
      if (reload) { const src = v.currentSrc || v.src; v.addEventListener("loadedmetadata", go, { once: true }); v.src = src; v.load(); } else go();
      toast(T("Skipped a damaged part of the file (%s to %s)", fmtS(t), fmtS(to)));
      { const csrf = document.body.dataset.csrf || "";
        if (tvp.dataset.entry && tvp.dataset.fileRel) fetch("/play/damaged", { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf },
          body: new URLSearchParams({ csrf, entry: tvp.dataset.entry, file: tvp.dataset.fileRel, f: tvp.dataset.f || "0", at: String(t), to: String(to), tv: "1" }) }).catch(() => {}); }
      return true;
    };
    setInterval(() => {
      if (v.paused || v.ended || v.seeking || document.hidden) { lastT = v.currentTime; still = 0; return; }
      if (Math.abs(v.currentTime - lastT) > 0.05) { lastT = v.currentTime; still = 0; return; }
      if (++still >= 3 && ahead()) { still = 0; skipFrom(v.currentTime, false); }
    }, 1000);
    v.addEventListener("error", () => {
      const e = v.error;
      if (played && e && e.code === 3 && skipFrom(lastT >= 0 ? lastT : v.currentTime, true)) return;
      toast(T("This file can't play in the browser. Try another version, or open it on the PC."));
    });
    v.addEventListener("click", toggle);
    seek.addEventListener("pointerdown", (e) => {
      const r = $(".tvp-rail", tvp).getBoundingClientRect();
      if (isFinite(v.duration)) v.currentTime = Math.min(Math.max(0, (e.clientX - r.left) / r.width), 1) * v.duration;
    });
    paintPlay();
    // a browser can refuse to start sound by itself: then it waits for select
    // Start by itself. A browser lets a page play sound by itself only after
    // a click or a key on the site (a controller press doesn't count), so
    // when it says no, play muted and turn the sound on at the next press.
    const soundNote = $("#tvpSound");
    let wantSound = false;
    const autoStart = () => v.play().catch((err) => {
      if (err && err.name === "NotAllowedError" && !v.muted) {
        v.muted = true; wantSound = true; soundNote.hidden = false;
        return v.play().catch(() => { tvp.classList.add("paused"); wake(playBtn); });
      }
      tvp.classList.add("paused"); wake(playBtn);
    });
    const soundOn = () => {
      if (!wantSound) return;
      wantSound = false; soundNote.hidden = true; v.muted = false;
      // a browser may pause it when the sound comes back without a click: play on muted then
      if (v.paused) v.play().catch(() => { v.muted = true; wantSound = true; soundNote.hidden = false; v.play().catch(() => {}); });
    };
    ["keydown", "pointerdown"].forEach((ev) => document.addEventListener(ev, soundOn, true));
    if (v.readyState >= 1) autoStart(); else v.addEventListener("loadedmetadata", autoStart, { once: true });

    // where you were (Settings → Video player → continue where I stopped), or ?t=
    const q = new URLSearchParams(location.search), startAt = parseFloat(q.get("t") || "0");
    // (kept under the file's name; its number changes when files are added)
    const spotKey = `pos-${tvp.dataset.entry}-${tvp.dataset.fileRel}`;
    const saved = parseFloat(store.get(spotKey) || "") || (tvp.dataset.spotDev && tvp.dataset.spotDev === store.get("gt-device-id") ? parseFloat(tvp.dataset.spot) || 0 : 0);
    v.addEventListener("loadedmetadata", () => {
      if (startAt > 0 && startAt < v.duration) v.currentTime = startAt;
      else if (tvp.dataset.resume && saved > 30 && saved < v.duration - 30 && saved / v.duration * 100 >= (+tvp.dataset.resumeMin || 0) && saved / v.duration * 100 <= (+tvp.dataset.resumeMax || 100)) { v.currentTime = saved; toast(T("Resumed at %s", clockOf(saved))); }
    }, { once: true });
    let lastSave = 0;
    v.addEventListener("timeupdate", () => { if (Date.now() - lastSave > 5000) { lastSave = Date.now(); if (v.currentTime >= 30 || saved <= 30) { store.set(spotKey, String(v.currentTime)); store.set(key, String(v.currentTime)); } } });

    // other tabs show a "Now playing" bar (app.js)
    if (window.BroadcastChannel && !shell) {
      const ch = new BroadcastChannel("gt-now"), tab = Math.random().toString(36).slice(2);
      const tell = () => ch.postMessage({ tab, title: $(".tvp-show")?.textContent || "", sub: $(".tvp-title")?.textContent || "", url: location.pathname + location.search,
        cover: $("#tvVideo")?.getAttribute("poster") || "", paused: v.paused, t: v.currentTime || 0, d: v.duration || 0, at: Date.now() });
      ["play", "pause", "seeked", "loadedmetadata"].forEach((ev) => v.addEventListener(ev, tell));
      setInterval(() => { if (!v.paused) tell(); }, 2000);
      window.addEventListener("pagehide", () => ch.postMessage({ tab, gone: true }));
      ch.onmessage = (e) => { const m = e.data || {}; if (m.to !== tab) return; if (m.cmd === "toggle") { if (v.paused) v.play().catch(() => {}); else v.pause(); } else if (m.cmd === "back") v.currentTime = Math.max(0, v.currentTime - 10); else if (m.cmd === "fwd") v.currentTime = Math.min(v.duration || 1e9, v.currentTime + 10); };
    }
    // ---- continue on another device (the PC player's twin, in app.js) ----
    {
      const entry = tvp.dataset.entry, file = tvp.dataset.fileRel, csrf = document.body.dataset.csrf || "";
      let dev = store.get("gt-device-id") || "";
      if (!dev) { dev = Math.random().toString(36).slice(2, 12); store.set("gt-device-id", dev); }
      let last = 0;
      // the last known spot: the page being left empties its videos, maybe before this hears of it
      let at = 0, len = 0;
      const note = () => { if (v.duration) { at = v.ended ? v.duration : v.currentTime; len = v.duration; } };
      const save = (force, leaving) => {
        note();
        if (!file || !len || (!force && Date.now() - last < 10000)) return;
        last = Date.now();
        const body = new URLSearchParams({ csrf, entry, file, f: tvp.dataset.f || "0", ep: tvp.dataset.episode || "0", pos: String(at), dur: String(len), device: dev, tv: "1" });
        if (leaving && navigator.sendBeacon?.("/play/pos", body)) return;
        fetch("/play/pos", { method: "POST", body, credentials: "same-origin", keepalive: true, headers: { "X-CSRF-Token": csrf } }).catch(() => {});
      };
      v.addEventListener("timeupdate", () => { note(); if (!v.paused) save(false); });
      ["pause", "ended", "seeked"].forEach((ev) => v.addEventListener(ev, () => save(true)));
      window.addEventListener("pagehide", () => save(true, true));
      const ask = (text, yesLabel, yes) => {
        if (tvp.dataset.ask !== "1") return;
        const box = document.createElement("div"); box.className = "tvp-continue"; box.setAttribute("role", "dialog");
        const t = document.createElement("p"); t.textContent = text;
        const acts = document.createElement("div"); acts.className = "tv-acts";
        const b1 = document.createElement("button"); b1.type = "button"; b1.className = "tv-btn lead"; b1.textContent = yesLabel;
        const b2 = document.createElement("button"); b2.type = "button"; b2.className = "tv-btn"; b2.textContent = T("Stay here");
        const done = () => { box.remove(); playBtn?.focus({ preventScroll: true }); };
        b1.addEventListener("click", () => { yes(); done(); });
        b2.addEventListener("click", done);
        // it goes by itself after 10 s: the seconds and a draining bar show when
        const secs = document.createElement("span"); secs.className = "vc-secs"; secs.setAttribute("aria-hidden", "true"); secs.textContent = "10 s";
        const bar = document.createElement("i"); bar.className = "vc-bar"; bar.setAttribute("aria-hidden", "true");
        const b3 = document.createElement("button"); b3.type = "button"; b3.className = "tv-btn never"; b3.textContent = T("Don't ask again");
        b3.addEventListener("click", async () => { done(); try { await post("/settings/player-auto-skip", { on: "", part: "ask" }); tvp.dataset.ask = ""; showFlash(T("Won't ask again")); } catch (e) { showFlash(e.message); } });
        acts.append(b1, b2, b3, secs); box.append(t, acts, bar); tvp.append(box);
        b1.focus({ preventScroll: true }); sound("tv-panel");
        const total = 10000, t0 = performance.now();
        const tick = () => {
          if (!box.isConnected) return;
          const left = total - (performance.now() - t0);
          if (left <= 0) { done(); return; }
          secs.textContent = Math.ceil(left / 1000) + " s";
          bar.style.transform = `scaleX(${left / total})`;
          requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      };
      if (file && !(startAt > 0)) v.addEventListener("loadedmetadata", () => {
        fetch(`/play/pos?entry=${encodeURIComponent(entry)}&file=${encodeURIComponent(file)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).then((j) => {
          const h = j.here, l = j.latest;
          if (l && l.file !== file && l.device_id !== dev && (!h || l.updated > h.updated) && l.pos > 30 && l.pos < l.dur - 30) {
            ask(T("%s was left at %s on %s (%s).", l.ep ? T("Episode %s", l.ep) : T("Another file"), clockOf(l.pos), l.device, j.latest_ago), T("Go there"), () => go(`/tv/play/${entry}?f=${l.f}&t=${Math.floor(l.pos)}`));
            return;
          }
          if (!h || h.pos < 30 || h.pos > v.duration - 30 || Math.abs(h.pos - v.currentTime) < 20) return;
          ask(h.device_id === dev ? T("Resume where you left off (%s)?", clockOf(h.pos)) : T("Continue from %s? You stopped there on %s (%s).", clockOf(h.pos), h.device, j.ago), T("Continue"), () => { v.currentTime = h.pos; v.play().catch(() => {}); });
        }).catch(() => {});
      }, { once: true });
    }

    // counted as watched at 85%, like the PC player
    let marked = false;
    const ep = parseInt(tvp.dataset.episode, 10) || 0;
    v.addEventListener("timeupdate", async () => {
      if (marked || !v.duration || v.currentTime / v.duration < (+tvp.dataset.watchedAt || 85) / 100) return;
      marked = true;
      const prog = parseInt(tvp.dataset.progress, 10) || 0, id = tvp.dataset.entry;
      try {
        if (ep > prog) { await post(`/entry/${id}/quick`, { action: "progress", value: ep }); toast(T("Episode %s watched", ep)); sound("tv-watched"); }
        else if (!ep) { await post(`/entry/${id}/quick`, { action: "inc" }); toast(T("Marked as watched")); }
      } catch (err) { toast(err.message); }
    });

    // the end (or the credits): with "Next episode on its own" the next one
    // starts after a 10 s countdown unless you stay; without, it waits for you
    let countT = 0, stayed = false;
    v.addEventListener("ended", () => {
      try { localStorage.removeItem(key); } catch (e) { /* private mode */ }
      if (!upNext) { wake(playBtn); return; }
      if (tvp.dataset.autoNext && !stayed) { if (!countT) countDown(); return; }
      upNext.hidden = false; tvp.classList.add("awake"); $(".tvp-count-line", upNext)?.setAttribute("hidden", "");
      $("a", upNext).focus({ preventScroll: true });
    });
    function countDown(from) {
      if (!upNext || countT || stayed) return;
      upNext.hidden = false; tvp.classList.add("awake");
      $(".tvp-count-line", upNext)?.removeAttribute("hidden");
      const go = $("a", upNext); go.focus({ preventScroll: true });
      let n = from || 10; $("#tvpCount").textContent = n;
      countT = setInterval(() => {
        if (v.paused && !v.ended) return; // paused at the credits: the count waits
        n -= 1; $("#tvpCount").textContent = n;
        if (n <= 0) { clearInterval(countT); location.href = go.href; }
      }, 1000);
    }
    const stay = () => { clearInterval(countT); countT = 0; stayed = true; if (upNext) upNext.hidden = true; wake(playBtn); };

    // subtitles: the setting's choice first (Settings → Video player)
    const tracks = Array.from(v.textTracks || []);
    const subsList = $("#tvpSubsList");
    tracks.forEach((t, i) => { const b = document.createElement("button"); b.type = "button"; b.dataset.sub = i; b.textContent = t.label || T("Track %s", i + 1); subsList.append(b); });
    let subIdx = -1;
    const setSub = (i, say) => {
      subIdx = i;
      tracks.forEach((t, j) => { t.mode = j === i ? "showing" : "disabled"; });
      $$("[data-sub]", tvp).forEach((b) => b.classList.toggle("on", +b.dataset.sub === i));
      // the button stays short: the language when the track has a short name, else "Subtitles on"
      const lab = i < 0 ? T("Subtitles off") : (tracks[i].label || "").length <= 14 && tracks[i].label ? tracks[i].label : (tracks[i].language || T("Subtitles on"));
      $("#tvpSubsLabel").textContent = lab;
      $("#tvpSubsBtn").title = i < 0 ? T("Subtitles off") : tracks[i].label || T("Subtitles");
      if (say) showFlash(i < 0 ? T("Subtitles off") : tracks[i].label || T("Subtitles on"));
      // a track you pick (or Off) is remembered for this title; the PC player shares it
      if (say) store.set(pickKey, JSON.stringify(i < 0 ? { off: 1 } : { label: tracks[i].label || "", lang: tracks[i].language || "" }));
    };
    const pickKey = "gt-subpick:" + (tvp.dataset.entry || "");
    let mem = null;
    try { mem = JSON.parse(store.get(pickKey) || "null"); } catch (e) { mem = null; }
    let memIdx = -1;
    if (mem && !mem.off) { memIdx = tracks.findIndex((t) => (t.label || "") === mem.label); if (memIdx < 0 && mem.lang) memIdx = tracks.findIndex((t) => (t.language || "") === mem.lang); }
    if (mem && mem.off) setSub(-1);
    else if (memIdx >= 0) setSub(memIdx);
    else if (tracks.length && tvp.dataset.subs !== "off") {
      const lang = (tvp.dataset.sublang || "").toLowerCase();
      const pref = lang ? tracks.findIndex((t) => (t.label + " " + t.language).toLowerCase().includes(lang)) : -1;
      setSub(pref >= 0 ? pref : 0);
    } else setSub(-1);
    if (!tracks.length) $("#tvpSubsBtn").hidden = true;
    // position, background and size are shared with the PC player (its "gt-subs"),
    // so a change in either player carries over to the other
    let pcSubs = {};
    try { pcSubs = JSON.parse(store.get("gt-subs") || "{}") || {}; } catch (e) { pcSubs = {}; }
    const toPC = (k, x) => { pcSubs[k] = x; store.set("gt-subs", JSON.stringify(pcSubs)); };
    const fromPC = {
      size: () => { const n = parseInt(pcSubs.size, 10); return n ? String([80, 100, 130, 160].reduce((b, x) => (Math.abs(x - n) < Math.abs(b - n) ? x : b), 100)) : ""; },
      pos: () => ({ bottom: "bottom", raised: "higher", middle: "higher", top: "top" }[pcSubs.pos] || ""),
      bg: () => { if (pcSubs.bg === undefined) return ""; const b = parseFloat(pcSubs.bg) || 0; return b < 0.15 ? "none" : b < 0.7 ? "soft" : "solid"; },
    };
    const setSize = (x, keep) => { tvp.dataset.cue = x; $$("[data-subsize]", tvp).forEach((b) => b.classList.toggle("on", b.dataset.subsize === x)); store.set("gt-tv-subsize", x); if (!keep) toPC("size", x); };
    setSize(store.get("gt-tv-subsize") || fromPC.size() || "100", true);
    const setSubPos = (x, keep) => { tvp.dataset.subpos = x; $$("[data-subpos]", tvp).forEach((b) => b.classList.toggle("on", b.dataset.subpos === x)); store.set("gt-tv-subpos", x); if (!keep) toPC("pos", { higher: "raised" }[x] || x); placeCues(); };
    setSubPos(store.get("gt-tv-subpos") || fromPC.pos() || "bottom", true);
    const setSubBg = (x, keep) => { tvp.dataset.cuebg = x; $$("[data-subbg]", tvp).forEach((b) => b.classList.toggle("on", b.dataset.subbg === x)); store.set("gt-tv-subbg", x); if (!keep) toPC("bg", { none: "0", soft: "0.45", solid: "0.9" }[x]); };
    setSubBg(store.get("gt-tv-subbg") || fromPC.bg() || "soft", true);
    // volume, remembered on this device
    const volOut = $("#tvpVolOut"), volLabel = $("#tvpVolLabel"), volBar = $("#tvpVolBar"), muteBtn = $("#tvpMuteBtn");
    const paintVol = () => {
      const pct = Math.round(level() * 100);
      volOut.textContent = v.muted ? T("Muted") : pct + "%"; volLabel.textContent = v.muted ? T("Muted") : pct + "%";
      volBar.style.width = pct / 2 + "%"; volBar.classList.toggle("boosted", pct > 100); tvp.classList.toggle("muted", v.muted || pct === 0);
      muteBtn.textContent = v.muted ? T("Sound on") : T("Mute"); muteBtn.classList.toggle("on", v.muted);
    };
    // past 100% (up to 200%) the sound goes through a Web Audio gain, made on
    // first use; the boost isn't remembered, so the player never opens louder than 100%
    let actx = null, gain = null;
    const boostOK = () => {
      if (gain) return true;
      try { actx = new (window.AudioContext || window.webkitAudioContext)(); gain = actx.createGain(); actx.createMediaElementSource(v).connect(gain).connect(actx.destination); return true; } catch (e) { return false; }
    };
    const level = () => (v.muted ? 0 : v.volume * (gain ? gain.gain.value : 1));
    const setVol = (x) => {
      x = Math.min(2, Math.max(0, Math.round(x * 10) / 10));
      if (x > 1 && !boostOK()) x = 1;
      if (gain) gain.gain.value = Math.max(1, x);
      if (actx && actx.state === "suspended") actx.resume().catch(() => {});
      v.volume = Math.min(1, x); if (v.volume > 0) v.muted = false;
      store.set("gt-tv-vol", String(v.volume)); paintVol();
    };
    { const sv = parseFloat(store.get("gt-tv-vol")); if (sv >= 0 && sv <= 1) v.volume = sv; }
    v.addEventListener("volumechange", paintVol);
    paintVol();
    $$("[data-vol]", tvp).forEach((b) => b.addEventListener("click", () => {
      const d = b.dataset.vol;
      if (d === "mute") { v.muted = !v.muted; paintVol(); }
      else if (b.closest(".tvp-vol")) setVol(level() + parseFloat(d));
      else setVol(parseFloat(d));
      showFlash(v.muted ? T("Muted") : Math.round(level() * 100) + "%");
    }));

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
      const tg = e.target.closest("[data-toggle]");
      if (tg) {
        // "Skip intros on their own" / "Next episode on its own": saved for the account
        const on = tg.getAttribute("aria-pressed") !== "true", k = tg.dataset.toggle;
        tg.setAttribute("aria-pressed", String(on)); tg.classList.toggle("on", on);
        const ds = k === "auto-skip" ? "autoSkip" : "autoNext";
        if (on) tvp.dataset[ds] = "1"; else delete tvp.dataset[ds];
        if (k === "auto-next") { if (on) stayed = false; else { clearInterval(countT); countT = 0; } }
        post(`/settings/player-${k}`, { on: on ? "1" : "" }).then(() => showFlash(on ? T("On") : T("Off"))).catch((err) => toast(err.message));
        return;
      }
      const b = e.target.closest("[data-p], [data-sub], [data-subsize], [data-subpos], [data-subbg], [data-speed], [data-fit], [data-same-time]");
      if (!b) return;
      if (b.dataset.sameTime !== undefined) { e.preventDefault(); location.href = b.getAttribute("href") + "&t=" + Math.floor(v.currentTime); return; }
      if (b.dataset.sub !== undefined) setSub(+b.dataset.sub, true);
      else if (b.dataset.subsize) { setSize(b.dataset.subsize); return; }
      else if (b.dataset.subpos) { setSubPos(b.dataset.subpos); return; }
      else if (b.dataset.subbg) { setSubBg(b.dataset.subbg); return; }
      else if (b.dataset.speed) setSpeed(b.dataset.speed);
      else if (b.dataset.fit) setFit(b.dataset.fit);
      else {
        const p = b.dataset.p;
        if (p === "play") toggle();
        else if (p === "back") jump(-10);
        else if (p === "fwd") jump(10);
        else if (p === "full") toggleFull();
        else if (p === "stay") stay();
        else if (p === "hide") { sleep(true); showFlash(T("Any button brings the controls back")); return; }
        else if (p === "noskip") { dontSkip(); return; }
        else if (p === "skip") window.gtTvSkip();
        wake();
        return;
      }
      $(".tvp-panel[open]")?.close();
    });
    ["mousemove", "pointerdown"].forEach((ev) => document.addEventListener(ev, () => wake()));

    playerHook = (k) => {
      if (wantSound) { soundOn(); if (k === "enter" || k === "play") return true; }
      if (tvp.classList.contains("paused-idle")) { tvp.classList.remove("paused-idle"); wake(playBtn); return true; }
      // a counting skip button: Back stops the count
      if (skipCount && k === "back") { dontSkip(); return true; }
      // left / right go between Cancel and Skip while it counts
      if (skipCount && noSkip && !panelOpen()) {
        const at = document.activeElement;
        if (k === "enter" && at === noSkip) { dontSkip(); return true; }
        if (k === "left" && at === skipBtn) { noSkip.focus({ preventScroll: true }); return true; }
        if (k === "right" && at === noSkip) { skipBtn.focus({ preventScroll: true }); return true; }
      }
      // Skip intro on screen: OK / A skips, even with the controls hidden
      if (skipBtn && !skipBtn.hidden && k === "enter" && !panelOpen() && (!isAwake() || document.activeElement === skipBtn)) { window.gtTvSkip(); return true; }
      if (upNext && !upNext.hidden) { if (k === "back") { stay(); return true; } return false; }
      if (panelOpen()) return false; // move inside the panel; back closes it
      switch (k) {
        case "play": toggle(); wake(); return true;
        case "ffwd": jump(30); if (isAwake()) wake(); return true;
        case "rew": jump(-30); if (isAwake()) wake(); return true;
        case "fwd10": jump(10); if (isAwake()) wake(); return true;
        case "back10": jump(-10); if (isAwake()) wake(); return true;
        case "full": toggleFull(); return true;
        case "subs": if (tracks.length) setSub(subIdx + 1 >= tracks.length ? -1 : subIdx + 1, true); wake(); return true;
        case "next": { const n = $("#tvpNext"); if (n) location.href = n.href; return true; }
        case "prev": { const pv = $('a[aria-label="Previous episode"]', tvp); if (pv) location.href = pv.href; return true; }
        case "back": leave(); return true;
      }
      if (!isAwake()) {
        if (k === "left" || k === "right") { jump(k === "left" ? -5 : 5); return true; } // only the +5 / −5 in the middle
        if (k === "enter") { toggle(); wake(); return true; }
        wake(document.activeElement && document.activeElement !== document.body ? document.activeElement : playBtn);
        return true;
      }
      if (document.activeElement === seek && (k === "left" || k === "right")) { jump(k === "left" ? -5 : 5); wake(); stripAt(v.currentTime); return true; }
      // Down from the lowest row (nothing below it): hide the controls
      if (k === "down" && !panelOpen() && document.activeElement && document.activeElement.closest(".tvp-row")) { sleep(true); return true; }
      wake();
      return false;
    };
  }

  // ---------- details: your own video behind the page, muted until asked ----------
  const bgv = $(".tv-bg-video"), bgBtn = $("[data-bg-sound]");
  if (bgv) {
    // past the opening, so it shows the show rather than its intro
    bgv.addEventListener("loadedmetadata", () => { if (isFinite(bgv.duration) && bgv.duration > 120) bgv.currentTime = Math.min(bgv.duration * 0.15, 300); }, { once: true });
    bgv.addEventListener("playing", () => bgv.closest(".tv-hero-bg")?.classList.add("has-video"));
    bgv.play().catch(() => {});
    if (bgBtn) {
      const paintBg = () => { const on = !bgv.muted; bgBtn.classList.toggle("on", on); bgBtn.setAttribute("aria-pressed", String(on)); $("[data-l]", bgBtn).textContent = on ? T("Sound on") : T("Sound off"); };
      bgBtn.addEventListener("click", () => {
        bgv.muted = !bgv.muted;
        if (!bgv.muted) bgv.play().catch(() => { bgv.muted = true; paintBg(); });
        paintBg();
      });
      paintBg();
    }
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
      if (fav) { fav.classList.toggle("on", !!j.favorite); fav.setAttribute("aria-pressed", !!j.favorite); $("[data-fav-label]", fav).textContent = j.favorite ? T("Favourite") : T("Add to favourites"); }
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
        if (b.dataset.q === "status") { toast(T("Moved to %s", j.status_text || b.textContent.trim())); sound("tv-watched"); }
        else if (b.dataset.q === "score_step") { sound("tv-rate"); toast(j.score_display ? T("Score: %s", j.score_display) : T("Score cleared")); }
        else if (b.dataset.q === "favorite") toast(j.favorite ? T("Added to favourites") : T("Removed from favourites"));
        else if (j.total) toast(T("%s of %s", j.progress, j.total));
      } catch (err) { sound("tv-error"); toast(err.message); }
    });
    $$("[data-open]", det).forEach((b) => b.addEventListener("click", async () => {
      try { await post(`/entry/${b.dataset.open}/open`, {}); toast(T("Opening…")); } catch (err) { toast(err.message); }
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

// ---------- TV search: an on-screen keyboard, results as you type ----------
(() => {
  const inp = document.getElementById("tvQ"), kb = document.querySelector(".tv-kb"), out = document.getElementById("tvResults");
  if (!inp || !kb || !out) return;
  let t = 0, seq = 0;
  const run = () => {
    clearTimeout(t);
    t = setTimeout(async () => {
      const q = inp.value.trim(), my = ++seq;
      const url = "/tv/search" + (q ? "?q=" + encodeURIComponent(q) : "");
      history.replaceState(null, "", url);
      if (!q) { out.innerHTML = ""; return; }
      try {
        const html = await fetch(url, { credentials: "same-origin" }).then((r) => r.text());
        if (my !== seq) return;
        const doc = new DOMParser().parseFromString(html, "text/html");
        const fresh = doc.getElementById("tvResults");
        if (fresh) out.replaceChildren(...Array.from(fresh.childNodes).map((n) => document.importNode(n, true)));
      } catch (e) { /* keep the last results */ }
    }, 350);
  };
  kb.addEventListener("click", (e) => {
    const b = e.target.closest("[data-key]");
    if (!b) return;
    const k = b.dataset.key;
    if (k === "back") inp.value = inp.value.slice(0, -1);
    else if (k === "clear") inp.value = "";
    else inp.value += k;
    run();
  });
  inp.addEventListener("input", run);
})();

// ---------- TV hover card: rest on a title (mouse, remote or controller) ----------
// After a second on the same title a glass card shows what it is, and plays
// your own file (with sound) or its trailer. The trailer is YouTube's own player,
// shown whole with nothing on top of it (YouTube's rules).
(() => {
  let timer = 0, card = null, over = null;
  const cache = new Map();
  const hide = () => { clearTimeout(timer); if (card) { card.querySelector("video")?.pause(); card.remove(); card = null; } };
  const ytOK = (u) => /^https:\/\/www\.youtube(-nocookie)?\.com\/embed\/[\w-]+$/.test(u || "");
  const show = async (tile) => {
    hide();
    const id = tile.dataset.id;
    let d = id ? cache.get(id) : null;
    if (id && !d) {
      try { d = await fetch(`/entry/${encodeURIComponent(id)}/preview`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)); } catch (e) { d = null; }
      if (d) cache.set(id, d);
    }
    if (over !== tile) return;
    card = document.createElement("div");
    card.className = "tv-hovercard"; card.setAttribute("role", "tooltip");
    // what plays: your own file first, else the trailer
    if (d && /^\/media\/\d+\/\d+$/.test(d.local || "")) {
      const v = document.createElement("video");
      v.className = "hc-video"; v.src = d.local; v.loop = true; v.playsInline = true; v.preload = "metadata";
      // with sound, at the player's volume; muted when the browser won't allow sound yet
      let tvVol = 0.5; try { const x = parseFloat(localStorage.getItem("gt-tv-vol")); if (x >= 0 && x <= 1) tvVol = x; } catch (e) { /* private mode */ }
      v.volume = tvVol;
      v.addEventListener("loadeddata", () => { v.play().catch(() => { v.muted = true; v.play().catch(() => {}); }); }, { once: true });
      v.addEventListener("loadedmetadata", () => { if (isFinite(v.duration) && v.duration > 120) v.currentTime = Math.min(v.duration * 0.15, 300); }, { once: true });
      card.append(v);
    } else if (d && ytOK(d.trailer)) {
      // YouTube's terms: hovering or focusing may not start a video, so it waits for a click / OK
      const b = document.createElement("button");
      b.type = "button"; b.className = "hc-video hc-play"; b.setAttribute("aria-label", T("Play the trailer (YouTube)"));
      b.innerHTML = `<span class="hp-play-ico"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 5.5 19 12 8 18.5z" fill="currentColor"/></svg></span>`;
      b.addEventListener("click", (e) => {
        e.preventDefault(); e.stopPropagation();
        const f = document.createElement("iframe");
        f.className = "hc-video"; f.title = T("Trailer"); f.allow = "autoplay; encrypted-media; fullscreen"; f.allowFullscreen = true; f.referrerPolicy = "strict-origin";
        const vid = d.trailer.split("/").pop();
        f.src = `${d.trailer}?autoplay=1&playsinline=1&rel=0&controls=1&loop=1&playlist=${encodeURIComponent(vid)}`;
        b.replaceWith(f);
      });
      card.append(b);
    }
    const add = (tag, cls, txt) => { if (!txt) return; const el = document.createElement(tag); el.className = cls; el.textContent = txt; card.append(el); };
    add("small", "hc-meta", tile.dataset.meta);
    add("b", "hc-title", tile.dataset.title);
    add("span", "hc-status", tile.dataset.status);
    add("p", "hc-desc", tile.dataset.desc);
    document.body.append(card);
    const place = () => {
      if (!card) return;
      const r = tile.getBoundingClientRect(), w = card.offsetWidth, h = card.offsetHeight;
      let x = r.right + 16;
      if (x + w > innerWidth - 16) x = r.left - w - 16;
      x = Math.min(Math.max(16, x), innerWidth - w - 16);
      const y = Math.min(Math.max(16, r.top + r.height / 2 - h / 2), innerHeight - h - 16);
      card.style.left = x + "px"; card.style.top = y + "px";
    };
    place(); card.querySelector(".hc-video")?.addEventListener("loadeddata", place);
  };
  const rest = (tile) => {
    if (tile === over) return;
    over = tile; hide();
    if (tile) timer = setTimeout(() => { if (over === tile) show(tile); }, 1000);
  };
  if (matchMedia("(hover: hover)").matches) document.addEventListener("mouseover", (e) => rest(e.target.closest(".tv-tile")));
  document.addEventListener("focusin", (e) => rest(e.target.closest(".tv-tile")));
  document.addEventListener("focusout", (e) => { if (e.target.closest(".tv-tile") === over && !e.relatedTarget?.closest?.(".tv-tile")) { over = null; hide(); } });
  ["scroll", "mousedown"].forEach((ev) => window.addEventListener(ev, () => { over = null; hide(); }, { passive: true, capture: true }));
  window.addEventListener("pagehide", hide);
})();

// ---------- full screen ----------
// TV view asks for full screen when you switch to it. Browsers end full screen
// whenever the page changes and only allow it again after a key or a click on
// the new page, so each TV page goes back to full screen on your first press.
// Leaving full screen yourself (Esc, F11) turns it off until you switch again.
(() => {
  const root = document.documentElement;
  if (!root.requestFullscreen) return;
  try { if (window.parent !== window && window.parent.document.querySelector(".tv-shell")) return; } catch (e) { /* not ours */ } // the frame is already full screen
  let want = false;
  try { want = localStorage.getItem("gt-tv-fs") !== "0"; } catch (e) { /* private mode */ }
  let leaving = false;
  window.addEventListener("pagehide", () => { leaving = true; });
  const enter = (e) => {
    if (!want || document.fullscreenElement || (e && e.key === "Escape")) return;
    root.requestFullscreen({ navigationUI: "hide" }).catch(() => {});
  };
  ["keydown", "pointerdown"].forEach((ev) => document.addEventListener(ev, enter, { capture: true }));
  document.addEventListener("fullscreenchange", () => {
    if (document.fullscreenElement || leaving) return;
    // out of full screen while the page stays: you left it on purpose
    setTimeout(() => { if (!leaving && !document.fullscreenElement) { want = false; try { localStorage.setItem("gt-tv-fs", "0"); } catch (e) { /* private mode */ } } }, 300);
  });
})();
