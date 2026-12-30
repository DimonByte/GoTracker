// GoTracker UI behaviour (no framework, no external requests)
// The icon set and its drawer, for the blocks after the main one too (the
// command palette and others); the main block fills them in.
var ICONS = {}, svgIcon = (name) => (window.gtSvg ? window.gtSvg(name) : "");
(function () {
  "use strict";
  const csrf = document.body.dataset.csrf || "";
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => Array.from(el.querySelectorAll(s));
  // Text first: heavy things (videos, trailers, background pictures) start
  // only once the page has been drawn, so its words never wait for them.
  window.gtAfterPaint = (fn) => {
    const idle = () => (window.requestIdleCallback ? requestIdleCallback(fn, { timeout: 900 }) : setTimeout(fn, 50));
    requestAnimationFrame(() => requestAnimationFrame(idle));
  };
  // background pictures marked data-late-bg fade in after the page is drawn
  window.gtAfterPaint(() => document.querySelectorAll("[data-late-bg]").forEach((el) => {
    const u = el.dataset.lateBg;
    if (!u) { el.removeAttribute("data-late-bg"); return; }
    const im = new Image();
    im.decoding = "async";
    im.onload = im.onerror = () => { el.style.backgroundImage = `url("${u.replace(/"/g, "%22")}")`; el.removeAttribute("data-late-bg"); };
    im.src = u;
  }));
  // a few of GoTracker's icons (funcs.go) for buttons drawn here, so no emoji stands in for them
  const ICONS = {
    volume: '<path d="M11 5 6 9H2v6h4l5 4z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a10 10 0 0 1 0 14"/>',
    "volume-low": '<path d="M11 5 6 9H2v6h4l5 4z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/>',
    "volume-x": '<path d="M11 5 6 9H2v6h4l5 4z"/><path d="m22 9-6 6M16 9l6 6"/>',
    play: '<path d="m6 3 14 9-14 9z"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
  };
  // the rest of the set the scripts draw with comes from the page (funcs.go → jsIcons)
  // GoTracker's own icon drawings, set by the page (window.gtIconSet)
  Object.assign(ICONS, window.gtIconSet || {});
  const svgIcon = (name) => `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ""}</svg>`;
  window.gtSvg = svgIcon;
  window.ICONS = ICONS; // the outer ICONS, for the blocks after this one
  // animations off: GoTracker's own switch, or the system's reduced motion unless the
  // user ticked "show animations anyway" (design kit §8); scrolls jump instead of glide
  window.gtMotionOff = () => { const b = document.body.classList; return b.contains("no-anim") || (matchMedia("(prefers-reduced-motion: reduce)").matches && !b.contains("force-motion")); };
  window.gtSmooth = () => (window.gtMotionOff() ? "auto" : "smooth");
  // leaving for an entry page from its cover: name that cover so it grows into the
  // entry's cover (see base.html); any other page change skips the transition
  let vtLink = null, tabGo = "", ownBack = false;
  window.gtOwnBack = () => { ownBack = true; };
  const unnameCovers = () => document.querySelectorAll('[style*="view-transition-name"]').forEach((i) => { if (i.style.viewTransitionName === "gt-cover") i.style.viewTransitionName = ""; });
  addEventListener("pageshow", (e) => { if (e.persisted) unnameCovers(); });
  document.addEventListener("click", (e) => { vtLink = e.target.closest && e.target.closest("a.poster, a.th-link"); }, true);
  addEventListener("pageswap", (e) => {
    if (!e.viewTransition) return;
    { const q = () => {}; e.viewTransition.ready?.catch(q); e.viewTransition.finished?.catch(q); e.viewTransition.updateCallbackDone?.catch(q); } // a skipped one rejects these
    let to = "", href = "";
    // the address can be hidden from the page being left (no-referrer): then the link clicked says it
    try { const u = new URL(e.activation?.entry?.url || vtLink?.href || ""); to = u.pathname; href = u.href; } catch (_) {}
    // Back and Forward, the browser's or the mouse's too: this page slides out while the other slides in (base.html, app.css)
    const own = ownBack; ownBack = false;
    if (e.activation?.navigationType === "traverse") {
      if (pageStill() || (document.body.classList.contains("no-anim-back") && !own)) { e.viewTransition.skipTransition(); return; }
      sessionStorage.setItem("gt-navvt", String(Date.now()));
      document.documentElement.classList.add("gt-swap");
      return;
    }
    // another tab of the same page: the new content fades in over the old, and nothing else seems to move
    if (tabGo && !pageStill() && (!href || href === tabGo)) {
      sessionStorage.setItem("gt-tabvt", String(Date.now()));
      // the slide goes on in the new page from exactly here, not from where the clock says it should be
      try {
        const st = JSON.parse(sessionStorage.getItem("gt-tab") || "null"), ink = document.querySelector(".tab-ink");
        if (st) {
          st.left = ink ? Math.max(120, TAB_MS - (Date.now() - st.at)) : 0; st.at = Date.now();
          if (ink) { st.fr = placeIn(ink.parentElement, ink); ink.style.visibility = "hidden"; }
          sessionStorage.setItem("gt-tab", JSON.stringify(st));
        }
      } catch (_) {}
      return;
    }
    const img = vtLink && vtLink.querySelector(".poster > img, img.th-cover"); // covers only: a wide picture would stretch into a tall one
    if (pageStill() || !img || !/^\/entry\/\d+$/.test(to) || vtLink.pathname !== to) { e.viewTransition.skipTransition(); return; }
    unnameCovers(); // Back brings this page back as it was left, with the last cover still named: two of them cancel the animation
    img.style.viewTransitionName = "gt-cover";
    const r = img.getBoundingClientRect(); // where the cover starts from (base.html moves it with a transform only)
    sessionStorage.setItem("gt-vt", JSON.stringify({ x: r.left, y: r.top, w: r.width, h: r.height }));
  });
  // where you've been in this tab, by place in its history, for the Back button.
  // The browser can't say it: GoTracker sends no referrer, and that hides the addresses here too
  {
    let at = window.navigation?.currentEntry?.index ?? -1;
    const key = "gt-trail" + (window.top === window ? "" : "-frame");
    let trail = [];
    try { trail = JSON.parse(sessionStorage.getItem(key) || "[]"); } catch (_) {}
    if (!Array.isArray(trail)) trail = [];
    if (at >= 0 && at < 500) { trail[at] = location.pathname; trail.length = at + 1; try { sessionStorage.setItem(key, JSON.stringify(trail)); } catch (_) {} }
    // a library tab adds a step without loading a page
    window.gtTrailAdd = () => {
      at = window.navigation?.currentEntry?.index ?? -1;
      if (at >= 0 && at < 500) { trail[at] = location.pathname; trail.length = at + 1; try { sessionStorage.setItem(key, JSON.stringify(trail)); } catch (_) {} }
    };
    const came = sessionStorage.getItem("gt-prev") || "";
    addEventListener("pagehide", () => { try { sessionStorage.setItem("gt-prev", location.pathname); } catch (_) {} });
    // how many steps back the page before this one is (saving a form adds steps
    // of this same page: they are skipped); 0 when there is none in GoTracker
    window.gtStepsBack = () => {
      for (let i = at - 1; i >= 0; i--) if (trail[i] && trail[i] !== location.pathname && !/^\/(login|setup|unlock)/.test(trail[i])) return at - i;
      return came && came !== location.pathname && !/^\/(login|setup|unlock)/.test(came) && history.length > 1 ? 1 : 0;
    };
  }

  // ---------- tab rows: the selection slides to the tab you pick ----------
  // The same movement as the sidebar's. On one page (entry, Settings, Admin…)
  // the tab's code calls gtTabMove; a tab that opens another page starts the
  // slide at the click, and the new page carries on from the same point.
  function pageStill() { return window.gtMotionOff() || document.body.classList.contains("no-anim-page"); }
  const TAB_MS = 240, TAB_ON = "a.active, a.on, button.on, button.active";
  const lookOf = (el) => { const c = getComputedStyle(el); return { background: c.backgroundColor, backgroundImage: c.backgroundImage, boxShadow: c.boxShadow, borderRadius: c.borderRadius, borderBottom: c.borderBottomWidth === "0px" ? "0" : `${c.borderBottomWidth} solid ${c.borderBottomColor}` }; };
  const placeIn = (nav, el) => { const n = nav.getBoundingClientRect(), r = el.getBoundingClientRect(); return { x: r.left - n.left + nav.scrollLeft - nav.clientLeft, y: r.top - n.top + nav.scrollTop - nav.clientTop, w: r.width, h: r.height }; };
  const tabSlide = (nav, fr, look, to, done, ms = TAB_MS) => {
    if (!to || !to.offsetParent || done >= ms) return;
    nav.querySelector(":scope > .tab-ink")?.remove();
    const tr = placeIn(nav, to), ink = document.createElement("i");
    ink.className = "tab-ink"; ink.setAttribute("aria-hidden", "true");
    Object.assign(ink.style, { left: "0", top: "0", width: tr.w + "px", height: tr.h + "px" }, look);
    if (getComputedStyle(nav).position === "static") nav.style.position = "relative";
    nav.classList.add("tab-moving"); to.classList.add("tab-to");
    nav.prepend(ink);
    // a transform alone: the browser plays that by itself, so it stays smooth while a long list is being laid out
    const an = ink.animate([{ transform: `translate(${fr.x}px, ${fr.y}px) scale(${fr.w / tr.w || 1}, ${fr.h / tr.h || 1})` }, { transform: `translate(${tr.x}px, ${tr.y}px)` }],
      { duration: ms, delay: -done, easing: "cubic-bezier(.3,.7,.2,1)", fill: "both" });
    let ended = false;
    const end = () => {
      if (ended) return; ended = true;
      to.style.transition = "none"; to.classList.remove("tab-to"); void to.offsetWidth; // its own colour is there at once, not faded in
      ink.remove(); if (!nav.querySelector(":scope > .tab-ink")) nav.classList.remove("tab-moving");
      requestAnimationFrame(() => { to.style.transition = ""; });
    };
    an.finished.then(end, end); setTimeout(end, ms + 300);
  };
  // gtTabMove(nav, change): change() moves the "active" class; the selection slides there
  window.gtTabMove = (nav, change) => {
    const from = nav && nav.querySelector(TAB_ON);
    if (!from || window.gtMotionOff() || !from.offsetParent) { change(); return; }
    const fr = placeIn(nav, from), look = lookOf(from);
    change();
    const to = nav.querySelector(TAB_ON);
    if (to && to !== from) tabSlide(nav, fr, look, to, 0);
  };
  // what the tab opened fades in
  window.gtPaneIn = (el) => { if (!el || pageStill()) return; el.classList.remove("pane-in"); void el.offsetWidth; el.classList.add("pane-in"); el.addEventListener("animationend", () => el.classList.remove("pane-in"), { once: true }); };
  const TABNAV = "nav.tabs, nav.seg, .seg, .lib-quick, .lang-tabs", navKey = (n) => n.className.replace(/\s*\b(tab-moving|over|at-end|clipped)\b/g, "").trim();
  // finish a slide the page before started
  try {
    const st = JSON.parse(sessionStorage.getItem("gt-tab") || "null");
    sessionStorage.removeItem("gt-tab");
    if (st && Date.now() - st.at < 8000) {
      const nav = $$(TABNAV).find((n) => navKey(n) === st.nav);
      if (nav && st.y > 0 && scrollY === 0) { if ("scrollRestoration" in history) history.scrollRestoration = "manual"; scrollTo(0, st.y); }
      if (nav && !window.gtMotionOff()) {
        if (st.left === undefined) tabSlide(nav, st.fr, st.look, nav.querySelector(TAB_ON), Date.now() - st.at);
        else if (st.left) tabSlide(nav, st.fr, st.look, nav.querySelector(TAB_ON), 0, st.left);
      }
    }
  } catch (_) {}
  window.addEventListener("click", (e) => {
    tabGo = "";
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = e.target.closest?.("a[href]"), nav = a?.closest(TABNAV);
    if (!nav || a.target === "_blank" || a.hasAttribute("download") || a.origin !== location.origin) return;
    if (a.pathname === location.pathname && a.search === location.search) return; // this tab, or a place on this page
    const from = nav.querySelector(TAB_ON), stuck = !!nav.closest(".stuck-tabs");
    if (!from || from === a) return;
    if (nav.classList.contains("status-tabs") && window.gtLibGo?.(a.href, a.dataset.tabKey)) { e.preventDefault(); return; } // a library's status tab: into this page
    // only rows that lead to the same kind of page: a library's tabs, not a link that leaves it
    if (a.pathname.split("/")[1] !== location.pathname.split("/")[1]) return;
    tabGo = a.href;
    const on = from.classList.contains("active") ? "active" : "on";
    if (window.gtMotionOff()) { from.classList.remove(on); a.classList.add(on); return; }
    const fr = placeIn(nav, from), look = lookOf(from);
    from.classList.remove(on); a.classList.add(on);
    tabSlide(nav, fr, look, a, 0);
    if (!stuck) try { sessionStorage.setItem("gt-tab", JSON.stringify({ nav: navKey(nav), fr, look, at: Date.now(), y: Math.round(scrollY) })); } catch (_) {}
  });
  // Back / Forward to a page kept in memory reloads it (below), so its row needs no undoing
  // tab rows that don't fit scroll sideways and fade at the edge with more
  const tabFit = (t) => { t.classList.toggle("over", t.scrollWidth > t.clientWidth + 2); t.classList.toggle("at-end", t.scrollLeft + t.clientWidth >= t.scrollWidth - 2); };
  document.addEventListener("DOMContentLoaded", () => document.querySelectorAll(".tabs").forEach((t) => { tabFit(t); t.addEventListener("scroll", () => tabFit(t), { passive: true }); }));
  addEventListener("resize", () => document.querySelectorAll(".tabs").forEach(tabFit));

  // ---------- dates and times in the user's format (Settings → Preferences) ----------
  const MON = [T("Jan"), T("Feb"), T("Mar"), T("Apr"), T("May"), T("Jun"), T("Jul"), T("Aug"), T("Sep"), T("Oct"), T("Nov"), T("Dec")];
  const dateFmt = document.body.dataset.datefmt || "";
  const pad = (n) => String(n).padStart(2, "0");
  function fmtDay(iso) {
    const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso || "");
    if (!m) return iso;
    const [y, mo, d] = [m[1], +m[2], +m[3]];
    switch (dateFmt) {
      case "dmy": return `${d} ${MON[mo - 1]} ${y}`;
      case "iso": return `${y}-${pad(mo)}-${pad(d)}`;
      case "dmy-num": return `${pad(d)}/${pad(mo)}/${y}`;
      case "mdy-num": return `${pad(mo)}/${pad(d)}/${y}`;
      case "dmy-dot": return `${pad(d)}.${pad(mo)}.${y}`;
      default: return `${MON[mo - 1]} ${d}, ${y}`;
    }
  }
  function fmtTime(date) {
    if (document.body.dataset.clock24) return `${pad(date.getHours())}:${pad(date.getMinutes())}`;
    const h = date.getHours() % 12 || 12;
    return `${h}:${pad(date.getMinutes())} ${date.getHours() < 12 ? "AM" : "PM"}`;
  }
  window.gtFmtDay = fmtDay;
  // Edit entry → "Add a copy": once saved, back to "No" (saving again adds no second copy)
  document.addEventListener("submit", (e) => {
    const sel = e.target.querySelector?.("select[name=owned_tpl]");
    if (sel && sel.value) setTimeout(() => { sel.value = ""; }, 0);
  }, true);
  // the sidebar keeps where it was scrolled to when you open another page
  {
    const nav = document.querySelector(".sidebar nav");
    if (nav) {
      const k = "gt-side-scroll";
      const y = parseInt(sessionStorage.getItem(k) || "0", 10);
      if (y > 0) nav.scrollTop = y;
      const save = () => { try { sessionStorage.setItem(k, String(Math.round(nav.scrollTop))); } catch (e) {} };
      let t = 0;
      nav.addEventListener("scroll", () => { clearTimeout(t); t = setTimeout(save, 120); }, { passive: true });
      nav.addEventListener("click", save, true);
      window.addEventListener("pagehide", save);
    }
  }
  // covers: once a picture has arrived, the card is drawn again. Some covers
  // (on Home especially, while the cards fade in) arrived but stayed blank
  // until the mouse passed over them and the browser redrew the card.
  document.addEventListener("load", (e) => {
    const im = e.target;
    if (!(im instanceof HTMLImageElement) || !im.closest(".poster")) return;
    im.style.opacity = "0.999";
    requestAnimationFrame(() => requestAnimationFrame(() => { im.style.opacity = ""; }));
  }, true);
  // every request the page starts can be cancelled when you leave it
  // (requests started after that, like saving where you were, still go out)
  let pageAbort = new AbortController();
  const abortAll = () => { try { pageAbort.abort(); } catch (e) {} pageAbort = new AbortController(); };
  {
    const nativeFetch = window.fetch.bind(window);
    window.fetch = (input, init = {}) => {
      if (init.signal || init.keepalive) return nativeFetch(input, init);
      return nativeFetch(input, { ...init, signal: pageAbort.signal });
    };
  }

  // ---------- the sidebar's selection slides to the button you clicked ----------
  // (Settings → Appearance). The click remembers which button was selected;
  // the next page draws the selection there and slides it to its new place.
  {
    const nav = $(".sidebar nav");
    // the slide itself: a copy of the selection moves from fr to the link; the
    // link gets its selection back at the end. `done` ms of it already played.
    const NAV_MS = 260;
    function navSlide(fr, a, look, done) {
      const tr = a.getBoundingClientRect(), gh = document.createElement("div");
      gh.className = "nav-slide";
      Object.assign(gh.style, { left: fr.l + "px", top: fr.t + "px", width: fr.w + "px", height: fr.h + "px" }, look);
      document.body.appendChild(gh);
      a.classList.add("nav-slide-to");
      const anim = gh.animate([{ transform: "translate(0,0)", width: fr.w + "px" }, { transform: `translate(${tr.left - fr.l}px, ${tr.top - fr.t}px)`, width: tr.width + "px" }],
        { duration: NAV_MS, delay: -Math.min(done, NAV_MS - 1), easing: "cubic-bezier(.3,.7,.2,1)", fill: "forwards" });
      const end = () => { if (!gh.isConnected) return; a.classList.add("active"); a.classList.remove("nav-slide-to"); gh.remove(); };
      anim.finished.then(end, end); setTimeout(end, NAV_MS + 300);
    }
    if (nav) {
      // finish a slide the previous page started
      try {
        const st = JSON.parse(sessionStorage.getItem("gt-nav-slide") || "null");
        sessionStorage.removeItem("gt-nav-slide");
        const done = st ? Date.now() - st.at : 1e9;
        const a = st && $$("a[href]", nav).find((x) => x.getAttribute("href") === st.href);
        if (a && done < NAV_MS && !window.gtMotionOff?.() && a.offsetParent) {
          a.classList.remove("active");
          navSlide(st.fr, a, st.look, done);
        }
      } catch (_) {}
      // the selection moves the moment you click (a slow page still shows where
      // you're going); the next page then draws it in place, without a second slide
      nav.addEventListener("click", (e) => {
        const a = e.target.closest("a[href]");
        const from = $("a.active", nav);
        if (!a || a === from || e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0 || e.defaultPrevented) return;
        if (a.target === "_blank" || a.hasAttribute("download") || !a.getAttribute("href").startsWith("/")) return;
        const bc = document.body.classList;
        const slide = from && bc.contains("anim-nav-slide") && !window.gtMotionOff() && from.offsetParent && a.offsetParent;
        if (slide) {
          const cs = getComputedStyle(from), fr = from.getBoundingClientRect(), tr = a.getBoundingClientRect();
          const look = { background: cs.backgroundColor, backgroundImage: cs.backgroundImage, boxShadow: cs.boxShadow, borderRadius: cs.borderRadius };
          from.classList.remove("active");
          navSlide({ l: fr.left, t: fr.top, w: fr.width, h: fr.height }, a, look, 0);
          // the next page usually arrives mid-slide: it carries on from the same point
          try { sessionStorage.setItem("gt-nav-slide", JSON.stringify({ fr: { l: fr.left, t: fr.top, w: fr.width, h: fr.height }, look, href: a.getAttribute("href"), at: Date.now() })); } catch (_) {}
        } else {
          from?.classList.remove("active");
          a.classList.add("active");
        }
        a.setAttribute("aria-current", "page"); from?.removeAttribute("aria-current");
      });
      // Back / Forward to this page: put the selection back where the page has it
      const keep = $("a.active", nav);
      window.addEventListener("pageshow", (e) => {
        if (!e.persisted || !keep) return;
        $$("a.active", nav).forEach((x) => x !== keep && x.classList.remove("active"));
        keep.classList.add("active");
      });
    }
  }

  // ---------- the activity window in the top bar ----------
  // Always there: a tick when GoTracker is idle, spinning while it fetches
  // metadata or pictures, backs up or checks the database, runs one of your
  // tasks (imports, scans…), or while this page loads things (pictures, the
  // YouTube player…). Click it for the list; possible duplicates show as a
  // warning. Page code can add its own work with gtBusy("label") → end().
  {
    const box = $("#actInd");
    const local = new Map(); // label → count, this page's own work
    window.gtBusy = (label) => {
      local.set(label, (local.get(label) || 0) + 1);
      window.gtActRender?.();
      let ended = false;
      return () => {
        if (ended) return;
        ended = true;
        const n = (local.get(label) || 1) - 1;
        if (n <= 0) local.delete(label); else local.set(label, n);
        window.gtActRender?.();
      };
    };
    if (box) {
      const items = $(".act-items", box), state = $(".act-state", box), warn = $(".act-warn", box);
      const esc = (t) => String(t).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
      const L = {
        metadata: T("Getting details from metadata sites"), pictures: T("Downloading pictures"), backup: T("Backing up the database"),
        check: T("Checking the database"), repair: T("Repairing and optimising the database"), images: T("Cleaning up unused pictures"), restore: T("Restoring a backup"),
      };
      let pending = 0, busyServer = false, pollTimer = 0, last = null, doneTimer = 0;
      // finished tasks stay listed (for this browser session, the last hour)
      const FKEY = "gt-act-done";
      const loadDone = () => { try { return JSON.parse(sessionStorage.getItem(FKEY) || "[]").filter((d) => Date.now() - d.at < 3600e3); } catch (e) { return []; } };
      let finished = loadDone(), running = new Map(); // key → html of what was running
      const noteFinished = (now) => {
        for (const [k, h] of running) if (!now.has(k)) finished.unshift({ h, at: Date.now() });
        running = now;
        finished = finished.slice(0, 8);
        try { sessionStorage.setItem(FKEY, JSON.stringify(finished)); } catch (e) {}
      };
      const ago = (t) => { const m = Math.round((Date.now() - t) / 60000); return m < 1 ? "just now" : T("%s min ago", m); };
      const pageImgs = () => [...document.images].filter((im) => im.src && !im.complete && im.loading !== "lazy" && im.getBoundingClientRect().bottom > 0 && im.getBoundingClientRect().top < innerHeight).length;
      const render = () => {
        const imgs = pageImgs();
        const busy = busyServer || pending > 0 || imgs > 0 || local.size > 0;
        const lines = []; // [icon class, html]
        const now = new Map(); // what's running that's worth remembering once it ends
        if (last) {
          const k = last.kinds || {};
          for (const [kind, n] of Object.entries(k)) {
            const label = L[kind] || kind;
            const extra = kind === "metadata" && last.sites?.length ? ` <span class="muted">· ${esc(last.sites.join(", "))}</span>` : (n > 1 ? ` <span class="muted">· ${n}</span>` : "");
            lines.push(["spin", esc(label) + extra]);
            now.set("k:" + kind, esc(label));
          }
          (last.jobs || []).forEach((j) => {
            lines.push(["spin", `<a href="/jobs/${encodeURIComponent(j.ID)}">${esc(j.Name)}</a>${j.Total ? ` <span class="muted">· ${j.Done}/${j.Total}</span>` : ""}${j.Current ? `<div class="muted small act-sub">${esc(j.Current)}</div>` : ""}`]);
            now.set("j:" + j.ID, `<a href="/jobs/${encodeURIComponent(j.ID)}">${esc(j.Name)}</a>`);
          });
        }
        for (const [label, n] of local) {
          lines.push(["spin", esc(label) + (n > 1 ? ` <span class="muted">· ${n}</span>` : "")]);
          if (!/^Loading /.test(label)) now.set("l:" + label, esc(label));
        }
        noteFinished(now);
        if (pending > 0) lines.push(["spin", `${TH("Loading data for this page")} <span class="muted">· ${pending}</span>`]);
        if (imgs > 0) lines.push(["spin", `${TH("Loading this page's pictures")} <span class="muted">· ${imgs}</span>`]);
        const dups = last?.duplicates || 0;
        if (dups) lines.push(["warn", `<a href="/duplicates">${THN(dups === 1, "%s possible duplicate in your library", "%s possible duplicates in your library", dups)}</a><div class="muted small act-sub">${TH("Merge them, or mark them as not duplicates.")}</div>`]);
        warn.hidden = !dups;
        warn.textContent = dups > 99 ? "99+" : String(dups || "");
        box.classList.toggle("busy", busy);
        if (!busy && box.classList.contains("was-busy")) {
          box.classList.remove("was-busy"); box.classList.add("done");
          clearTimeout(doneTimer); doneTimer = setTimeout(() => box.classList.remove("done"), 1200);
        }
        if (busy) box.classList.add("was-busy");
        state.textContent = busy ? T("Working…") : T("Idle");
        const done = finished.filter((d) => Date.now() - d.at < 3600e3);
        items.innerHTML = (lines.length
          ? lines.map(([ic, h]) => `<div class="act-row ${ic}"><span class="act-ic" aria-hidden="true"></span><div>${h}</div></div>`).join("")
          : `<p class="muted small bell-empty">${TH("Nothing running. Downloads, backups, scans and imports show up here while they run.")}</p>`)
          + (done.length ? `<div class="act-done-head muted small">${TH("Finished")}</div>${done.map((d) => `<div class="act-row ok"><span class="act-ic" aria-hidden="true"></span><div>${d.h} <span class="muted small">· ${ago(d.at)}</span></div></div>`).join("")}` : "");
        box.querySelector("summary").title = busy ? T("GoTracker is working — click to see what") : (dups ? T("%s possible duplicate(s)", dups) : T("Activity: idle"));
      };
      window.gtActRender = render;
      // video players count while they load
      const watchPlayer = (el) => {
        if (el.dataset.gtAct) return;
        let label = "";
        if (el.tagName === "IFRAME") {
          const src = el.getAttribute("src") || "";
          if (/^https:\/\/www\.youtube(-nocookie)?\.com\/embed\//.test(src)) label = T("Loading the YouTube player");
          else if (/^https:\/\/embed\.nicovideo\.jp\//.test(src)) label = T("Loading the Niconico player");
        } else if (el.tagName === "VIDEO" && el.readyState < 2 && (el.currentSrc || el.getAttribute("src") || el.querySelector("source"))) label = T("Loading the video");
        if (!label) return;
        el.dataset.gtAct = "1";
        const end = window.gtBusy(label);
        el.addEventListener(el.tagName === "VIDEO" ? "loadeddata" : "load", end, { once: true });
        el.addEventListener("error", end, { once: true });
        setTimeout(end, 20000);
      };
      new MutationObserver((ms) => {
        for (const m of ms) for (const n of m.addedNodes) {
          if (n.nodeType !== 1) continue;
          if (n.matches("iframe, video")) watchPlayer(n);
          n.querySelectorAll?.("iframe, video").forEach(watchPlayer);
        }
      }).observe(document.documentElement, { childList: true, subtree: true });
      const origFetch = window.fetch;
      const nativeGet = (u) => origFetch(u, { credentials: "same-origin" }).then((r) => r.json());
      const poll = async () => {
        clearTimeout(pollTimer);
        if (!document.hidden) {
          try {
            last = await nativeGet("/activity.json");
            busyServer = (last?.busy || 0) > 0;
          } catch (e) { busyServer = false; }
          render();
        }
        pollTimer = setTimeout(poll, busyServer || pending > 0 || box.open ? 1200 : 8000);
      };
      // the page's own requests count too (not this window's own)
      window.fetch = (input, init) => {
        pending++; render();
        clearTimeout(pollTimer); pollTimer = setTimeout(poll, 400);
        return origFetch(input, init).finally(() => { pending = Math.max(0, pending - 1); render(); });
      };
      document.addEventListener("load", () => render(), true);
      document.addEventListener("visibilitychange", () => { if (!document.hidden) poll(); });
      box.addEventListener("toggle", () => { if (box.open) poll(); });
      document.addEventListener("click", (e) => { if (box.open && !box.contains(e.target)) box.open = false; });
      poll();
    }
  }

  // ---------- library banner: fade to another background every so often ----------
  // (Settings → Appearance → Library banner → "Fade to another background every…")
  {
    const bn = $(".lib-banner");
    if (bn) {
      const list = (bn.dataset.banners || "").split("|").filter(Boolean);
      const every = Math.max(3, +bn.dataset.rotate || 0) * 1000;
      const target = bn.style.opacity || "";
      let i = 0, cur = bn, timer = 0;
      const fadeTo = (url) => {
        const img = new Image();
        img.onload = img.onerror = () => {
          const layer = cur.cloneNode(false);
          layer.removeAttribute("data-banners");
          layer.classList.remove("bn-old");
          layer.style.backgroundImage = `url("${url.replace(/"/g, "%22")}")`;
          layer.style.opacity = "0";
          cur.classList.add("bn-old");
          cur.after(layer);
          const old = cur;
          cur = layer;
          requestAnimationFrame(() => requestAnimationFrame(() => { layer.style.opacity = target; old.style.opacity = "0"; }));
          setTimeout(() => old.remove(), 1800);
          if (list.length > 1) { clearTimeout(timer); timer = setTimeout(next, every); }
        };
        img.src = url;
      };
      const next = () => {
        if (document.hidden) { timer = setTimeout(next, every); return; }
        i = (i + 1) % list.length;
        fadeTo(list[i]);
      };
      window.gtBannerShow = fadeTo; // another tab of the library brings its own background
      if (list.length > 1) timer = setTimeout(next, every);
    }
  }

  // ---------- Admin → Storage: what takes up space ----------
  {
    const box = $("[data-storage-box]");
    if (box) {
      // one colour per part, always in the same order
      const colors = ["#5b8def", "#9b6bdf", "#3fb6a8", "#7d8597", "#e0a33b", "#d9658b", "#58a55c", "#c77d3a", "#a0a7b4", "#4aa3c9"];
      const status = $("[data-storage-status]", box), bar = $("[data-storage-bar]", box), rows = $("[data-storage-rows]", box), gt = $("[data-storage-gt]", box);
      // parts can be left out of the bar (Local files linked to entries is often far
      // bigger than the rest); the choice is kept in this browser
      let lastParts = [];
      const hiddenParts = () => { try { return JSON.parse(localStorage.getItem("gt-stor-hide") || "[]"); } catch (e) { return []; } };
      const paintBar = () => {
        const hide = hiddenParts();
        const shown = lastParts.map((p, i) => ({ p, i })).filter(({ p }) => !hide.includes(p.Key) && p.Bytes > 0);
        const total = shown.reduce((a, { p }) => a + p.Bytes, 0) || 1;
        bar.replaceChildren(...shown.map(({ p, i }) => {
          const seg = document.createElement("span");
          const pct = Math.round(p.Bytes * 100 / total);
          seg.style.flexGrow = String(p.Bytes); seg.style.background = colors[i % colors.length];
          seg.title = `${p.Label}: ${p.Size} (${pct}%)`;
          const t = document.createElement("em"); t.textContent = `${p.Label} · ${p.Size}`; seg.append(t);
          return seg;
        }));
        const n = lastParts.filter((p) => hide.includes(p.Key)).length; // empty parts just have no segment
        let note = box.querySelector(".stor-hidden-note");
        if (!note) { note = document.createElement("p"); note.className = "muted small stor-hidden-note"; bar.after(note); }
        note.textContent = n ? TN(n > 1, "%s parts left out of the bar (the eye in the table shows them again).", "%s part left out of the bar (the eye in the table shows it again).", n) : "";
        note.hidden = !n;
      };
      const paintEyes = () => {
        const hide = hiddenParts();
        $$("[data-stor-hide]", rows).forEach((b) => {
          const off = hide.includes(b.dataset.storHide);
          b.innerHTML = svgIcon(off ? "eye-off" : "eye");
          b.title = off ? T("Left out of the bar: show it") : T("Leave out of the bar");
          b.setAttribute("aria-label", b.title); b.setAttribute("aria-pressed", off ? "true" : "false");
          b.closest("tr").classList.toggle("stor-off", off);
        });
      };
      rows.addEventListener("click", (e) => {
        const b = e.target.closest("[data-stor-hide]");
        if (!b) return;
        const k = b.dataset.storHide, hide = hiddenParts();
        const next = hide.includes(k) ? hide.filter((x) => x !== k) : [...hide, k];
        try { localStorage.setItem("gt-stor-hide", JSON.stringify(next)); } catch (err) {}
        paintBar(); paintEyes();
      });
      const load = async (fresh) => {
        status.hidden = false; status.textContent = T("Measuring… (counting files can take a few seconds)");
        try {
          const j = await fetch("/admin/storage.json" + (fresh ? "?fresh=1" : ""), { credentials: "same-origin" }).then((r) => r.json());
          const parts = j.parts || [];
          lastParts = parts;
          paintBar();
          rows.replaceChildren(...parts.map((p, i) => {
            const tr = document.createElement("tr");
            const tick = p.Clear ? `<input type="checkbox" name="clear" value="${escapeHTML(p.Clear)}" aria-label="${TH("Clear %s", escapeHTML(p.Label))}">` : "";
            tr.className = "stor-row";
            tr.innerHTML = `<td class="stor-tick">${tick}</td><td><button type="button" class="stor-open" data-stor-open="${escapeHTML(p.Key)}" aria-expanded="false" title="${TH("See what in it takes the most space")}"><span class="stor-caret">▸</span><span class="stor-key" style="background:${colors[i % colors.length]}"></span>${escapeHTML(p.Label)}</button></td><td class="num">${escapeHTML(p.Size)}${p.Partial ? " +" : ""}</td><td class="num">${p.Files ? p.Files.toLocaleString() : "–"}</td><td class="muted small">${escapeHTML(p.Note)}${p.Partial ? ` ${TH("(still counting: there are more)")}` : ""}</td><td class="stor-eye"><button type="button" class="icon-btn" data-stor-hide="${escapeHTML(p.Key)}"></button></td>`;
            return tr;
          }));
          gt.textContent = j.gotracker;
          paintEyes();
          status.hidden = true;
        } catch (e) { status.textContent = T("Couldn't measure the storage just now."); }
      };
      // open a part: its biggest items, each with its own button
      rows.addEventListener("click", async (e) => {
        const b = e.target.closest("[data-stor-open]");
        if (b) {
          const tr = b.closest("tr");
          const next = tr.nextElementSibling;
          if (next?.classList.contains("stor-detail")) { next.remove(); b.setAttribute("aria-expanded", "false"); b.classList.remove("open"); return; }
          b.setAttribute("aria-expanded", "true"); b.classList.add("open");
          const row = document.createElement("tr"); row.className = "stor-detail";
          row.innerHTML = `<td></td><td colspan="5"><p class="muted small">${TH("Looking…")}</p></td>`;
          tr.after(row);
          const cell = row.lastElementChild;
          try {
            const j = await fetch(`/admin/storage/detail?key=${encodeURIComponent(b.dataset.storOpen)}`, { credentials: "same-origin" }).then((r) => r.json());
            if (j.error) throw new Error(j.error);
            const items = j.items || [];
            if (!items.length) { cell.innerHTML = `<p class="muted small">${TH("Nothing here.")}</p>`; return; }
            const max = items[0].bytes || 1;
            cell.innerHTML = (j.note ? `<p class="muted small">${escapeHTML(j.note)}</p>` : "")
              + `<table class="table compact stor-items"><tbody>${items.map((it) => `<tr>
                  <td class="stor-item-name">${it.link ? `<a href="${escapeHTML(it.link)}">${escapeHTML(it.label)}</a>` : escapeHTML(it.label)}${it.sub ? `<div class="muted small">${escapeHTML(it.sub)}</div>` : ""}</td>
                  <td class="stor-item-bar"><span style="width:${Math.max(1, Math.round(it.bytes * 100 / max))}%"></span></td>
                  <td class="num">${escapeHTML(it.size)}</td>
                  <td>${it.clear ? `<button type="button" class="btn small ghost" data-stor-clear="${escapeHTML(b.dataset.storOpen)}" data-id="${escapeHTML(it.id)}" data-label="${escapeHTML(it.label)}">${escapeHTML(it.clear)}</button>` : ""}</td></tr>`).join("")}</tbody></table>`
              + (j.total > items.length ? `<p class="muted small">${TH("The biggest %s of %s.", items.length, j.total)}</p>` : "")
              + (j.partial ? `<p class="muted small">${TH("Still counting when it stopped: there are more.")}</p>` : "");
          } catch (err) { cell.innerHTML = `<p class="warn small">${TH("Couldn't look:")} ${escapeHTML(err.message)}</p>`; }
          return;
        }
        const c = e.target.closest("[data-stor-clear]");
        if (!c) return;
        const word = c.textContent.trim().toLowerCase();
        if (!confirm(`${c.textContent.trim()} “${c.dataset.label}”?${c.dataset.storClear === "local" ? ` ${T("Your files aren't deleted, only unlinked.")}` : ""}`)) return;
        c.disabled = true;
        try {
          const j = await post("/admin/storage/clear-item", { key: c.dataset.storClear, id: c.dataset.id });
          const tr = c.closest("tr");
          tr.classList.add("stor-gone");
          c.replaceWith(Object.assign(document.createElement("span"), { className: "muted small", textContent: j.ok || word + "ed" }));
          toast(j.ok || T("Done"));
        } catch (err) { c.disabled = false; toast(err.message); }
      });
      let started = false;
      const start = () => { if (!started) { started = true; load(false); } };
      // only measured when the tab is opened (walking big folders takes a moment)
      if (location.hash === "#storage") start();
      window.addEventListener("hashchange", () => { if (location.hash === "#storage") start(); });
      new IntersectionObserver((es, io) => { if (es.some((e) => e.isIntersecting)) { io.disconnect(); start(); } }).observe(box);
      $("[data-storage-refresh]")?.addEventListener("click", () => { started = true; load(true); });
    }
  }
  // the marker / screenshot icons (as in the rest of the app, not emoji)
  const MARK_SVG = '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/></svg>';
  const SHOT_SVG = '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-5-5L5 21"/></svg>';

  // ---------- statistics: "Show all" on the short lists ----------
  $$("[data-show-all]").forEach((b) => b.addEventListener("click", () => {
    const list = b.previousElementSibling;
    const open = b.dataset.open === "1";
    $$(".more-row", list).forEach((li) => { li.hidden = open; });
    b.dataset.open = open ? "" : "1";
    if (!b.dataset.label) b.dataset.label = b.textContent;
    b.textContent = open ? b.dataset.label : T("Show fewer");
  }));

  // ---------- "Find similar": drag the priority list, exclude titles ----------
  {
    const form = $("[data-sim-form]");
    if (form) {
      const list = $("[data-sim-prio]", form);
      let drag = null;
      $$("li[draggable]", list).forEach((li) => {
        li.addEventListener("dragstart", (e) => { drag = li; li.classList.add("dragging"); e.dataTransfer.effectAllowed = "move"; });
        li.addEventListener("dragend", () => { li.classList.remove("dragging"); drag = null; });
        li.addEventListener("dragover", (e) => {
          if (!drag || drag === li) return;
          e.preventDefault();
          const r = li.getBoundingClientRect();
          li.parentNode.insertBefore(drag, e.clientY < r.top + r.height / 2 ? li : li.nextSibling);
        });
        $("[data-up]", li)?.addEventListener("click", () => { const p = li.previousElementSibling; if (p) list.insertBefore(li, p); });
        $("[data-down]", li)?.addEventListener("click", () => { const n = li.nextElementSibling; if (n) list.insertBefore(n, li); });
      });
      const pack = () => {
        const items = $$("li[data-v]", list);
        form.elements.sp.value = items.map((li) => li.dataset.v).join("\x1f");
        form.elements.soff.value = items.filter((li) => !$("input", li).checked).map((li) => li.dataset.v).join("\x1f");
      };
      form.addEventListener("submit", pack);
      const go = (mut) => { pack(); mut(); form.requestSubmit ? form.requestSubmit() : form.submit(); };
      $$("[data-sim-exclude]").forEach((b) => b.addEventListener("click", () => go(() => {
        const i = document.createElement("input"); i.type = "hidden"; i.name = "sx_entry"; i.value = b.dataset.simExclude; form.append(i);
      })));
      $$("[data-sim-unexclude]").forEach((a) => a.addEventListener("click", (e) => { e.preventDefault(); go(() => {
        $$('input[name="sx_entry"]', form).forEach((i) => { if (i.value === a.dataset.simUnexclude) i.remove(); });
      }); }));
    }
  }

  // ---------- sidebar: slowly moving, blurred art behind the open library ----------
  if (document.body.dataset.navArt) {
    const a = document.querySelector(".sidebar nav a.active[data-movetype]");
    const key = a && a.dataset.movetype;
    if (key) {
      fetch(`/library/${encodeURIComponent(key)}/art.json`, { credentials: "same-origin" }).then((r) => r.json()).then((list) => {
        if (!Array.isArray(list) || !list.length) return;
        const box = document.createElement("span"); box.className = "nav-art"; box.setAttribute("aria-hidden", "true");
        const track = document.createElement("span"); track.className = "nav-art-track";
        const pics = list.length < 4 ? list.concat(list, list) : list;
        pics.forEach((src) => { const im = new Image(); im.src = src; im.alt = ""; im.loading = "lazy"; im.decoding = "async"; track.append(im); });
        track.style.setProperty("--nav-art-dur", `${Math.max(150, pics.length * 35)}s`); // a slow drift
        box.append(track); a.prepend(box); a.classList.add("has-art");
      }).catch(() => {});
    }
  }

  // ---------- calendar: "+N more" opens the day, a colour legend, arrow keys for months ----------
  if ($(".cal-grid")) {
    $$("[data-cal-more]").forEach((b) => {
      const more = b.textContent;
      b.addEventListener("click", () => { const d = b.closest(".cal-day"); const all = d.classList.toggle("all"); b.textContent = all ? b.dataset.less : more; });
    });
    const legend = $("#calLegend");
    if (legend) {
      const seen = new Map();
      $$(".cal-ev").forEach((a) => { const t = Array.from(a.classList).find((c) => c.startsWith("t-")); if (t && !seen.has(t)) seen.set(t, a.dataset.typeName || t.slice(2)); });
      seen.forEach((name, t) => { const s = document.createElement("span"); const i = document.createElement("i"); i.className = t; s.append(i, name); legend.append(s); });
      legend.hidden = seen.size < 2;
    }
    const d0 = new Date(), today = `${d0.getFullYear()}-${pad(d0.getMonth() + 1)}-${pad(d0.getDate())}`;
    $$(".cal-day[data-date]").forEach((d) => { if (d.dataset.date < today) d.classList.add("past"); });
    document.addEventListener("keydown", (e) => {
      if (e.target.closest("input, textarea, select") || e.ctrlKey || e.metaKey || e.altKey) return;
      if (e.key === "ArrowLeft") $("#calPrev")?.click();
      if (e.key === "ArrowRight") $("#calNext")?.click();
    });
  }

  // ---------- styled subtitles: the colours of .ass / .srt files come as cue classes gt-rrggbb ----------
  {
    const seen = new Set();
    let sheet = null;
    const scan = (track) => {
      const cues = track && track.cues;
      if (!cues) return;
      let add = "";
      for (const c of Array.from(cues)) {
        for (const m of String(c.text || "").matchAll(/<c\.gt-([0-9a-f]{6})>/g)) {
          if (!seen.has(m[1])) { seen.add(m[1]); add += `html:not(.subs-plain) video::cue(.gt-${m[1]}){color:#${m[1]}}`; }
        }
      }
      if (!add) return;
      if (!sheet) { sheet = document.createElement("style"); sheet.id = "gtCueColors"; document.head.append(sheet); }
      sheet.textContent += add;
    };
    document.addEventListener("load", (e) => { if (e.target && e.target.tagName === "TRACK") scan(e.target.track); }, true);
    window.gtCueColors = scan;
  }
  window.gtFmtTime = fmtTime;
  const applyDates = (root) => {
    $$("time[data-d]", root).forEach((t) => { if (dateFmt) t.textContent = fmtDay(t.dataset.d); });
    $$("time[data-dt]", root).forEach((t) => {
      const d = new Date(t.dataset.dt);
      if (!isNaN(d)) t.textContent = (t.dataset.only === "time" ? "" : fmtDay(`${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`) + " ") + fmtTime(d);
    });
  };
  applyDates(document);
  new MutationObserver((ms) => ms.forEach((m) => m.addedNodes.forEach((n) => n.nodeType === 1 && applyDates(n.matches("time") ? n.parentNode || n : n)))).observe(document.body, { childList: true, subtree: true });

  function toast(msg) {
    const t = $("#toast");
    if (!t) return;
    t.textContent = msg;
    t.classList.add("show");
    clearTimeout(t._h);
    t._h = setTimeout(() => t.classList.remove("show"), 2200);
  }
  window.gtToast = toast;

  // ---------- search results ----------
  // Every site is asked at the same time and answers in its own time. "By site"
  // shows each answer as it came; "Together" shows a title once, however many
  // sites know it, with a button per site to choose whose details to add.
  function searchPage() {
    const one = $("#srOne");
    if (!one) return;
    const groups = $$(".search-group[data-src]"), bar = $("#srBar"), status = $("#srStatus"), errs = $("#srErrs"), none = $("#srNone");
    const chip = (key) => $$("[data-site]", bar).find((b) => b.dataset.site === key);
    // titles that say little by themselves: the maker has to match as well
    const byMaker = ["book", "music", "podcast", "fanfic", "course", "theatre"].includes(one.dataset.type);
    const words = $("h1")?.textContent || "";
    const norm = (s) => s.toLowerCase().replace(/&/g, "and").replace(/[\u0000-\u007f]/g, (c) => (/[a-z0-9]/.test(c) ? c : "")).replace(/^the/, "");
    const asked = norm(words.replace(/[“”]/g, ""));
    let items = [], site = "", settled = false, left = groups.length, waiting = new Set(groups.map((g) => g.dataset.name));

    const makers = (s) => s.split(/[^\p{L}\p{N}]+/u).filter((w) => w.length > 2);
    const same = (it, c) => {
      if (it.cards.some((x) => x.dataset.site === c.dataset.site)) return false; // one site lists two: they are two
      const x = it.cards[0].dataset, y = c.dataset;
      const ka = [x.k, x.k2].filter((k) => k && k.length > 1), kb = [y.k, y.k2].filter((k) => k && k.length > 1);
      if (!ka.some((k) => kb.includes(k))) return false;
      if (+x.year && +y.year && Math.abs(x.year - y.year) > 1) return false;
      if (x.format && y.format && x.format.includes("movie") !== y.format.includes("movie")) return false;
      if (!byMaker) return true;
      const a = makers(x.by), b = makers(y.by);
      return !a.length || !b.length || a.some((w) => b.includes(w));
    };
    const draw = (it) => { // the card of the site chosen for this title
      const want = it.cards.findIndex((c) => c.dataset.site === site);
      const c = it.cards[want >= 0 ? want : it.shown];
      const card = c.cloneNode(true);
      if (it.cards.length > 1) {
        const src = $(".sr-src", card);
        const link = src.querySelector("a");
        src.textContent = "";
        it.cards.forEach((x, i) => {
          const b = document.createElement("button");
          b.type = "button"; b.className = "sr-from" + (x === c ? " on" : ""); b.textContent = x.dataset.siteName;
          b.setAttribute("aria-pressed", x === c); b.title = T("Use the details from %s", x.dataset.siteName);
          b.addEventListener("click", () => { it.shown = i; const old = it.el; draw(it); old.replaceWith(it.el); $$(".sr-from", it.el)[i]?.focus(); });
          src.append(b);
        });
        if (link) { link.textContent = ""; link.insertAdjacentHTML("beforeend", svgIcon("external")); link.title = T("Open on %s", c.dataset.siteName); link.setAttribute("aria-label", link.title); src.append(link); }
      }
      const have = it.cards.find((x) => x.hasAttribute("data-have"));
      if (have && !card.hasAttribute("data-have")) $(".add-form", card)?.replaceWith($(".sr-have", have).cloneNode(true));
      it.el = card;
    };
    const rank = (it) => {
      const exact = it.cards.some((c) => c.dataset.k === asked || c.dataset.k2 === asked) ? 0 : 1000;
      return exact + Math.min(...it.cards.map((c) => +c.dataset.pos)) - Math.min(it.cards.length, 6) * 1.5;
    };
    const best = (it, f) => Math.max(...it.cards.map((c) => +c.dataset[f] || 0));
    const how = {
      "": (a, b) => rank(a) - rank(b), year: (a, b) => best(b, "year") - best(a, "year"), old: (a, b) => (best(a, "year") || 9999) - (best(b, "year") || 9999),
      score: (a, b) => best(b, "score") - best(a, "score"), title: (a, b) => a.cards[0].dataset.k.localeCompare(b.cards[0].dataset.k),
    };
    const show = () => {
      const hide = $("#srHide").checked;
      const list = items.filter((it) => (!site || it.cards.some((c) => c.dataset.site === site)) && !(hide && it.cards.some((c) => c.hasAttribute("data-have"))));
      list.forEach(draw);
      const wait = left ? [...Array(Math.max(0, 6 - list.length))].map(() => { const s = document.createElement("div"); s.className = "card skeleton"; s.innerHTML = '<div class="poster"></div><div class="card-body"><i></i><i></i></div>'; return s; }) : [];
      one.replaceChildren(...list.map((it) => it.el), ...wait);
      $$("#srSites .result").forEach((c) => (c.hidden = hide && c.hasAttribute("data-have")));
      groups.forEach((g) => (g.hidden = !!site && g.dataset.key !== site));
      one.setAttribute("aria-busy", left > 0);
      $("#srAll").textContent = items.length || "";
      none.hidden = left > 0 || items.length > 0 || !!errs.children.length;
      const n = list.length, sites = new Set(items.flatMap((it) => it.cards.map((c) => c.dataset.site))).size;
      status.textContent = left ? T("%sWaiting for %s", n ? n + (n === 1 ? ` ${T("title so far.")} ` : ` ${T("titles so far.")} `) : "", [...waiting].join(", ")) : items.length ? T("%s%s %s from %s %s", n, n < items.length ? ` of ${items.length}` : "", items.length === 1 ? "title" : "titles", sites, sites === 1 ? "site" : "sites") : "";
    };
    const sortNow = () => { items.sort(how[$("#srSort").value]); };
    // once someone is choosing, late answers go to the end instead of pushing cards away
    const settle = () => { if (items.length) settled = true; };
    one.addEventListener("pointermove", settle, { passive: true });
    one.addEventListener("focusin", settle);
    window.addEventListener("scroll", settle, { passive: true, once: false });

    const load = async (sec, again) => {
      const key = sec.dataset.key, c = chip(key), em = $("em", c);
      if (again) { left++; waiting.add(sec.dataset.name); em.innerHTML = '<span class="spinner"></span>'; c.classList.remove("bad"); c.classList.add("busy"); errs.querySelector(`[data-for="${CSS.escape(key)}"]`)?.remove(); show(); }
      let err = "";
      try {
        const r = await fetch(sec.dataset.src, { credentials: "same-origin" });
        if (r.ok) sec.innerHTML = await r.text(); else err = T("The search failed (%s)", r.status);
      } catch (e) { err = T("GoTracker didn't answer"); }
      err = err || $("[data-sr-err]", sec)?.textContent || "";
      const cards = $$(".result", sec);
      cards.forEach((x, i) => {
        x.dataset.pos = i;
        const it = items.find((t) => same(t, x));
        if (it) it.cards.push(x); else items.push({ cards: [x], shown: 0 });
      });
      left--; waiting.delete(sec.dataset.name);
      c.classList.remove("busy"); c.classList.toggle("bad", !!err); c.classList.toggle("nil", !err && !cards.length);
      em.textContent = err && !cards.length ? "!" : cards.length;
      if (err) {
        if (!$("[data-sr-err]", sec)) { const d = document.createElement("div"); d.className = "flash err small"; d.textContent = err; sec.append(d); $(".spinner", sec)?.remove(); }
        const row = document.createElement("p"), b = document.createElement("button");
        row.className = "small"; row.dataset.for = key;
        b.type = "button"; b.className = "btn small ghost"; b.textContent = T("Try again"); b.addEventListener("click", () => load(sec, true));
        row.append(`${sec.dataset.name}: ${err} `, b); errs.append(row);
      }
      if (!settled || $("#srSort").value) sortNow();
      show();
    };
    groups.forEach((g) => load(g));

    bar.addEventListener("click", (e) => {
      const s = e.target.closest("[data-site]"), v = e.target.closest("[data-sr-view]");
      if (s) {
        site = s.dataset.site === site ? "" : s.dataset.site;
        $$("[data-site]", bar).forEach((b) => { b.classList.toggle("on", b.dataset.site === site); b.setAttribute("aria-pressed", b.dataset.site === site); });
        show();
      }
      if (v) { view(v.dataset.srView); try { localStorage.setItem("gt-sr-view", v.dataset.srView); } catch {} }
    });
    const view = (v) => {
      one.hidden = v === "site"; $("#srSites").hidden = v !== "site";
      $("#srSort").hidden = v === "site";
      $$("[data-sr-view]", bar).forEach((b) => { b.classList.toggle("on", b.dataset.srView === v); b.setAttribute("aria-pressed", b.dataset.srView === v); });
    };
    try { if (localStorage.getItem("gt-sr-view") === "site") view("site"); } catch {}
    $("#srHide").addEventListener("change", show);
    $("#srSort").addEventListener("change", () => { sortNow(); show(); });

    // adding stays on this page, so several titles can be added from one search
    document.addEventListener("submit", async (e) => {
      const f = e.target.closest?.("form[data-add-here]");
      if (!f) return;
      e.preventDefault();
      const b = $("button", f), sel = $("select", f), id = f.elements.id.value, prov = f.elements.provider.value;
      if (b.disabled) return;
      b.disabled = true; b.classList.add("loading");
      try {
        const r = await fetch("/add", { method: "POST", body: new URLSearchParams(new FormData(f)), credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": csrf } });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(j.error || T("Couldn't add it"));
        const it = items.find((t) => t.cards.some((c) => c.dataset.site === prov && c.dataset.id === id));
        (it?.cards || []).forEach((c) => {
          const a = document.createElement("a");
          a.className = "btn small wide sr-have"; a.href = "/entry/" + Number(j.id); a.innerHTML = svgIcon("check"); a.append(` ${T("In library")}`);
          c.setAttribute("data-have", ""); $(".add-form", c)?.replaceWith(a);
        });
        const old = it?.el, had = f.contains(document.activeElement);
        if (old?.isConnected) { draw(it); old.replaceWith(it.el); if (had) $(".sr-have", it.el)?.focus(); }
        toast(T("Added as “%s”", sel.selectedOptions[0]?.textContent.trim()));
      } catch (err) { toast(err.message); b.disabled = false; b.classList.remove("loading"); }
    });
  }

  // requests only ever go to this site: a path like "/entry/12/quick"
  const sameSite = (url) => {
    const u = String(url);
    if (!u.startsWith("/") || u.startsWith("//") || u.includes("\\")) throw new Error(T("blocked request to %s", u));
    return u;
  };
  const escapeHTML = (s) => String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  window.gtToast = toast;
  window.gtPost = (u, d) => post(u, d);
  async function post(url, data) {
    // rebuild the path from encoded segments: only ever "/a/b/c" on this site
    const path = "/" + sameSite(url).split("/").filter(Boolean).map((seg) => encodeURIComponent(decodeURIComponent(seg))).join("/");
    const body = new URLSearchParams(data);
    body.set("csrf", csrf);
    const r = await fetch(path, { method: "POST", body, headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.statusText);
    return j;
  }

  // notifications: the bell at the top right, and pop-ups for new ones
  const bell = $("#bell");
  if (bell) {
    const items = $(".bell-items", bell), count = $(".bell-count", bell), stack = $("#ntoasts");
    const icons = { error: svgIcon("alert"), sync: svgIcon("sync"), import: svgIcon("download"), release: svgIcon("calendar"), job: svgIcon("clock"), badge: svgIcon("trophy"), reminder: svgIcon("bell"), subscription: svgIcon("money") };
    let last = 0, first = true;
    const toasted = () => parseInt(localStorage.getItem("gt-ntoast") || "0", 10);
    const when = (ts) => { const d = new Date(ts); return isNaN(d) ? "" : d.toLocaleString(document.documentElement.lang || undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }); };
    const row = (n) => {
      const a = document.createElement(n.link ? "a" : "div");
      if (n.link) a.href = n.link;
      a.className = "bell-item k-" + n.kind + (n.seen ? "" : " unseen");
      a.innerHTML = `<span class="bi-ic">${icons[n.kind] || svgIcon("info")}</span><span class="bi-txt"><b>${escapeHTML(n.title)}</b>${n.body ? `<span class="muted small">${escapeHTML(n.body)}</span>` : ""}<span class="muted small">${when(n.ts)}</span></span>`;
      return a;
    };
    const dropLast = (box, keep) => { while (box.children.length > keep) box.lastElementChild.remove(); };
    const toast = (n) => {
      const t = row(n); t.classList.add("ntoast");
      const x = document.createElement("button"); x.type = "button"; x.className = "nt-x"; x.setAttribute("aria-label", T("Dismiss")); x.textContent = "×";
      x.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); t.remove(); });
      t.append(x); stack.prepend(t);
      dropLast(stack, 4);
      setTimeout(() => { t.classList.add("out"); setTimeout(() => t.remove(), 400); }, n.kind === "error" ? 12000 : 8000);
    };
    // two numbers: the usual one for everything new except errors, and a red
    // one on the right for new errors
    const errs = $(".bell-errs", bell);
    const setCount = (n, e) => {
      e = Math.min(+e || 0, n);
      const rest = n - e;
      count.hidden = !rest; count.textContent = rest > 99 ? "99+" : rest;
      if (errs) { errs.hidden = !e; errs.textContent = e > 99 ? "99+" : e; }
      bell.classList.toggle("has-new", n > 0);
    };
    const poll = async () => {
      if (document.hidden && !first) return;
      try {
        const r = await fetch("/notifications.json?after=" + last, { credentials: "same-origin" });
        if (!r.ok) return;
        const j = await r.json();
        setCount(j.unseen, j.errors);
        if (j.items.length) {
          const empty = $(".bell-empty", bell); if (empty) empty.remove();
          const upTo = toasted();
          // newest first from the server: add oldest first so the newest ends on top
          [...j.items].reverse().forEach((n) => items.prepend(row(n)));
          // pop up at most two; more than that at once (after being away, or
          // a batch of reminders) is one pop-up for the newest and one that
          // says how many more are in the bell
          const fresh = j.items.filter((n) => !n.seen && n.id > upTo);
          if (fresh.length <= 2) [...fresh].reverse().forEach(toast);
          else {
            toast({ kind: "info", title: T("%s more notifications", fresh.length - 1), body: T("Open the bell at the top to see them all."), ts: fresh[1].ts, seen: true });
            toast(fresh[0]);
          }
          dropLast(items, 30);
          last = Math.max(last, j.items[0].id);
          localStorage.setItem("gt-ntoast", String(Math.max(upTo, last)));
        }
      } catch (_) { /* offline or restarting: try again next time */ }
      first = false;
    };
    poll();
    setInterval(poll, 30000);
    document.addEventListener("visibilitychange", () => { if (!document.hidden) poll(); });
    bell.addEventListener("toggle", () => {
      if (!bell.open || !bell.classList.contains("has-new")) return;
      setCount(0);
      post("/notifications", { action: "seen" }).then(() => $$(".bell-item.unseen", items).forEach((i) => i.classList.remove("unseen"))).catch(() => {});
    });
    $("[data-nclear]", bell).addEventListener("click", () => post("/notifications", { action: "clear" }).then(() => { items.innerHTML = `<p class="muted small bell-empty">${TH("No notifications.")}</p>`; setCount(0); }).catch(() => {}));
    document.addEventListener("click", (e) => { if (bell.open && !bell.contains(e.target)) bell.open = false; });
  }

  // sidebar at the top: search, Manual, Online, the bell and the profile join
  // the same bar instead of a second one underneath (wide screens only)
  {
    const side = $("#sidebar"), top = $(".topbar"), home = $(".main"), mq = window.matchMedia("(min-width: 861px)");
    const place = () => {
      const merge = document.body.classList.contains("side-top") && mq.matches;
      if (!top || !side) return;
      if (merge && top.parentElement !== side) { side.append(top); document.body.classList.add("top-merged"); }
      else if (!merge && top.parentElement === side) { home.prepend(top); document.body.classList.remove("top-merged"); }
      fit();
    };
    // when the menus' names don't fit beside the search, the menus show only their icons
    // (their names stay as tooltips), so nothing wraps or slides under the search box
    const fit = () => {
      const b = document.body, nav = side && $("nav", side);
      b.classList.remove("top-icons");
      if (!nav || !b.classList.contains("top-merged")) return;
      if (nav.scrollWidth > nav.clientWidth + 1) b.classList.add("top-icons");
    };
    if (side) $$(".nav-group > .nav-label", side).forEach((l) => { if (!l.title) l.title = l.querySelector("span")?.textContent.trim() || ""; });
    place();
    mq.addEventListener?.("change", place);
    let fitQueued = 0;
    window.addEventListener("resize", () => { if (!fitQueued) fitQueued = requestAnimationFrame(() => { fitQueued = 0; fit(); }); });
  }

  // YouTube players follow the trailer volume (Settings → Previews & sounds).
  // They start muted (browsers block sound until you've clicked the page) and
  // are unmuted through YouTube's own player API once the player answers.
  // YouTube's player follows the preview volume. Commands go to the player's
  // own origin (youtube.com or youtube-nocookie.com: a message sent to the
  // wrong one is dropped without a word). Browsers only allow sound once you've
  // clicked or pressed a key on the page; until then a "Sound on" button shows.
  // ytPlayer talks to one YouTube player through its own API: it hears what the
  // player is doing (playing, paused, muted, errors) and can set the volume.
  const ytPlayer = (f) => {
    let origin = "https://www.youtube.com";
    try { origin = new URL(f.src).origin; } catch (e) {}
    const send = (o) => { try { f.contentWindow?.postMessage(JSON.stringify(o), origin); } catch (e) {} };
    const cmd = (func, args) => send({ event: "command", func, args: args || [] });
    const st = { state: null, muted: null, started: false, cbs: [] };
    const onMsg = (e) => {
      if (!f.isConnected) { window.removeEventListener("message", onMsg); return; }
      if (e.origin !== origin || e.source !== f.contentWindow) return;
      let d; try { d = JSON.parse(e.data); } catch (_) { return; }
      if (!d) return;
      if (d.info && typeof d.info.muted === "boolean") st.muted = d.info.muted;
      if (d.info && typeof d.info.playerState === "number") st.state = d.info.playerState;
      if (d.event === "onStateChange" && typeof d.info === "number") st.state = d.info;
      if (st.state === 1) st.started = true;
      st.cbs.forEach((cb) => cb(d, st));
    };
    window.addEventListener("message", onMsg);
    const listen = () => send({ event: "listening", id: 1, channel: "widget" });
    return { st, cmd, listen, on: (cb) => st.cbs.push(cb), setVolume: (v) => { listen(); cmd("setVolume", [v]); if (v > 0) cmd("unMute"); else cmd("mute"); } };
  };
  // YouTube players follow the trailer volume (Settings → Previews & sounds).
  // Commands go to the player's own origin (youtube.com or
  // youtube-nocookie.com: a message sent to the wrong one is dropped). Browsers
  // only allow sound once you've clicked or pressed a key on the page; until
  // then a "Sound on" button shows. play=false: the player waits for you to
  // press play, and only then gets the volume.
  // It asks the player to start only until it has started: once it's playing,
  // pausing it stays paused (it used to keep asking for a few seconds).
  // a video from another site that starts only when clicked: the cover (from
  // GoTracker's cache) with a play button, swapped for the player on click
  const clickToPlay = (bg, label, make) => {
    const b = document.createElement("button");
    b.type = "button"; b.className = "hp-video hp-play"; b.title = label; b.setAttribute("aria-label", label);
    if (bg && bg.startsWith("/")) b.style.backgroundImage = `url("${bg.replace(/"/g, "%22")}")`;
    b.innerHTML = `<span class="hp-play-ico"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 5.5 19 12 8 18.5z" fill="currentColor"/></svg></span>`;
    b.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); b.replaceWith(make()); });
    return b;
  };
  const ytVolume = (f, vol, play = true) => {
    const yt = ytPlayer(f);
    let n = 0;
    const apply = () => {
      yt.listen();
      if (vol > 0) { yt.cmd("setVolume", [vol]); yt.cmd("unMute"); }
      if (play && !yt.st.started) yt.cmd("playVideo");
    };
    if (!play) {
      // the first time you press play: the chosen volume
      let done = false;
      yt.listen();
      yt.on((d, st) => { if (!done && st.state === 1) { done = true; if (vol > 0) yt.setVolume(vol); } });
      return yt;
    }
    const tick = () => {
      if (!f.isConnected) return;
      if (yt.st.started && yt.st.muted === false) return; // playing with sound: done
      if (n++ > 8) {
        const blocked = yt.st.muted === true || (navigator.userActivation && !navigator.userActivation.hasBeenActive);
        if (vol > 0 && blocked && f.parentNode && !f.parentNode.querySelector(".yt-sound")) {
          const b = document.createElement("button");
          b.type = "button"; b.className = "yt-sound"; b.innerHTML = svgIcon("volume") + ` ${TH("Sound on")}`;
          b.title = T("Your browser starts videos muted until you click on the page");
          b.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); yt.setVolume(vol); setTimeout(() => yt.setVolume(vol), 400); b.remove(); });
          f.insertAdjacentElement("afterend", b);
        }
        return;
      }
      if (yt.st.started && vol <= 0) return;
      apply();
      setTimeout(tick, n < 3 ? 400 : 1000);
    };
    setTimeout(tick, 300);
    return yt;
  };
  window.gtYtVolume = ytVolume;
  // ytGuard: a YouTube player that never answers (black, no controls) or
  // keeps buffering is loaded again once; if it's still stuck, a note offers
  // to try again (the "Watch on YouTube" link stays beside it).
  const ytGuard = (f, remake) => {
    const yt = ytPlayer(f);
    let heard = false, buffering = 0;
    yt.listen();
    yt.on((d, st) => { heard = true; buffering = st.state === 3 ? (buffering || Date.now()) : 0; });
    const ask = setInterval(() => { if (!f.isConnected) return clearInterval(ask); if (!heard) yt.listen(); }, 1000);
    setTimeout(() => {
      clearInterval(ask);
      if (!f.isConnected) return;
      const stuck = !heard || (buffering && Date.now() - buffering > 6000) || yt.st.state === 3;
      if (!stuck) return;
      if (!f.dataset.retried) { // once, quietly
        const g = remake(); g.dataset.retried = "1"; f.replaceWith(g); return;
      }
      const note = document.createElement("div");
      note.className = "yt-stuck";
      note.innerHTML = `<span>${TH("The trailer didn't start.")}</span> <button type="button" class="btn small">${TH("Try again")}</button>`;
      note.querySelector("button").addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); const g = remake(); g.dataset.retried = "1"; note.remove(); f.replaceWith(g); });
      f.insertAdjacentElement("afterend", note);
    }, 9000);
  };

  // ---------- trailers from YouTube / Niconico: only after you agree ----------
  // Nothing loads from those sites until you've agreed once (their terms and
  // Google's Privacy Policy); Settings → Previews & sounds can withdraw it.
  const askTrailers = (turnOn) => new Promise((resolve) => {
    if (document.body.dataset.trailersOk) return resolve(true);
    const dlg = document.createElement("dialog");
    dlg.className = "modal terms-dlg";
    dlg.innerHTML = `<form method="dialog" class="stack"><h2>${TH("Play trailers from YouTube and Niconico?")}</h2>
      <p class="small">${TH("Trailers play in YouTube's or Niconico's own player. Loading it sends your browser's request (its internet address, browser details and YouTube cookies if you're signed in) to that site, and YouTube's player collects data as Google's Privacy Policy describes.")}</p>
      <p class="small"><a href="https://policies.google.com/privacy" target="_blank" rel="noopener">${TH("Google Privacy Policy ↗")}</a> · <a href="https://www.youtube.com/t/terms" target="_blank" rel="noopener">${TH("YouTube Terms of Service ↗")}</a></p>
      <label class="check"><input type="checkbox" class="terms-ok"> <span>${TH("I agree to YouTube's and Niconico's terms and to their players loading in GoTracker")}</span></label>
      <p class="muted small">${TH("You can withdraw this in Settings → Previews & sounds.")}</p>
      <div class="row gap form-actions"><button class="btn ghost" value="no">${TH("Not now")}</button><button class="btn primary terms-yes" value="yes" disabled>${TH("Turn trailers on")}</button></div></form>`;
    dlg.querySelector(".terms-ok").addEventListener("change", (e) => { dlg.querySelector(".terms-yes").disabled = !e.target.checked; });
    dlg.addEventListener("close", async () => {
      const ok = dlg.returnValue === "yes";
      dlg.remove();
      if (!ok) return resolve(false);
      try { await post("/settings/trailers", { agree: "1", on: turnOn ? "1" : "" }); document.body.dataset.trailersOk = "1"; resolve(true); }
      catch (e) { toast(e.message); resolve(false); }
    });
    document.body.append(dlg);
    dlg.showModal();
  });
  window.gtAskTrailers = askTrailers;
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-trailers]");
    if (!b) return;
    e.preventDefault();
    if (b.dataset.trailers === "agree") { if (await askTrailers(true)) location.reload(); return; }
    try { const j = await post("/settings/trailers", { [b.dataset.trailers]: "1" }); toast(j.ok); setTimeout(() => location.reload(), 400); } catch (err) { toast(err.message); }
  });

  // entry pages: the trailer / your own file next to or instead of the background picture
  const evBox = $("[data-entry-video]");
  if (evBox && !matchMedia("(max-width: 860px)").matches) {
    const tools = $(".bd-tools", evBox);
    const loadBtn = $("[data-ev-load]", evBox), noneIcon = $("[data-ev-none]", evBox), errIcon = $("[data-ev-err]", evBox);
    // shows the player; auto = starts by itself (muted), otherwise it waits for a click on play
    const build = (d, auto) => {
      const local = d.kind === "local";
      // YouTube / Niconico players must stay visible and unchanged: those go on the right
      const mode = d.mode === "replace" && local ? "replace" : "side";
      const wrap = document.createElement("div");
      wrap.className = "entry-video " + mode;
      // our own volume slider: YouTube's hides before you reach it in a player this small
      let vol = parseInt(localStorage.getItem("gt-evvol") ?? "", 10);
      if (!(vol >= 0 && vol <= 100)) vol = +d.volume || 50;
      const volBar = (apply, init = vol) => {
        const bar = document.createElement("div"); bar.className = "ev-vol";
        const mute = document.createElement("button"); mute.type = "button"; mute.className = "ev-mute";
        const r = document.createElement("input"); r.type = "range"; r.min = "0"; r.max = "100"; r.value = String(init);
        r.setAttribute("aria-label", T("Volume")); r.title = T("Volume");
        let last = vol || 50;
        const show = () => { const v = +r.value; mute.innerHTML = svgIcon(v === 0 ? "volume-x" : v < 50 ? "volume-low" : "volume"); mute.title = v === 0 ? T("Sound on") : T("Mute"); mute.setAttribute("aria-label", mute.title); r.style.setProperty("--v", v + "%"); };
        r.addEventListener("input", () => { const v = +r.value; if (v > 0) last = v; localStorage.setItem("gt-evvol", String(v)); apply(v); show(); });
        mute.addEventListener("click", () => { r.value = String(+r.value === 0 ? last : 0); r.dispatchEvent(new Event("input")); });
        show();
        bar.append(mute, r);
        return bar;
      };
      if (local) {
        const v = document.createElement("video");
        v.src = d.src; v.loop = true; v.playsInline = true; v.preload = "metadata";
        v.volume = vol / 100;
        if (auto) {
          v.muted = true;
          // as the background it plays by itself; beside it, it shows a still and plays
          // while the mouse is over it (no spoilers or test patterns running while you read)
          v.autoplay = mode === "replace";
          if (mode !== "replace") {
            let kept = false;
            v.addEventListener("mouseenter", () => { v.play().catch(() => {}); });
            v.addEventListener("mouseleave", () => { if (!kept) v.pause(); });
            v.addEventListener("click", () => { setTimeout(() => { kept = !v.paused; }, 0); });
          }
        } else v.controls = true;
        // start past the opening (Settings → Video player: "Your own file starts at")
        v.addEventListener("loadedmetadata", () => { const at = +d.start || 0; if (at > 0 && isFinite(v.duration) && v.duration > at + 30) v.currentTime = at; }, { once: true });
        if (typeof d.sub === "string" && d.sub.startsWith("/media/")) {
          const tr = document.createElement("track"); tr.kind = "subtitles"; tr.default = true; tr.label = T("Subtitles"); tr.src = d.sub; v.append(tr);
          v.addEventListener("loadedmetadata", () => { for (const t of v.textTracks) t.mode = "showing"; }, { once: true });
        }
        v.addEventListener("error", () => { if (errIcon) errIcon.hidden = false; });
        if (auto) {
          v.title = T("Click to play / pause");
          v.addEventListener("click", () => { if (v.paused) v.play().catch(() => {}); else v.pause(); });
        }
        // starting by itself means starting muted (browsers' rule): the slider shows that
        const vb = volBar((x) => { v.volume = x / 100; v.muted = x === 0; }, auto ? 0 : vol);
        wrap.append(v);
        if (mode === "replace") {
          const bd = $(".backdrop", evBox); if (bd) bd.classList.add("has-video");
          // as the background, the video sits under the page: its volume goes
          // with the buttons at the top instead of appearing over the page
          // whenever the mouse passes a gap above the video
          if (tools) { vb.classList.add("in-tools"); tools.prepend(vb); } else wrap.append(vb);
        } else wrap.append(vb);
      } else if (/^https:\/\/(www\.youtube(-nocookie)?\.com\/embed\/[\w-]+|embed\.nicovideo\.jp\/watch\/(sm|so|nm)\d+)$/.test(d.src)) {
        const f = document.createElement("iframe");
        f.allow = "autoplay; encrypted-media; fullscreen; picture-in-picture";
        f.allowFullscreen = true;
        f.referrerPolicy = "strict-origin";
        f.title = d.title || T("Trailer");
        const vid = d.src.split("/").pop();
        const src = d.kind === "youtube"
          ? `${d.src}?${auto ? "autoplay=1&mute=1&" : ""}playsinline=1&rel=0&loop=1&playlist=${encodeURIComponent(vid)}&enablejsapi=1&origin=${encodeURIComponent(location.origin)}`
          : d.src + (auto ? "?autoplay=1" : "");
        // one that starts by itself is loaded once more than half of it is on the screen (YouTube's rule)
        if (auto && "IntersectionObserver" in window) {
          const io = new IntersectionObserver((es) => { if (es.some((x) => x.intersectionRatio > 0.5)) { io.disconnect(); f.src = src; } }, { threshold: [0.51] });
          io.observe(f);
        } else f.src = src;
        wrap.append(f);
        wrap.classList.add("is-embed"); // nothing may sit on top of a YouTube / Niconico player
        if (d.kind === "youtube") {
          let yt = null;
          f.addEventListener("load", () => {
            yt = ytVolume(f, vol, auto);
            // YouTube's player says when a video can't be played (removed, private, not embeddable)
            yt.on((m) => { if (m.event === "onError" && errIcon) errIcon.hidden = false; });
          }, { once: true });
          wrap.append(volBar((x) => { yt?.setVolume(x); wrap.querySelector(".yt-sound")?.remove(); }));
        }
      } else { if (errIcon) errIcon.hidden = false; return; }
      (mode === "side" && $(".ent-vid", evBox) || evBox).prepend(wrap);
      // the quick bar reaches under a side player; if a short header puts it beside the player, keep it in its column
      const qb = $("#quickbar");
      if (qb && mode === "side" && !qb.closest(".ent-new")) {
        const fit = () => { qb.classList.remove("qb-beside"); if (qb.getBoundingClientRect().top < wrap.getBoundingClientRect().bottom + 8) qb.classList.add("qb-beside"); };
        fit(); addEventListener("resize", fit);
      }
      if (tools && d.link && !local) { // your own file: the Play button under the title already opens it
        const a = document.createElement("a");
        a.className = "btn small ghost"; a.href = d.link;
        if (!local) { a.target = "_blank"; a.rel = "noopener"; }
        a.innerHTML = svgIcon(local ? "play" : "external"); a.append(local ? ` ${T("Open in the player")}` : ` ${T("Watch on %s", d.kind === "youtube" ? "YouTube" : "Niconico")}`);
        a.title = local ? T("Play it in GoTracker's player") : T("Watch it on %s", d.kind === "youtube" ? "YouTube" : "Niconico");
        tools.prepend(a);
      }
    };
    // a trailer you haven't agreed to: a switched-off player that asks
    const askBox = (d) => {
      const site = d.kind === "niconico" ? "Niconico" : "YouTube";
      const box = document.createElement("div");
      box.className = "entry-video side ev-ask";
      box.innerHTML = `<div class="ev-ask-in"><b></b><p class="small"></p><div class="row gap wrap"><button type="button" class="btn small primary" data-ask="on">${TH("Turn trailers on…")}</button><a class="btn small ghost" target="_blank" rel="noopener" data-ask="watch"></a><button type="button" class="btn small ghost" data-ask="hide">${TH("Hide")}</button></div></div>`;
      box.querySelector("b").textContent = `${d.title && d.title !== T("Trailer") ? d.title : T("Trailer")} · ${site}`;
      box.querySelector("p").textContent = T("Trailers are off. Turning them on loads %s's player here, which collects data as %s describe%s.", site, site === "YouTube" ? T("Google's Privacy Policy") : T("Niconico's terms"), site === "YouTube" ? "s" : "");
      const w = box.querySelector('[data-ask="watch"]');
      if (/^https:\/\/(www\.youtube\.com|www\.nicovideo\.jp)\//.test(d.link || "")) { w.href = d.link; w.innerHTML = svgIcon("external"); w.append(` ${T("Watch on %s", site)}`); } else w.remove();
      box.querySelector('[data-ask="on"]').addEventListener("click", async () => { if (await askTrailers(true)) location.reload(); });
      box.querySelector('[data-ask="hide"]').addEventListener("click", async () => { try { await post("/settings/trailers", { hide: "1" }); box.remove(); toast(T("Hidden — turn trailers on any time in Settings → Previews & sounds")); } catch (e) { toast(e.message); } });
      ($(".ent-vid", evBox) || evBox).prepend(box);
    };
    // how it starts (Settings → Video player): by itself; own files by themselves
    // and YouTube / Niconico loaded but waiting for play; or a Load button
    const startMode = evBox.dataset.evStart || "";
    const auto = evBox.dataset.evMode && startMode !== "click";
    // the video waits until the page's text is on screen
    new Promise((ok) => window.gtAfterPaint(ok))
      .then(() => fetch(`/entry/${encodeURIComponent(evBox.dataset.entryVideo)}/video.json${auto ? "" : "?load=1"}`, { credentials: "same-origin" }))
      .then((r) => { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then((d) => {
        if (d && d.consent && d.kind && d.kind !== "local") return askBox(d);
        if (!d || !d.kind || !d.src) { if (noneIcon) noneIcon.hidden = false; return; }
        if (auto) return build(d, d.kind === "local" || startMode !== "local");
        // nothing is loaded from YouTube / Niconico until you click
        if (!loadBtn) return;
        loadBtn.hidden = false;
        loadBtn.title = T("Load %s here (it waits for you to press play)", d.title && d.title !== T("Trailer") ? "“" + d.title + "”" : "the " + (d.kind === "local" ? "video" : "trailer"));
        loadBtn.addEventListener("click", () => { loadBtn.remove(); build(d, false); }, { once: true });
      })
      .catch(() => { if (errIcon) errIcon.hidden = false; });
  }

  // ---------- music keeps playing on other pages ----------
  // What's playing is saved as it plays. Every other page shows a small player
  // that carries on from there. While music plays, links and forms open in a
  // frame over this page, so the sound never stops between pages (Back and
  // Forward still work, and the address bar shows the page you're on).
  const inShell = (() => { try { return window.top !== window && window.top.location.origin === location.origin && !!window.top.document.getElementById("gtShell"); } catch (e) { return false; } })();
  if (inShell) document.documentElement.classList.add("in-shell");
  const readMP = () => { try { return JSON.parse(localStorage.getItem("gt-mp-state") || "null"); } catch (e) { return null; } };
  const mpFresh = (st) => st && st.playing && Date.now() - (st.ts || 0) < 30000 && Array.isArray(st.queue) && st.queue[st.pos];
  const okSrc = (u) => /^\/media\/\d+\/\d+$/.test(u || "");
  // the small player's bar, for any controller { audio, next, prev, stop, info }
  let bar = null;
  const buildBar = (ctl) => {
    bar?.remove();
    bar = document.createElement("div");
    bar.className = "mini-music"; bar.setAttribute("role", "region"); bar.setAttribute("aria-label", T("Music"));
    const art = document.createElement("a"); art.className = "mm-art"; art.href = "/music"; art.title = T("Open the music player");
    const txt = document.createElement("a"); txt.className = "mm-text"; txt.href = "/music";
    const tt = document.createElement("b"), ar = document.createElement("small");
    txt.append(tt, ar);
    const mk = (label, title) => { const b = document.createElement("button"); b.type = "button"; b.className = "mm-btn"; b.innerHTML = svgIcon(label); b.title = title; b.setAttribute("aria-label", title); return b; };
    const bPrev = mk("skip-prev", T("Previous")), bPlay = mk(ctl.audio.paused ? "play" : "pause", T("Play / pause")), bNext = mk("skip-next", T("Next")), bClose = mk("x", T("Stop the music"));
    const prog = document.createElement("i"); prog.className = "mm-prog";
    bar.append(art, txt, bPrev, bPlay, bNext, bClose, prog);
    document.body.append(bar);
    document.body.classList.add("has-mini-music");
    let cover = null;
    const show = () => {
      const i = ctl.info(); if (!i) return;
      tt.textContent = i.title; ar.textContent = i.sub;
      if (i.cover !== cover) { cover = i.cover; art.textContent = ""; if (cover && cover.startsWith("/")) { const im = new Image(); im.src = cover; im.alt = ""; art.append(im); } else art.textContent = "♪"; }
    };
    const a = ctl.audio;
    const onPlay = () => { bPlay.innerHTML = svgIcon("pause"); bar.classList.remove("mm-wait"); bPlay.title = T("Play / pause"); show(); };
    const onPause = () => { bPlay.innerHTML = svgIcon("play"); };
    const onTime = () => { prog.style.width = a.duration ? (a.currentTime / a.duration * 100) + "%" : "0"; };
    a.addEventListener("play", onPlay); a.addEventListener("pause", onPause); a.addEventListener("timeupdate", onTime); a.addEventListener("loadstart", show);
    bar.gtUnbind = () => { a.removeEventListener("play", onPlay); a.removeEventListener("pause", onPause); a.removeEventListener("timeupdate", onTime); a.removeEventListener("loadstart", show); };
    bar.gtWait = () => { bPlay.innerHTML = svgIcon("play"); bar.classList.add("mm-wait"); bPlay.title = T("Click to carry on playing"); };
    bPlay.addEventListener("click", () => { if (a.paused) a.play().catch(() => {}); else a.pause(); });
    bNext.addEventListener("click", () => ctl.next(false));
    bPrev.addEventListener("click", () => ctl.prev());
    bClose.addEventListener("click", () => { ctl.stop(); dropBar(); });
    show();
    return bar;
  };
  const dropBar = () => { bar?.gtUnbind?.(); bar?.remove(); bar = null; document.body.classList.remove("has-mini-music"); };
  // the small player's own sound (every page but the music player)
  let mini = null;
  const startMini = (st) => {
    if (inShell || document.getElementById("musicPlayer")) return null;
    if (!mini) {
      const audio = new Audio();
      audio.preload = "auto";
      mini = { audio, st, pos: 0 };
      const save = () => { const s = mini.st; try { s.pos = mini.pos; s.t = audio.currentTime || 0; s.playing = !audio.paused && !audio.ended; s.ts = Date.now(); localStorage.setItem("gt-mp-state", JSON.stringify(s)); } catch (e) {} };
      mini.load = (i, at) => {
        mini.pos = i; const t = mini.st.queue[i];
        if (!t || !okSrc(t.src)) return;
        audio.src = t.src;
        if (at > 0) audio.addEventListener("loadedmetadata", () => { if (at < (audio.duration || 0) - 1) audio.currentTime = at; }, { once: true });
        audio.play().catch(() => bar?.gtWait());
        if ("mediaSession" in navigator) try { navigator.mediaSession.metadata = new MediaMetadata({ title: t.title, artist: t.artist || mini.st.album.artist || "", album: mini.st.album.title, artwork: mini.st.album.cover ? [{ src: mini.st.album.cover, sizes: "512x512" }] : [] }); } catch (e) {}
      };
      mini.next = (auto) => {
        const s = mini.st;
        if (auto && s.repeat === "one") { audio.currentTime = 0; audio.play().catch(() => {}); return; }
        if (mini.pos + 1 < s.queue.length) mini.load(mini.pos + 1, 0);
        else if (s.repeat === "all" || !auto) mini.load(0, 0);
        else { save(); dropBar(); }
      };
      mini.prev = () => { if (audio.currentTime > 3 || mini.pos <= 0) audio.currentTime = 0; else mini.load(mini.pos - 1, 0); };
      mini.stop = () => { audio.pause(); mini.st.playing = false; try { localStorage.setItem("gt-mp-state", JSON.stringify(mini.st)); } catch (e) {} };
      mini.info = () => { const t = mini.st.queue[mini.pos]; return t && { title: t.title, sub: [t.artist || mini.st.album.artist, mini.st.album.title].filter(Boolean).join(" · "), cover: mini.st.album.cover || "" }; };
      audio.addEventListener("pause", save);
      audio.addEventListener("ended", () => mini.next(true));
      audio.addEventListener("error", () => setTimeout(() => mini.next(true), 800));
      setInterval(() => { if (!audio.paused) save(); }, 1000);
      // leaving the page while it plays: the next page carries on
      window.addEventListener("pagehide", () => { const playing = !audio.paused; save(); if (playing) { mini.st.playing = true; try { localStorage.setItem("gt-mp-state", JSON.stringify(mini.st)); } catch (e) {} } });
      if ("mediaSession" in navigator) try {
        navigator.mediaSession.setActionHandler("play", () => audio.play());
        navigator.mediaSession.setActionHandler("pause", () => audio.pause());
        navigator.mediaSession.setActionHandler("nexttrack", () => mini.next(false));
        navigator.mediaSession.setActionHandler("previoustrack", () => mini.prev());
      } catch (e) {}
    }
    mini.st = st;
    mini.audio.volume = Math.max(0, Math.min(1, (st.vol ?? 80) / 100));
    if (!bar) buildBar(mini);
    mini.load(st.pos || 0, st.t || 0);
    return mini;
  };
  // Only one tab plays: a page that's playing answers "who plays?", and a new
  // tab (opened while music plays in another) stays quiet instead of starting
  // the same song again. The next page in the same tab gets no answer (the
  // page before it is gone), so it carries on as before.
  const ownCh = window.BroadcastChannel ? new BroadcastChannel("gt-mp-own") : null;
  const playingHere = () => (mini && !mini.audio.paused) || [...document.querySelectorAll("audio")].some((a) => !a.paused);
  if (ownCh) ownCh.onmessage = (e) => { if (e.data === "who" && playingHere()) ownCh.postMessage("me"); };
  {
    const st = readMP();
    if (mpFresh(st)) {
      if (!ownCh || inShell) startMini(st);
      else {
        let taken = false;
        const hear = (e) => { if (e.data === "me") taken = true; };
        ownCh.addEventListener("message", hear);
        ownCh.postMessage("who");
        setTimeout(() => { ownCh.removeEventListener("message", hear); if (!taken) startMini(readMP() || st); }, 250);
      }
    }
  }
  // Back / Forward brought this page back as it was (with its sound paused):
  // carry on with what was playing a moment ago
  window.addEventListener("pageshow", (e) => {
    if (!e.persisted || inShell) return;
    document.documentElement.classList.remove("gt-leaving", "gt-nav");
    const st = readMP();
    if (!mpFresh(st)) return;
    if (document.getElementById("musicPlayer")) window.gtMusicResume?.(st);
    else if (!mini || mini.audio.paused) startMini(st);
  });
  // play an album right here (the entry page's Play), without leaving the page
  window.gtPlayAlbum = async (id) => {
    if (inShell) return window.top.gtPlayAlbum(id);
    const r = await fetch(`/music/album/${encodeURIComponent(id)}`, { credentials: "same-origin" });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.status);
    if (!j.tracks || !j.tracks.length) throw new Error(T("No audio files in this album's folder"));
    let vol = 80, repeat = "off";
    try { vol = +(localStorage.getItem("gt-mp-volume") || 80); repeat = localStorage.getItem("gt-mp-repeat") || "off"; localStorage.setItem("gt-mp-last", JSON.stringify({ album: j.id, n: j.tracks[0].n })); } catch (e) {}
    const st = { album: { id: j.id, title: j.title, artist: j.artist || "", cover: j.cover || "" }, queue: j.tracks.map((t) => ({ src: t.src, title: t.title, artist: t.artist || "" })),
      pos: 0, t: 0, playing: true, ts: Date.now(), vol, repeat, shuffle: false };
    try { localStorage.setItem("gt-mp-state", JSON.stringify(st)); } catch (e) {}
    startMini(st);
  };
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-play-album]");
    if (!b || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || document.getElementById("musicPlayer")) return;
    e.preventDefault();
    try { await window.gtPlayAlbum(b.dataset.playAlbum); toast(T("Playing — the small player keeps going on every page")); }
    catch (err) { toast(T("Couldn't play it: %s", err.message)); }
  });
  // music in this page: the small player's, or the music player's own
  window.gtMusicOn = () => !!((mini && !mini.audio.paused) || (window.gtMusicCtl && !window.gtMusicCtl.audio.paused));

  // the frame pages open in while music plays
  let shell = null, shellTitle = document.title;
  const closeShell = () => {
    if (!shell) return;
    shell.remove(); shell = null;
    document.documentElement.classList.remove("shelled");
    document.title = shellTitle;
    if (!mini && window.gtMusicCtl) dropBar();
  };
  const openShell = (url, push) => {
    if (!shell) {
      shellTitle = document.title;
      shell = document.createElement("iframe");
      shell.id = "gtShell"; shell.name = "gtShellFrame"; shell.title = T("Page");
      shell.setAttribute("allow", "fullscreen; autoplay; picture-in-picture; encrypted-media; clipboard-write");
      shell.setAttribute("allowfullscreen", "");
      document.body.append(shell);
      document.documentElement.classList.add("shelled");
      if (!bar && window.gtMusicCtl) buildBar(window.gtMusicCtl); // from the music player: its sound, the small bar
      if (push !== false) history.pushState({ gtShell: 1 }, "", url || location.href);
      shell.addEventListener("load", () => {
        try {
          const w = shell.contentWindow;
          if (w.location.origin !== location.origin) return;
          document.title = w.document.title;
          history.replaceState({ gtShell: 1 }, "", w.location.href);
        } catch (e) {}
      });
    }
    if (url) shell.src = url;
    return shell;
  };
  window.addEventListener("popstate", (e) => {
    if (e.state && e.state.gtShell) { if (!shell) openShell(location.href, false); }
    else closeShell();
  });
  // pages that need the whole window (or are the music player itself) leave the frame
  const ownWindow = (u) => /^\/(music(\/|$|\?)|tv(\/|$)|logout|setup|login|static\/|media\/|img\/)/.test(u.pathname);
  const shellable = (href, target) => {
    if (target && target !== "_self") return null;
    let u; try { u = new URL(href, location.href); } catch (e) { return null; }
    if (u.origin !== location.origin || ownWindow(u)) return null;
    if (u.pathname === location.pathname && u.search === location.search && u.hash) return null; // a jump on this page
    return u;
  };
  // window listeners run after every other click handler, so links those
  // handle themselves are left alone
  window.addEventListener("click", (e) => {
    if (inShell || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = e.target.closest?.("a[href]");
    if (!a || a.hasAttribute("download") || !window.gtMusicOn()) return;
    const u = shellable(a.href, a.getAttribute("target"));
    if (!u) return;
    e.preventDefault();
    openShell(u.href);
  });
  window.addEventListener("submit", (e) => {
    if (inShell || e.defaultPrevented || !window.gtMusicOn()) return;
    const f = e.target;
    if (!(f instanceof HTMLFormElement) || f.method === "dialog" || e.submitter?.formMethod === "dialog" || f.closest("dialog") && (f.getAttribute("method") || "").toLowerCase() === "dialog") return; // a dialog's own buttons only close it
    if (!shellable(f.action, f.getAttribute("target"))) return;
    openShell(null);
    f.target = "gtShellFrame";
    setTimeout(() => f.removeAttribute("target"), 0);
  });
  // in the frame: the music player and full-window pages open in the window itself
  if (inShell) {
    document.addEventListener("click", (e) => {
      if (e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey) return;
      const a = e.target.closest("a[href]");
      if (!a || a.target) return;
      let u; try { u = new URL(a.href, location.href); } catch (err) { return; }
      if (u.origin === location.origin && ownWindow(u)) { e.preventDefault(); window.top.location.href = u.href; }
    });
    document.querySelectorAll('form[action="/logout"]').forEach((f) => (f.target = "_top"));
  }
  // a page's own "go there" (filters that apply themselves…) stays in the frame too
  window.gtGo = (url) => { if (!inShell && window.gtMusicOn() && shellable(url)) openShell(new URL(url, location.href).href); else location.href = url; };

  // ---------- "Browse…" next to boxes that take a folder or file path ----------
  // The page can't use the computer's own folder dialog (browsers don't hand
  // out real paths), so this lists the folders of the computer GoTracker runs
  // on: drives for admins, the media folders for everyone else.
  const ICON_FOLDER = `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`, ICON_FILE = `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6"/></svg>`;
  const pickPath = (opts) => new Promise((resolve) => {
    const dlg = document.createElement("dialog");
    dlg.className = "modal fs-pick";
    dlg.innerHTML = `<form method="dialog" class="stack"><div class="fs-head"><b>${opts.file ? TH("Choose a file") : opts.any ? TH("Choose a folder or file") : TH("Choose a folder")}</b><button class="icon-btn" value="cancel" aria-label="${TH("Close")}">${svgIcon("x")}</button></div>
      <div class="fs-roots"></div>
      <div class="fs-path row gap"><button type="button" class="btn small ghost fs-up" title="${TH("Up one folder")}" aria-label="${TH("Up one folder")}">${svgIcon("folder-up")}</button><input class="grow fs-input" spellcheck="false" aria-label="${TH("Folder")}"><button type="button" class="btn small fs-go">${TH("Go")}</button></div>
      <div class="fs-list" role="listbox" aria-label="${TH("Folders")}"></div>
      <p class="muted small fs-err" hidden></p>
      <div class="row gap fs-foot"><span class="muted small grow fs-chosen"></span><button class="btn ghost" value="cancel">${TH("Cancel")}</button>${opts.file ? "" : `<button type="button" class="btn primary fs-use">${TH("Use this folder")}</button>`}</div></form>`;
    document.body.append(dlg);
    const $d = (s) => dlg.querySelector(s);
    let cur = "";
    const done = (v) => { dlg.close(); dlg.remove(); resolve(v); };
    const open = async (p) => {
      const qs = new URLSearchParams({ path: p || "" });
      if (opts.file || opts.any) qs.set("files", opts.ext || ".*");
      let j = {};
      try { j = await fetch("/fs/browse?" + qs, { credentials: "same-origin" }).then((r) => r.json()); } catch (e) { j = { error: e.message }; }
      const roots = $d(".fs-roots"); roots.textContent = "";
      (j.roots || []).forEach((r) => { const b = document.createElement("button"); b.type = "button"; b.className = "chip inline"; b.textContent = r.name; b.title = r.path; b.addEventListener("click", () => open(r.path)); roots.append(b); });
      $d(".fs-err").hidden = !j.error; $d(".fs-err").textContent = j.error || "";
      // nothing chosen yet: start in the home folder (or the only place there is)
      if (!j.path) { if (!p && j.roots?.length) { const h = j.roots.find((r) => /^home$/i.test(r.name)) || (j.roots.length === 1 && j.roots[0]); if (h) open(h.path); } return; }
      cur = j.path; $d(".fs-input").value = cur; $d(".fs-chosen").textContent = opts.file ? "" : cur;
      $d(".fs-up").disabled = !j.parent; $d(".fs-up").onclick = () => j.parent && open(j.parent);
      const list = $d(".fs-list"); list.textContent = "";
      (j.items || []).forEach((it) => {
        const b = document.createElement("button"); b.type = "button"; b.className = "fs-item" + (it.dir ? " dir" : " file");
        b.innerHTML = it.dir ? ICON_FOLDER : ICON_FILE; b.append(" " + it.name); b.title = it.path;
        b.addEventListener("click", () => { if (it.dir) open(it.path); else done(it.path); });
        list.append(b);
      });
      if (!j.items?.length) { const e = document.createElement("p"); e.className = "muted small"; e.textContent = T("Nothing in here."); list.append(e); }
    };
    $d(".fs-go").addEventListener("click", () => open($d(".fs-input").value.trim()));
    $d(".fs-input").addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); open($d(".fs-input").value.trim()); } });
    $d(".fs-use")?.addEventListener("click", () => cur && done(cur));
    dlg.addEventListener("close", () => { if (dlg.isConnected) { dlg.remove(); resolve(null); } });
    dlg.showModal();
    open(opts.start || "");
  });
  const addPicker = (el) => {
    let kind = el.dataset.pick;
    const b = document.createElement("button");
    b.type = "button"; b.className = "btn small ghost pick-btn";
    b.innerHTML = (kind === "file" ? ICON_FILE : ICON_FOLDER) + ` ${TH("Browse…")}`;
    b.title = kind === "file" ? T("Pick the program on this computer") : kind === "lines" ? T("Add a folder from this computer") : T("Pick a folder on this computer");
    el.insertAdjacentElement("afterend", b);
    b.addEventListener("click", async () => {
      kind = el.dataset.pick; // a row of the media folders can turn from a folder into a file
      const last = kind === "lines" ? (el.value.trim().split("\n").pop() || "") : el.value.trim();
      // the computer's own dialog when this browser is on the computer GoTracker
      // runs on; otherwise (or if it can't be shown) GoTracker's folder list
      let v = null, native = false;
      if (kind !== "any" && !b.dataset.webOnly) {
        b.disabled = true;
        const old = b.innerHTML;
        b.innerHTML = `${svgIcon("clock")} ${TH("A window opened…")}`;
        b.title = T("Choose in the window that opened on this computer (it may be behind the browser)");
        try {
          const j = await post("/fs/native", { kind: kind === "file" ? "file" : "folder", ext: el.dataset.ext || "", start: last });
          if (j.unavailable) b.dataset.webOnly = "1";
          else { native = true; v = j.path || null; }
        } catch (e) { b.dataset.webOnly = "1"; }
        b.disabled = false; b.innerHTML = old;
      }
      if (!native) v = await pickPath({ file: kind === "file", any: kind === "any", ext: el.dataset.ext, start: last });
      if (!v) return;
      if (kind === "lines") el.value = (el.value.trim() ? el.value.trim() + "\n" : "") + v;
      else el.value = v;
      el.dispatchEvent(new Event("input", { bubbles: true }));
      el.dispatchEvent(new Event("change", { bubbles: true }));
    });
  };
  $$("[data-pick]").forEach(addPicker);

  // media folders (Data Providers): a row per folder, with the library it's for
  const mfRows = document.getElementById("mfRows"), mfTpl = document.getElementById("mfRowTpl");
  if (mfRows && mfTpl) {
    document.querySelector("[data-mf-add]")?.addEventListener("click", () => {
      const row = mfTpl.content.firstElementChild.cloneNode(true);
      mfRows.append(row); mfKind(row);
      row.querySelectorAll("[data-pick]").forEach(addPicker);
      row.querySelector("input")?.focus();
    });
    // an unticked box isn't sent, so its answer goes in the hidden field beside it
    // what a row is decides its hint, whether a file is picked, and what Test reads
    const mfProv = { calibre: "calibrelocal", playnite: "playnitelocal", steam: "installedgames", epic: "installedgames", gog: "installedgames", nfo: "nfo", comicinfo: "comicinfo", epub: "epublocal" };
    const mfKind = (row) => {
      const sel = row.querySelector("select"), o = sel.selectedOptions[0], app = sel.value.startsWith("app:") ? sel.value.slice(4) : "", inp = row.querySelector("input");
      row.classList.toggle("is-app", Boolean(app));
      inp.dataset.pick = o?.hasAttribute("data-file") ? "file" : "folder";
      inp.placeholder = o?.dataset.eg || T("D:\\Media");
      row.querySelector("[data-mf-hint]").textContent = o?.dataset.hint || "";
      const t = row.querySelector("[data-test-provider]");
      t.dataset.testProvider = mfProv[app] || ""; t.dataset.testPart = mfProv[app] === "installedgames" ? app : "";
      const out = row.querySelector(".test-result"); out.textContent = ""; out.className = "test-result small";
    };
    mfRows.querySelectorAll(".mf-row").forEach(mfKind);
    mfRows.addEventListener("change", (e) => { if (e.target.matches("select")) mfKind(e.target.closest(".mf-row")); });
    const mfLocal = (b) => { b.previousElementSibling.value = b.checked ? "1" : "0"; };
    mfRows.addEventListener("change", (e) => { if (e.target.matches("[data-mf-local]")) mfLocal(e.target); });
    mfRows.addEventListener("click", (e) => {
      const x = e.target.closest("[data-mf-remove]");
      if (!x) return;
      const row = x.closest(".mf-row");
      if (mfRows.querySelectorAll(".mf-row").length > 1) row.remove();
      else { row.querySelector("input").value = ""; row.querySelector("select").value = ""; mfKind(row); const b = row.querySelector("[data-mf-local]"); b.checked = false; mfLocal(b); }
    });
  }

  // Ctrl+Enter (Cmd+Enter on a Mac) posts a comment
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" || !(e.ctrlKey || e.metaKey) || e.isComposing) return;
    const ta = e.target.closest?.(".comment-form textarea");
    if (!ta || !ta.value.trim()) return;
    e.preventDefault();
    ta.form.requestSubmit();
  });

  // links that open a tab and then scroll to a part of it ("+ 5 more tags" → Details)
  document.addEventListener("click", (e) => {
    const a = e.target.closest?.("a[data-goto]");
    if (!a) return;
    const go = () => document.getElementById(a.dataset.goto)?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
    setTimeout(go, 80);
  });

  // entry page: the quick bar sits on its own row right under the tabs, as
  // wide as the page (labels hidden, the icons keep their tooltips; the
  // progress bar takes the spare width). It shows on the Overview tab only.
  {
    const qb = document.getElementById("quickbar"), row = document.getElementById("tabsRow");
    const nav = row?.querySelector(".entry-tabs");
    if (qb && row && nav && !qb.closest(".ent-new")) { // Stage and Workbench keep it in their own card
      qb.classList.add("in-tabs", "under-tabs");
      row.append(qb);
      // Owned, Screenshots, Files and Comments keep their names while the tabs
      // fit on one line, and become icons only when they don't
      const fitTabs = () => {
        nav.classList.remove("tight");
        const links = nav.querySelectorAll("a[data-tab]");
        const top = links[0]?.getBoundingClientRect().top ?? 0;
        if ([...links].some((a) => Math.abs(a.getBoundingClientRect().top - top) > 4) || nav.scrollWidth > nav.clientWidth + 1) nav.classList.add("tight");
      };
      const size = () => { fitTabs(); qb.style.setProperty("--tabs-h", Math.round(nav.getBoundingClientRect().height) + "px"); }; // the same height as the tabs
      size();
      let t = 0;
      addEventListener("resize", () => { clearTimeout(t); t = setTimeout(size, 120); });
    }
  }

  // a filter box over tiles (Studios)
  $$("[data-filter-tiles]").forEach((inp) => inp.addEventListener("input", () => {
    const q = inp.value.trim().toLowerCase();
    $$(inp.dataset.filterTiles).forEach((tile) => { tile.hidden = Boolean(q) && !(tile.dataset.search || "").includes(q); });
  }));

  // The player is only loaded when you click "Load the player" (nothing is
  // fetched from the video site before that); a warning shows when the video
  // can't be played any more.
  const trailerPlayer = (box, src, title, again) => {
    const f = document.createElement("iframe");
    f.title = title || T("Trailer"); f.allowFullscreen = true; f.referrerPolicy = "strict-origin";
    f.allow = "autoplay; encrypted-media; fullscreen; picture-in-picture";
    const yt = /^https:\/\/www\.youtube(-nocookie)?\.com\/embed\//.test(src);
    f.src = yt ? `${src}?autoplay=1&rel=0&playsinline=1&enablejsapi=1&origin=${encodeURIComponent(location.origin)}` : src + "?autoplay=1";
    box.replaceChildren(f);
    if (yt && !again) f.addEventListener("load", () => ytGuard(f, () => { trailerPlayer(box, src, title, true); return box.querySelector("iframe") || document.createElement("span"); }), { once: true });
    if (yt) f.addEventListener("load", () => {
      let origin = "https://www.youtube.com";
      try { origin = new URL(f.src).origin; } catch (e) {}
      try { f.contentWindow?.postMessage(JSON.stringify({ event: "listening", id: 1 }), origin); } catch (e) {}
      window.addEventListener("message", (e) => {
        if (e.source !== f.contentWindow) return;
        try {
          const m = JSON.parse(e.data);
          if (m && m.event === "onError" && !box.parentNode.querySelector(".tr-err")) {
            const w = document.createElement("p"); w.className = "warn small tr-err";
            w.innerHTML = svgIcon("alert"); w.append(` ${T("This video can't be played here any more (removed, private or not allowed on other sites). Use “Change video” to pick another.")}`);
            box.after(w);
          }
        } catch (_) {}
      });
    }, { once: true });
  };
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-trailer-load]");
    if (!b) return;
    const box = b.closest("[data-trailer-src]");
    const src = box?.dataset.trailerSrc || "";
    if (!/^https:\/\/(www\.youtube(-nocookie)?\.com\/embed\/[\w-]+|embed\.nicovideo\.jp\/watch\/(sm|so|nm)\d+)$/.test(src)) return;
    if (!(await askTrailers(false))) return;
    trailerPlayer(box, src, box.dataset.trailerTitle);
  });
  // entry pages: the Trailer section for titles without one of their own
  // (the video their hover preview plays, found on YouTube or Niconico)
  const trBox = $("[data-trailer-lookup]");
  if (trBox) {
    const none = $("[data-trailer-none]", trBox);
    new Promise((ok) => window.gtAfterPaint(ok)).then(() => fetch(`/entry/${encodeURIComponent(trBox.dataset.trailerLookup)}/trailer.json`, { credentials: "same-origin" })).then((r) => { if (!r.ok) throw new Error(r.status); return r.json(); }).then((d) => {
      if (d && d.consent) {
        if (none) {
          none.lastChild.textContent = ` ${T("Trailers are off, so none is looked up.")} `;
          const b = document.createElement("button"); b.type = "button"; b.className = "btn small"; b.dataset.trailers = "agree"; b.textContent = T("Turn trailers on…");
          none.append(b);
        }
        return;
      }
      if (!d || !/^https:\/\/(www\.youtube(-nocookie)?\.com\/embed\/[\w-]+|embed\.nicovideo\.jp\/watch\/(sm|so|nm)\d+)$/.test(d.src || "")) {
        if (none) none.lastChild.textContent = ` ${T("No video was found for this entry. Paste a link under “Change video” to add one.")}`;
        return;
      }
      const box = $(".video", trBox);
      box.dataset.trailerSrc = d.src; box.dataset.trailerTitle = d.title || T("Trailer");
      const b = document.createElement("button");
      b.type = "button"; b.className = "tr-load"; b.dataset.trailerLoad = "";
      b.title = T("Nothing is loaded from the video site until you click");
      b.innerHTML = `<span>${svgIcon("play")} ${TH("Load the player")}</span>`;
      box.replaceChildren(b);
      box.hidden = false;
      none?.remove();
      const note = $("[data-trailer-note]", trBox);
      if (note) note.textContent = T("%sfound automatically on %s", d.title ? d.title + " · " : "", d.kind === "niconico" ? "Niconico" : "YouTube");
    }).catch(() => {
      if (none) { none.classList.add("warn"); none.lastChild.textContent = ` ${T("Couldn't look for a video just now.")}`; }
    });
  }

  // mobile nav
  const menu = $("#menuBtn");
  if (menu) {
    menu.addEventListener("click", () => document.body.classList.toggle("nav-open"));
    $("#scrim").addEventListener("click", () => document.body.classList.remove("nav-open"));
  }

  // entry page: remove a finish date from something that isn't completed
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-clear-end]");
    if (!b) return;
    ev.preventDefault();
    try {
      await post(`/entry/${b.dataset.clearEnd}/quick`, { action: "clear_end" });
      b.closest(".stray-end-chip")?.remove();
      toast(T("Finish date cleared"));
      setTimeout(() => reloadKeep(), 500);
    } catch (e) { toast(e.message); }
  });

  // list views: a column heading sorts by it; clicking the sorted one again
  // turns the order round. Numbers and dates start highest / newest first.
  document.addEventListener("click", (e) => {
    const b = e.target.closest(".th-sort[data-sort]");
    const form = $("#libFilters");
    if (!b || !form) return;
    const sort = form.querySelector("select[name=sort]"), dir = form.querySelector("[name=dir]");
    if (!sort || !dir) return;
    const k = b.dataset.sort;
    if (sort.value === k) dir.value = dir.value === "desc" ? "asc" : "desc";
    else { sort.value = k; dir.value = k === "title" || k === "status" || k === "format" ? "asc" : "desc"; }
    form.querySelector("[name=page]")?.remove();
    form.requestSubmit ? form.requestSubmit() : form.submit();
  });

  // seamless scrolling: the next page is added as you reach the end of the list
  let seamStop = null;
  window.gtSeamless = (back) => {
    seamStop?.(); seamStop = null;
    const pager = $(".pager[data-seamless]");
    const list = $("[data-entries]");
    if (!pager || !list || !("IntersectionObserver" in window)) return;
    let next = pager.querySelector("a[data-next]")?.href;
    if (!next) return;
    pager.innerHTML = `<span class="muted small seamless-status">${TH("Scroll for more…")}</span>`;
    const status = pager.querySelector(".seamless-status");
    let busy = false;
    const gone = new AbortController();
    // far from the screen (about three screens away), cards drop their images
    // and effects, keeping their size so nothing jumps; they come back on the way up
    const far = new IntersectionObserver((es) => {
      es.forEach((e) => {
        const el = e.target;
        if (!e.isIntersecting) {
          // the observer measured it already: asking the card itself, between
          // changes to the others, made the browser lay out the page once a card
          const h = Math.round(e.boundingClientRect.height);
          if (el.classList.contains("gt-far") || !h) return;
          el.style.containIntrinsicSize = `auto ${h}px`;
          el.querySelectorAll("img[src]").forEach((im) => { im.dataset.farSrc = im.getAttribute("src"); im.removeAttribute("src"); });
          el.classList.add("gt-far");
        } else {
          back(el);
        }
      });
    }, { rootMargin: "300% 0px" });
    // bring a card's images back. The card is shown first, and the images load
    // straight away: a lazy image given its address again inside a card that
    // was hidden sometimes waited for the mouse to pass over it
    function back(el) {
      el.classList.remove("gt-far");
      el.querySelectorAll("img[data-far-src]").forEach((im) => { im.loading = "eager"; im.setAttribute("src", im.dataset.farSrc); delete im.dataset.farSrc; });
    }
    // and a safety net: once scrolling stops, any card on screen still
    // missing its picture gets it back
    let settle = 0;
    window.addEventListener("scroll", () => {
      clearTimeout(settle);
      settle = setTimeout(() => {
        const h = innerHeight;
        const cards = new Set([...list.querySelectorAll("img[data-far-src]")].map((im) => im.closest("[data-entries] > *") || im));
        [...cards].filter((c) => { const r = c.getBoundingClientRect(); return r.bottom > -h && r.top < h * 2; }).forEach(back); // all measured, then all changed
      }, 150);
    }, { passive: true, signal: gone.signal });
    const watch = (els) => els.forEach((c) => far.observe(c));
    watch([...list.children]);
    // how far you got (pages added, scroll position) is kept for this page, so
    // coming back to it (Back, or a reload) adds those pages again and returns
    // to the same place instead of the top
    const KEY = "gt-seam:" + location.pathname + location.search;
    let added = 0;
    const remember = () => { try { sessionStorage.setItem(KEY, JSON.stringify({ n: added, y: Math.round(scrollY), t: Date.now() })); } catch (e) {} };
    let saveT = 0;
    addEventListener("scroll", () => { clearTimeout(saveT); saveT = setTimeout(remember, 200); }, { passive: true, signal: gone.signal });
    addEventListener("pagehide", remember, { signal: gone.signal });
    // the page after this one is fetched ahead, so it is there before the end is reached
    let ahead = null;
    const fetchNext = () => {
      if (!next) return null;
      if (!ahead) {
        ahead = fetch(next, { credentials: "same-origin" }).then((r) => { if (!r.ok) throw new Error(r.status); return r.text(); });
        ahead.catch(() => { ahead = null; }); // asked again the next time
      }
      return ahead;
    };
    const loadMore = async () => {
      const doc = new DOMParser().parseFromString(await fetchNext(), "text/html");
      ahead = null;
      const more = doc.querySelector("[data-entries]");
      if (more) {
        const cards = [...more.children].map((c) => document.importNode(c, true)), f = document.createDocumentFragment();
        f.append(...cards); list.append(f); // all at once: the page is laid out one time, not once a card
        watch(cards);
      }
      next = doc.querySelector(".pager a[data-next]")?.href || "";
      added++;
      const pg = doc.querySelector(".pager .muted")?.textContent || "";
      status.textContent = next ? T("Scroll for more… (%s)", pg.toLowerCase()) : T("That's everything.");
      if (next) (window.requestIdleCallback || setTimeout)(fetchNext);
    };
    // three screens before the end. It goes on until the end is that far away
    // again: the observer only speaks up when that changes, so one page at a
    // time could leave a fast scroll waiting at the bottom
    const AHEAD = 3;
    const near = () => pager.getBoundingClientRect().top < innerHeight * (AHEAD + 1);
    const io = new IntersectionObserver(async (es) => {
      if (!es.some((e) => e.isIntersecting) || busy || !next) return;
      busy = true;
      status.textContent = T("Loading more…"); status.classList.add("loading");
      try {
        while (next && near()) await loadMore();
        // watched anew, so it reports again: when the end came close once more
        // before the browser noticed it had been far, it would stay silent
        io.unobserve(pager); if (next) io.observe(pager);
      } catch (e) { status.textContent = T("Couldn't load more — scroll to try again."); }
      status.classList.remove("loading");
      busy = false;
    }, { rootMargin: `${AHEAD * 100}% 0px` });
    seamStop = () => { remember(); clearTimeout(saveT); next = ""; gone.abort(); io.disconnect(); far.disconnect(); };
    let saved = null;
    try { saved = JSON.parse(sessionStorage.getItem(KEY) || "null"); } catch (e) {}
    const navType = performance.getEntriesByType?.("navigation")?.[0]?.type || "";
    if (saved && saved.n > 0 && Date.now() - saved.t < 6 * 3600e3 && (back || (back === undefined && (navType === "back_forward" || navType === "reload")))) {
      if ("scrollRestoration" in history) history.scrollRestoration = "manual";
      busy = true;
      (async () => {
        status.textContent = T("Bringing back where you were…"); status.classList.add("loading");
        try { while (added < saved.n && next) await loadMore(); } catch (e) {}
        status.classList.remove("loading");
        // twice: pictures above may still change the height on the first frame
        scrollTo(0, saved.y);
        requestAnimationFrame(() => scrollTo(0, saved.y));
        busy = false;
        if (next) io.observe(pager);
      })();
    } else {
      io.observe(pager);
    }
  };
  window.gtSeamless();

  // ---------- a library's status tabs: the tab's titles come into this page ----------
  // Loading a whole page for them made the selection stop halfway and jump, and
  // the covers of a long list turn up one by one. Here the selection slides at
  // once, the titles are fetched meanwhile, and they rise in with their covers
  // ready. Whatever has data-lib-part in library.html is replaced; when the two
  // pages don't match part for part, the tab opens as an ordinary page.
  {
    const TABS = ".lib-head .status-tabs, .lw-facets .status-tabs";
    const nav = $(TABS), here = $('[data-lib-part="results"]');
    if (nav && here && !here.querySelector(".theatre")) {
      let seq = 0, shown = location.pathname + location.search, typed = false;
      document.addEventListener("input", (e) => { if (e.target.matches("#libFilters input[name=q]")) typed = true; });
      document.addEventListener("change", (e) => { if (e.target.closest("#libFilters") && e.target.name !== "q") typed = false; });
      document.addEventListener("click", (e) => { if (e.target.closest("#libFilters button")) typed = false; });
      const parts = (root) => new Map([...root.querySelectorAll("[data-lib-part]")].map((el) => [el.dataset.libPart, el]));
      const statusOf = (href) => new URL(href, location.href).searchParams.get("status");
      const mark = (row, st) => {
        const to = [...row.querySelectorAll("a[data-tab-key]")].find((a) => a.dataset.tabKey === st);
        if (!to || to.classList.contains("active")) return;
        window.gtTabMove(row, () => row.querySelectorAll("a[data-tab-key]").forEach((a) => { a.classList.toggle("active", a === to); if (a === to) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current"); }));
      };
      const rows = () => $$(".status-tabs");
      const load = async (href, push, tab, inPlace) => {
        const my = ++seq, st = tab || statusOf(href);
        if (st !== null) rows().forEach((row) => mark(row, st || "all"));
        parts(document).get("results")?.classList.add("lib-going");
        let doc;
        try {
          const r = await fetch(href, { credentials: "same-origin" });
          if (!r.ok || r.redirected) throw new Error(r.status);
          doc = new DOMParser().parseFromString(await r.text(), "text/html");
        } catch (e) { if (my === seq) location.href = href; return; }
        if (my !== seq) return; // another tab was picked meanwhile
        const now = parts(document), then = parts(doc);
        const fits = now.size === then.size && [...now.keys()].every((k) => then.has(k)) && !then.get("results").querySelector(".theatre");
        if (!fits) { location.href = href; return; }
        const fresh = document.importNode(then.get("results"), true);
        // the covers at the top are ready before they're shown (not waiting long for a slow disk)
        const first = [...fresh.querySelectorAll("img:not([loading=lazy])")].slice(0, 24);
        await Promise.race([Promise.allSettled(first.map((im) => im.decode())), new Promise((ok) => setTimeout(ok, 250))]);
        if (my !== seq) return;
        window.gtSeamless(false); seamStop?.(); seamStop = null;
        if (inPlace) history.replaceState(history.state, "", href);
        else if (push) { history.pushState({ gtLib: 1 }, "", href); window.gtTrailAdd?.(); }
        shown = location.pathname + location.search;
        const stuck = $(".stuck-tabs.on");
        now.forEach((el, k) => {
          const nu = then.get(k);
          if (k === "results") el.replaceWith(fresh);
          else if (el.tagName === "A") el.setAttribute("href", nu.getAttribute("href"));
          else el.replaceWith(document.importNode(nu, true));
        });
        const theirs = doc.querySelector(TABS);
        const on = theirs?.querySelector("a.active[data-tab-key]")?.dataset.tabKey;
        if (st === null && on) rows().forEach((row) => mark(row, on)); // Back to a page opened on its usual tab
        nav.querySelectorAll("a[data-tab-key]").forEach((a) => {
          const t = [...(theirs?.querySelectorAll("a[data-tab-key]") || [])].find((x) => x.dataset.tabKey === a.dataset.tabKey), n = t?.querySelector("em"), m = a.querySelector("em");
          if (n && m) m.textContent = n.textContent;
          if (t) $$(`.status-tabs a[data-tab-key="${CSS.escape(a.dataset.tabKey)}"]`).forEach((x) => x.setAttribute("href", t.getAttribute("href")));
        });
        const pin = nav.querySelector(".tab-pin"), pin2 = theirs?.querySelector(".tab-pin");
        if (pin && pin2) { ["class", "data-default-tab", "aria-pressed", "title"].forEach((k) => pin.setAttribute(k, pin2.getAttribute(k) || "")); }
        const bn = doc.querySelector(".lib-banner")?.style.backgroundImage.match(/url\(["']?(.*?)["']?\)/);
        if (bn && window.gtBannerShow) window.gtBannerShow(bn[1]);
        if (stuck) scrollTo(0, Math.max(0, fresh.getBoundingClientRect().top + scrollY - stuck.getBoundingClientRect().bottom - 16));
        window.gtSeamless(!push);
        document.dispatchEvent(new CustomEvent("gt:swapped"));
      };
      // the Workbench design's filters change the list in place too
      document.addEventListener("click", (e) => {
        const a = e.target.closest("a[data-lib-go]");
        if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.button) return;
        e.preventDefault();
        load(a.href, true);
      });
      window.gtLibGo = (href, tab, filter) => {
        if (!$('[data-lib-part="results"]') || new URL(href).pathname !== location.pathname) return false;
        if (filter) {
          // only for what was typed: a change of view or order draws the whole page
          const a = new URLSearchParams(new URL(href).search), b = new URLSearchParams(location.search), skip = ["q", "page"];
          const same = [...new Set([...a.keys(), ...b.keys()])].every((k) => skip.includes(k) || a.get(k) === b.get(k) || typed);
          if (!same) return false;
        }
        load(href, true, tab, filter);
        return true;
      };
      addEventListener("popstate", () => {
        if (location.pathname + location.search === shown || document.documentElement.classList.contains("shelled")) return;
        load(location.href, false);
      });
    }
  }

  // Owned & Inventory: a copy is edited where it is listed
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-inv-edit]"), dlg = $("#modal");
    if (!b || !dlg || e.ctrlKey || e.metaKey || e.shiftKey || e.button) return;
    e.preventDefault();
    try {
      const q = new URLSearchParams({ inv: b.dataset.inv || "", back: location.pathname + location.search });
      const r = await fetch(`/entry/${encodeURIComponent(b.dataset.invEdit)}/inventory/form?${q}`, { credentials: "same-origin" });
      if (!r.ok || r.redirected) throw new Error(r.status);
      const doc = new DOMParser().parseFromString(await r.text(), "text/html");
      const x = document.createElement("button"); x.type = "button"; x.className = "icon-btn modal-x"; x.setAttribute("aria-label", T("Close")); x.innerHTML = svgIcon("x");
      x.addEventListener("click", () => dlg.close());
      $("#modalBody").replaceChildren(x, ...[...doc.body.childNodes].map((n) => document.importNode(n, true)));
      dlg.showModal();
      $("#modalBody form input:not([type=hidden])")?.focus();
    } catch (err) { location.href = b.href; }
  });

  // entry page: the heart button
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-entry-fav]");
    if (!b) return;
    ev.preventDefault();
    try {
      await post(`/entry/${b.dataset.entryFav}/quick`, { action: "favorite" });
      const on = !b.classList.contains("on");
      b.classList.toggle("on", on);
      b.setAttribute("aria-pressed", on ? "true" : "false");
      b.title = on ? T("Remove from favourites") : T("Add to favourites");
      const lab = b.querySelector("span"); if (lab) lab.textContent = on ? T("Favourited") : T("Favourite");
      sfx("tick");
      toast(on ? T("Added to favourites") : T("Removed from favourites"));
    } catch (e) { toast(e.message); }
  });

  // card hover buttons: favourite, add to a list
  let listMenu = null;
  const closeListMenu = () => { listMenu?.remove(); listMenu = null; };
  document.addEventListener("click", async (ev) => {
    const fav = ev.target.closest(".card-fav");
    if (fav) {
      ev.preventDefault();
      try {
        await post(`/entry/${fav.dataset.entry}/quick`, { action: "favorite" });
        const on = !fav.classList.contains("on");
        fav.classList.toggle("on", on);
        fav.title = on ? T("Remove from favourites") : T("Add to favourites");
        sfx("tick");
        toast(on ? T("Added to favourites") : T("Removed from favourites"));
      } catch (e) { toast(e.message); }
      return;
    }
    const lb = ev.target.closest(".card-list");
    if (lb) {
      ev.preventDefault();
      const again = listMenu && listMenu.dataset.entry === lb.dataset.entry;
      closeListMenu();
      if (again) return;
      const id = lb.dataset.entry;
      const menu = document.createElement("div");
      menu.className = "card-list-menu";
      menu.dataset.entry = id;
      menu.setAttribute("role", "menu");
      menu.innerHTML = `<p class="muted small">${TH("Loading lists…")}</p>`;
      document.body.append(menu);
      const r = lb.getBoundingClientRect();
      menu.style.top = Math.min(r.bottom + 6 + window.scrollY, window.scrollY + window.innerHeight - 260) + "px";
      menu.style.left = Math.max(8, Math.min(r.left + window.scrollX - 80, window.scrollX + document.documentElement.clientWidth - 248)) + "px";
      listMenu = menu;
      const render = (j) => {
        menu.textContent = "";
        const h = document.createElement("b"); h.textContent = T("Add to list"); menu.append(h);
        (j.lists || []).forEach((l) => {
          const lab = document.createElement("label"); lab.className = "check";
          const cb = document.createElement("input"); cb.type = "checkbox"; cb.checked = l.in;
          cb.addEventListener("change", async () => {
            try { await post(`/entry/${id}/lists.json`, { list: l.id, in: cb.checked ? "1" : "0" }); toast(cb.checked ? T("Added to “%s”", l.name) : T("Removed from “%s”", l.name)); }
            catch (e) { cb.checked = !cb.checked; toast(e.message); }
          });
          lab.append(cb, " " + l.name); menu.append(lab);
        });
        const nf = document.createElement("form"); nf.className = "row gap";
        const ni = document.createElement("input"); ni.placeholder = T("New list…"); ni.setAttribute("aria-label", T("New list name"));
        const nb = document.createElement("button"); nb.className = "btn small"; nb.textContent = T("Add");
        nf.append(ni, nb);
        nf.addEventListener("submit", async (e) => {
          e.preventDefault();
          if (!ni.value.trim()) return;
          try { render(await post(`/entry/${id}/lists.json`, { new_list: ni.value.trim(), in: "1" })); toast(T("Added to the new list")); }
          catch (err) { toast(err.message); }
        });
        menu.append(nf);
      };
      try { render(await fetch(`/entry/${id}/lists.json`, { credentials: "same-origin" }).then((x) => x.json())); }
      catch (e) { menu.textContent = e.message; }
      return;
    }
    if (listMenu && !ev.target.closest(".card-list-menu")) closeListMenu();
  });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeListMenu(); });

  // quick +1 on cards and list rows
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest(".quick-inc");
    if (!b) return;
    ev.preventDefault();
    b.disabled = true;
    try {
      const j = await post(`/entry/${b.dataset.entry}/quick`, { action: b.dataset.action || "inc" });
      $$(`[data-prog="${j.id}"]`).forEach((el) => {
        const unit = el.textContent.replace(/^[\d/\s]+/, "");
        el.textContent = `${j.progress}${j.total ? "/" + j.total : ""}${unit ? " " + unit.trim() : ""}`;
      });
      const card = b.closest(".card");
      if (card) {
        const bar = $(".pbar i", card);
        if (bar) bar.style.width = j.pct + "%";
        const chip = $(".chip", card);
        if (chip) { chip.textContent = j.status_label; chip.className = "chip st-" + j.status; }
        if (j.status === "completed") b.remove();
      }
      const nu = b.closest(".nextup");
      if (nu) { // Next up: move the card on to the next one
        const bar = $(".pbar i", nu); if (bar) bar.style.width = j.pct + "%";
        const next = $(".nu-body .muted.small", nu);
        if (next) next.textContent = j.status === "completed" ? T("Finished") : T("Next: #%s%s", j.progress + 1, j.total ? ` (${j.progress}/${j.total})` : "");
        b.title = T("Mark #%s watched", j.progress + 1);
        if (j.status === "completed") nu.classList.add("done");
      }
      sfx(j.status === "completed" ? "complete" : "plus");
      toast(T("Progress %s%s%s", j.progress, j.total ? " / " + j.total : "", j.status === "completed" ? " — completed" : ""));
    } catch (e) {
      toast(T("Error: %s", e.message));
    } finally {
      b.disabled = false;
    }
  });

  // turning a metadata site on: agree to its terms first (and, for the
  // unofficial ones that start off, read what that means)
  const askTerms = (c) => new Promise((resolve) => {
    const d = c.dataset, dlg = document.createElement("dialog");
    dlg.className = "modal terms-dlg";
    dlg.innerHTML = `<form method="dialog" class="stack"><h2></h2><p class="note-warn small terms-warn" hidden></p>
      <p class="terms-lic"></p><p><a class="terms-link" target="_blank" rel="noopener"></a></p>
      <label class="check"><input type="checkbox" class="terms-ok"> <span></span></label>
      <div class="row gap form-actions"><button class="btn ghost" value="no">${TH("Cancel")}</button><button class="btn primary terms-yes" value="yes" disabled>${TH("Turn on")}</button></div></form>`;
    const q = (s) => dlg.querySelector(s);
    q("h2").textContent = T("Turn on %s?", d.terms);
    if (d.warnOn) { q(".terms-warn").hidden = false; q(".terms-warn").textContent = d.warnOn; }
    q(".terms-lic").textContent = T("%s's data is used under: %s.", d.terms, d.termsLicence);
    const a = q(".terms-link");
    if (/^https:\/\//.test(d.termsUrl)) a.href = d.termsUrl;
    a.textContent = ("termsSite" in d ? T("Its terms are on %s's site", d.terms) : T("Read %s's terms", d.terms)) ; a.insertAdjacentHTML("beforeend", " " + svgIcon("external"));
    q(".terms-ok + span").textContent = T("I've read and agree to %s's terms", d.terms);
    q(".terms-ok").addEventListener("change", (e) => { q(".terms-yes").disabled = !e.target.checked; });
    dlg.addEventListener("close", () => { const ok = dlg.returnValue === "yes"; dlg.remove(); resolve(ok); });
    document.body.append(dlg);
    dlg.showModal();
  });
  const termsKey = (c) => c.name.replace(/^(on|enabled)_/, "");
  const needsTerms = (c) => !!c.dataset.terms && !c.defaultChecked && !c.form?.querySelector(`input[name="agree_${CSS.escape(termsKey(c))}"]`);
  const agreeTo = async (c) => {
    if (!(await askTerms(c))) return false;
    const h = document.createElement("input");
    h.type = "hidden"; h.name = "agree_" + termsKey(c); h.value = "1";
    c.form?.append(h);
    return true;
  };
  // "Toggle both": one box for the others in its row. It is ticked when they
  // all are, and shows a dash when only some are.
  const rowBoxes = (b) => $$("input[type=checkbox]:not([data-toggle-both])", b.closest("tr"));
  const syncBoth = (b) => {
    const on = rowBoxes(b).filter((x) => x.checked).length;
    b.checked = on === rowBoxes(b).length;
    b.indeterminate = on > 0 && !b.checked;
  };
  $$("[data-toggle-both]").forEach(syncBoth);
  document.addEventListener("reset", () => setTimeout(() => $$("[data-toggle-both]").forEach(syncBoth), 0));
  document.addEventListener("input", (ev) => {
    const b = ev.target.closest?.("tr")?.querySelector("[data-toggle-both]");
    if (b && b !== ev.target) syncBoth(b);
  });
  document.addEventListener("change", async (ev) => {
    const c = ev.target;
    if (!(c instanceof HTMLInputElement)) return;
    if (c.matches("[data-toggle-both]")) {
      const on = c.checked, boxes = rowBoxes(c), ask = on && boxes.find((x) => !x.checked && needsTerms(x));
      if (ask) { // the terms are asked once for both
        syncBoth(c);
        if (!(await agreeTo(ask))) return;
      }
      boxes.forEach((x) => { x.checked = on; });
      syncBoth(c);
      return;
    }
    if (!c.checked || c.defaultChecked) return;
    if (c.dataset.terms) {
      if (!needsTerms(c)) return;
      c.checked = false;
      const both = c.closest("tr")?.querySelector("[data-toggle-both]");
      if (both) syncBoth(both);
      if (!(await agreeTo(c))) return;
      c.checked = true;
      c.dispatchEvent(new Event("input", { bubbles: true }));
      return;
    }
    if (c.dataset.warnOn && !confirm(c.dataset.warnOn)) c.checked = false;
  });

  // confirmations
  document.addEventListener("submit", (ev) => {
    const f = ev.target;
    const msg = ev.submitter?.dataset.confirm || f.dataset.confirm; // a button can ask its own question
    if (msg && !confirm(msg)) ev.preventDefault();
  }, true);

  // star rating widget (5 stars; half steps when step < 1)
  function wireStars(root) { $$(".stars", root).forEach((w) => {
    const input = $("input", w);
    const max = parseFloat(w.dataset.max) || 5;
    const step = parseFloat(w.dataset.step) || 0.5;
    const stars = $$(".star", w);
    const paint = (v) => stars.forEach((s, i) => {
      s.classList.toggle("full", v >= i + 1);
      s.classList.toggle("half", v > i && v < i + 1);
    });
    const valueAt = (s, ev) => {
      const i = parseInt(s.dataset.i, 10);
      const r = s.getBoundingClientRect();
      const half = step < 1 && ev.clientX - r.left < r.width / 2;
      return Math.min(max, i + (half ? 0.5 : 1));
    };
    stars.forEach((s) => {
      s.addEventListener("mousemove", (ev) => paint(valueAt(s, ev)));
      s.addEventListener("click", (ev) => { input.value = valueAt(s, ev); paint(parseFloat(input.value)); });
    });
    w.addEventListener("mouseleave", () => paint(parseFloat(input.value) || 0));
    $(".clear-score", w).addEventListener("click", () => { input.value = ""; paint(0); });
    input.addEventListener("gt-sync", () => paint(parseFloat(input.value) || 0)); // value changed elsewhere (quick bar)
    paint(parseFloat(input.value) || 0);
  }); }
  wireStars(document);

  // smiley rating
  $$(".smileys").forEach((w) => {
    const input = $("input", w);
    const btns = $$("button", w);
    const paint = () => btns.forEach((b) => b.classList.toggle("on", b.dataset.v === input.value && b.dataset.v !== "0"));
    btns.forEach((b) => b.addEventListener("click", () => { input.value = b.dataset.v === "0" ? "" : b.dataset.v; paint(); }));
    input.addEventListener("gt-sync", paint);
    paint();
  });

  // "show more" description
  $$("[data-expand]").forEach((b) => {
    const el = document.getElementById(b.dataset.expand);
    if (!el) return;
    if (el.scrollHeight <= el.clientHeight + 4) { b.remove(); el.classList.add("open"); return; }
    b.addEventListener("click", () => {
      el.classList.toggle("open");
      b.textContent = el.classList.contains("open") ? T("Show less") : T("Show more");
    });
  });

  // select all / none helpers
  $$("button[data-checkall],button[data-checknone]").forEach((b) =>
    b.addEventListener("click", () => {
      const name = b.dataset.checkall || b.dataset.checknone;
      const on = !!b.dataset.checkall;
      $$(`input[type=checkbox][name="${name}"], input[type=checkbox][data-group="${name}"]`).forEach((c) => (c.checked = on));
    })
  );

  searchPage();

  // heatmaps start scrolled to today
  $$(".heatmap-wrap").forEach((w) => (w.scrollLeft = w.scrollWidth));

  // tooltips for charts / heatmap
  let tip;
  document.addEventListener("mouseover", (ev) => {
    const el = ev.target.closest("[data-tip]");
    if (!el) { if (tip) tip.remove(), (tip = null); return; }
    if (!tip) { tip = document.createElement("div"); tip.className = "tip"; document.body.appendChild(tip); }
    tip.textContent = el.dataset.tip;
    const r = el.getBoundingClientRect();
    tip.style.left = r.left + r.width / 2 + "px";
    tip.style.top = r.top + "px";
  });

  // job progress polling
  const job = $("[data-job]");
  if (job) {
    const id = job.dataset.job;
    const tick = async () => {
      try {
        const r = await fetch(`/jobs/${id}/status`, { credentials: "same-origin" });
        const j = await r.json();
        const st = $(".job-status", job);
        if (st) st.textContent = ({ running: T("running"), done: T("done"), failed: T("failed"), cancelled: T("cancelled") })[j.status] || j.status;
        $(".job-count", job).textContent = `${j.done}/${j.total}`;
        const cur = $(".job-current", job);
        if (cur) cur.textContent = j.status === "running" ? (j.current ? T("Currently: %s", j.current) : T("Working…")) : "";
        const pct = j.total ? Math.min(100, Math.floor((j.done * 100) / j.total)) : 0;
        $(".pbar i", job).style.width = pct + "%";
        // the tab title shows progress too: "Reviewing metadata (92%)"
        const base = job.dataset.title || job.closest("main")?.querySelector("h1")?.textContent.trim() || T("Working");
        document.title = j.status === "running" ? `${base} (${pct}%) · GoTracker` : `${base} · GoTracker`;
        const log = $(".log", job);
        const atBottom = log.scrollTop + log.clientHeight >= log.scrollHeight - 10;
        log.textContent = (j.log || []).join("\n");
        if (atBottom) log.scrollTop = log.scrollHeight;
        if (j.status === "running") setTimeout(tick, 1000);
        else {
          const c = $(".job-cancel", job); if (c) c.remove();
          const d = $(".job-done", job); if (d) d.hidden = false;
          if (j.next && j.status === "done") location.replace(j.next);
          else if (job.dataset.reload) reloadKeep();
        }
      } catch (e) { setTimeout(tick, 3000); }
    };
    tick();
  }

  // "tick all / untick all" buttons for a group of checkboxes
  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-check-all]");
    if (!b) return;
    $$(`${b.dataset.checkAll} input[type=checkbox]`).forEach((c) => (c.checked = b.type === "checkbox" ? b.checked : b.dataset.v === "1"));
  });

  // Small behaviours the pages mark with an attribute: the Content-Security-
  // Policy refuses onclick="…" and the like, so none are written in the HTML.
  document.addEventListener("change", (e) => {
    const f = e.target.matches?.("[data-submit-on-change]") && e.target.form;
    if (f) f.method === "post" ? f.requestSubmit() : f.submit();
  });
  document.addEventListener("click", (e) => { if (e.target.closest("[data-history-back]")) history.back(); });
  // a video file without a thumbnail: the word "video" stands in for it
  const noThumb = (im) => { im.parentNode?.classList.add("none"); im.remove(); };
  document.addEventListener("error", (e) => { if (e.target.matches?.("img[data-thumb]")) noThumb(e.target); }, true);
  $$("img[data-thumb]").forEach((im) => { if (im.complete && im.currentSrc && !im.naturalWidth) noThumb(im); });

  // Local files: the "N selected · Clear selected" bar shows once something is ticked
  const selbar = $("[data-local-selbar]");
  if (selbar) {
    const upd = () => {
      const n = $$("#localRows input[type=checkbox]:checked").length;
      selbar.hidden = n === 0;
      $("[data-sel-count]", selbar).textContent = n;
    };
    document.addEventListener("change", (e) => { if (e.target.closest("#localRows")) upd(); });
    document.addEventListener("click", (e) => { if (e.target.closest("[data-check-all]")) setTimeout(upd); });
    upd();
  }

  // a page restored from the back/forward cache may be out of date: reload it
  window.addEventListener("pagehide", () => document.documentElement.classList.add("gt-leaving"));
  // leaving a page lets go of what it was playing and showing: video players
  // (yours and YouTube / Niconico) stop and are emptied, pictures still
  // downloading are dropped and the page's requests are cancelled, so nothing
  // keeps playing or loading behind the next page (or in the browser's back /
  // forward memory). Music isn't touched: it carries on on the next page.
  // What was only paused comes back with the page; a player that was emptied
  // can't, so such a page is loaded again (gutted).
  let gutted = false, dropped = [];
  window.addEventListener("pagehide", () => {
    $$("video").forEach((v) => { try { if (v.currentSrc || v.getAttribute("src")) gutted = true; v.pause(); v.removeAttribute("src"); v.load(); } catch (e) {} });
    $$("iframe").forEach((f) => { gutted = true; try { f.src = "about:blank"; f.remove(); } catch (e) {} });
    $$("img").forEach((im) => { if (!im.complete && im.hasAttribute("src")) { dropped.push([im, im.getAttribute("src")]); im.removeAttribute("src"); } });
    abortAll();
  });
  // "← Back" on entry pages: the page slides away to the right, and the one
  // before it slides back in from the left (where it was scrolled to): the same
  // movement as the browser's own Back (pageswap, at the top). Opened
  // straight from a link elsewhere, it goes to the title's library instead.
  document.addEventListener("click", (e) => {
    const a = e.target.closest("[data-back]");
    if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
    const steps = window.gtStepsBack();
    if (!steps) return; // opened straight from elsewhere: the link's own library page
    e.preventDefault();
    const calm = document.body.classList.contains("no-anim") || (matchMedia("(prefers-reduced-motion: reduce)").matches && !document.body.classList.contains("force-motion"));
    window.gtOwnBack();
    if (calm || "PageRevealEvent" in window) { history.go(-steps); return; }
    try { sessionStorage.setItem("gt-backin", "1"); } catch (err) {}
    document.documentElement.classList.add("gt-backout");
    setTimeout(() => history.go(-steps), 200);
  });
  window.addEventListener("pageshow", (e) => {
    const html = document.documentElement;
    html.classList.remove("gt-backout", "gt-leaving", "gt-swap", "gt-nav");
    if (!e.persisted) return;
    // The browser kept this page and shows it as it was. It is loaded again only
    // if something of yours changed since, or its players were emptied; the new
    // copy then takes this one's place without moving (gt-still). Loading it
    // again every time drew the page twice: it slid in, went blank and came back.
    if (sessionStorage.getItem("gt-backin")) {
      sessionStorage.removeItem("gt-backin");
      html.classList.remove("gt-tabin", "gt-vt"); html.classList.add("gt-backin");
      setTimeout(() => html.classList.remove("gt-backin"), 400);
    }
    const again = () => { try { sessionStorage.setItem("gt-bf", "1"); } catch (err) {} location.reload(); };
    if (gutted) { again(); return; }
    dropped.forEach(([im, src]) => { if (!im.hasAttribute("src")) im.setAttribute("src", src); }); dropped = [];
    const rev = document.body.dataset.rev;
    if (!rev) return;
    fetch("/rev", { credentials: "same-origin", headers: { Accept: "application/json" } })
      .then((r) => (r.ok && !r.redirected ? r.json() : { rev: "" }))
      .then((j) => { if (j.rev !== rev) again(); }).catch(() => {});
  });

  // ---------- top bar search on the web (Google / DuckDuckGo) ----------
  $$("form.search").forEach((f) => f.addEventListener("submit", (e) => {
    const t = f.querySelector("select[name=type]")?.value || "";
    if (!t.startsWith("web:")) return;
    e.preventDefault();
    const q = encodeURIComponent(f.querySelector("input[name=q]")?.value || "");
    const url = (f.querySelector("select[name=type]").selectedOptions[0]?.dataset.web || "https://www.google.com/search?q=") + q;
    window.open(url, "_blank", "noopener");
  }));

  // ---------- right-click menu on covers and rows ----------
  // A second right-click while the menu is open shows the browser's own menu.
  let ctx = null;
  const closeCtx = () => { if (ctx) { ctx.remove(); ctx = null; } };
  let statusChoices = [];
  try { statusChoices = JSON.parse($("#gtStatuses")?.textContent || "[]") || []; } catch (e) {}
  document.addEventListener("contextmenu", (e) => {
    if (ctx) { closeCtx(); return; } // let the browser menu open
    const host = e.target.closest(".card[data-id], tr[data-id], .drow[data-id]");
    if (!host || e.shiftKey) return;
    e.preventDefault();
    const id = host.dataset.id;
    const title = host.querySelector(".card-title, a.strong, .drow-title")?.textContent.trim() || T("Entry");
    const m = document.createElement("div");
    m.className = "ctx-menu";
    m.setAttribute("role", "menu");
    const item = (label, fn, cls) => { const b = document.createElement("button"); b.type = "button"; b.className = "ctx-item" + (cls ? " " + cls : ""); b.innerHTML = label; b.setAttribute("role", "menuitem"); b.addEventListener("click", async () => { closeCtx(); try { await fn(); } catch (err) { toast(err.message); } }); m.appendChild(b); return b; };
    const sep = () => m.appendChild(Object.assign(document.createElement("hr"), { className: "ctx-sep" }));
    m.appendChild(Object.assign(document.createElement("div"), { className: "ctx-head", textContent: title }));
    item(T("Open"), () => { location.href = `/entry/${id}`; });
    item(T("Open in a new tab"), () => { window.open(`/entry/${id}`, "_blank"); });
    sep();
    item(T("+1 progress"), async () => { const j = await post(`/entry/${id}/quick`, { action: "inc" }); toast(T("Progress: %s%s", j.progress, j.total ? "/" + j.total : "")); reloadKeep(); });
    item(T("Edit score…"), async () => {
      const v = prompt(T("Score for “%s” (empty clears it):", title));
      if (v === null) return;
      await post(`/entry/${id}/quick`, { action: "score", value: v.trim() || "0" }); toast(T("Score saved")); reloadKeep();
    });
    item(T("Quick edit…"), () => { host.querySelector("[data-edit]")?.click() || (location.href = `/entry/${id}?edit=1`); });
    const sub = document.createElement("div"); sub.className = "ctx-sub";
    sub.innerHTML = `<span class="ctx-sublabel">${TH("Set status")} ${svgIcon("arrow-right")}</span>`;
    const subList = document.createElement("div"); subList.className = "ctx-sublist";
    statusChoices.forEach((s) => { const b = document.createElement("button"); b.type = "button"; b.className = "ctx-item"; b.textContent = s.l; b.addEventListener("click", async () => { closeCtx(); try { if (!(await quickStatus(id, s.v))) return; toast(T("Status: %s", s.l.trim())); reloadKeep(); } catch (err) { toast(err.message); } }); subList.appendChild(b); });
    sub.appendChild(subList); m.appendChild(sub);
    item(T("Toggle favourite"), async () => { const j = await post(`/entry/${id}/quick`, { action: "favorite" }); toast(j.favorite ? T("Added to favourites") : T("Removed from favourites")); reloadKeep(); });
    sep();
    item(T("Scan for metadata (refresh)"), async () => { toast(T("Refreshing metadata…")); await post(`/entry/${id}/refresh`, {}); toast(T("Metadata refreshed")); reloadKeep(); });
    item(T("Find / replace metadata…"), () => { location.href = `/entry/${id}/enrich`; });
    sep();
    // hiding, and for what a scan can find (it has files, or is from a game
    // store) hiding or removing so that scans don't add it again
    const scanned = host.dataset.scan === "1";
    if (scanned) item(T("Link to another title…"), () => window.gtLinkEntry([id], title, () => host.remove()));
    if (new URLSearchParams(location.search).get("hidden") === "1") item(T("Show it again"), async () => { await post(`/entry/${id}/visibility`, { v: "" }); toast(T("Shown normally")); host.remove(); });
    else if (scanned) item(T("Hide, and skip it in scans"), async () => { const j = await post("/local/added", { do: "hide", ids: id }); toast(j.msg); host.remove(); });
    else item(T("Hide"), async () => { await post(`/entry/${id}/visibility`, { v: "hidden" }); toast(T("Hidden: it's now only on the Hidden page")); host.remove(); });
    if (scanned) item(T("Remove, and skip it in scans…"), async () => {
      if (!confirm(T("Remove “%s” and its history from your library? Scans won't add it again, and your files aren't deleted.", title))) return;
      const j = await post("/local/added", { do: "remove", ids: id }); toast(j.msg); host.remove();
    }, "danger");
    item(T("Delete entry…"), async () => {
      if (!confirm(T("Remove “%s” from your library? This can't be undone.", title))) return;
      await post(`/entry/${id}/delete`, {}); toast(T("Removed")); host.remove();
    }, "danger");
    if (document.body.dataset.purge) item(T("Purge (remove every trace)…"), async () => {
      if (!confirm(T("Purge “%s”?\n\nIt is removed as if it was never added: nothing is written to your history, its activity and history go, and its metadata and pictures too unless someone else tracks it.\n\nThis can't be undone.", title))) return;
      await post(`/entry/${id}/purge`, {}); toast(T("Purged")); host.remove();
    }, "danger");
    const hint = document.createElement("div"); hint.className = "ctx-hint"; hint.textContent = T("Right-click again for the browser menu"); m.appendChild(hint);
    document.body.appendChild(m);
    const r = m.getBoundingClientRect();
    const x = Math.min(e.clientX, innerWidth - r.width - 8), y = Math.min(e.clientY, innerHeight - r.height - 8);
    m.style.left = x + "px";
    m.style.top = y + "px";
    // it grows out of the pointer, also when it had to open to the left or above
    m.style.transformOrigin = `${e.clientX - x}px ${e.clientY - y}px`;
    ctx = m;
    m.querySelector(".ctx-item")?.focus();
  });
  document.addEventListener("click", (e) => { if (ctx && !ctx.contains(e.target)) closeCtx(); });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeCtx(); });
  window.addEventListener("scroll", closeCtx, { passive: true });

  // ---------- optional 3D tilt of covers toward the mouse ----------
  if (document.body.classList.contains("anim-tilt") && matchMedia("(hover: hover)").matches) {
    document.addEventListener("mousemove", (e) => {
      const p = e.target.closest?.(".card .poster");
      $$(".poster.tilting").forEach((x) => { if (x !== p) { x.classList.remove("tilting"); x.style.transform = ""; } });
      if (!p) return;
      const r = p.getBoundingClientRect();
      const x = (e.clientX - r.left) / r.width - 0.5, y = (e.clientY - r.top) / r.height - 0.5;
      p.classList.add("tilting");
      p.style.transform = `perspective(700px) rotateY(${(x * 10).toFixed(2)}deg) rotateX(${(-y * 10).toFixed(2)}deg) translateY(-4px)`;
    }, { passive: true });
  }

  // ---------- Data Providers: find a site by name, library or status ----------
  $$("[data-prov-list]").forEach((sec) => {
    const q = $("[data-prov-q]", sec), lib = $("[data-prov-lib]", sec), st = $("[data-prov-status]", sec), none = $("[data-prov-none]", sec);
    if (!q) return;
    const rows = $$("[data-prov-row]", sec);
    [...lib.options].slice(1).forEach((o) => { if (!rows.some((r) => r.dataset.libs.split(", ").includes(o.value))) o.remove(); });
    const run = () => {
      const s = q.value.trim().toLowerCase();
      let n = 0;
      rows.forEach((r) => {
        r.hidden = !((!s || r.textContent.toLowerCase().includes(s)) && (!lib.value || r.dataset.libs.split(", ").includes(lib.value)) && (!st?.value || r.dataset.status === st.value));
        if (!r.hidden) n++;
      });
      $$("[data-prov-group]", sec).forEach((g) => { g.hidden = !$("[data-prov-row]:not([hidden])", g); });
      if (none) none.hidden = n > 0;
    };
    [q, lib, st].forEach((x) => x?.addEventListener("input", run));
    q.addEventListener("keydown", (e) => { if (e.key === "Enter") e.preventDefault(); });
  });

  // ---------- "Test" buttons next to metadata providers ----------
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-test-provider]");
    if (!b) return;
    const out = b.parentElement.querySelector(".test-result") || b.nextElementSibling;
    b.disabled = true;
    if (out) { out.className = "test-result small"; out.textContent = T("Testing…"); }
    try {
      // a folder / file typed in but not saved yet is tested too
      const pathIn = b.closest("tr, .mf-row")?.querySelector("input[data-pick]");
      const part = b.dataset.testPart; // one launcher of the installed games
      const j = await post(b.dataset.testUrl, pathIn ? { key: b.dataset.testProvider, path: part ? ["steam", "epic", "gog"].map((k) => `${k}=${k === part ? pathIn.value : ""}`).join(";") : pathIn.value } : { key: b.dataset.testProvider });
      if (out) { out.classList.add(j.ok ? "ok" : "bad"); out.innerHTML = svgIcon(j.ok ? "check" : "x"); out.append(` ${j.message}${j.ms ? ` · ${T("%s ms", j.ms)}` : ""}`); }
    } catch (err) { if (out) { out.classList.add("bad"); out.innerHTML = svgIcon("x"); out.append(" " + err.message); } }
    finally { b.disabled = false; }
  });

  // ---------- sound effects (Settings → Appearance) ----------
  // Each is a file: /sounds/<name> (built in from static/sounds, or your own
  // file of that name in the data folder's "sounds" folder). If a file can't
  // be played, a tone made here stands in.
  function sfx(kind, arg) {
    const v = document.body.dataset.sounds;
    if (v === undefined) return;
    try {
      const ac = sfx.ctx || (sfx.ctx = new (window.AudioContext || window.webkitAudioContext)());
      if (ac.state === "suspended") ac.resume();
      const master = ac.createGain();
      master.gain.value = Math.max(0.01, Math.min(1, (parseInt(v, 10) || 40) / 100)) * 0.35;
      master.connect(ac.destination);
      sfx.bufs = sfx.bufs || new Map();
      const got = sfx.bufs.get(kind);
      const playBuf = (buf) => {
        master.gain.value *= 2.2; // the files are made a little quieter than the tones
        const src = ac.createBufferSource(); src.buffer = buf;
        if (kind === "score") src.playbackRate.value = 0.5 + (arg || 0); // higher scores sound higher
        src.connect(master); src.start();
        sfx.until = Math.max(sfx.until || 0, performance.now() + (buf.duration / src.playbackRate.value) * 1000);
      };
      if (got === undefined || got === null) {
        // not decoded yet: the file is usually already fetched (sfxPreload)
        sfx.until = Math.max(sfx.until || 0, performance.now() + 300);
        if (got === null) return; // still loading
        sfx.bufs.set(kind, null);
        sfxRaw(kind)
          .then((b) => ac.decodeAudioData(b.slice(0)))
          .then((buf) => { sfx.bufs.set(kind, buf); playBuf(buf); })
          .catch(() => { sfx.bufs.set(kind, false); sfx(kind, arg); });
        return;
      }
      if (got) { playBuf(got); return; }
      const now = ac.currentTime;
      sfx.until = Math.max(sfx.until || 0, performance.now() + 400);
      const tone = (freq, start, dur, type = "sine", peak = 1) => {
        const o = ac.createOscillator(), g = ac.createGain();
        o.type = type; o.frequency.setValueAtTime(freq, now + start);
        g.gain.setValueAtTime(0.0001, now + start);
        g.gain.exponentialRampToValueAtTime(peak, now + start + 0.012);
        g.gain.exponentialRampToValueAtTime(0.0001, now + start + dur);
        o.connect(g); g.connect(master); o.start(now + start); o.stop(now + start + dur + 0.02);
        return o;
      };
      switch (kind) {
        case "complete": [523.25, 659.25, 783.99, 1046.5].forEach((f, i) => tone(f, i * 0.09, 0.35, "triangle", 0.8)); break;
        case "score": { const f = 330 + (arg || 0) * 660; tone(f, 0, 0.16, "sine", 0.7); tone(f * 1.5, 0.05, 0.14, "sine", 0.3); break; }
        case "plus": tone(880, 0, 0.08, "sine", 0.5); break;
        case "open": { const o = tone(520, 0, 0.12, "triangle", 0.5); o.frequency.exponentialRampToValueAtTime(760, now + 0.1); break; }
        case "close": { const o = tone(760, 0, 0.12, "triangle", 0.5); o.frequency.exponentialRampToValueAtTime(480, now + 0.1); break; }
        case "tick": tone(1200, 0, 0.05, "square", 0.15); break;
        default: if (kind.startsWith("tv-")) tone(kind === "tv-back" ? 520 : kind === "tv-error" ? 220 : 1100, 0, 0.06, "sine", 0.4);
      }
    } catch (e) {}
  }
  window.gtSfx = sfx;
  // the sound files are fetched once the page is idle, so the first sound on
  // a page plays straight away instead of after a download (a click that
  // opens another page used to leave before it was heard)
  function sfxRaw(kind) {
    sfxRaw.m = sfxRaw.m || new Map();
    if (!sfxRaw.m.has(kind)) sfxRaw.m.set(kind, fetch(`/sounds/${encodeURIComponent(kind)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.arrayBuffer() : Promise.reject(new Error("no sound")))));
    return sfxRaw.m.get(kind);
  }
  if (document.body.dataset.sounds !== undefined) {
    const kinds = ["tick", "plus", "complete", "score", "open", "close"];
    if (document.documentElement.classList.contains("tv-view")) kinds.push("tv-open", "tv-select", "tv-back", "tv-toggle", "tv-move", "tv-hover", "tv-rate", "tv-error");
    (window.requestIdleCallback || ((f) => setTimeout(f, 600)))(() => kinds.forEach((k) => sfxRaw(k).catch(() => {})));
  }
  // a link to another page waits for a sound that is still playing (at most
  // about half a second), so it isn't cut off by the page changing
  const sfxWait = () => Math.min(550, Math.max(0, (sfx.until || 0) - performance.now()));
  window.gtSfxWait = sfxWait;
  // (on window, so it runs after every other click handler, including the
  // ones that start this click's sound; only when a sound is still playing)
  if (document.body.dataset.sounds !== undefined) window.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    const w = sfxWait();
    if (w < 30) return;
    const a = e.target.closest?.("a[href]");
    if (!a || (a.target && a.target !== "_self") || a.hasAttribute("download")) return;
    let u;
    try { u = new URL(a.href, location.href); } catch (err) { return; }
    if (u.origin !== location.origin || !/^https?:$/.test(u.protocol) || (u.pathname === location.pathname && u.search === location.search && u.hash)) return;
    e.preventDefault();
    setTimeout(() => { location.href = u.href; }, w);
  });
  // clicking a cover to open it
  if (document.body.dataset.sounds !== undefined) {
    document.addEventListener("click", (e) => {
      const a = e.target.closest(".card a.poster, .card a.card-title, .drow a.drow-cover, .rec");
      if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return;
      e.preventDefault();
      if (!document.documentElement.classList.contains("tv-view")) sfx("tick");
      setTimeout(() => { location.href = a.href; }, Math.max(90, sfxWait()));
    });
    // star / smiley / number ratings in the full form
    document.addEventListener("change", (e) => { if (e.target.matches(".score-input:not(.qb-scoreval)")) sfx("score", (parseFloat(e.target.value) || 0) / (parseFloat(e.target.max) || 10)); });
  }

  // copy token
  // copy text, also where the clipboard API isn't allowed (plain http from another device)
  const copyText = async (text) => {
    try {
      if (navigator.clipboard && window.isSecureContext) { await navigator.clipboard.writeText(text); return true; }
    } catch (e) { /* fall back below */ }
    const ta = document.createElement("textarea");
    ta.value = text; ta.setAttribute("readonly", ""); ta.style.position = "fixed"; ta.style.opacity = "0";
    document.body.appendChild(ta); ta.select();
    let ok = false;
    try { ok = document.execCommand("copy"); } catch (e) { ok = false; }
    ta.remove();
    return ok;
  };
  $$("[data-copy]").forEach((el) => el.addEventListener("click", async () => {
    toast((await copyText(el.textContent.trim())) ? T("Copied") : T("Couldn't copy — select it and press Ctrl+C"));
  }));
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-copy-text]");
    if (!b) return;
    ev.preventDefault();
    const ok = await copyText(b.dataset.copyText);
    toast(ok ? T("Copied: %s", b.dataset.copyText.slice(0, 80)) : T("Couldn't copy — select it and press Ctrl+C"));
    b.closest("details")?.removeAttribute("open");
  });
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-copy-url]");
    if (!b) return;
    ev.preventDefault();
    const ok = await copyText(b.dataset.copyUrl);
    toast(ok ? T("Link copied") : T("Couldn't copy the link"));
    if (ok) { b.classList.add("copied"); setTimeout(() => b.classList.remove("copied"), 1200); }
  });

  // ordering lists (home sections, library tabs): drag & drop + arrows
  $$("ul.sortable").forEach((sort) => {
    let dragging;
    sort.addEventListener("dragstart", (e) => { dragging = e.target.closest("li"); dragging.classList.add("dragging"); });
    sort.addEventListener("dragend", () => { dragging && dragging.classList.remove("dragging"); dragging = null; });
    sort.addEventListener("dragover", (e) => {
      e.preventDefault();
      const over = e.target.closest("li");
      if (!over || over === dragging) return;
      const r = over.getBoundingClientRect();
      const ref = e.clientY > r.top + r.height / 2 ? over.nextSibling : over;
      if (ref === dragging || ref === dragging.nextSibling) return; // already there
      sort.insertBefore(dragging, ref);
    });
    sort.addEventListener("click", (e) => {
      const b = e.target.closest("[data-move]");
      if (!b) return;
      const li = b.closest("li");
      if (b.dataset.move === "-1" && li.previousElementSibling) sort.insertBefore(li, li.previousElementSibling);
      if (b.dataset.move === "1" && li.nextElementSibling) sort.insertBefore(li.nextElementSibling, li);
    });
  });

  // ---------- automatic dates when the status changes ----------
  const today = () => {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  };
  function wireAutoDates(root) {
    $$("select[data-autodate]", root).forEach((sel) => {
      const form = sel.form;
      const start = form.querySelector("input[name=start_date]");
      const end = form.querySelector("input[name=end_date]");
      const prog = form.querySelector("input[name=progress]");
      const flash = (el) => { el.classList.remove("date-flash"); void el.offsetWidth; el.classList.add("date-flash"); };
      let prev = sel.value;
      sel.addEventListener("change", async () => {
        const v = sel.value, was = prev;
        prev = v;
        if (v === was) return;
        if ((v === "current" || v === "repeating") && start && !start.value) { start.value = today(); flash(start); }
        else if ((v === "current" || v === "repeating") && start && start.value !== today() && !was.startsWith("current") && !was.startsWith("repeating")) {
          const c = await askDates("start", fmtDay(start.value));
          if (c === null) { sel.value = prev = was; return; }
          if (c === "today") { start.value = today(); flash(start); }
        }
        if (v === "completed") {
          if (end && end.value && end.value !== today() && !was.startsWith("completed")) {
            const c = await askDates("end", fmtDay(end.value));
            if (c === null) { sel.value = prev = was; return; }
            if (c === "today") { end.value = today(); flash(end); }
          }
          if (end && !end.value) { end.value = today(); flash(end); }
          if (start && !start.value) { start.value = end ? end.value : today(); flash(start); }
          const tot = prog && parseInt(prog.dataset.total || form.querySelector("#progressInput + span")?.textContent.replace(/\D/g, "") || "0", 10);
          if (prog && tot > 0 && (parseInt(prog.value, 10) || 0) < tot) { prog.value = tot; flash(prog); }
        }
      });
    });
  }
  wireAutoDates(document);

  // ---------- edit modal (pencil on cards, drag & drop) ----------
  const modal = $("#modal");
  async function openEditor(id, status) {
    if (!modal) return;
    const body = $("#modalBody");
    body.innerHTML = '<div class="spinner big"></div>';
    modal.showModal();
    try {
      if (!/^\d+$/.test(String(id))) throw new Error("bad entry id");
      const r = await fetch(`/entry/${encodeURIComponent(id)}/quickedit${status ? "?status=" + encodeURIComponent(status) : ""}`, { credentials: "same-origin" });
      body.innerHTML = await r.text();
    } catch (e) { body.innerHTML = `<div class="flash err">${escapeHTML(e.message)}</div>`; return; }
    wireAutoDates(body);
    wireStars(body);
    const form = $("form[data-quickedit]", body);
    $$("[data-close]", body).forEach((c) => c.addEventListener("click", () => modal.close()));
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const fd = new FormData(form);
      try {
        const r = await fetch(form.action, { method: "POST", body: new URLSearchParams(fd), headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
        const j = await r.json();
        if (!r.ok) throw new Error(j.error || r.statusText);
        modal.close();
        toast(T("Saved — %s", j.status_label));
        setTimeout(() => reloadKeep(), 350);
      } catch (e) { toast(T("Error: %s", e.message)); }
    });
  }
  modal?.addEventListener("click", (e) => { if (e.target === modal) modal.close(); });
  document.addEventListener("click", (ev) => {
    const b = ev.target.closest("[data-edit]");
    if (!b) return;
    ev.preventDefault();
    openEditor(b.dataset.edit);
  });
  // drag a card onto a status tab
  let dragId = null, dragIds = [];
  const selected = () => $$(".sel:checked").map((c) => c.value).filter((v, i, a) => a.indexOf(v) === i);
  document.addEventListener("dragstart", (e) => {
    const c = e.target.closest?.(".card[data-id], tr[data-id]");
    if (!c) return;
    dragId = c.dataset.id;
    // dragging one of several selected entries drags the whole selection
    const sel = selected();
    dragIds = sel.includes(dragId) && sel.length > 1 ? sel : [dragId];
    (dragIds.length > 1 ? $$(".picked") : [c]).forEach((x) => x.classList.add("dragging"));
    document.querySelector(".lib-quick")?.classList.add("drag-on"); // the library links become drop targets (empty libraries too)
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", dragId);
    if (dragIds.length > 1) {
      const ghost = document.createElement("div");
      ghost.className = "drag-ghost";
      ghost.textContent = T("%s entries", dragIds.length);
      document.body.appendChild(ghost);
      e.dataTransfer.setDragImage(ghost, 20, 20);
      setTimeout(() => ghost.parentNode && ghost.parentNode.removeChild(ghost), 0);
    }
  });
  document.addEventListener("dragend", () => { document.querySelector(".lib-quick")?.classList.remove("drag-on"); $$(".dragging").forEach((c) => c.classList.remove("dragging")); $$(".drop-ok").forEach((t) => t.classList.remove("drop-ok")); dragId = null; dragIds = []; });
  const bulkDrop = async (op, value) => {
    try { const j = await post("/entries/bulk", { ids: dragIds.join(","), op, value }); toast(j.ok); window.gtKeepUndo?.(j); setTimeout(() => reloadKeep(), 400); }
    catch (err) { toast(T("Error: %s", err.message)); }
  };
  $$("[data-drop]").forEach((tab) => {
    tab.addEventListener("dragover", (e) => { if (dragId) { e.preventDefault(); tab.classList.add("drop-ok"); } });
    tab.addEventListener("dragleave", () => tab.classList.remove("drop-ok"));
    tab.addEventListener("drop", (e) => {
      e.preventDefault();
      tab.classList.remove("drop-ok");
      const id = e.dataTransfer.getData("text/plain") || dragId;
      if (!tab.dataset.drop) return;
      if (dragIds.length > 1) bulkDrop("status", tab.dataset.drop);
      else if (id) openEditor(id, tab.dataset.drop);
    });
  });

  // ---------- local files ----------
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-open]");
    if (!b) return;
    ev.preventDefault();
    const d = { action: "open" };
    if (b.dataset.f) d.f = b.dataset.f;
    if (b.dataset.reveal) d.reveal = "1";
    try { const j = await post(`/entry/${b.dataset.open}/open`, d); toast(j.ok || T("Opened")); } catch (e) { toast(e.message); }
  });
  $$("[data-findlocal]").forEach((b) => b.addEventListener("click", async () => {
    b.disabled = true;
    try {
      const r = await fetch(`/entry/${b.dataset.findlocal}/local/find`, { credentials: "same-origin" });
      const hits = await r.json();
      const dl = $("#localHits"), inp = b.form.querySelector("input[name=local_path]");
      dl.innerHTML = "";
      (hits || []).forEach((h) => { const o = document.createElement("option"); o.value = h.Path; dl.appendChild(o); });
      if (hits && hits.length) { inp.value = hits[0].Path; toast(TN(hits.length > 1, "Found %s matches — check and press Link", "Found %s match — check and press Link", hits.length)); }
      else toast(T("Nothing found in the media folders (Data Providers → Media folders)"));
    } catch (e) { toast(e.message); } finally { b.disabled = false; }
  }));

  // books and comics: reading a file to the end marks its chapter (or volume)
  // read, like passing 85% of an episode; the button in the bar does it at once
  const markRead = (() => {
    const pg = $(".player-page"), btn = $("#markRead");
    if (!pg || !btn) return () => {};
    const n = parseInt(pg.dataset.episode, 10) || 0;
    const u = (pg.dataset.unit || "").toLowerCase(), unit = u.endsWith("s") ? u.slice(0, -1) : (u || "part");
    const prog = () => parseInt(pg.dataset.progress, 10) || 0;
    let busy = false;
    const paint = () => {
      const done = n > 0 && n <= prog();
      btn.classList.toggle("on", done); btn.disabled = done;
      btn.querySelector("span").textContent = done ? T("%s %s read", unit[0].toUpperCase() + unit.slice(1), n) : T("Mark %s %s as read", unit, n);
    };
    paint();
    const mark = async (auto) => {
      if (busy || !n || n <= prog()) return;
      busy = true;
      try {
        await post(`/entry/${pg.dataset.entry}/quick`, { action: "progress", value: n });
        pg.dataset.progress = String(n); paint();
        toast(T("%s%s %s marked as read", auto ? `${T("You reached the end:")} ` : "", unit, n));
      } catch (e) { toast(e.message); }
      busy = false;
    };
    btn.addEventListener("click", () => mark(false));
    return mark;
  })();
  if ($("#markRead")) window.gtMarkRead = markRead; // the EPUB reader (reader.js)
  const ep = $(".epub");
  // comic (CBZ) reader: picture size, zoom, position, gap and background, kept
  // in this browser; the page you're on shows in the bar, the last page marks it read
  const cw = $(".comic-wrap");
  if (cw) {
    const box = $(".comic", cw), pages = $$("img", box), posEl = $(".comic-pos", cw);
    const CDEF = { size: "height", zoom: 100, align: "center", gap: 4, bgmode: "theme", bg: "#101114" };
    let cp = { ...CDEF };
    try { cp = { ...CDEF, ...JSON.parse(localStorage.getItem("comicPrefs") || "{}") }; } catch (e) {}
    const capply = () => {
      cw.dataset.size = cp.size; cw.dataset.align = cp.align;
      cw.style.setProperty("--cz", cp.zoom / 100); cw.style.setProperty("--cgap", cp.gap + "px");
      cw.style.setProperty("--cbg", { theme: "transparent", black: "#000", white: "#fff", own: cp.bg }[cp.bgmode] || "transparent");
      $$("[data-cpref]", cw).forEach((el) => { el.value = cp[el.dataset.cpref]; });
      { const b = $("[data-cpref=bg]", cw); if (b) b.hidden = cp.bgmode !== "own"; }
      $$("[data-cout]", cw).forEach((o) => { const k = o.dataset.cout; o.textContent = k === "gap" ? cp.gap + "px" : cp[k] + "%"; });
    };
    $$("[data-cpref]", cw).forEach((el) => el.addEventListener(el.type === "range" ? "input" : "change", () => {
      const k = el.dataset.cpref; cp[k] = el.type === "range" ? Number(el.value) : el.value;
      try { localStorage.setItem("comicPrefs", JSON.stringify(cp)); } catch (e) {}
      capply();
    }));
    $("[data-comic-reset]", cw)?.addEventListener("click", () => { cp = { ...CDEF }; try { localStorage.removeItem("comicPrefs"); } catch (e) {} capply(); });
    $("[data-comic-full]", cw)?.addEventListener("click", () => { if (document.fullscreenElement) document.exitFullscreen(); else cw.requestFullscreen?.(); });
    capply();
    // the page you're on is kept on the server, for your other devices and e-readers
    let cAt = -1, cMoved = false, cT = 0;
    const cUrl = cw.dataset.book;
    const cSave = () => { if (cUrl && cMoved && cAt >= 0) post(cUrl, { pct: ((cAt + 1) / pages.length).toFixed(5), loc: cAt + 1, device: localStorage.getItem("gt-device-id") || "" }).catch(() => {}); };
    const cPage = (n) => { if (n === cAt) return; cMoved = cMoved || cAt >= 0; cAt = n; clearTimeout(cT); cT = setTimeout(cSave, 1500); };
    if (cUrl && pages.length) fetch(cUrl, { credentials: "same-origin" }).then((r) => r.json()).then(({ pos }) => {
      if (!pos || window.scrollY > 200) return;
      const n = Math.min(pages.length, /^\d+$/.test(pos.loc) ? parseInt(pos.loc, 10) : Math.round(pos.pct * pages.length)) - 1;
      if (n < 1 || n >= pages.length - 1) return;
      // the pages above have to be there first, or the page would slide away
      pages.slice(0, n + 1).forEach((p) => { p.loading = "eager"; });
      Promise.all(pages.slice(0, n).map((p) => p.complete || new Promise((ok) => { p.onload = p.onerror = ok; }))).then(() => { if (window.scrollY < 200) { pages[n].scrollIntoView(); toast(T("Opened at page %s, where you left off", n + 1)); } });
    }).catch(() => {});
    if (pages.length && "IntersectionObserver" in window) {
      const seen = new Set();
      const io = new IntersectionObserver((es) => {
        es.forEach((e) => { if (e.isIntersecting) seen.add(e.target); else seen.delete(e.target); });
        const on = pages.findIndex((p) => seen.has(p));
        if (on >= 0 && posEl) posEl.textContent = T("Page %s of %s", on + 1, pages.length);
        if (on >= 0) cPage(on);
        // the last page in view, after you scrolled (or when everything fits): read
        // the last page in view (once the pages have arrived), after you scrolled
        // or when everything fits on screen: read
        const last = pages[pages.length - 1], loaded = (p) => p.complete && p.naturalHeight > 0;
        if (seen.has(last) && loaded(last) && (window.scrollY > 0 || cw.scrollTop > 0 || (pages.every(loaded) && document.documentElement.scrollHeight <= window.innerHeight + 4))) markRead(true);
      }, { threshold: 0.6 });
      pages.forEach((p) => io.observe(p));
    }
  }
  // other readers (PDF, comics) also get the room: the sidebar hides while
  // they're open, without changing the saved choice
  if (!ep && $(".comic, .reader-frame")) {
    let hide = true;
    try { hide = JSON.parse(localStorage.getItem("epubPrefs") || "{}").hideside !== false; } catch (e) {}
    if (hide) document.body.classList.add("side-mini");
  }
  // restart page: reload when the server is back
  if ($("[data-restart]")) {
    const wait = async () => {
      await new Promise((r) => setTimeout(r, 1500));
      try { const r = await fetch("/ping", { cache: "no-store" }); if (r.ok) { location.href = "/admin#database"; return; } } catch (e) {}
      wait();
    };
    wait();
  }


  // ================= v3 UI =================

  // ---------- collapsible sidebar ----------
  $("#sideToggle")?.addEventListener("click", () => {
    const on = document.body.classList.toggle("side-mini");
    sfx(on ? "close" : "open");
    try { localStorage.setItem("sideMini", on ? "1" : "0"); } catch (e) {}
  });
  // collapsed sidebar: show the label as a tooltip
  $$(".sidebar nav a").forEach((a) => { if (!a.title) a.title = a.querySelector("span")?.textContent || ""; });
  // the top bar and the pill can show only a menu's icon: its name is the tooltip
  $$(".sidebar .nav-label").forEach((l) => { const t = l.querySelector("span")?.textContent.trim(), a = l.querySelector(".nav-go"); if (t && !l.title) { l.title = t; (a || l).setAttribute("aria-label", t); } });
  // a link name cut short with "…" shows in full on hover
  $$(".sidebar nav a > span").forEach((s) => { if (s.scrollWidth > s.clientWidth + 1 && !s.parentElement.title) s.parentElement.title = s.textContent.trim(); });

  // ---------- keep the scroll position when a form reloads the same page ----------
  // (saving the tracker, quick actions, filters… used to jump back to the top)
  try {
    const saved = JSON.parse(sessionStorage.getItem("keepScroll") || "null");
    sessionStorage.removeItem("keepScroll");
    if (saved && saved.path === location.pathname && Date.now() - saved.t < 15000 && !location.pathname.startsWith("/settings")) {
      history.scrollRestoration = "manual";
      window.scrollTo(0, saved.y);
      requestAnimationFrame(() => window.scrollTo(0, saved.y));
    }
  } catch (e) {}
  const keepScroll = () => { try { sessionStorage.setItem("keepScroll", JSON.stringify({ path: location.pathname, y: window.scrollY, t: Date.now() })); } catch (e) {} };
  document.addEventListener("submit", (e) => { if (!e.defaultPrevented && !e.target.matches("[data-noscroll]")) keepScroll(); });
  window.addEventListener("gt:reload", keepScroll);
  function reloadKeep() { keepScroll(); location.reload(); }

  // ---------- user menu: close when clicking elsewhere ----------
  document.addEventListener("click", (e) => {
    $$("details.usermenu[open], details.pop[open], details.netmenu[open]").forEach((d) => { if (!d.contains(e.target)) d.removeAttribute("open"); });
  });

  // ---------- generic toggles (filters panel, tracker form) ----------
  // the library filters open as a window in the middle of the screen, over a blurred page
  const advBackdrop = () => {
    let bd = $("#advBackdrop");
    if (!bd) { bd = document.createElement("div"); bd.id = "advBackdrop"; bd.className = "adv-backdrop"; bd.hidden = true; document.body.appendChild(bd); }
    return bd;
  };
  const openAdv = (el, on) => {
    // the window goes to the top of the page, so nothing around it (a page effect,
    // a layer of the layout) can pull it under the blur or off centre; its fields
    // stay with the filter form through their form attribute
    if (on && el.parentElement !== document.body) {
      const f = el.closest("form");
      if (f?.id) el.querySelectorAll("input, select, textarea, button").forEach((c) => { if (!c.hasAttribute("form")) c.setAttribute("form", f.id); });
      document.body.append(el);
    }
    el.hidden = !on;
    advBackdrop().hidden = !on;
    document.body.classList.toggle("adv-open", on);
    if (on) el.querySelector("input, select")?.focus();
  };
  document.addEventListener("click", (e) => {
    const el = $("#advFilters");
    if (!el || el.hidden) return;
    if (e.target.closest("[data-adv-close]") || e.target.id === "advBackdrop") openAdv(el, false);
  });
  document.addEventListener("keydown", (e) => { const el = $("#advFilters"); if (e.key === "Escape" && el && !el.hidden) openAdv(el, false); });
  $$("[data-toggle]").forEach((b) => b.addEventListener("click", () => {
    const el = document.getElementById(b.dataset.toggle);
    if (!el) return;
    if (el.classList.contains("tracker")) { el.classList.toggle("collapsed"); b.classList.toggle("on"); return; }
    if (el.classList.contains("adv-filters")) { openAdv(el, el.hidden); return; }
    el.hidden = !el.hidden;
    b.classList.toggle("on");
  }));

  // "Add tags" beside the score: open the tracking form at the tags and type
  const toTags = () => {
    const tr = $("#tracker"), inp = $("#tags");
    if (!tr || !inp) return false;
    tr.classList.remove("collapsed");
    $$('[data-toggle="tracker"]').forEach((b) => b.classList.add("on"));
    const typer = inp.parentElement.querySelector(".chips-input") || inp;
    typer.closest("label")?.scrollIntoView({ block: "center", behavior: gtSmooth() });
    setTimeout(() => typer.focus({ preventScroll: true }), 250);
    return true;
  };
  $$("[data-add-tags]").forEach((a) => a.addEventListener("click", (e) => { if (toTags()) e.preventDefault(); }));
  if (location.hash === "#tags") setTimeout(toTags, 50);

  // ---------- lightbox: click a cover / photo / background to view it full screen ----------
  const lb = $("#lightbox");
  // The picture grows out of the one you clicked (a cover, a background, a
  // person) and shrinks back into it on closing; the dark backdrop fades.
  // Transform and opacity only, so it stays smooth; off with animations.
  let lbFrom = null, lbClosing = false;
  const lbEase = "cubic-bezier(.2,.7,.2,1)";
  // where the picture sits on the page: the image itself, or for a "View" button
  // the image (or background) showing the same picture
  const lbSource = (z, src) => {
    if (z.tagName === "IMG") return z;
    const abs = new URL(src, location.href).href;
    const im = [...document.images].find((i) => i.offsetParent && (i.currentSrc === abs || i.src === abs) && !i.closest("#lightbox"));
    if (im) return im;
    return [...document.querySelectorAll("[data-late-bg], .content [style*='background-image']")].find((el) => el.getClientRects().length && (el.dataset.lateBg === src || el.style.backgroundImage.includes(src))) || z;
  };
  const lbFlip = (fr, to) => `translate(${fr.left - to.left}px, ${fr.top - to.top}px) scale(${fr.width / to.width}, ${fr.height / to.height})`;
  const openLB = (src, from) => {
    if (!lb) return;
    const img = $("img", lb);
    lbClosing = false; lbFrom = from || null;
    img.getAnimations().forEach((a) => a.cancel()); lb.getAnimations().forEach((a) => a.cancel());
    img.src = src; lb.hidden = false; document.body.classList.add("lb-open");
    if (!from || window.gtMotionOff()) return;
    img.style.opacity = "0";
    const go = () => {
      img.style.opacity = "";
      const to = img.getBoundingClientRect(), fr = from.getBoundingClientRect();
      if (!to.width || !fr.width) return;
      img.style.transformOrigin = "0 0";
      img.animate([{ transform: lbFlip(fr, to), borderRadius: "10px" }, { transform: "none" }], { duration: 320, easing: lbEase });
      lb.animate([{ backgroundColor: "rgba(0,0,0,0)" }, {}], { duration: 260, easing: "ease-out" });
      $(".icon-btn", lb)?.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 200, delay: 160, fill: "backwards" });
    };
    (img.decode ? img.decode() : Promise.resolve()).then(go, go);
  };
  const closeLB = () => {
    if (!lb || lb.hidden || lbClosing) return;
    const img = $("img", lb), from = lbFrom;
    const end = () => { lb.hidden = true; lbClosing = false; img.style.transformOrigin = ""; document.body.classList.remove("lb-open"); };
    const fr = from && from.isConnected && from.getBoundingClientRect();
    const seen = fr && fr.width && fr.bottom > 0 && fr.top < innerHeight;
    if (window.gtMotionOff()) { end(); return; }
    lbClosing = true;
    const to = img.getBoundingClientRect();
    const a = seen
      ? img.animate([{ transform: "none" }, { transform: lbFlip(fr, to), borderRadius: "10px" }], { duration: 260, easing: lbEase, fill: "forwards" })
      : img.animate([{ transform: "none", opacity: 1 }, { transform: "scale(.94)", opacity: 0 }], { duration: 200, easing: "ease-in", fill: "forwards" });
    lb.animate([{}, { backgroundColor: "rgba(0,0,0,0)" }], { duration: 240, easing: "ease-in", fill: "forwards" });
    a.finished.then(() => { end(); img.getAnimations().forEach((x) => x.cancel()); lb.getAnimations().forEach((x) => x.cancel()); }, end);
  };
  document.addEventListener("click", (e) => {
    const z = e.target.closest("img[data-zoom], [data-zoom-src]");
    if (z) { e.preventDefault(); const src = z.dataset.zoomSrc || z.currentSrc || z.src; openLB(src, lbSource(z, src)); return; }
    if (lb && !lb.hidden && (e.target === lb || e.target.closest("#lightbox button") || e.target.closest("#lightbox img"))) closeLB();
  });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeLB(); });

  // ---------- library filters apply themselves ----------
  window.gtAutosubmit = (f) => {
    let t;
    f.addEventListener("change", (e) => {
      if (e.target.closest(".adv-filters")) return; // the filter window applies with its own button
      if (e.target.matches("[data-spans-toggle]")) return; // the calendar bars switch handles itself
      if (e.target.matches("[data-genre-select]") && e.target.value === "__search") return; // handled below
      if (e.target.matches("select, input[type=checkbox], input[type=number]")) f.requestSubmit();
    });
    f.addEventListener("input", (e) => {
      if (e.target.closest(".adv-filters")) return;
      if (e.target.matches("input[type=text], input:not([type])")) { clearTimeout(t); t = setTimeout(() => f.requestSubmit(), 600); }
    });
    $$("[data-view]", f).forEach((b) => b.addEventListener("click", () => { f.querySelector("input[name=view]").value = b.dataset.view; f.requestSubmit(); }));
    // sort direction: one arrow button instead of a select, so the toolbar fits one line
    $$("[data-dir-toggle]", f).forEach((b) => b.addEventListener("click", () => { const i = f.querySelector("input[name=dir]"); i.value = i.value === "asc" ? "desc" : "asc"; f.requestSubmit(); }));
    // a short address: leave out the filters that are empty (?q=&genre=&… made links unreadable)
    if ((f.getAttribute("method") || "get").toLowerCase() === "get") f.addEventListener("submit", (e) => {
      if (e.defaultPrevented) return;
      e.preventDefault();
      const q = new URLSearchParams();
      for (const [k, v] of new FormData(f, e.submitter || undefined)) if (typeof v === "string" && v !== "") q.append(k, v);
      const to = new URL(f.getAttribute("action") || location.pathname, location.href);
      to.search = q.toString();
      if (f.id === "libFilters" && window.gtLibGo?.(to.href, "", true)) return;
      (window.gtGo || ((u) => { location.href = u; }))(to.pathname + to.search);
    });
  };
  $$("form[data-autosubmit]").forEach(window.gtAutosubmit);
  // genre filter: "Search genres…" turns the list into a search box
  $$("[data-genre-select]").forEach((sel) => sel.addEventListener("change", () => {
    if (sel.value !== "__search") return;
    const inp = document.createElement("input");
    inp.type = "search"; inp.name = "genre"; inp.setAttribute("list", "genreList");
    inp.placeholder = T("Type a genre…"); inp.setAttribute("aria-label", T("Search genres")); inp.className = "genre-search";
    const opts = $$("#genreList option").map((o) => o.value.toLowerCase());
    inp.addEventListener("input", () => { if (opts.includes(inp.value.toLowerCase())) inp.form.requestSubmit(); });
    sel.replaceWith(inp);
    inp.focus();
  }));

  // keep focus in the filter box after the page reloads
  const fq = $("#libFilters input[name=q]");
  if (fq && fq.value) { fq.focus(); fq.setSelectionRange(fq.value.length, fq.value.length); }

  // ---------- select mode + bulk actions ----------
  const bulkbar = $("#bulkbar");
  const updateBulk = () => {
    const n = selected().length;
    if (!bulkbar) return;
    $("#bulkCount").textContent = n;
    bulkbar.hidden = n === 0 && !document.body.classList.contains("selecting");
  };
  document.addEventListener("gt:swapped", () => updateBulk());
  document.addEventListener("click", (e) => {
    const b = e.target.closest?.("#selectMode");
    if (!b) return;
    document.body.classList.toggle("selecting");
    b.classList.toggle("on");
    if (!document.body.classList.contains("selecting")) $$(".sel").forEach((c) => (c.checked = false));
    updateBulk();
  });
  // one title can be on several rows (Owned & inventory lists each copy): its boxes move together
  const pick = (value, on) => {
    $$(".sel").forEach((c) => { if (c.value === value) { c.checked = on; c.closest(".card,tr")?.classList.toggle("picked", on); } });
    updateBulk();
  };
  // Shift+click: everything between the last box clicked and this one takes its state
  let lastSel = null;
  const pickRange = (c, on) => {
    const all = $$(".sel");
    const a = all.indexOf(lastSel), b = all.indexOf(c);
    if (a < 0 || b < 0) return false;
    const [from, to] = a < b ? [a, b] : [b, a];
    const vals = new Set(all.slice(from, to + 1).map((x) => x.value));
    $$(".sel").forEach((x) => { if (vals.has(x.value)) { x.checked = on; x.closest(".card,tr")?.classList.toggle("picked", on); } });
    updateBulk();
    return true;
  };
  document.addEventListener("change", (e) => {
    if (!e.target.matches(".sel")) return;
    if (e.target.dataset.shift === "1" && lastSel && lastSel !== e.target) pickRange(e.target, e.target.checked);
    else pick(e.target.value, e.target.checked);
    delete e.target.dataset.shift;
    lastSel = e.target;
  });
  document.addEventListener("click", (e) => {
    if (e.target.matches?.(".sel")) { e.target.dataset.shift = e.shiftKey ? "1" : ""; return; }
    if (!document.body.classList.contains("selecting")) return;
    // a click anywhere on a cover or a row (but its own box) picks it
    const item = e.target.closest(".card[data-id], tr[data-id]");
    if (item && !e.target.closest(".card-check, .selcell")) {
      const c = $(".sel", item);
      if (!c) return;
      e.preventDefault();
      if (e.shiftKey && lastSel && lastSel !== c) { getSelection()?.removeAllRanges(); pickRange(c, !c.checked); }
      else pick(c.value, !c.checked);
      lastSel = c;
    }
  }, true);
  $("#bulkClear")?.addEventListener("click", () => { $$(".sel").forEach((c) => (c.checked = false)); $$(".picked").forEach((c) => c.classList.remove("picked")); lastSel = null; updateBulk(); });
  $("#bulkAll")?.addEventListener("click", () => {
    const boxes = $$(".sel");
    const on = boxes.some((c) => !c.checked); // all ticked already: a second press clears
    boxes.forEach((c) => { c.checked = on; c.closest(".card,tr")?.classList.toggle("picked", on); });
    $("#bulkAll").lastChild.textContent = on ? ` ${T("Select none")}` : ` ${T("Select all")}`;
    updateBulk();
  });
  $("#bulkApply")?.addEventListener("click", async () => {
    const ids = selected();
    const v = $("#bulkOp").value;
    if (!ids.length) return toast(T("Select some entries first"));
    if (!v) return toast(T("Choose an action"));
    let [op, value] = v.split("|");
    if (op === "tag") { value = prompt(T("Tag to add to %s entries:", ids.length)); if (!value) return; }
    if (op === "untag") { value = prompt(T("Tag to take off %s entries:", ids.length), $("[data-page-tag]")?.dataset.pageTag || ""); if (!value) return; }
    if (op === "score") { value = prompt(T("Score for %s entries (0 clears):", ids.length)); if (value === null) return; }
    if (op === "delete" && !confirm(T("Remove %s entries and their history from your library?", ids.length))) return;
    if (op === "clearmeta" && !confirm(T("Clear the fetched metadata of %s entries? Descriptions, pictures, genres, tags, cast, ratings and episode lists go; your status, scores and notes stay. Fetch it again with Refresh or the Metadata scanner.", ids.length))) return;
    try { const j = await post("/entries/bulk", { ids: ids.join(","), op, value }); toast(j.ok); window.gtKeepUndo?.(j); setTimeout(() => reloadKeep(), 500); }
    catch (e) { toast(T("Error: %s", e.message)); }
  });

  // ---------- drag a card onto a sidebar category to move it ----------
  $$("[data-movetype]").forEach((a) => {
    a.addEventListener("dragover", (e) => { if (dragId) { e.preventDefault(); a.classList.add("drop-ok"); } });
    a.addEventListener("dragleave", () => a.classList.remove("drop-ok"));
    a.addEventListener("drop", async (e) => {
      e.preventDefault();
      a.classList.remove("drop-ok");
      const id = e.dataTransfer.getData("text/plain") || dragId;
      if (!id) return;
      if (dragIds.length > 1) return bulkDrop("move", a.dataset.movetype);
      try { const j = await post(`/entry/${id}/move`, { type: a.dataset.movetype }); toast(j.ok); setTimeout(() => reloadKeep(), 500); }
      catch (err) { toast(T("Error: %s", err.message)); }
    });
  });
  $$("[data-move-form]").forEach((f) => f.addEventListener("submit", async (e) => {
    e.preventDefault();
    try { const j = await post(`/entry/${f.dataset.moveForm}/move`, { type: f.type.value }); toast(j.ok); setTimeout(() => reloadKeep(), 500); }
    catch (err) { toast(T("Error: %s", err.message)); }
  }));

  // ---------- +/- steppers, scores coloured from red (0) to green (max) ----------
  const colorScore = (inp) => {
    const max = parseFloat(inp.dataset.max) || 10, v = parseFloat(inp.value);
    inp.style.setProperty("--sc", isNaN(v) || v <= 0 ? "" : `hsl(${Math.round((v / max) * 120)},70%,50%)`);
    inp.classList.toggle("scored", !isNaN(v) && v > 0);
  };
  $$(".score-input").forEach((i) => { colorScore(i); i.addEventListener("input", () => colorScore(i)); });
  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-stepfor]");
    if (!b) return;
    const form = b.closest("form"), inp = form && form.querySelector(`input[name="${b.dataset.stepfor}"]`);
    if (!inp) return;
    const d = parseFloat(b.dataset.d), step = parseFloat(inp.step) || 1;
    let v = (parseFloat(inp.value) || 0) + d;
    const min = inp.min !== "" ? parseFloat(inp.min) : -Infinity, max = inp.max !== "" ? parseFloat(inp.max) : Infinity;
    v = Math.min(max, Math.max(min, v));
    inp.value = step < 1 ? (Math.round(v / step) * step).toFixed(1).replace(/\.0$/, "") : Math.round(v);
    inp.dispatchEvent(new Event("input", { bubbles: true }));
  });
  // season · episode ↔ absolute progress
  $$("form[data-seasons]").forEach((f) => {
    let seasons = [];
    try { seasons = JSON.parse(f.dataset.seasons || "[]") || []; } catch (e) {}
    const prog = f.querySelector("input[name=progress]"), sIn = f.querySelector("#seasonInput"), eIn = f.querySelector("#seasonEpInput");
    if (!seasons.length || !prog || !sIn || !eIn) return;
    const toSE = (abs) => { let left = abs; for (const s of seasons) { if (left <= s.episodes) return [s.number, left]; left -= s.episodes; } const l = seasons[seasons.length - 1]; return [l.number, left + l.episodes]; };
    const toAbs = (sn, ep) => seasons.filter((s) => s.number < sn).reduce((a, s) => a + s.episodes, 0) + ep;
    prog.addEventListener("input", () => { const [a, b] = toSE(parseInt(prog.value, 10) || 0); sIn.value = a; eIn.value = b; });
    const back = () => { prog.value = toAbs(parseInt(sIn.value, 10) || 1, parseInt(eIn.value, 10) || 0); };
    sIn.addEventListener("input", back); eIn.addEventListener("input", back);
  });
  // MAL list: -1 progress
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-step-prog]");
    if (!b) return;
    try { const j = await post(`/entry/${b.dataset.stepProg}/quick`, { action: "dec" }); $$(`[data-prog="${j.id}"]`).forEach((el) => (el.textContent = `${j.progress}${j.total ? "/" + j.total : ""}`)); }
    catch (err) { toast(err.message); }
  });

  // ---------- entry quick bar: status, progress and score saved instantly ----------
  // (run again when the player puts another episode's bar on the page)
  const initQuickbar = (again) => {
    const qb = $("#quickbar");
    window.gtQuickSync = null;
    if (!qb) return;
    const id = qb.dataset.entry;
    const prog = $(".qb-progress", qb), score = $(".qb-scoreval", qb), status = $(".qb-status", qb);
    const tracker = $("#tracker");
    const sync = (j) => {
      if (prog) prog.value = j.progress;
      const rv = $(".qb-repval", qb);
      if (rv && j.repeats !== undefined) { rv.textContent = j.repeats; const tr = tracker?.querySelector("[name=repeats]"); if (tr) tr.value = j.repeats; }
      if (score) score.value = j.score_user !== undefined ? Math.round(j.score_user * 100) / 100 : "";
      const bar = $(".ep-bar i", qb);
      if (bar) { bar.style.width = j.pct + "%"; bar.parentElement.style.setProperty("--pct", j.pct); }
      const pct = $(".qb-pct", qb);
      if (pct) pct.textContent = j.pct + "%";
      // keep the full form in step, so saving it later doesn't undo a quick change
      if (tracker) {
        const tp = tracker.querySelector("[name=progress]");
        if (tp) tp.value = j.progress;
        const ts = tracker.querySelector("input[name=score]");
        if (ts && score) { ts.value = score.value; ts.dispatchEvent(new Event("gt-sync")); if (ts.matches(".score-input")) colorScore(ts); }
      }
      // the score's colour, without a reload (the quickbar itself shows the score)
      if (score) { colorScore(score); fmtScore(score); }
      // the share picture uses the new score, progress and status too
      const sh = $("[data-share]");
      if (sh) {
        try {
          const d = JSON.parse(sh.dataset.share);
          d.score = j.score !== undefined ? (j.score_display || "") : "";
          d.scoreColor = j.score !== undefined ? `hsl(${Math.round(j.score * 1.2)}, 70%, 50%)` : "";
          d.progress = j.progress;
          if (j.status_text || j.status_label) d.status = j.status_text || j.status_label;
          if (j.status_color) d.statusColor = j.status_color;
          sh.dataset.share = JSON.stringify(d);
        } catch (e) {}
      }
      if (j.status === "completed" && !String(qb.dataset.status).startsWith("completed")) sfx("complete");
      if (j.status_value && j.status_value !== qb.dataset.status) {
        // status changed (maybe by finishing the last episode): update the page in place
        qb.dataset.status = j.status_value;
        if (status) status.value = j.status_value;
        if (qb.classList.contains("st-tint") && j.status_color) qb.style.setProperty("--qb-st", j.status_color);
        const chip = $(".status-chip");
        if (chip) { chip.style.color = j.status_color || ""; const ic = chip.querySelector("svg"); chip.textContent = " " + (j.status_text || j.status_label); if (ic) chip.prepend(ic); }
        if (tracker) { const ts = tracker.querySelector("select[name=status]"); if (ts) ts.value = j.status_value; }
        toast(T("Now: %s", j.status_text || j.status_label));
      }
      // dates the status change filled in
      if (tracker) {
        const sd = tracker.querySelector("[name=start_date]"), ed = tracker.querySelector("[name=end_date]");
        if (sd && j.start_date) sd.value = j.start_date;
        if (ed && j.end_date) ed.value = j.end_date;
      }
      // your score and the dates in the header
      const sl = $(".scoreline");
      if (sl) {
        const set = (cls, label, text, small, first, day) => {
          let el = [...sl.children].find((x) => x.dataset.sl === cls);
          if (!text) { el?.remove(); return null; }
          if (!el) {
            el = document.createElement("div"); el.dataset.sl = cls; el.className = cls === "mine" ? "sl-mine" : "sl-date";
            const dt = document.createElement("dt"); if (first) dt.innerHTML = svgIcon("star"); dt.append((first ? " " : "") + label);
            el.append(dt, document.createElement("dd"));
            first ? sl.prepend(el) : sl.append(el);
          }
          const dd = el.querySelector("dd"); dd.textContent = "";
          if (day) { const t = document.createElement("time"); t.dataset.d = day; t.textContent = text; dd.append(t); } else dd.textContent = text; // dates are put in your format as they arrive
          if (small) { const s = document.createElement("small"); s.textContent = small; dd.append(" ", s); }
          return el;
        };
        set("mine", T("Your score"), j.score_display, "", true)?.style.setProperty("--sc", `hsl(${Math.floor(j.score * 1.2)}, 70%, 50%)`);
        set("start", T("Started"), j.start_text, "", false, j.start_date);
        set("end", T("Finished"), j.start_text && j.end_text, j.took_text, false, j.end_date);
        sl.hidden = !sl.children.length;
      }
      // the score's meaning from your score guide, in the tooltip
      const qs = $(".qb-score", qb);
      if (qs && score) {
        let g = {};
        try { g = JSON.parse(qs.dataset.guide || "{}") || {}; } catch (e) {}
        const v = parseFloat(score.value);
        const k = isNaN(v) ? null : [String(v), String(Math.floor(v))].find((x) => g[x]);
        qs.title = qs.dataset.tipBase + (k ? `
${k} = ${g[k]}` : "");
      }
      const warn = $(".qb-warn", qb);
      if (warn) warn.hidden = !(j.status === "completed" && j.score === undefined);
    };
    const send = async (data) => {
      qb.classList.add("busy");
      try {
        sync(await post(`/entry/${id}/quick`, data));
        // the change lands: a short pulse on the bar (status animation)
        qb.classList.remove("saved"); void qb.offsetWidth; qb.classList.add("saved");
      }
      catch (err) { toast(err.message); }
      finally { qb.classList.remove("busy"); }
    };
    qb.addEventListener("click", (e) => {
      const b = e.target.closest("[data-qb]");
      if (!b) return;
      const k = b.dataset.qb;
      if (k === "inc" || k === "dec") { sfx("plus"); send({ action: k }); }
      else if (k === "rep+" || k === "rep-") { sfx("plus"); send({ action: "repeats_step", value: k === "rep+" ? "1" : "-1" }); }
      // the video player's buttons
      else if (k === "complete") { send({ action: "complete" }).then(() => { if (qb.dataset.status === "completed") b.remove(); }); }
      else if (k === "rewatch") { sfx("plus"); send({ action: "repeats_step", value: "1" }).then(() => toast(T("Counted as rewatched"))); }
      else {
        // whole points on 10-point scales (5 on the 100-point one); typing still allows decimals
        const max = parseFloat(score?.max) || 10;
        const step = max >= 100 ? 5 : max >= 10 ? 1 : parseFloat(b.dataset.d) || 1;
        const cur = parseFloat(score?.value) || 0;
        sfx("score", Math.max(0, Math.min(1, (cur + (k === "score-" ? -step : step)) / max)));
        send({ action: "score_step", value: String(k === "score-" ? -step : step) });
      }
    });
    prog?.addEventListener("change", () => send({ action: "progress", value: prog.value || "0" }));
    score?.addEventListener("change", () => { sfx("score", (parseFloat(score.value) || 0) / (parseFloat(score.max) || 10)); send({ action: "score", value: score.value || "0" }); });
    status?.addEventListener("change", async () => {
      // "Remove from library…": the same as More → Remove, with its warning
      if (status.value === "__remove") {
        status.value = qb.dataset.status;
        const f = document.querySelector(`form[action="/entry/${id}/delete"]`);
        if (f) { f.requestSubmit(); return; }
        if (!confirm(T("Remove this entry and its history from your library? (Local media files are not affected.)"))) return;
        try { await post(`/entry/${id}/delete`, {}); location.href = "/"; } catch (err) { toast(err.message); }
        return;
      }
      qb.classList.add("busy");
      try { const j = await quickStatus(id, status.value); if (j) sync(j); else status.value = qb.dataset.status; }
      catch (err) { toast(err.message); }
      finally { qb.classList.remove("busy"); }
    });
    // the player saved something itself (an episode counted as watched): show it here
    window.gtQuickSync = (j) => { if (String(j?.id) !== String(id)) return; sync(j); qb.classList.remove("saved"); void qb.offsetWidth; qb.classList.add("saved"); };
    if (again && score) { colorScore(score); fmtScore(score); }
  };
  initQuickbar();

  // ---------- a library in the Workbench design: the picked title beside the list ----------
  // Pressing a row shows it in the column on the right, where its status,
  // progress and score save right away. Its title opens the page, as does
  // pressing a cover a second time. On narrow windows links work as usual.
  const peek = $("[data-peek]");
  if (peek) {
    let id = "", seq = 0, t = 0;
    const list = () => $('[data-lib-part="results"]');
    const items = () => [...list().querySelectorAll("[data-id]")];
    const wide = () => peek.offsetWidth > 0;
    const mark = () => items().forEach((x) => { const on = x.dataset.id === id; x.classList.toggle("peeked", on); if (x.tagName === "TR") x.tabIndex = on ? 0 : -1; });
    const show = async (el, wait) => {
      if (!el) { id = ""; peek.replaceChildren(); return; }
      id = el.dataset.id; mark();
      const my = ++seq;
      clearTimeout(t); await new Promise((ok) => (t = setTimeout(ok, wait || 0)));
      if (my !== seq) return;
      try {
        const r = await fetch(`/entry/${encodeURIComponent(id)}/peek`, { credentials: "same-origin" });
        if (!r.ok || r.redirected) throw new Error(r.status);
        const doc = new DOMParser().parseFromString(await r.text(), "text/html");
        if (my !== seq) return;
        doc.querySelectorAll("option[value=__remove], option[disabled]").forEach((o) => o.remove());
        peek.replaceChildren(...[...doc.body.childNodes].map((n) => document.importNode(n, true)));
        const sc = $(".qb-scoreval", peek); if (sc) { colorScore(sc); fmtScore(sc); }
      } catch (e) { if (my === seq) peek.textContent = T("This title couldn't be shown."); }
    };
    document.addEventListener("click", (e) => {
      if (!wide() || e.ctrlKey || e.metaKey || e.shiftKey || e.button || e.defaultPrevented) return;
      const el = e.target.closest('[data-lib-part="results"] [data-id]');
      if (!el || document.body.classList.contains("selecting") || e.target.closest("button, input, label, select")) return;
      const a = e.target.closest("a");
      if (a && !a.matches(".poster, .thumb a, .drow-cover")) return;
      if (a && el.dataset.id === id) return; // the second press opens it
      e.preventDefault();
      show(el);
    });
    document.addEventListener("dblclick", (e) => { const el = e.target.closest('[data-lib-part="results"] tr[data-id]'); if (el && wide() && !e.target.closest("button, input, a")) location.href = `/entry/${el.dataset.id}`; });
    document.addEventListener("keydown", (e) => {
      const row = e.target.closest?.("tr.peeked");
      if (!row || e.target !== row) return;
      if (e.key === "Enter") { location.href = `/entry/${id}`; return; }
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      e.preventDefault();
      const all = items(), to = all[all.indexOf(row) + (e.key === "ArrowDown" ? 1 : -1)];
      if (to) { show(to, 120); to.focus(); to.scrollIntoView({ block: "nearest" }); }
    });
    // what changed, in the list as well
    const inList = (j) => {
      const el = items().find((x) => x.dataset.id === String(j.id));
      if (!el) return;
      const chip = el.querySelector(".chip"), pill = el.querySelector(".scorepill"), badge = el.querySelector(".badge.score"), bar = el.querySelector(".pbar i");
      if (chip && j.status_text) { chip.style.color = j.status_color || ""; const ic = chip.querySelector("svg"); chip.textContent = j.status_text; if (ic) chip.prepend(ic); }
      el.querySelectorAll("[data-prog]").forEach((p) => (p.textContent = `${j.progress}${j.total ? "/" + j.total : ""}`));
      const col = j.score !== undefined ? `hsl(${Math.round(j.score * 1.2)}, 70%, 50%)` : "";
      if (pill) { pill.textContent = j.score !== undefined ? j.score_display : "–"; pill.style.setProperty("--sc", col); }
      if (badge && j.score !== undefined) { badge.lastChild.textContent = j.score_display; badge.style.setProperty("--sc", col); }
      if (bar) bar.style.width = j.pct + "%";
    };
    const saved = (j) => {
      if (!j) return;
      inList(j);
      const q = $(".quickbar", peek);
      if (!q || q.dataset.entry !== String(j.id)) return;
      const pr = $(".qb-progress", q), sc = $(".qb-scoreval", q), st = $(".qb-status", q), rp = $(".qb-repval", q), bar = $(".ep-bar i", q), pct = $(".qb-pct", q), warn = $(".qb-warn", q);
      if (pr) pr.value = j.progress;
      if (sc) { sc.value = j.score_user !== undefined ? Math.round(j.score_user * 100) / 100 : ""; colorScore(sc); fmtScore(sc); }
      if (rp && j.repeats !== undefined) rp.textContent = j.repeats;
      if (bar) { bar.style.width = j.pct + "%"; bar.parentElement.style.setProperty("--pct", j.pct); }
      if (pct) pct.textContent = j.pct + "%";
      if (warn) warn.hidden = !(j.status === "completed" && j.score === undefined);
      if (j.status_value && j.status_value !== q.dataset.status) { if (j.status === "completed") sfx("complete"); q.dataset.status = j.status_value; if (st) st.value = j.status_value; toast(T("Now: %s", j.status_text)); }
      q.classList.remove("saved"); void q.offsetWidth; q.classList.add("saved");
    };
    const quick = async (q, data) => { try { saved(await post(`/entry/${q.dataset.entry}/quick`, data)); } catch (e) { toast(e.message); } };
    peek.addEventListener("click", (e) => {
      const b = e.target.closest("[data-qb]"), q = b?.closest(".quickbar");
      if (!q) return;
      const k = b.dataset.qb, sc = $(".qb-scoreval", q), max = parseFloat(sc?.max) || 10, step = max >= 100 ? 5 : max >= 10 ? 1 : parseFloat(b.dataset.d) || 1;
      sfx("plus");
      if (k === "inc" || k === "dec") quick(q, { action: k });
      else if (k === "rep+" || k === "rep-") quick(q, { action: "repeats_step", value: k === "rep+" ? "1" : "-1" });
      else quick(q, { action: "score_step", value: String(k === "score-" ? -step : step) });
    });
    peek.addEventListener("change", async (e) => {
      const q = e.target.closest(".quickbar");
      if (!q) return;
      if (e.target.matches(".qb-progress")) quick(q, { action: "progress", value: e.target.value || "0" });
      else if (e.target.matches(".qb-scoreval")) quick(q, { action: "score", value: e.target.value || "0" });
      else if (e.target.matches(".qb-status")) {
        try { const j = await quickStatus(q.dataset.entry, e.target.value); if (j) saved(j); else e.target.value = q.dataset.status; } catch (err) { toast(err.message); }
      }
    });
    const again = () => { if (!wide()) return; const all = items(); const same = all.find((x) => x.dataset.id === id); if (same) mark(); else show(all[0]); };
    document.addEventListener("gt:swapped", again);
    again();
  }

  // ---------- rating guide: show what the chosen score means ----------
  $$(".score-guide").forEach((out) => {
    let guide = {};
    try { guide = JSON.parse(out.dataset.guide || "{}") || {}; } catch (e) {}
    if (!Object.keys(guide).length) return;
    const form = out.closest("form");
    const show = () => {
      const v = parseFloat(form.querySelector("[name=score]")?.value);
      if (isNaN(v) || v <= 0) { out.textContent = ""; return; }
      // exact match first (8.5), then the whole number below it (8)
      const k = [String(v), String(Math.floor(v))].find((x) => guide[x]);
      out.textContent = k ? `${k} — ${guide[k]}` : "";
    };
    ["input", "change", "click"].forEach((ev) => form.addEventListener(ev, () => setTimeout(show, 0)));
    show();
  });

  // ---------- "select all" boxes and busy buttons ----------
  $$("input[data-checkall]").forEach((all) => all.addEventListener("change", () => {
    $$(`input[name="${all.dataset.checkall}"]`, all.closest("form")).forEach((c) => (c.checked = all.checked));
  }));
  $$("form[data-busy]").forEach((f) => f.addEventListener("submit", () => {
    const b = f.querySelector("button");
    if (b) { b.disabled = true; b.textContent = f.dataset.busy; }
  }));

  // ---------- selects with an "Other…" choice ----------
  $$("select[data-custom-select]").forEach((sel) => {
    const box = sel.parentElement.querySelector('input[name="' + sel.name + '_custom"]');
    const upd = () => { if (box) { box.hidden = sel.value !== "__custom"; if (!box.hidden) box.focus(); } };
    sel.addEventListener("change", upd);
    upd();
  });

  // ---------- a cover that fails while its picture is still being downloaded
  // (a title just added or linked): tried once more a few seconds later ----------
  document.addEventListener("error", (e) => {
    const img = e.target;
    if (!(img instanceof HTMLImageElement) || img.dataset.retried || !img.closest(".rec-cover, .poster, .vov-cover")) return;
    img.dataset.retried = "1";
    const src = img.getAttribute("src") || "";
    if (!src.startsWith("/")) return;
    setTimeout(() => { if (img.isConnected) img.src = src + (src.includes("?") ? "&" : "?") + "retry=1"; }, 3000);
  }, true);

  // ---------- episode thumbnails that can't be loaded: show the episode number ----------
  document.addEventListener("error", (e) => {
    const img = e.target;
    if (!(img instanceof HTMLImageElement) || !img.classList.contains("ep-img")) return;
    if (img.dataset.alt) { const alt = img.dataset.alt; delete img.dataset.alt; img.src = alt; return; }
    const box = img.parentElement;
    img.remove();
    if (box && !box.querySelector(".ep-num")) {
      const n = document.createElement("span");
      n.className = "ep-num";
      n.textContent = box.dataset.num || "";
      box.prepend(n);
    }
  }, true);

  // ---------- never submit a review with nothing ticked ----------
  $$("form[data-need-one]").forEach((f) => f.addEventListener("submit", (e) => {
    const g = f.dataset.needOne;
    const any = $$('input[type=checkbox]', f).some((c) => c.checked && (c.dataset.group === g || c.name === g));
    if (!any) {
      e.preventDefault();
      toast(T("Nothing is selected: tick at least one title first."));
    }
  }));

  // ---------- chip editor for comma lists (tags, genres) ----------
  // add with Enter/comma, remove with ×, drag to reorder, double-click to rename
  $$("input[data-chips]").forEach((input) => {
    const box = document.createElement("div");
    box.className = "chips-editor";
    const typer = document.createElement("input");
    typer.className = "chips-input";
    typer.placeholder = T("Add…");
    typer.setAttribute("aria-label", T("Add a tag"));
    input.type = "hidden";
    input.after(box);
    // suggestions: typing shows matches; the most used ones are one click away
    const dl = input.dataset.list && document.getElementById(input.dataset.list);
    let quick = null;
    if (dl) {
      typer.setAttribute("list", dl.id);
      typer.addEventListener("input", () => { if ([...dl.options].some((o) => o.value === typer.value)) { add(); } });
      quick = document.createElement("div");
      quick.className = "chips-quick";
      box.after(quick);
    }
    let items = input.value.split(",").map((x) => x.trim()).filter(Boolean);
    let dragFrom = -1;
    const sync = () => { input.value = items.join(", "); };
    const render = () => {
      box.textContent = "";
      items.forEach((t, i) => {
        const c = document.createElement("span");
        c.className = "chip-item";
        c.draggable = true;
        const label = document.createElement("span");
        label.textContent = t;
        const x = document.createElement("button");
        x.type = "button";
        x.className = "chip-x";
        x.textContent = "×";
        x.title = T("Remove %s", t);
        x.addEventListener("click", () => { items.splice(i, 1); sync(); render(); });
        c.append(label, x);
        c.addEventListener("dragstart", (e) => { dragFrom = i; c.classList.add("dragging"); e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", t); });
        c.addEventListener("dragend", () => { dragFrom = -1; c.classList.remove("dragging"); });
        c.addEventListener("dragover", (e) => { if (dragFrom >= 0) { e.preventDefault(); c.classList.add("drop-ok"); } });
        c.addEventListener("dragleave", () => c.classList.remove("drop-ok"));
        c.addEventListener("drop", (e) => {
          e.preventDefault();
          e.stopPropagation();
          if (dragFrom < 0 || dragFrom === i) return;
          const [m] = items.splice(dragFrom, 1);
          items.splice(i, 0, m);
          sync(); render();
        });
        label.addEventListener("dblclick", () => {
          const v = prompt(T("Rename"), t);
          if (v && v.trim()) { items[i] = v.trim(); sync(); render(); }
        });
        box.append(c);
      });
      box.append(typer);
      if (quick) {
        quick.textContent = "";
        const have = new Set(items.map((x) => x.toLowerCase()));
        const opts = [...dl.options].map((o) => o.value).filter((v) => !have.has(v.toLowerCase())).slice(0, 14);
        if (opts.length) { const l = document.createElement("span"); l.className = "muted small"; l.textContent = T("Add:"); quick.append(l); }
        opts.forEach((v) => {
          const b = document.createElement("button"); b.type = "button"; b.className = "chip-suggest"; b.textContent = "+ " + v;
          b.addEventListener("click", () => { items.push(v); sync(); render(); });
          quick.append(b);
        });
      }
    };
    const add = () => {
      typer.value.split(",").map((x) => x.trim()).filter(Boolean).forEach((v) => {
        if (!items.some((x) => x.toLowerCase() === v.toLowerCase())) items.push(v);
      });
      typer.value = "";
      sync(); render(); typer.focus();
    };
    typer.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === ",") { e.preventDefault(); add(); }
      else if (e.key === "Backspace" && !typer.value && items.length) { items.pop(); sync(); render(); typer.focus(); }
    });
    typer.addEventListener("blur", () => { if (typer.value.trim()) add(); });
    box.addEventListener("click", (e) => { if (e.target === box) typer.focus(); });
    render();
  });

  // ---------- owned copies: fill the form from a template ----------
  document.addEventListener("change", (e) => {
    const sel = e.target;
    if (!sel.matches?.("select[data-inv-template]") || !sel.value) return;
    let t = {};
    try { t = JSON.parse(sel.value); } catch (e) { return; }
    const f = sel.closest("form");
    ["format", "edition", "location", "store", "currency"].forEach((k) => {
      if (t[k] === undefined || !f.elements[k]) return;
      if (k === "currency" && f.elements[k].dataset.prefCurrency) return; // your currency setting wins
      f.elements[k].value = t[k] || "";
    });
    if (t.condition && f.elements.condition) f.elements.condition.value = t.condition;
    toast(T("Filled in from “%s”", t.name));
  });

  // ---------- covers rise in as they come into view ----------
  // every cover, also those further down and those added by seamless
  // scrolling, rises in when it scrolls into view; the ones that arrive
  // together are staggered a little, in reading order. Off when animations are.
  {
    const calm = document.body.classList.contains("no-anim") || document.body.classList.contains("no-anim-page") ||
      (matchMedia("(prefers-reduced-motion: reduce)").matches && !document.body.classList.contains("force-motion"));
    if (!calm && "IntersectionObserver" in window) {
      // Back / Forward: the page slides in as a whole; the covers already on it
      // stay (no hide-and-rise again after the slide), later ones still rise
      const hist = /\bgt-(backin|fwdin|tabin|histnav)\b/.test(document.documentElement.className);
      if (hist) document.querySelectorAll(".th-shelf > .th-tile, .genre-tiles > .genre-tile, .grid > .card, .shelf > .card, .studio-grid > .studio-tile, .people-grid > .people-tile").forEach((c) => c.classList.add("risen", "rise-quiet"));
      document.documentElement.classList.add("gt-rise");
      window.gtRiseOn = true;
      // scrolling fast: covers are simply there, or they'd lag behind the page.
      // Speed is in pixels a second, so a 60 Hz and a 240 Hz screen act alike
      let sy = scrollY, st = performance.now(), fast = 0;
      addEventListener("scroll", () => {
        const now = performance.now(), dt = now - st;
        if (dt < 40) return;
        if (Math.abs(scrollY - sy) / dt > 2.5) fast = now;
        sy = scrollY; st = now;
      }, { passive: true });
      const io = new IntersectionObserver((es) => {
        const quick = performance.now() - fast < 250;
        es.filter((e) => e.isIntersecting).forEach((e, i) => {
          if (quick) e.target.classList.add("rise-quiet");
          e.target.style.setProperty("--i", Math.min(i, 12));
          e.target.classList.add("risen");
          io.unobserve(e.target);
        });
      }, { rootMargin: "0px 0px -24px 0px" });
      const RISE = ".th-shelf > .th-tile:not(.risen), .genre-tiles > .genre-tile:not(.risen), .grid > .card:not(.risen), .shelf > .card:not(.risen), .studio-grid > .studio-tile:not(.risen), .people-grid > .people-tile:not(.risen)";
      const watchCards = (root) => root.querySelectorAll?.(RISE).forEach((c) => io.observe(c));
      watchCards(document);
      new MutationObserver((ms) => ms.forEach((m) => m.addedNodes.forEach((n) => {
        if (n.nodeType !== 1) return;
        if (n.matches(RISE)) io.observe(n); else watchCards(n);
      }))).observe(document.querySelector(".content") || document.body, { childList: true, subtree: true });
    }
  }

  // ---------- hover preview ----------
  if (document.body.classList.contains("hover-preview") && matchMedia("(hover: hover)").matches) {
    const cache = new Map();
    let timer = null, pop = null, current = null;
    // the player in the card is full screen (its maximize button): leave it alone
    const fullInPop = () => { const fe = document.fullscreenElement || document.webkitFullscreenElement; return !!(pop && fe && (fe === pop || pop.contains(fe))); };
    const hide = () => { if (fullInPop()) return; clearTimeout(timer); clearTimeout(hideTimer); timer = null; current = null; if (pop) { pop.hidden = true; const v = pop.querySelector(".hp-video"); if (v) { if (v.tagName === "VIDEO") { v.pause(); v.removeAttribute("src"); v.load(); } v.remove(); } pop.classList.remove("has-yt"); } };
    // a link under a trailer to watch it on the site itself
    const watchOn = (site, url) => {
      const a = document.createElement("div"); a.className = "hp-actions";
      const l = document.createElement("a"); l.className = "btn small"; l.href = url; l.target = "_blank"; l.rel = "noopener"; l.textContent = `${T("Watch on %s", site)} `; l.insertAdjacentHTML("beforeend", svgIcon("external"));
      a.append(l); return a;
    };
    // the "Currently playing" line: the words scroll sideways when they don't
    // fit (so the whole title can be read); the time stays fixed on the right
    const nowLine = (text) => {
      const box = document.createElement("div"); box.className = "hp-now";
      const clip = document.createElement("span"); clip.className = "hp-now-clip";
      const span = document.createElement("span"); span.className = "hp-now-text"; span.textContent = text;
      const time = document.createElement("span"); time.className = "hp-now-time";
      clip.append(span); box.append(clip, time); box.title = text;
      const check = () => {
        const over = span.scrollWidth - clip.clientWidth;
        box.classList.toggle("long", over > 4);
        box.style.setProperty("--hp-over", `-${Math.max(0, over + 8)}px`);
        box.style.setProperty("--hp-dur", `${Math.max(6, Math.min(30, (over + 8) / 18 + 4))}s`);
      };
      if (window.ResizeObserver) new ResizeObserver(check).observe(clip);
      requestAnimationFrame(check); setTimeout(check, 300);
      return { box, span, time, check };
    };
    let hideTimer = null;
    const hideSoon = () => { clearTimeout(hideTimer); hideTimer = setTimeout(hide, 1400); };
    const stay = () => { clearTimeout(hideTimer); hideTimer = null; };
    let mx = 0, my = 0;
    document.addEventListener("mousemove", (e) => { mx = e.clientX; my = e.clientY; }, { passive: true });
    const place = (el) => {
      let r = el.getBoundingClientRect();
      // a row of a list is as wide as the page: beside the mouse, not beside the row
      if (r.width > innerWidth * 0.5) r = { left: mx - 6, right: mx + 6, top: Math.max(r.top, my - 120) };
      const w = pop.offsetWidth || 440, gap = 12;
      let left = r.right + gap;
      if (left + w > window.innerWidth - 8) left = r.left - w - gap;
      // no room on either side: over the card, kept inside the window
      left = Math.min(Math.max(8, left), window.innerWidth - w - 8);
      let top = Math.min(Math.max(8, r.top), window.innerHeight - pop.offsetHeight - 8);
      pop.style.left = left + "px";
      pop.style.top = Math.max(8, top) + "px";
    };
    const show = async (el, id) => {
      pop?.classList.remove("has-subs");
      let d = cache.get(id);
      if (!d) {
        try {
          const r = await fetch(`/entry/${encodeURIComponent(id)}/preview`, { credentials: "same-origin" });
          if (!r.ok) return;
          d = await r.json();
          cache.set(id, d);
        } catch (e) { return; }
      }
      if (current !== el) return;
      if (!pop) { pop = document.createElement("div"); pop.className = "hover-pop"; pop.setAttribute("role", "tooltip"); document.body.appendChild(pop); }
      pop.textContent = "";
      const bg = d.backdrop || d.cover;
      const trailerVol = document.body.dataset.trailer;
      const body = document.createElement("div"); body.className = "hp-body";
      if (d.local && trailerVol !== undefined && /^\/media\/\d+\/\d+$/.test(d.local)) {
        // your own file: the first, a random one, or the next one you haven't watched
        const mode = document.body.dataset.hoverStart || "";
        const files = Array.isArray(d.locals) && d.locals.length ? d.locals : [{ i: parseInt(d.local.split("/").pop(), 10), name: "" }];
        let pick = files[0], resumeAt = 0;
        if (mode === "random") pick = files[Math.floor(Math.random() * files.length)];
        if (mode === "resume") {
          pick = files.find((f) => f.i === d.next) || files[0];
          try { resumeAt = parseFloat(localStorage.getItem(`pos-${d.entry}-${pick.i}`) || "0") || 0; } catch (e) {}
        }
        const v = document.createElement("video");
        v.className = "hp-video";
        v.muted = true; v.autoplay = true; v.loop = true; v.playsInline = true; v.preload = "metadata";
        v.src = `/media/${d.entry || d.local.split("/")[2]}/${pick.i}`;
        v.addEventListener("error", () => v.remove(), { once: true });
        if (Number.isInteger(pick.sub)) { // subtitles, as in GoTracker's player (Settings → Video player)
          const tr = document.createElement("track");
          tr.kind = "subtitles"; tr.default = true; tr.srclang = "und"; tr.label = T("Subtitles");
          tr.src = `/media/${d.entry || d.local.split("/")[2]}/${pick.i}/sub/${pick.sub}`;
          v.append(tr);
          v.addEventListener("loadedmetadata", () => { for (const t of v.textTracks) t.mode = "showing"; }, { once: true });
          pop.classList.add("has-subs");
        }
        const lvol = parseInt(trailerVol, 10) || 0;
        v.addEventListener("loadedmetadata", () => {
          const dur = isFinite(v.duration) ? v.duration : 0;
          if (mode === "resume" && resumeAt > 5 && resumeAt < dur - 5) v.currentTime = resumeAt;
          else if (mode === "random" && dur > 60) v.currentTime = Math.floor(dur * (0.1 + Math.random() * 0.75));
          else if (dur > 60) v.currentTime = Math.floor(dur * 0.2);
          if (lvol > 0) { // with sound, at the trailer volume; browsers allow it once you've clicked the page
            v.volume = Math.min(1, lvol / 100);
            v.muted = false;
            v.play().catch(() => { v.muted = true; v.play().catch(() => {}); });
          } else v.play().catch(() => {});
        }, { once: true });
        pop.append(v);
        pop.classList.add("has-yt"); // the card takes the mouse so you can click what's playing
        const entry = d.entry || d.local.split("/")[2];
        const playHere = () => { location.href = `/play/${entry}?f=${pick.i}&t=${Math.floor(v.currentTime || 0)}`; };
        v.title = T("Click to keep watching in GoTracker's player");
        v.style.cursor = "pointer";
        v.addEventListener("click", playHere);
        const acts = document.createElement("div");
        acts.className = "hp-actions";
        // round icon buttons (their names are in the tooltip and for screen readers)
        const icoBtn = (paths, label, tip, primary) => {
          const b = document.createElement("button"); b.type = "button";
          b.className = "btn small hp-ico" + (primary ? " primary" : "");
          b.title = tip; b.setAttribute("aria-label", label);
          const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
          svg.setAttribute("viewBox", "0 0 24 24"); svg.setAttribute("class", "icon"); svg.setAttribute("aria-hidden", "true");
          svg.setAttribute("fill", "none"); svg.setAttribute("stroke", "currentColor"); svg.setAttribute("stroke-width", "2.2");
          svg.setAttribute("stroke-linecap", "round"); svg.setAttribute("stroke-linejoin", "round");
          paths.forEach(([d, fill]) => { const pa = document.createElementNS("http://www.w3.org/2000/svg", "path"); pa.setAttribute("d", d); if (fill) pa.setAttribute("fill", "currentColor"); svg.append(pa); });
          b.append(svg);
          return b;
        };
        const b1 = icoBtn([["M7 4.5 19 12 7 19.5z", true]], T("Play here"), T("Play here: carry on in GoTracker's player from this moment"), true);
        b1.addEventListener("click", playHere); acts.append(b1);
        const b0 = icoBtn([["M19 4.5 9 12l10 7.5z", true], ["M5 5v14"]], T("Play from the start"), T("Play this file from the beginning"));
        b0.addEventListener("click", () => { location.href = `/play/${entry}?f=${pick.i}&start=1`; }); acts.append(b0);
        if (d.can_open) {
          const b2 = icoBtn([["M14 4h6v6"], ["M20 4 10 14"], ["M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"]], T("Open in my player"), T("Open the file in your own video player (VLC, mpv…) on this computer"));
          b2.dataset.open = entry; b2.dataset.f = pick.i;
          acts.append(b2);
        }
        pop.append(acts);
        // what's playing, in small green text (scrolls when it's long; the time stays visible)
        const what = pick.ep ? T("Local episode %s", pick.ep) : T("Local file");
        const nl = nowLine(T("Currently playing: %s%s", what, pick.name ? " · " + pick.name : ""));
        const fmt = (t) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, "0")}`;
        const paint = () => { nl.time.textContent = fmt(v.currentTime || 0); };
        v.addEventListener("timeupdate", paint);
        pop.append(nl.box);
        paint();
        if (bg && bg.startsWith("/")) { body.classList.add("with-bg"); body.style.setProperty("--hp-bg", `url("${bg.replace(/"/g, "%22")}")`); }
      } else if (d.trailer && trailerVol !== undefined && /^https:\/\/embed\.nicovideo\.jp\/watch\/(sm|so|nm)\d+$/.test(d.trailer)) {
        // Niconico's own embedded player, as Niconico provides it, once it's clicked
        pop.append(clickToPlay(bg, T("Play %s (Niconico)", d.trailer_title || "the video"), () => {
          const f = document.createElement("iframe");
          f.className = "hp-video";
          f.allow = "autoplay; encrypted-media; fullscreen";
          f.allowFullscreen = true; // the player's maximize button
          f.referrerPolicy = "strict-origin";
          f.title = T("Video (Niconico)");
          f.src = d.trailer + "?autoplay=1";
          return f;
        }));
        pop.classList.add("has-yt");
        pop.append(watchOn("Niconico", "https://www.nicovideo.jp/watch/" + d.trailer.split("/").pop()));
        pop.append(nowLine(T("Video: %s (Niconico%s)", d.trailer_title || T("Video"), d.trailer_auto ? T(", found automatically") : "")).box);
        if (bg && bg.startsWith("/")) { body.classList.add("with-bg"); body.style.setProperty("--hp-bg", `url("${bg.replace(/"/g, "%22")}")`); }
      } else if (d.trailer && trailerVol !== undefined && /^https:\/\/www\.youtube(-nocookie)?\.com\/embed\/[\w-]+/.test(d.trailer)) {
        // the trailer plays where the picture was; the picture moves behind the text, blurred and faint
        const vid = d.trailer.split("?")[0].split("/").pop();
        // YouTube's terms: a mouseover may not start a video, so the card shows a
        // play button and the player loads when it's clicked
        const makeYt = () => {
          const f = document.createElement("iframe");
          f.className = "hp-video";
          f.allow = "autoplay; encrypted-media; fullscreen; picture-in-picture";
          f.allowFullscreen = true; // YouTube's maximize button
          f.referrerPolicy = "strict-origin";
          f.title = T("Trailer");
          // YouTube's player as YouTube shows it (its title, logo and links stay visible and
          // clickable, as YouTube's terms require), at least 200 px tall
          f.src = `${d.trailer.split("?")[0]}?autoplay=1&playsinline=1&rel=0&iv_load_policy=3&loop=1&playlist=${encodeURIComponent(vid)}&enablejsapi=1&origin=${encodeURIComponent(location.origin)}`;
          const vol = parseInt(trailerVol, 10) || 0;
          // the click started it (autoplay): only the volume is set, once it plays.
          // Asking it to play over and over while it loads could leave it black.
          f.addEventListener("load", () => { ytVolume(f, vol, false); ytGuard(f, makeYt); }, { once: true });
          return f;
        };
        pop.append(clickToPlay(bg, T("Play %s (YouTube)", d.trailer_title || "the trailer"), makeYt));
        pop.classList.add("has-yt"); // the card takes the mouse so the player can be used
        pop.append(watchOn("YouTube", "https://www.youtube.com/watch?v=" + encodeURIComponent(vid)));
        pop.append(nowLine(T("Trailer: %s (YouTube%s)", d.trailer_title || T("Trailer"), d.trailer_auto ? T(", found automatically") : "")).box);
        if (bg && bg.startsWith("/")) { body.classList.add("with-bg"); body.style.setProperty("--hp-bg", `url("${bg.replace(/"/g, "%22")}")`); }
      } else if (bg && bg.startsWith("/")) { const im = document.createElement("div"); im.className = "hp-img"; im.style.backgroundImage = `url("${bg.replace(/"/g, "%22")}")`; pop.append(im); }
      const h = document.createElement("b"); h.textContent = d.title; body.append(h);
      const meta = document.createElement("div"); meta.className = "hp-meta";
      meta.textContent = [d.type, d.format, d.year || ""].filter(Boolean).join(" · ");
      if (d.age) { const a = document.createElement("span"); a.className = "age-badge inline " + (d.ageClass || ""); a.textContent = d.age; meta.append(" ", a); }
      body.append(meta);
      // where it's from and who made it
      if (d.country || d.studio) {
        const from = document.createElement("div"); from.className = "hp-from";
        const bit = (icon, text, tip) => { const s = document.createElement("span"); s.innerHTML = icon; s.append(text); s.title = tip; from.append(s); return s; };
        if (d.country) bit((d.flags || []).join("") || svgIcon("globe"), d.country, T("Country of origin")); // flags are GoTracker's own drawings (flags.go)
        if (d.studio) {
          const st = bit(svgIcon("building"), d.studio, d.studios || T("Studio"));
          const logo = (u) => { const im = new Image(); im.className = "kv-logo"; im.alt = ""; im.decoding = "async"; im.onload = () => st.querySelector(".icon")?.replaceWith(im); im.src = u; };
          if (d.studioLogo) logo(d.studioLogo);
          // the first time it's being looked up: show it when it's there
          else setTimeout(() => { if (st.isConnected) fetch("/studios/logos?n=" + encodeURIComponent(d.studio), { credentials: "same-origin" }).then((r) => r.json()).then((j) => { if (j[d.studio]) logo(d.studioLogo = j[d.studio]); }).catch(() => {}); }, 2500);
        }
        body.append(from);
      }
      // your files' quality and dynamic range ("4K", "HDR10"), from their names, or what's playing
      const qrow = document.createElement("div"); qrow.className = "hp-quality";
      const qb = (t, cls, tip) => { const s = document.createElement("span"); s.className = "q-badge " + cls; s.textContent = t; s.title = tip; qrow.append(s); return s; };
      if (d.quality) qb(d.quality, "q-res", T("Resolution of your copy (from its file names)"));
      if (d.hdr) qb(d.hdr, d.hdr === "SDR" ? "q-sdr" : "q-hdr", d.hdr === "SDR" ? T("Standard dynamic range") : T("High dynamic range (from the file names)"));
      if (qrow.childElementCount) body.append(qrow);
      const hv = pop.querySelector("video.hp-video");
      if (hv && !d.quality) hv.addEventListener("loadedmetadata", () => {
        const h = hv.videoHeight; if (!h) return;
        const lbl = h >= 4000 ? "8K" : h >= 2000 ? "4K" : h >= 1400 ? "1440p" : h >= 1000 ? "HD 1080p" : h >= 700 ? "HD 720p" : `SD ${h}p`;
        qb(lbl, "q-res", T("Resolution of the file playing")); if (!qrow.isConnected) meta.after(qrow);
      }, { once: true });
      const chips = document.createElement("div"); chips.className = "hp-chips";
      const chip = (t) => { const c = document.createElement("span"); c.className = "chip inline"; c.textContent = t; chips.append(c); };
      chip(d.status);
      if (d.total) chip(`${d.progress}/${d.total} ${d.unit || ""}`.trim());
      if (d.score) { // your score stands out: bold, red (0) to green (10)
        const c = document.createElement("span"); c.className = "chip inline hp-myscore";
        c.style.setProperty("--sc", `hsl(${Math.round((d.score_pct || 0) * 1.2)}, 72%, 52%)`);
        const bb = document.createElement("b"); bb.innerHTML = svgIcon("star"); bb.append(" " + d.score); c.append(bb); c.title = T("Your score"); chips.append(c);
      }
      if (d.avg) chip(T("Avg %s", d.avg));
      body.append(chips);
      if (d.total) { const b = document.createElement("div"); b.className = "ep-bar small"; const i = document.createElement("i"); i.style.width = (d.pct || 0) + "%"; b.append(i); body.append(b); }
      if (d.description) { const p = document.createElement("p"); p.textContent = d.description; body.append(p); }
      // its main tags (or else its genres), each a link to your other titles with it
      const tagList = d.tags && d.tags.length ? d.tags : (d.genres || []).slice(0, 5).map((g) => ({ name: g, kind: "genre" }));
      if (tagList.length) {
        const tg = document.createElement("div"); tg.className = "hp-tags";
        tagList.forEach((t) => {
          const a = document.createElement("a"); a.className = "tag";
          a.href = `/library/${encodeURIComponent(d.mtype || "all")}?${t.kind === "genre" ? "genre" : "tag"}=${encodeURIComponent(t.name)}`;
          a.textContent = t.name; a.dataset.noPeek = "1"; tg.append(a);
        });
        body.append(tg);
      }
      // Remind me: a reminder about this title, without opening it
      {
        const rm = document.createElement("details"); rm.className = "hp-remind";
        const sm = document.createElement("summary"); sm.className = "btn small ghost";
        // GoTracker's own bell (the same icon as Remind me on entry pages)
        const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
        svg.setAttribute("class", "icon"); svg.setAttribute("viewBox", "0 0 24 24"); svg.setAttribute("fill", "none"); svg.setAttribute("stroke", "currentColor");
        svg.setAttribute("stroke-width", "2"); svg.setAttribute("stroke-linecap", "round"); svg.setAttribute("stroke-linejoin", "round"); svg.setAttribute("aria-hidden", "true");
        ["M6 16V11a6 6 0 0 1 12 0v5l2 2H4z", "M10 20a2 2 0 0 0 4 0"].forEach((d) => { const pa = document.createElementNS("http://www.w3.org/2000/svg", "path"); pa.setAttribute("d", d); svg.append(pa); });
        sm.append(svg, ` ${T("Remind me")}`); rm.append(sm);
        const list = document.createElement("div"); list.className = "hp-remind-list";
        [["1h", T("In an hour")], ["tonight", T("Tonight")], ["tomorrow", T("Tomorrow")], ["weekend", T("At the weekend")], ["week", T("Next week")]].forEach(([k, label]) => {
          const b = document.createElement("button"); b.type = "button"; b.textContent = label;
          b.addEventListener("click", async () => {
            try { const j = await post("/reminders", { action: "add", entry: id, text: T("Watch / read / play this"), in: k }); toast(j.ok || T("Reminder set")); rm.open = false; }
            catch (er) { toast(er.message); }
          });
          list.append(b);
        });
        const more = document.createElement("a"); more.href = `/entry/${encodeURIComponent(id)}#reminders`; more.textContent = T("Other time…"); list.append(more);
        rm.append(list);
        rm.addEventListener("toggle", () => { if (rm.open) pop.classList.add("has-yt"); });
        const open = document.createElement("a"); open.className = "btn small primary hp-open"; open.href = `/entry/${encodeURIComponent(id)}`; open.textContent = T("Open entry");
        // one bar under the picture: what plays on the left, Open entry + Remind me on the right
        const right = document.createElement("span"); right.className = "hp-right";
        right.append(rm, open);
        const bar = pop.querySelector(":scope > .hp-actions");
        if (bar) { bar.classList.add("hp-bar"); bar.append(right); }
        else { const row = document.createElement("div"); row.className = "hp-actions hp-bar"; row.append(right); body.prepend(row); }
      }
      pop.append(body);
      pop.hidden = false;
      place(el);
    };
    document.addEventListener("mouseover", (e) => {
      if (pop && !pop.hidden && pop.contains(e.target)) { clearTimeout(timer); timer = null; stay(); return; }
      const el = e.target.closest(".card[data-id], tr[data-id], .rec[data-id], .cal-span[data-id], .cal-ev[data-id], .up-item[data-id]");
      if (!el || document.body.classList.contains("selecting")) return;
      if (el === current) { if (pop && !pop.hidden) { clearTimeout(timer); timer = null; stay(); } return; }
      clearTimeout(timer);
      if (pop && !pop.hidden) {
        // a preview is open: crossing other cards on the way to it doesn't
        // close it; resting on another card for a moment opens that one instead
        timer = setTimeout(() => { hide(); current = el; show(el, el.dataset.id); }, 800);
        return;
      }
      hide();
      current = el;
      timer = setTimeout(() => show(el, el.dataset.id), 900);
    });
    document.addEventListener("mouseout", (e) => {
      const el = e.target.closest(".card[data-id], tr[data-id], .rec[data-id], .cal-span[data-id], .cal-ev[data-id], .up-item[data-id]");
      // moving onto the preview (to use the YouTube player) keeps it open
      // leaving the card or the preview closes it after a moment, so you can
      // move from one to the other (and click what's playing)
      if (el && el === current && (!e.relatedTarget || !el.contains(e.relatedTarget)) && !(pop && pop.contains(e.relatedTarget))) { if (pop && !pop.hidden) hideSoon(); else hide(); }
      if (pop && e.target.closest?.(".hover-pop") && !(e.relatedTarget && (pop.contains(e.relatedTarget) || current?.contains(e.relatedTarget)))) hideSoon();
    });
    document.addEventListener("mouseover", (e) => { if (pop && !pop.hidden && (pop.contains(e.target) || current?.contains(e.target))) stay(); });
    document.addEventListener("fullscreenchange", () => { if (pop && !pop.hidden && !fullInPop() && !pop.matches(":hover")) hideSoon(); });
    // Ctrl + scroll over the card changes the volume of what's playing in it
    // (a YouTube player takes the wheel itself while the mouse is on it, so
    // there it works from the card around the player)
    let hpVol = null;
    document.addEventListener("wheel", (e) => {
      if (!e.ctrlKey || !pop || pop.hidden || !pop.contains(e.target)) return;
      const v = pop.querySelector("video.hp-video"), f = pop.querySelector("iframe.hp-video");
      if (!v && !f) return;
      e.preventDefault();
      const step = e.deltaY < 0 ? 0.05 : -0.05;
      if (v) {
        v.volume = Math.max(0, Math.min(1, (v.muted ? 0 : v.volume) + step));
        v.muted = v.volume === 0;
        hpVol = v.volume;
      } else {
        hpVol = Math.max(0, Math.min(1, (hpVol ?? (parseInt(document.body.dataset.trailer, 10) || 0) / 100) + step));
        if (f.src.includes("youtube")) ytVolume(f, Math.round(hpVol * 100));
      }
      toast(T("Volume %s%%", Math.round(hpVol * 100)));
    }, { passive: false });
    ["scroll", "mousedown", "keydown", "dragstart"].forEach((ev) => window.addEventListener(ev, (e) => { if (pop && e.target instanceof Node && pop.contains(e.target)) return; hide(); }, { passive: true, capture: true }));
    // the top bar and the sidebar: a card about to open doesn't, and one that's
    // open (and maybe playing) closes after the mouse has rested there a second
    {
      let away = null;
      $$(".topbar, #sidebar").forEach((zone) => {
        zone.addEventListener("mouseenter", () => {
          clearTimeout(timer); timer = null;
          if (!pop || pop.hidden) hide(); // nothing open yet: don't open anything
          clearTimeout(away);
          away = setTimeout(() => { if (!(pop && pop.matches(":hover"))) hide(); }, 1000);
        });
        zone.addEventListener("mouseleave", () => clearTimeout(away));
      });
    }
  }

  // ---------- Settings / Admin: one tab at a time ----------
  // library page: how much space this library takes
  $$("[data-lib-storage]").forEach(async (el) => {
    try {
      const j = await fetch(`/library/${encodeURIComponent(el.dataset.libStorage)}/storage`, { credentials: "same-origin" }).then((r) => r.json());
      if (j.error) throw new Error(j.error);
      if (el.dataset.short !== undefined) { el.querySelector("span").textContent = j.total; el.title = `${T("metadata %s", j.metadata)} · ${T("images %s", j.images)} · ${T("image cache %s", j.cache)} · ${T("local files %s", j.local)}`; return; }
      el.querySelector("span").textContent = `${T("Storage: %s — metadata %s", j.total, j.metadata)} · ${T("images %s", j.images)} · ${T("image cache %s", j.cache)} · ${T("local files %s%s", j.local, j.files ? ` ${T("(%s files%s)", j.files, j.partial ? T(", still counting") : "")}` : "")}`;
    } catch (e) { if (el.dataset.short !== undefined) el.querySelector("span").textContent = "–"; else el.remove(); }
  });
  // entry page: what a game takes on disk, measured when it isn't known yet
  $$("[data-disk]").forEach(async (el) => {
    try {
      const j = await fetch(`/entry/${el.dataset.disk}/disk`, { credentials: "same-origin" }).then((r) => r.json());
      if (j.error) throw new Error(j.error);
      el.lastElementChild.textContent = j.text;
    } catch (e) { el.remove(); }
  });
  // popups open toward the left when there's no room on the right, and stay inside the window
  const placePop = (d) => {
    const b = d.querySelector(":scope > .pop-body, :scope > form.pop-body");
    if (!b) return;
    b.style.left = b.style.right = b.style.maxWidth = "";
    if (!d.open) return;
    const vw = document.documentElement.clientWidth;
    const r = b.getBoundingClientRect();
    if (r.left >= 8 && r.right <= vw - 8) return; // fits where its CSS puts it
    // keep the whole popup inside the window: start under the button, then shift as needed
    const box = d.getBoundingClientRect();
    const w = Math.min(r.width, vw - 16);
    let left = Math.min(box.left, vw - 8 - w);
    if (left < 8) left = 8;
    b.style.right = "auto";
    b.style.left = (left - box.left) + "px";
    b.style.maxWidth = (vw - 16) + "px";
  };
  document.addEventListener("toggle", (e) => { if (e.target.matches?.("details.pop")) placePop(e.target); }, true);
  window.addEventListener("resize", () => $$("details.pop[open]").forEach(placePop));

  // panels you can fold away remember whether they were open
  $$("details[data-remember]").forEach((d) => {
    const k = "gt-open-" + d.dataset.remember;
    try { const v = localStorage.getItem(k); if (v !== null) d.open = v === "1"; } catch (e) {}
    d.addEventListener("toggle", () => { try { localStorage.setItem(k, d.open ? "1" : "0"); } catch (e) {} });
  });
  // old links to the provider settings now live on Data Providers
  if (location.hash === "#providers" && (location.pathname === "/settings" || location.pathname === "/admin")) {
    location.replace(location.pathname === "/admin" ? "/data#globalmeta" : "/data#mymeta");
  }
  const secNav = $("nav[data-section-tabs]");
  if (secNav) {
    const links = $$("a[href^='#']", secNav);
    const groups = links.map((a) => a.getAttribute("href").slice(1));
    const sections = $$("section.panel[id]").filter((s) => !secNav.contains(s));
    const groupOf = (sec) => sec.dataset.tabGroup || sec.id;
    let ready = false; // the first tab is there with the page, without its own fade
    const show = (hash, scroll) => {
      const target = hash ? document.getElementById(hash) : null;
      const sec = target ? target.closest("section.panel[id]") : null;
      if (scroll && target?.matches("details")) target.open = true;
      let g = sec ? groupOf(sec) : groups[0];
      if (!groups.includes(g)) g = groups[0];
      const was = sections.filter((s) => !s.hidden);
      sections.forEach((s) => (s.hidden = groupOf(s) !== g));
      window.gtTabMove(secNav, () => links.forEach((a) => a.classList.toggle("active", a.getAttribute("href") === "#" + g)));
      { // on a narrow window the menu is a row that scrolls: keep the open tab in sight
        const a = links.find((x) => x.getAttribute("href") === "#" + g);
        if (a && secNav.scrollWidth > secNav.clientWidth) secNav.scrollLeft = a.getBoundingClientRect().left - secNav.getBoundingClientRect().left + secNav.scrollLeft - 24;
      }
      if (ready) sections.filter((s) => !s.hidden && !was.includes(s)).forEach(window.gtPaneIn);
      if (scroll && target && target !== sec) target.scrollIntoView({ block: "start" });
      else if (scroll) window.scrollTo(0, 0);
    };
    secNav.addEventListener("click", (e) => {
      const a = e.target.closest("a[href^='#']");
      if (!a) return;
      e.preventDefault();
      history.replaceState(null, "", a.getAttribute("href"));
      show(a.getAttribute("href").slice(1), true);
    });
    window.addEventListener("hashchange", () => show(location.hash.slice(1), true));
    show(location.hash.slice(1), !!location.hash);
    ready = true;
  }

  // ---------- favourite characters / people ----------
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-fav-person]");
    if (!b) return;
    e.preventDefault();
    const d = b.dataset;
    try {
      const j = await post("/people/favorite", { kind: d.kind, name: d.name, native: d.native || "", role: d.role || "", image: d.image || "", url: d.url || "", media: d.media || "", also: d.also || "" });
      // the same person can appear several times on a page (and on the
      // favourites page a character's other titles go with it)
      const also = (d.also || "").split(",");
      $$("[data-fav-person]").filter((x) => x.dataset.kind === d.kind && x.dataset.name === d.name && (d.kind !== "character" || x.dataset.media === d.media || also.includes(x.dataset.media)))
        .forEach((x) => x.classList.toggle("on", j.on));
      toast(j.ok);
    } catch (err) { toast(err.message); }
  });

  // ---------- refresh one part of a page ----------
  // data-part-refresh="x" on a form: it is sent in the background, and only the
  // [data-part="x"] of the page is replaced. A comment or review being written stays.
  document.addEventListener("submit", async (e) => {
    const f = e.target.closest?.("form[data-part-refresh]");
    if (!f) return;
    e.preventDefault();
    const part = f.dataset.partRefresh, sel = `[data-part="${part}"]`, box = document.querySelector(sel), btn = f.querySelector("button");
    if (btn.disabled) return;
    btn.disabled = true; btn.classList.add("loading");
    try {
      const r = await fetch(f.action, { method: "POST", body: new URLSearchParams(new FormData(f)), credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": csrf } });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || T("Refresh failed"));
      const page = await fetch(location.pathname, { credentials: "same-origin" });
      if (!page.ok) throw new Error(T("Refresh failed"));
      const next = new DOMParser().parseFromString(await page.text(), "text/html").querySelector(sel);
      if (!box || !next) throw new Error(T("Refreshed. Reload the page to see it"));
      const still = !!next.querySelector(`form[data-part-refresh="${part}"]`) && part === "spread";
      box.replaceChildren(...[...next.childNodes].map((n) => document.importNode(n, true)));
      [...box.children].forEach(window.gtPaneIn);
      toast(still ? T("Asked again, but there are no votes for this title yet") : T("Refreshed"));
    } catch (err) {
      btn.disabled = false; btn.classList.remove("loading");
      toast(err.message);
    }
  });

  // ---------- the cast in another language ----------
  {
    let turn = 0;
    const castOf = async (box, lang) => {
      const r = await fetch(`/entry/${box.dataset.cast}/cast` + (lang ? "?lang=" + encodeURIComponent(lang) : ""), { credentials: "same-origin" });
      if (!r.ok) throw new Error(T("The cast couldn't be loaded"));
      return new DOMParser().parseFromString(await r.text(), "text/html").body;
    };
    document.addEventListener("click", async (e) => {
      const a = e.target.closest?.("a[data-cast-lang]"), box = a?.closest("[data-cast]");
      if (!box || e.button || e.ctrlKey || e.metaKey || e.shiftKey) return;
      e.preventDefault();
      if (a.classList.contains("on")) return;
      const me = ++turn, nav = a.parentElement;
      window.gtTabMove(nav, () => [...nav.children].forEach((x) => { x.classList.toggle("on", x === a); if (x === a) x.setAttribute("aria-current", "true"); else x.removeAttribute("aria-current"); }));
      try {
        const got = await castOf(box, a.dataset.castLang), next = got.querySelector(".people");
        if (me !== turn || !next) return;
        box.querySelector(".people").replaceWith(next);
        box.querySelector(".people-more")?.remove();
        next.after(...got.querySelectorAll(".people-more"));
        window.gtPaneIn(next);
      } catch (err) { toast(err.message); }
    });
    // Load more / Show all: the next people go under the ones shown
    document.addEventListener("click", async (e) => {
      const b = e.target.closest?.("[data-people-more] button[data-n]");
      if (!b) return;
      const more = b.closest("[data-people-more]"), sec = more.closest("section"), me = turn;
      const lang = sec.querySelector("a[data-cast-lang].on")?.dataset.castLang || "";
      b.disabled = true; b.classList.add("loading");
      try {
        const q = new URLSearchParams({ from: more.dataset.from, n: b.dataset.n, lang });
        const r = await fetch(`${more.dataset.peopleMore}?${q}`, { credentials: "same-origin" });
        if (!r.ok) throw new Error(T("The list couldn't be loaded"));
        const got = new DOMParser().parseFromString(await r.text(), "text/html").body;
        if (me !== turn) return;
        const cells = [...got.querySelector(".people").children];
        sec.querySelector(".people").append(...cells);
        more.replaceWith(...got.querySelectorAll(".people-more"));
        cells[0]?.querySelector("a")?.focus({ preventScroll: true });
      } catch (err) { b.disabled = false; b.classList.remove("loading"); toast(err.message); }
    });
    // the first visit: the rest of the people are still being looked up
    $$("[data-people-wait]").forEach((sec) => {
      let tries = 0;
      const url = sec.dataset.cast ? `/entry/${sec.dataset.cast}/cast` : `/entry/${sec.dataset.staff}/staff`;
      const look = async () => {
        let r = null, next = null;
        try { r = await fetch(url, { credentials: "same-origin" }); if (r.ok) next = new DOMParser().parseFromString(await r.text(), "text/html").body; } catch (e) {}
        if (turn && sec.dataset.cast) return; // a language was picked meanwhile
        if (r?.status === 202 && ++tries < 12) { setTimeout(look, 3000); return; }
        if (next?.childElementCount) sec.replaceChildren(...next.childNodes);
        if (r?.status === 202) sec.querySelector("p.people-more")?.remove();
      };
      setTimeout(look, 1500);
    });
  }

  // ---------- entry page tabs ----------
  const tabs = $("[data-tabs]");
  if (tabs) {
    const show = (name) => {
      if (!$(`[data-pane="${name}"]`)) name = "overview";
      $$("[data-pane]").forEach((p) => (p.hidden = p.dataset.pane !== name));
      window.gtTabMove(tabs, () => $$("a[data-tab]", tabs).forEach((a) => a.classList.toggle("active", a.dataset.tab === name)));
      const qb = document.getElementById("quickbar");
      if (qb) qb.classList.toggle("off-tab", name !== "overview"); // the quick bar belongs to Overview
    };
    tabs.addEventListener("click", (e) => { const a = e.target.closest("a[data-tab]"); if (!a) return; e.preventDefault(); show(a.dataset.tab); history.replaceState(null, "", "#" + a.dataset.tab); });
    show(new URLSearchParams(location.search).get("tab") || location.hash.slice(1) || "overview");
    // a link elsewhere on the page that opens a tab (the quick bar's "Season scores")
    document.addEventListener("click", (e) => {
      const a = e.target.closest("a[data-open-tab]");
      if (!a) return;
      e.preventDefault();
      const t = $(`a[data-tab="${a.dataset.openTab}"]`, tabs);
      if (t) { t.click(); t.scrollIntoView({ block: "start", behavior: gtSmooth() }); }
    });
  }

  // ---------- per-episode ratings ----------
  document.addEventListener("change", async (ev) => {
    const inp = ev.target.closest?.("input[data-episode]");
    if (!inp) return;
    // the same episode can have an input in the list and in the grid: keep them in step
    $$(`input[data-episode="${inp.dataset.episode}"]`).forEach((x) => { if (x !== inp) x.value = inp.value; });
    try {
      await post(`/entry/${inp.dataset.entry}/episode`, { episode: inp.dataset.episode, score: inp.value });
      const bar = $(`#epChart i[data-ep="${inp.dataset.episode}"]`), max = parseFloat(inp.max) || 10, v = parseFloat(inp.value);
      if (bar) { const pct = isNaN(v) || v <= 0 ? 0 : (v / max) * 100; bar.style.height = pct ? pct + "%" : "2px"; bar.style.setProperty("--sc", pct ? `hsl(${Math.round(pct * 1.2)},70%,50%)` : "var(--line2)"); bar.dataset.tip = T("Episode %s: %s", inp.dataset.episode, inp.value || "not rated"); }
      inp.classList.add("saved"); setTimeout(() => inp.classList.remove("saved"), 800);
    } catch (e) { toast(e.message); }
  });

  // ---------- episode list (thumbnails, synopses, play buttons) ----------
  const epList = $("#epList");
  const loadEpisodes = async (refresh) => {
    if (!epList) return;
    epList.classList.add("loading");
    if (refresh || !epList.children.length || epList.dataset.load) epList.innerHTML = window.gtGhost("rows", 6, T("Loading episodes"));
    try {
      const r = await fetch(`/entry/${epList.dataset.entry}/episodes${refresh ? "?refresh=1" : ""}`, { credentials: "same-origin" });
      epList.innerHTML = await r.text();
      delete epList.dataset.load;
      window.gtEpShow(epList);
      if (epList.querySelector(".ep-row")) $$(".ep-grid").forEach((g) => (g.hidden = true));
    } catch (e) { epList.innerHTML = `<p class="muted">${TH("Could not load episodes:")} ${escapeHTML(e.message)}</p>`; }
    epList.classList.remove("loading");
  };
  if (epList?.dataset.load) {
    // fetch when the Episodes tab is first opened (or right away if it's showing)
    const pane = epList.closest("[data-pane]");
    if (pane && !pane.hidden) loadEpisodes(false);
    else $$('a[data-tab="episodes"]').forEach((a) => a.addEventListener("click", () => epList.dataset.load && loadEpisodes(false), { once: true }));
  }
  $("[data-ep-refresh]")?.addEventListener("click", () => loadEpisodes(true));
  // ---------- Share: a picture of your progress, statistics or badges ----------
  document.addEventListener("click", (ev) => {
    const b = ev.target.closest("[data-share]");
    if (!b) return;
    let d;
    try { d = JSON.parse(b.dataset.share); } catch (e) { return; }
    shareCard(d);
  });
  async function shareCard(d) {
    const W = 1200, H = 630, c = document.createElement("canvas");
    c.width = W; c.height = H;
    const g = c.getContext("2d");
    const css = getComputedStyle(document.body);
    const v = (n, f) => css.getPropertyValue(n).trim() || f;
    const bg = v("--bg", "#0f1115"), panel = v("--panel", "#181b22"), text = v("--strong", "#ffffff"), muted = v("--muted", "#9aa3b2"), accent = v("--accent", "#7c9cff");
    const font = css.fontFamily || "system-ui, sans-serif";
    const load = (src) => new Promise((res) => { if (!src) return res(null); const im = new Image(); im.onload = () => res(im); im.onerror = () => res(null); im.src = src; });
    const rr = (x, y, w, h, r) => { g.beginPath(); g.roundRect(x, y, w, h, r); };
    const fit = (s, max) => { if (g.measureText(s).width <= max) return s; while (s.length > 1 && g.measureText(s + "…").width > max) s = s.slice(0, -1); return s + "…"; };
    const wrap = (s, max, lines) => { const out = []; let cur = ""; for (const w of String(s).split(/\s+/)) { const t = cur ? cur + " " + w : w; if (g.measureText(t).width > max && cur) { out.push(cur); cur = w; } else cur = t; } if (cur) out.push(cur); if (out.length > lines) { out.length = lines; out[lines - 1] = fit(out[lines - 1] + "…", max); } return out; };
    g.fillStyle = bg; g.fillRect(0, 0, W, H);
    const grad = g.createLinearGradient(0, 0, W, H); grad.addColorStop(0, accent + "33"); grad.addColorStop(1, "transparent");
    g.fillStyle = grad; g.fillRect(0, 0, W, H);
    g.fillStyle = panel; rr(40, 40, W - 80, H - 80, 28); g.fill();
    g.textBaseline = "top";
    if (d.kind === "entry") {
      const im = await load(d.cover);
      const cx = 80, cy = 80, cw = 314, ch = 470;
      g.save(); rr(cx, cy, cw, ch, 18); g.clip();
      if (im) { const s = Math.max(cw / im.width, ch / im.height); g.drawImage(im, cx + (cw - im.width * s) / 2, cy + (ch - im.height * s) / 2, im.width * s, im.height * s); }
      else { g.fillStyle = bg; g.fillRect(cx, cy, cw, ch); }
      g.restore();
      const x = 440, mw = W - x - 90;
      g.fillStyle = muted; g.font = `500 24px ${font}`; g.fillText(fit(d.sub || "", mw), x, 90);
      g.fillStyle = text; g.font = `700 54px ${font}`;
      const tl = wrap(d.title || "", mw, 3); tl.forEach((l, i) => g.fillText(l, x, 130 + i * 64));
      let y = 130 + tl.length * 64 + 24;
      g.fillStyle = d.statusColor || accent; g.font = `600 30px ${font}`; g.fillText(d.status + (d.repeats > 0 ? `  ·  ×${d.repeats + 1}` : ""), x, y); y += 60;
      if (d.total > 0 || d.progress > 0) {
        const pct = d.total > 0 ? Math.min(1, d.progress / d.total) : 0;
        g.fillStyle = text; g.font = `600 28px ${font}`;
        g.fillText(`${d.progress}${d.total ? " / " + d.total : ""} ${(d.unit || "").toLowerCase()}${d.total ? "  ·  " + Math.round(pct * 100) + "%" : ""}`, x, y); y += 46;
        g.fillStyle = bg; rr(x, y, mw, 18, 9); g.fill();
        if (pct > 0) { g.fillStyle = accent; rr(x, y, Math.max(18, mw * pct), 18, 9); g.fill(); }
        y += 50;
      }
      if (d.score) { g.fillStyle = muted; g.font = `500 24px ${font}`; g.fillText(T("My score"), x, y); g.fillStyle = d.scoreColor || text; g.font = `700 46px ${font}`; g.fillText(d.score, x, y + 30); }
    } else {
      g.fillStyle = muted; g.font = `500 24px ${font}`; g.fillText(d.sub || "", 80, 78);
      g.fillStyle = text; g.font = `700 50px ${font}`; g.fillText(fit(d.title || "", W - 160), 80, 110);
      const t = d.tiles || [], n = t.length / 2, tw = (W - 160 - (n - 1) * 16) / n;
      for (let i = 0; i < n; i++) {
        const tx = 80 + i * (tw + 16);
        g.fillStyle = bg; rr(tx, 190, tw, 120, 16); g.fill();
        g.fillStyle = text; g.font = `700 40px ${font}`; g.fillText(fit(t[i * 2], tw - 30), tx + 18, 210);
        g.fillStyle = muted; g.font = `500 19px ${font}`; g.fillText(fit(t[i * 2 + 1], tw - 30), tx + 18, 266);
      }
      g.fillStyle = text; g.font = `600 26px ${font}`; g.fillText(T("Badges%s", d.badgeCount ? "  ·  " + d.badgeCount : ""), 80, 345);
      let bx = 80, by = 390;
      g.font = `500 20px ${font}`;
      for (const name of (d.badges || [])) {
        const w = g.measureText(name).width + 36;
        if (bx + w > W - 80) { bx = 80; by += 50; }
        if (by > H - 110) break;
        g.fillStyle = accent + "2a"; rr(bx, by, w, 38, 19); g.fill();
        g.fillStyle = text; g.fillText("★ " + name, bx + 12, by + 8);
        bx += w + 10;
      }
      if (!(d.badges || []).length) { g.fillStyle = muted; g.fillText(T("No badges yet"), 80, 390); }
    }
    g.fillStyle = muted; g.font = `600 20px ${font}`; g.textAlign = "right"; g.fillText("GoTracker", W - 70, H - 72); g.textAlign = "left";
    const blob = await new Promise((r) => c.toBlob(r, "image/png"));
    if (!blob) { toast(T("Couldn't make the picture")); return; }
    const url = URL.createObjectURL(blob);
    const name = (d.title || "gotracker").replace(/[^\w\- ]+/g, "").trim().replace(/\s+/g, "-").toLowerCase() + ".png";
    const dlg = document.createElement("dialog"); dlg.className = "share-dlg";
    const im = document.createElement("img"); im.src = url; im.alt = T("Picture to share");
    const row = document.createElement("div"); row.className = "row gap wrap";
    const mk = (label, cls, fn) => { const x = document.createElement("button"); x.type = "button"; x.className = "btn " + cls; x.textContent = label; x.addEventListener("click", fn); row.append(x); return x; };
    mk(T("Download"), "primary", () => { const a = document.createElement("a"); a.href = url; a.download = name; a.click(); });
    if (navigator.clipboard && window.ClipboardItem) mk(T("Copy picture"), "", async () => { try { await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]); toast(T("Copied: paste it anywhere")); } catch (e) { toast(T("Your browser didn't allow copying, so use Download")); } });
    const file = new File([blob], name, { type: "image/png" });
    if (navigator.canShare && navigator.canShare({ files: [file] })) mk(T("Share…"), "", () => navigator.share({ files: [file], title: d.title }).catch(() => {}));
    mk(T("Close"), "ghost", () => dlg.close());
    dlg.append(im, row);
    dlg.addEventListener("close", () => { URL.revokeObjectURL(url); dlg.remove(); });
    document.body.append(dlg);
    dlg.showModal();
  }
  // ---------- warn before switching to a less precise rating system ----------
  $$("select[data-rating-warn]").forEach((sel) => {
    let was = sel.value;
    sel.addEventListener("change", () => {
      const lv = (v) => parseFloat(sel.querySelector(`option[value="${v}"]`)?.dataset.levels) || 0;
      if (lv(sel.value) < lv(was)) {
        const from = sel.querySelector(`option[value="${was}"]`).textContent, to = sel.selectedOptions[0].textContent;
        if (!confirm(T("“%s” is less precise than “%s”.\n\nYour scores are kept as they are, but any score you change while using it is saved at the new, rougher level. For example a 7.5 can become a 9 if you set it with smileys and later switch back.\n\nSwitch anyway?", to, from))) { sel.value = was; return; }
      }
      was = sel.value;
    });
  });
  // calendar: the bars switch on and off (unticked sends spans=0)
  $$("input[data-spans-toggle]").forEach((cb) => cb.addEventListener("change", () => {
    const u = new URL(location.href);
    if (cb.checked) u.searchParams.delete("spans"); else u.searchParams.set("spans", "0");
    location.href = u.toString();
  }));
  // ---------- a select that sets many others at once ----------
  $$("select[data-set-all]").forEach((s) => s.addEventListener("change", () => {
    if (!s.value) return;
    $$(s.dataset.setAll).forEach((x) => { x.value = s.value; });
  }));
  // ---------- reminders: custom text / exact time boxes, sent with the browser's time zone ----------
  $$("form[data-reminder-form]").forEach((f) => {
    const txt = f.querySelector("[data-reminder-text]"), inn = f.querySelector("[data-reminder-in]");
    const custom = f.querySelector(".reminder-custom"), at = f.querySelector(".reminder-at");
    const upd = () => { custom.hidden = txt.value !== "custom"; at.hidden = inn.value !== ""; at.querySelector("input").required = inn.value === ""; };
    txt.addEventListener("change", upd); inn.addEventListener("change", upd); upd();
    f.addEventListener("submit", () => {
      const v = f.querySelector("[name=due]").value;
      if (inn.value === "" && v) { const d = new Date(v); if (!isNaN(d)) f.querySelector("[name=due_iso]").value = d.toISOString().replace(/\.\d+Z$/, "Z"); }
    });
  });
  // ---------- Top-bar live search: titles, people, characters, tags ----------
  (() => {
    const form = $(".topbar form.search");
    const inp = form?.querySelector('input[name="q"]');
    const box = $("#findResults");
    if (!form || !inp || !box) return;
    const groups = [["titles", T("In your library")], ["people", T("People")], ["characters", T("Characters")], ["studios", T("Studios")], ["tags", T("Genres & tags")]];
    let t = null, seq = 0;
    // ---- quick commands: "/a Frieren" searches anime, "/s Frieren" goes online, "/st Trigger" studios… ----
    const sel = form.querySelector('select[name="type"]');
    const cmdChip = form.querySelector(".search-cmd");
    const icBox = form.querySelector(".search-ic");
    const icons = $("#searchIcons");
    const has = (v) => !!sel?.querySelector(`option[value="${v}"]`);
    const webOpt = sel?.querySelector('option[value^="web:"]'); // your search engine comes first
    const libM = /^\/library\/([a-z]+)\/?$/.exec(location.pathname); // a library's own page
    const lib = libM && libM[1] !== "all" ? libM[1] : "";
    const CMDS = [
      ["s", "online", T("Search online")],
      ["a", "anime", T("Anime")], ["m", "movie", T("Movies")], ["tv", "tv", T("TV shows")], ["b", "book", T("Books")],
      ["ma", "manga", T("Manga")], ["co", "comic", T("Comics")], ["g", "game", T("Games")], ["vn", "vn", T("Visual novels")],
      ["mu", "music", T("Music")], ["p", "podcast", T("Podcasts")], ["bg", "boardgame", T("Board games")], ["f", "fanfic", T("Fanfiction")],
      ["th", "theatre", T("Theatre")], ["cr", "course", T("Courses")], ["mod", "mod", T("Mods")],
      ["off", "local", T("Your library (offline)")], ["l", "local", T("Your library (offline)")],
      ["st", "studios", T("Studios & publishers")], ["c", "people", T("Characters & staff")], ["t", "tags", T("Genres & tags")],
      ["web", webOpt?.value || "web:google", T("The web (%s)", webOpt?.textContent || T("Google"))], ["ddg", "web:ddg", T("The web (DuckDuckGo)")],
    ];
    let mode = ""; // studios | people | tags: your library only, one kind of result; online: the sites, never your library
    // the library an online search is for: the one chosen, else this page's, else the last one searched
    const isLib = (v) => !!v && v !== "local" && !v.startsWith("web:") && has(v);
    const pickOnline = () => {
      if (!sel || isLib(sel.value)) return;
      let last = ""; try { last = localStorage.getItem("gt-online-type") || ""; } catch (e) {}
      const v = [lib, last, sel.options[0]?.value].find(isLib);
      if (v) sel.value = v;
    };
    const paintIcon = () => {
      if (!icBox || !icons) return;
      const k = (mode === "online" ? "" : mode) || (sel?.value || "").replace(/^web:.*/, "web");
      const src = icons.content.querySelector(`[data-k="${k}"]`);
      icBox.textContent = "";
      if (src) icBox.append(...[...src.childNodes].map((n) => n.cloneNode(true)));
      icBox.title = mode && mode !== "online" ? CMDS.find((c) => c[1] === mode)?.[2] || "" : sel?.selectedOptions[0]?.textContent || "";
    };
    const setMode = (m, label) => {
      mode = m;
      if (cmdChip) { cmdChip.hidden = !m; cmdChip.textContent = m ? label + " " : ""; if (m) cmdChip.insertAdjacentHTML("beforeend", svgIcon("x")); cmdChip.title = T("Click (or Backspace in an empty box) to search everything again"); }
      paintIcon();
    };
    const applyCmd = () => {
      const m = /^\/([a-z]+)\s/i.exec(inp.value);
      if (!m) return false;
      const c = CMDS.find((x) => x[0] === m[1].toLowerCase());
      if (!c) return false;
      inp.value = inp.value.slice(m[0].length);
      if (c[1] === "online") {
        if (sel) { pickOnline(); setMode("online", T("Online")); }
        else toast(T("Online services are off, so this searches your library."));
      }
      else if (["studios", "people", "tags"].includes(c[1])) { if (has("local")) sel.value = "local"; setMode(c[1], c[2]); }
      else if (sel && has(c[1])) { sel.value = c[1]; if (mode !== "online" || !isLib(c[1])) setMode("", ""); sel.dispatchEvent(new Event("change", { bubbles: true })); }
      return true;
    };
    const showHelp = () => {
      box.textContent = "";
      const h = document.createElement("div"); h.className = "fr-head"; h.textContent = T("Quick commands — type one, then a space"); box.append(h);
      CMDS.filter((c, i) => CMDS.findIndex((x) => x[1] === c[1]) === i && (["studios", "people", "tags"].includes(c[1]) || (c[1] === "online" ? !!sel : has(c[1])))).forEach((c) => {
        const b = document.createElement("button"); b.type = "button"; b.className = "fr-hit fr-cmd";
        const k = document.createElement("code"); k.textContent = "/" + c[0];
        const sp = document.createElement("span"); sp.textContent = c[2];
        b.append(k, sp);
        b.addEventListener("click", () => { inp.value = "/" + c[0] + " "; applyCmd(); inp.focus(); box.hidden = true; });
        box.append(b);
      });
      box.hidden = false;
    };
    sel?.addEventListener("change", () => { if (mode === "online" ? !isLib(sel.value) : sel.value !== "local") setMode("", ""); paintIcon(); });
    cmdChip?.addEventListener("click", () => { setMode("", ""); inp.focus(); });
    inp.addEventListener("keydown", (e) => { if (e.key === "Backspace" && !inp.value && mode) setMode("", ""); });
    // on a library page, search can stay offline (in this library) until you ask for online
    const libOnly = () => { try { return !!lib && localStorage.getItem("gt-lib-offline") !== "0"; } catch (e) { return !!lib; } };
    // the box's hint says what typing does: on a library page that is "this
    // library only" unless the tick box under the results is off
    const onlinePh = inp.placeholder;
    const libName = (Array.from(sel?.options || []).find((o) => o.value === lib)?.textContent || "").trim();
    const paintPh = () => { if (lib) inp.placeholder = libOnly() ? T("Search %s (only your library)…", libName || T("this library")) : onlinePh; };
    paintPh();
    const goLib = (q, where) => { location.href = `/library/${where}?q=${encodeURIComponent(q)}`; };
    form.addEventListener("submit", (e) => {
      applyCmd();
      const q = inp.value.trim();
      if (isLib(sel?.value) && (mode === "online" || !libOnly())) try { localStorage.setItem("gt-online-type", sel.value); } catch (er) {}
      if (mode === "online") return; // sent as it is: the online search page
      if (!mode && q && libOnly() && !form.dataset.online) { e.preventDefault(); goLib(q, lib); return; }
      delete form.dataset.online;
      if (!mode || !q) return;
      // studios / people / tags: straight to your library, filtered
      e.preventDefault();
      location.href = mode === "studios" ? "/studios?name=" + encodeURIComponent(q)
        : mode === "people" ? "/library/all?person=" + encodeURIComponent(q)
        : "/tags?name=" + encodeURIComponent(q);
    }, true);
    paintIcon();
    const run = async () => {
      if (applyCmd()) { /* the command is now the scope */ }
      if (/^\/[a-z]*$/i.test(inp.value)) { showHelp(); return; }
      const q = inp.value.trim();
      if (q.length < 2) { box.hidden = true; return; }
      const my = ++seq;
      if (mode === "online") { // nothing is looked up until you press Enter or this
        const b = document.createElement("button"); b.type = "submit"; b.className = "fr-all";
        b.textContent = T("Search online for “%s” →", q);
        box.replaceChildren(b); box.hidden = false; return;
      }
      try {
        // settings come from the same box (there's no second search in the top bar)
        const setsP = mode ? Promise.resolve(null) : fetch(`/settings/find?q=${encodeURIComponent(q)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)).catch(() => null);
        const j = await fetch(`/find?q=${encodeURIComponent(q)}`, { credentials: "same-origin" }).then((r) => r.json());
        const sets = await setsP;
        if (my !== seq) return;
        box.textContent = "";
        let n = 0;
        const only = { studios: ["studios"], people: ["people", "characters"], tags: ["tags"] }[mode];
        groups.forEach(([k, label]) => {
          if (!j[k]?.length || (only && !only.includes(k))) return;
          const h = document.createElement("div"); h.className = "fr-head"; h.textContent = label; box.append(h);
          j[k].forEach((x) => {
            const a = document.createElement("a"); a.href = x.url; a.className = "fr-hit"; n++;
            if (x.img) { const im = document.createElement("img"); im.src = x.img; im.alt = ""; im.loading = "lazy"; a.append(im); }
            else { const s = document.createElement("span"); s.className = "fr-noimg"; a.append(s); }
            const d = document.createElement("span"); const b = document.createElement("b"); b.textContent = x.label; d.append(b);
            if (x.sub) { const sm = document.createElement("small"); sm.textContent = x.sub; d.append(sm); }
            a.append(d); box.append(a);
          });
        });
        if (sets?.results?.length) {
          const h = document.createElement("div"); h.className = "fr-head"; h.textContent = T("Settings"); box.append(h);
          sets.results.slice(0, 4).forEach((x) => {
            const a = document.createElement("a"); a.href = x.url; a.className = "fr-hit fr-setting"; n++;
            const s = document.createElement("span"); s.className = "fr-noimg fr-set-ic"; s.setAttribute("aria-hidden", "true");
            const d = document.createElement("span"); const b = document.createElement("b"); b.textContent = x.label; d.append(b);
            const sm = document.createElement("small"); sm.textContent = x.where; d.append(sm);
            a.append(s, d); box.append(a);
            a.addEventListener("click", () => { box.hidden = true; if (a.pathname === location.pathname) setTimeout(() => window.dispatchEvent(new HashChangeEvent("hashchange")), 0); });
          });
        }
        if (lib) {
          const tg = document.createElement("label"); tg.className = "fr-offline";
          const cb = document.createElement("input"); cb.type = "checkbox"; cb.checked = libOnly();
          cb.addEventListener("change", () => { try { localStorage.setItem("gt-lib-offline", cb.checked ? "1" : "0"); } catch (er) {} paintPh(); run(); });
          const sp = document.createElement("span"); sp.textContent = T("Search this library only (nothing goes online)");
          tg.append(cb, sp); box.prepend(tg);
          const here = document.createElement("button"); here.type = "button"; here.className = "fr-all";
          here.textContent = T("Show “%s” in this library →", q); here.addEventListener("click", () => goLib(q, lib));
          if (libOnly()) box.append(here);
        }
        const every = document.createElement("button"); every.type = "button"; every.className = "fr-all fr-every";
        every.textContent = T("Search all offline libraries for “%s” →", q); every.addEventListener("click", () => goLib(q, "all"));
        box.append(every);
        const all = document.createElement("button"); all.type = "submit"; all.className = "fr-all";
        all.addEventListener("click", () => { form.dataset.online = "1"; });
        all.textContent = libOnly() ? T("Can't find what you're looking for? Search online →") : n ? T("Search online for “%s” →", q) : T("Nothing in your library matches “%s”. Search online →", q);
        box.append(all);
        box.hidden = false;
      } catch (e) { box.hidden = true; }
    };
    inp.addEventListener("input", () => { clearTimeout(t); t = setTimeout(run, 180); });
    // clicking into the box with words already in it shows the results again
    // (searched now if this page hasn't any yet, e.g. a term kept from the last search)
    const reshow = () => {
      if (inp.value.trim().length < 2 || !box.hidden) return;
      if (box.childElementCount) box.hidden = false; else run();
    };
    inp.addEventListener("focus", reshow);
    inp.addEventListener("click", reshow);
    inp.addEventListener("keydown", (e) => {
      if (e.key === "Escape") { box.hidden = true; return; }
      if (e.key === "ArrowDown" && !box.hidden) { e.preventDefault(); box.querySelector("a,button")?.focus(); }
    });
    box.addEventListener("keydown", (e) => {
      const items = [...box.querySelectorAll("a,button")];
      const i = items.indexOf(document.activeElement);
      if (e.key === "ArrowDown") { e.preventDefault(); items[Math.min(i + 1, items.length - 1)]?.focus(); }
      if (e.key === "ArrowUp") { e.preventDefault(); if (i <= 0) inp.focus(); else items[i - 1].focus(); }
      if (e.key === "Escape") { box.hidden = true; inp.focus(); }
    });
    document.addEventListener("click", (e) => { if (!form.contains(e.target)) box.hidden = true; });
  })();
  // ---------- Find a setting ----------
  $$("input[data-setting-find]").forEach((inp) => {
    const box = inp.parentElement.querySelector(".setting-find-results");
    let t = null;
    const run = async () => {
      const q = inp.value.trim();
      if (q.length < 2) { box.hidden = true; return; }
      try {
        const j = await fetch(`/settings/find?q=${encodeURIComponent(q)}`, { credentials: "same-origin" }).then((r) => r.json());
        box.textContent = "";
        if (!j.results.length) { const p = document.createElement("p"); p.className = "muted small"; p.textContent = T("No setting matches “%s”.", q); box.append(p); }
        j.results.forEach((h) => {
          const a = document.createElement("a"); a.href = h.url; a.className = "sf-hit";
          const b = document.createElement("b"); b.textContent = h.label;
          const w = document.createElement("small"); w.textContent = T("Go to: %s", h.where);
          a.append(b, w); box.append(a);
          a.addEventListener("click", () => { box.hidden = true; if (a.pathname === location.pathname) setTimeout(() => window.dispatchEvent(new HashChangeEvent("hashchange")), 0); });
        });
        box.hidden = false;
      } catch (e) { box.hidden = true; }
    };
    inp.addEventListener("input", () => { clearTimeout(t); t = setTimeout(run, 150); });
    inp.addEventListener("keydown", (e) => { if (e.key === "Escape") { box.hidden = true; inp.blur(); } if (e.key === "Enter") { e.preventDefault(); box.querySelector("a")?.click(); } });
    document.addEventListener("click", (e) => { if (!inp.parentElement.contains(e.target)) box.hidden = true; });
  });

  // ---------- Sign in with Plex (PIN login on plex.tv) ----------
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-plex-signin]");
    if (!b) return;
    ev.preventDefault();
    const win = window.open("about:blank", "plexauth", "width=600,height=720");
    b.disabled = true;
    const old = b.textContent;
    b.textContent = T("Waiting for Plex…");
    try {
      const start = await post("/data/plex/pin", {});
      if (start.error) throw new Error(start.error);
      if (win) win.location = start.url; else window.open(start.url, "_blank", "noopener");
      for (let i = 0; i < 90; i++) {
        await new Promise((r) => setTimeout(r, 2000));
        const r = await fetch(`/data/plex/pin/${start.id}`, { credentials: "same-origin" }).then((x) => x.json());
        if (r.error) throw new Error(r.error);
        if (r.done) {
          try { win?.close(); } catch (_) {}
          toast(r.server ? T("Signed in to Plex — server %s", r.server) : T("Signed in to Plex — now enter your server address"));
          setTimeout(() => location.reload(), 900);
          return;
        }
        if (win && win.closed && i > 3) break;
      }
      toast(T("Plex sign-in was not finished"));
    } catch (e) { toast(e.message); }
    b.disabled = false;
    b.textContent = old;
  });

  const seasonList = $("#seasonList");
  if (seasonList?.dataset.load) {
    const loadSeasons = async () => {
      if (!seasonList.dataset.load) return;
      delete seasonList.dataset.load;
      seasonList.innerHTML = window.gtGhost("cards", 4, T("Loading seasons"));
      try {
        const r = await fetch(`/entry/${seasonList.dataset.entry}/seasons`, { credentials: "same-origin" });
        seasonList.innerHTML = await r.text();
      } catch (e) { seasonList.innerHTML = `<p class="muted">${TH("Could not load seasons:")} ${escapeHTML(e.message)}</p>`; }
    };
    const pane = seasonList.closest("[data-pane]");
    if (pane && !pane.hidden) loadSeasons();
    else $$('a[data-tab="seasons"]').forEach((a) => a.addEventListener("click", loadSeasons, { once: true }));
  }
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-ep-progress]");
    if (b) {
      ev.preventDefault();
      const row0 = b.closest(".ep-row")?.dataset.abs || "";
      try {
        const j = await post(`/entry/${b.dataset.entry}/quick`, { action: "progress", value: b.dataset.epProgress });
        $$(".ep-row").forEach((row) => row.classList.toggle("seen", parseInt(row.dataset.abs, 10) <= j.progress));
        toast(T("Progress set to %s", j.progress));
        // the counts, tabs and what's up next; the search and tab chosen stay
        const r = await fetch(`/entry/${b.dataset.entry}/episodes`, { credentials: "same-origin" });
        if (r.ok && epList) { epList.innerHTML = await r.text(); window.gtEpShow(epList); epList.querySelector(`.ep-row[data-abs="${row0}"] .ep-seen`)?.focus({ preventScroll: true }); }
      } catch (e) { toast(e.message); }
      return;
    }
    const syn = ev.target.closest(".ep-syn");
    if (syn) syn.classList.toggle("open");
  });

  // ---------- Edit metadata: restore one field from its source ----------
  $$(".refetch").forEach((b) => b.addEventListener("click", async (e) => {
    e.preventDefault();
    const id = (location.pathname.match(/\/entry\/(\d+)/) || [])[1];
    const input = b.closest("label")?.querySelector("select, input:not([hidden]), textarea");
    if (!id || !input) return;
    b.disabled = true; b.classList.add("spin");
    try {
      const prov = $("#refetchProvider")?.value || "";
      const r = await fetch(`/entry/${id}/field?field=${encodeURIComponent(b.dataset.field)}${prov ? "&provider=" + encodeURIComponent(prov) : ""}`, { credentials: "same-origin" });
      const j = await r.json();
      if (!r.ok) throw new Error(j.error || r.statusText);
      if (input.tagName === "SELECT" && j.value && ![...input.options].some((o) => o.value === j.value)) {
        input.value = "__custom";
        const box = input.parentElement.querySelector('input[name="' + input.name + '_custom"]');
        if (box) { box.hidden = false; box.value = j.value; }
      } else input.value = j.value ?? "";
      input.classList.add("date-flash");
      toast(T("Restored from %s — press Save to keep it", j.source || T("the linked source")));
    } catch (err) { toast(T("Could not fetch: %s", err.message)); }
    finally { b.disabled = false; b.classList.remove("spin"); }
  }));

  // ---------- scores: show decimal rating systems the same way everywhere ("2.0", not "2") ----------
  function fmtScore(inp) {
    const st = parseFloat(inp.step);
    if (!(st > 0 && st < 1) || inp.value === "") return;
    const dec = String(inp.step).split(".")[1]?.length || 1;
    const v = parseFloat(inp.value);
    if (!isNaN(v)) inp.value = v.toFixed(dec);
  }
  $$(".qb-scoreval, input.score-input").forEach((i) => { fmtScore(i); i.addEventListener("blur", () => fmtScore(i)); i.addEventListener("input", () => { if (document.activeElement !== i) fmtScore(i); }); });

  // ---------- import page: source cards ----------
  const wireCards = (form, out) => {
    if (!form) return;
    const upd = () => {
      const r = form.querySelector(".source-card input:checked");
      if (!r) return;
      $$(".source-card", form).forEach((c) => c.classList.toggle("on", c.contains(r)));
      if (out) out.textContent = r.dataset.help || "";
      $$("[data-only]", form).forEach((el) => (el.hidden = el.dataset.only !== r.value));
      const needs = r.dataset.needs;
      if (needs) {
        const u = form.querySelector('[data-field="user"]'), t = form.querySelector('[data-field="token"]');
        if (u) u.hidden = needs === "token";
        if (t) t.hidden = needs === "user" && !["anilist", "vndb"].includes(r.value);
      }
    };
    form.addEventListener("change", (e) => { if (e.target.closest(".source-card")) upd(); });
    upd();
  };
  wireCards($("#fileForm"), $("#fmtHelp"));
  wireCards($("#onlineHelp")?.closest("form"), $("#onlineHelp"));

  // ---------- settings: custom status rows, range read-outs ----------
  $("#addCustomStatus")?.addEventListener("click", () => {
    const t = $("#csTemplate"); $("#customStatuses").appendChild(t.content.cloneNode(true));
  });
  document.addEventListener("click", (e) => { const b = e.target.closest("[data-remove-row]"); if (b) b.closest(".cs-row")?.remove(); });
  $$("input[data-show]").forEach((r) => r.addEventListener("input", () => { const o = $(`[data-out="${r.dataset.show}"]`); if (o) o.textContent = r.value + (r.dataset.suffix || ""); }));

  // ---------- "Now playing": a video in another tab ----------
  // The players tell the other tabs of this browser what they play
  // (BroadcastChannel); every other page shows a small bar to pause, skip or
  // open it (Settings → Appearance can turn the bar off).
  window.gtNowPlaying = (v, info) => {
    if (!window.BroadcastChannel || !v) return;
    const ch = new BroadcastChannel("gt-now"), tab = Math.random().toString(36).slice(2);
    const tell = () => ch.postMessage({ tab, ...info, cover: v.getAttribute("poster") || "", paused: v.paused, t: v.currentTime || 0, d: v.duration || 0, at: Date.now() });
    ["play", "pause", "seeked", "loadedmetadata"].forEach((ev) => v.addEventListener(ev, tell));
    setInterval(() => { if (!v.paused) tell(); }, 2000);
    window.addEventListener("pagehide", () => ch.postMessage({ tab, gone: true }));
    ch.onmessage = (e) => {
      const m = e.data || {};
      if (m.to !== tab) return;
      if (m.cmd === "toggle") { if (v.paused) v.play().catch(() => {}); else v.pause(); }
      else if (m.cmd === "back") v.currentTime = Math.max(0, v.currentTime - 10);
      else if (m.cmd === "fwd") v.currentTime = Math.min(v.duration || 1e9, v.currentTime + 10);
    };
  };
  if (window.BroadcastChannel && !document.body.dataset.noNowPlaying && !$("#vplayer") && !document.body.classList.contains("tv-body") && $(".sidebar")) {
    const ch = new BroadcastChannel("gt-now");
    let bar = null, cur = null, closed = "", stale = 0;
    const fmt = (t) => { t = Math.max(0, Math.floor(t || 0)); const m = Math.floor(t / 60), x = t % 60; return m + ":" + String(x).padStart(2, "0"); };
    const hideBar = () => { if (bar) bar.hidden = true; document.body.classList.remove("has-now-playing"); };
    const build = () => {
      bar = document.createElement("div"); bar.className = "now-bar"; bar.setAttribute("role", "region"); bar.setAttribute("aria-label", T("Now playing in another tab"));
      bar.innerHTML = `<img class="nb-art" alt=""><div class="nb-text"><small>${TH("Now playing in another tab")}</small><b class="nb-title"></b><span class="nb-sub"></span><div class="nb-prog"><i></i></div></div><button type="button" class="nb-btn" data-nb="back" title="${TH("Back 10 seconds")}" aria-label="${TH("Back 10 seconds")}">−10</button><button type="button" class="nb-btn nb-play" data-nb="toggle" aria-label="${TH("Play or pause")}"></button><button type="button" class="nb-btn" data-nb="fwd" title="${TH("Forward 10 seconds")}" aria-label="${TH("Forward 10 seconds")}">+10</button><a class="nb-btn nb-open" title="${TH("Open it here")}" aria-label="${TH("Open it here")}">${svgIcon("external")}</a><button type="button" class="nb-btn nb-x" title="${TH("Hide until something else plays")}" aria-label="${TH("Hide")}">${svgIcon("x")}</button>`;
      document.body.append(bar);
      bar.addEventListener("click", (e) => {
        const b = e.target.closest("[data-nb]");
        if (b && cur) { ch.postMessage({ to: cur.tab, cmd: b.dataset.nb }); return; }
        if (e.target.closest(".nb-x") && cur) { closed = cur.url; hideBar(); }
      });
    };
    const paint = () => {
      if (!cur || cur.url === closed) { hideBar(); return; }
      if (!bar) build();
      bar.hidden = false; document.body.classList.add("has-now-playing");
      const art = bar.querySelector(".nb-art"); if (cur.cover) { art.src = cur.cover; art.hidden = false; } else art.hidden = true;
      bar.querySelector(".nb-title").textContent = cur.title || T("A video");
      bar.querySelector(".nb-sub").textContent = (cur.sub ? cur.sub + " · " : "") + fmt(cur.t) + (cur.d ? " / " + fmt(cur.d) : "");
      bar.querySelector(".nb-prog i").style.width = cur.d ? (cur.t / cur.d * 100) + "%" : "0";
      const pb = bar.querySelector(".nb-play"); pb.innerHTML = svgIcon(cur.paused ? "play" : "pause"); pb.title = cur.paused ? T("Play") : T("Pause");
      bar.querySelector(".nb-open").href = cur.url;
    };
    ch.onmessage = (e) => {
      const m = e.data || {};
      if (m.to || m.cmd) return;
      if (m.gone) { if (cur && cur.tab === m.tab) { cur = null; hideBar(); } return; }
      if (!m.tab) return;
      if (cur && cur.tab !== m.tab && !cur.paused && m.paused) return; // keep showing the one that plays
      if (!cur || cur.url !== m.url) closed = closed === m.url ? closed : "";
      cur = m; paint();
      clearTimeout(stale); stale = setTimeout(() => { if (cur && !cur.paused) { cur = null; hideBar(); } }, 8000);
    };
  }

  // ---------- where you stopped, shared with your other devices ----------
  // (the TV player has its own copy in tv.js)
  window.gtPlayPos = (o) => {
    const { v } = o;
    if (!v || !o.entry || !o.file) return;
    let dev = "";
    try { dev = localStorage.getItem("gt-device-id") || ""; if (!dev) { dev = Math.random().toString(36).slice(2, 12); localStorage.setItem("gt-device-id", dev); } } catch (e) {}
    const csrf = document.body.dataset.csrf || "";
    const fmt = (t) => { t = Math.floor(t); const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60, x = t % 60; return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(x).padStart(2, "0"); };
    let last = 0;
    // the last known spot: the page being left empties its videos, maybe before this hears of it
    let at = 0, len = 0;
    const note = () => { if (v.duration) { at = v.ended ? v.duration : v.currentTime; len = v.duration; } };
    const save = (force, leaving) => {
      note();
      if (!len || (!force && Date.now() - last < 10000)) return;
      last = Date.now();
      const body = new URLSearchParams({ csrf, entry: o.entry, file: o.file, f: o.f, ep: o.ep, pos: String(at), dur: String(len), device: dev, tv: o.tv ? "1" : "0" });
      if (leaving && navigator.sendBeacon?.("/play/pos", body)) return;
      fetch("/play/pos", { method: "POST", body, credentials: "same-origin", keepalive: true, headers: { "X-CSRF-Token": csrf } }).catch(() => {});
    };
    v.addEventListener("timeupdate", () => { note(); if (!v.paused) save(false); });
    ["pause", "ended", "seeked"].forEach((ev) => v.addEventListener(ev, () => save(true)));
    window.addEventListener("pagehide", () => save(true, true));
    if (o.skip || !o.ask) return;
    v.addEventListener("loadedmetadata", () => {
      fetch(`/play/pos?entry=${encodeURIComponent(o.entry)}&file=${encodeURIComponent(o.file)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).then((j) => {
        const h = j.here, l = j.latest;
        // another file of this title was played later, on another device, and not finished
        if (l && l.file !== o.file && l.device_id !== dev && (!h || l.updated > h.updated) && l.pos > 30 && l.pos < l.dur - 30) {
          o.show(T("%s was left at %s on %s (%s).", l.ep ? T("Episode %s", l.ep) : T("Another file"), fmt(l.pos), l.device, j.latest_ago), null, `${o.tv ? "/tv" : ""}/play/${o.entry}?f=${l.f}&t=${Math.floor(l.pos)}`);
          return;
        }
        if (!h || h.device_id === dev || h.pos < 30 || h.pos > v.duration - 30 || Math.abs(h.pos - v.currentTime) < 20) return;
        o.show(T("Continue from %s? You stopped there on %s (%s).", fmt(h.pos), h.device, j.ago), () => { v.currentTime = h.pos; v.play().catch(() => {}); });
      }).catch(() => {});
    }, { once: true });
  };

  // ---------- video player ----------
  // initPlayer sets up the player on the page; it runs again when "Next" (or
  // another episode) is loaded into the page while it is full screen, as a
  // new page would leave full screen. Everything it listens to on the page or
  // the window, and its timers, stop when it runs again (life).
  let playerLife = null, playSwapped = false;
  const initPlayer = () => {
  const vp = $("#vplayer"), v = $("#video");
  if (!(vp && v)) return;
  playerLife?.abort();
  const life = (playerLife = new AbortController()).signal;
  const sig = (o) => (o && typeof o === "object" ? { ...o, signal: life } : { capture: !!o, signal: life });
  const onDoc = (t, f, o) => document.addEventListener(t, f, sig(o));
  const onWin = (t, f, o) => window.addEventListener(t, f, sig(o));
  const every = (f, ms) => { const t = setInterval(f, ms); life.addEventListener("abort", () => clearInterval(t)); return t; };
  {
    const key = vp.dataset.key, page = $(".player-page") || vp;
    // ---- markers & screenshots: save a moment / a picture, jump back to them ----
    (() => {
      const page = $(".player-page");
      let marks = [];
      try { marks = JSON.parse($("#vMarkData")?.textContent || "null") || []; } catch (e) {}
      const bar = $("#vMarkers"), list = $("#vMarkList"), count = $("#vMarkCount");
      const fmt = (t) => { t = Math.floor(t); const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60, s = t % 60; return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(s).padStart(2, "0"); };
      const paint = () => {
        if (!bar || !list) return;
        bar.textContent = ""; list.textContent = "";
        marks.sort((a, b) => a.at - b.at);
        if (count) count.textContent = marks.length;
        marks.forEach((m) => {
          const go = () => { v.currentTime = m.at; v.play().catch(() => {}); };
          if (v.duration) {
            const a = document.createElement("a"); a.innerHTML = m.marker ? MARK_SVG : SHOT_SVG; a.style.left = (m.at / v.duration * 100) + "%";
            a.title = `${fmt(m.at)} ${m.title || ""}${m.description ? " — " + m.description : ""}`; a.addEventListener("click", go); bar.append(a);
          }
          const b = document.createElement("button"); b.type = "button";
          if (m.image) { const im = new Image(); im.src = m.image; im.alt = ""; b.append(im); }
          const c = document.createElement("code"); c.textContent = fmt(m.at);
          const t = document.createElement("span"); t.innerHTML = m.marker ? MARK_SVG : SHOT_SVG; t.append(" " + (m.title || (m.marker ? T("Marker") : T("Screenshot"))) + (m.description ? " — " + m.description : ""));
          b.append(c, t); b.title = T("Jump here"); b.addEventListener("click", go); list.append(b);
        });
      };
      v.addEventListener("loadedmetadata", paint);
      paint();
      const dlg = $("#vMarkDlg");
      const ask = (kind, preview) => new Promise((resolve) => {
        if (!dlg) { resolve({ title: "", description: "", also: kind === "marker" }); return; }
        $("#vMarkDlgTitle").textContent = ({ marker: `${T("New marker at")} `, note: `${T("Note at")} ` }[kind] || `${T("Screenshot at")} `) + fmt(v.currentTime);
        $("#vMarkTitle").value = ""; $("#vMarkDesc").value = "";
        $("#vMarkTitle").hidden = kind === "note"; const nh = $("#vMarkNoteHint"); if (nh) nh.hidden = kind !== "note";
        $("#vMarkDesc").placeholder = kind === "note" ? T("Your note") : T("Description (optional)");
        const pv = $("#vMarkPreview"); pv.hidden = !preview; if (preview) pv.src = preview;
        $("#vMarkAlsoWrap").hidden = kind !== "shot"; $("#vMarkAlso").checked = false;
        dlg.returnValue = "";
        dlg.addEventListener("close", () => resolve(dlg.returnValue === "ok" ? { title: $("#vMarkTitle").value.trim(), description: $("#vMarkDesc").value.trim(), also: kind !== "shot" || $("#vMarkAlso").checked } : null), { once: true });
        dlg.showModal(); (kind === "note" ? $("#vMarkDesc") : $("#vMarkTitle")).focus();
      });
      const save = async (fd) => {
        fd.append("csrf", document.body.dataset.csrf || "");
        fd.append("entry", page?.dataset.entry || ""); fd.append("file", page?.dataset.fileRel || "");
        const r = await fetch("/shots", { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(j.error || r.statusText);
        return j;
      };
      const addMarker = async () => {
        const at = v.currentTime; const wasPaused = v.paused; v.pause();
        const a = await ask("marker");
        if (!wasPaused) v.play().catch(() => {});
        if (!a) return;
        const fd = new FormData(); fd.append("at", at); fd.append("marker", "1"); fd.append("title", a.title); fd.append("description", a.description);
        try { const j = await save(fd); marks.push(j); paint(); toast(T("Marker saved at %s", fmt(at))); } catch (e) { toast(e.message); }
      };
      // a note at this moment: a marker whose words are the point (title "Note")
      const addNote = async () => {
        const at = v.currentTime; const wasPaused = v.paused; v.pause();
        const a = await ask("note");
        if (!wasPaused) v.play().catch(() => {});
        if (!a || !a.description) return;
        const fd = new FormData(); fd.append("at", at); fd.append("marker", "1"); fd.append("title", T("Note")); fd.append("description", a.description);
        try { const j = await save(fd); marks.push(j); paint(); toast(T("Note saved at %s", fmt(at))); } catch (e) { toast(e.message); }
      };
      const addShot = async () => {
        const at = v.currentTime; const wasPaused = v.paused; v.pause();
        const cv = document.createElement("canvas"); cv.width = v.videoWidth || 1280; cv.height = v.videoHeight || 720;
        try { cv.getContext("2d").drawImage(v, 0, 0, cv.width, cv.height); } catch (e) { toast(T("This video can't be captured in the browser")); return; }
        const blob = await new Promise((res) => cv.toBlob(res, "image/jpeg", 0.9));
        if (!blob) { toast(T("Couldn't take the screenshot")); return; }
        const url = URL.createObjectURL(blob);
        const a = await ask("shot", url);
        URL.revokeObjectURL(url);
        if (!wasPaused) v.play().catch(() => {});
        if (!a) return;
        const fd = new FormData(); fd.append("file", blob, `screenshot-${Math.floor(at)}.jpg`); fd.append("at", at);
        fd.append("title", a.title); fd.append("description", a.description); if (a.also) fd.append("marker", "1");
        try { const j = await save(fd); marks.push(j); paint(); toast(TN(a.also, "Screenshot saved (and marked) — see the Screenshots page", "Screenshot saved — see the Screenshots page")); } catch (e) { toast(e.message); }
      };
      $("#vMark")?.addEventListener("click", addMarker);
      $("#vNote")?.addEventListener("click", addNote);
      $("#vShot")?.addEventListener("click", addShot);
      onDoc("keydown", (e) => {
        if (e.target.closest("input, textarea, select, dialog") || e.ctrlKey || e.metaKey || e.altKey) return;
        if (e.key === "b" || e.key === "B") { e.preventDefault(); addMarker(); }
        if (e.key === "p" || e.key === "P") { e.preventDefault(); addShot(); }
        if (e.key === "o" || e.key === "O") { e.preventDefault(); addNote(); }
      });
    })();
    // ---- "Previously on": back after a while, a card in the top right corner;
    // the video plays as usual, and the card goes after 15 s (held while the
    // mouse or focus is on it) ----
    (() => {
      const card = $("#vPrevOn"); if (!card) return;
      // keep clear of the controls, however tall they are
      { const stg = $("#vStage"), ctl = stg?.querySelector(".vov-bottom");
        if (stg && ctl) { const put = () => stg.style.setProperty("--vctl-h", Math.ceil(stg.getBoundingClientRect().bottom - ctl.getBoundingClientRect().top) + "px"); put(); new ResizeObserver(put).observe(stg); } }
      const bar = card.querySelector(".vpo-bar"), LIFE = 15000;
      let left = LIFE, last = performance.now(), held = false, gone = false;
      const close = () => {
        if (gone) return; gone = true;
        card.classList.add("out"); setTimeout(() => card.remove(), window.gtMotionOff?.() ? 0 : 220);
      };
      const tick = (now) => {
        if (gone) return;
        if (!held) left -= now - last;
        last = now;
        if (bar) bar.style.transform = `scaleX(${Math.max(0, left / LIFE)})`;
        if (left <= 0) close(); else requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
      setTimeout(() => { if (!gone && !held && document.hidden) close(); }, LIFE + 500); // rAF doesn't run in a hidden tab
      const hold = (on) => () => { held = on; };
      card.addEventListener("pointerenter", hold(true)); card.addEventListener("pointerleave", hold(false));
      card.addEventListener("focusin", hold(true)); card.addEventListener("focusout", hold(false));
      $("#vPrevOnGo")?.addEventListener("click", close);
      $("#vPrevOnOff")?.addEventListener("click", async () => {
        close();
        const fd = new FormData(); fd.append("csrf", document.body.dataset.csrf || ""); fd.append("on", "0");
        const r = await fetch("/settings/previously-on", { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } }).catch(() => null);
        toast(r && r.ok ? T("Turned off. Settings → Video player turns it back on.") : T("Couldn't save that"));
      });
    })();
    // ---- sleep timer, loop a part (A-B), one frame at a time ----
    (() => {
      const fmt = (t) => { t = Math.max(0, Math.round(t)); const m = Math.floor(t / 60), s = t % 60; return m + ":" + String(s).padStart(2, "0"); };
      // sleep: pause after N minutes of playing, or when this episode ends
      const sel = $("#vSleep"), left = $("#vSleepLeft");
      let sleepAt = 0, sleepEnd = false, sleepTick = 0;
      const sleepPaint = () => {
        if (!left) return;
        left.hidden = !sleepAt && !sleepEnd;
        left.textContent = sleepEnd ? T("Stops when this episode ends.") : sleepAt ? T("Pauses in %s.", fmt((sleepAt - Date.now()) / 1000)) : "";
      };
      const sleepOff = () => { sleepAt = 0; sleepEnd = false; clearInterval(sleepTick); if (sel) sel.value = ""; sleepPaint(); };
      const sleepNow = () => {
        v.pause(); sleepOff();
        try { if (document.fullscreenElement) document.exitFullscreen(); } catch (e) {}
        toast(T("Sleep timer: paused"));
      };
      sel?.addEventListener("change", () => {
        clearInterval(sleepTick); sleepAt = 0; sleepEnd = sel.value === "end";
        const min = parseInt(sel.value, 10);
        if (min > 0) {
          sleepAt = Date.now() + min * 60000;
          sleepTick = every(() => { if (Date.now() >= sleepAt) sleepNow(); else sleepPaint(); }, 1000);
        }
        sleepPaint();
        if (sel.value) toast(sleepEnd ? T("Stops at the end of this episode") : T("Pauses in %s minutes", min));
      });
      // the end of the episode: don't go on to the next one (runs before the auto-next handlers)
      v.addEventListener("ended", (e) => { if (sleepEnd) { e.stopImmediatePropagation(); sleepNow(); } }, true);
      // loop a part: A sets the start, A again the end, a third press stops
      const loopBtn = $("#vLoop"), loopLabel = loopBtn?.querySelector("span");
      let la = null, lb = null;
      const loopPaint = () => {
        if (loopLabel) loopLabel.textContent = la === null ? T("Loop a part") : lb === null ? T("From %s: press again at the end", fmt(la)) : T("Looping %s–%s (press to stop)", fmt(la), fmt(lb));
        loopBtn?.classList.toggle("on", la !== null);
        vp.classList.toggle("ab-loop", lb !== null);
        vp.gtLoop = lb !== null ? { a: la, b: lb } : null;
        const rail = $(".vov-rail"); let r = rail?.querySelector(".vov-ab");
        if (lb !== null && rail && v.duration) {
          if (!r) { r = document.createElement("i"); r.className = "vov-ab"; rail.append(r); }
          r.style.left = (la / v.duration * 100) + "%"; r.style.width = ((lb - la) / v.duration * 100) + "%";
        } else r?.remove();
      };
      const loop = () => {
        if (la === null) { la = v.currentTime; toast(T("Loop starts at %s", fmt(la))); }
        else if (lb === null) {
          if (v.currentTime <= la + 0.5) { toast(T("The end has to be after the start")); return; }
          lb = v.currentTime; v.currentTime = la; toast(T("Looping %s–%s", fmt(la), fmt(lb)));
        } else { la = lb = null; toast(T("Loop off")); }
        loopPaint();
      };
      loopBtn?.addEventListener("click", loop);
      const keepIn = () => { if (lb !== null && !v.paused && v.currentTime >= lb) v.currentTime = la; };
      v.addEventListener("timeupdate", keepIn);
      if (v.requestVideoFrameCallback) { const f = () => { keepIn(); v.requestVideoFrameCallback(f); }; v.requestVideoFrameCallback(f); }
      // one frame back / on (paused); the frame rate is measured while it plays
      let fps = 24;
      if (v.requestVideoFrameCallback) {
        let last = null;
        const t = (now, m) => {
          if (last !== null && !v.paused) { const d = m.mediaTime - last; if (d > 0.004 && d < 0.1) fps = fps * 0.9 + (1 / d) * 0.1; }
          last = m.mediaTime; v.requestVideoFrameCallback(t);
        };
        v.requestVideoFrameCallback(t);
      }
      const step = (dir) => { v.pause(); v.currentTime = Math.min(v.duration || 1e9, Math.max(0, v.currentTime + dir / fps)); };
      $("#vFrameBack")?.addEventListener("click", () => step(-1));
      $("#vFrameOn")?.addEventListener("click", () => step(1));
      onDoc("keydown", (e) => {
        if (e.target.closest("input, textarea, select, dialog") || e.ctrlKey || e.metaKey || e.altKey) return;
        if (e.key === ",") { e.preventDefault(); step(-1); }
        else if (e.key === ".") { e.preventDefault(); step(1); }
        else if (e.key === "a" || e.key === "A") { e.preventDefault(); loop(); }
      });
    })();
    // ---- chapters the file has: ticks on the bar, a list, Page up / down ----
    (() => {
      const [, entryId, fileIdx] = (vp.dataset.key || "").split("-"), ol = $("#vChapters"), tab = $('[data-vp="chapters"]', vp), rail = $(".vov-rail");
      if (!entryId || !ol || !tab) return;
      let chs = [];
      const at = (t) => { let k = -1; chs.forEach((c, i) => { if (c.start <= t + 0.05) k = i; }); return k; };
      vp.gtChapterAt = (t) => { const k = at(t); return k >= 0 ? chs[k].name : ""; };
      const clock = (t) => { t = Math.max(0, Math.floor(t)); const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60; return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(t % 60).padStart(2, "0"); };
      const go = (k) => { if (!chs[k]) return; v.currentTime = chs[k].start + 0.01; window.gtSeekFlash?.(0, chs[k].name); };
      const paint = () => { const k = at(v.currentTime); Array.from(ol.children).forEach((li, i) => li.classList.toggle("on", i === k)); };
      const ticks = () => {
        rail?.querySelectorAll(".vov-chap").forEach((x) => x.remove());
        if (rail && v.duration > 0) chs.slice(1).forEach((c) => { if (c.start >= v.duration) return; const i = document.createElement("i"); i.className = "vov-chap"; i.style.left = (c.start / v.duration * 100) + "%"; rail.append(i); });
      };
      fetch(`/media/${entryId}/${fileIdx}/info`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).then((j) => {
        chs = (j.probe?.chapters || []).map((c, i) => ({ start: c.start, name: c.title || T("Chapter %s", i + 1) }));
        if (chs.length < 2) return;
        chs.forEach((c, i) => {
          const li = document.createElement("li"), b = document.createElement("button"), t = document.createElement("span");
          b.type = "button"; t.className = "num"; t.textContent = clock(c.start); b.append(t, c.name); b.addEventListener("click", () => go(i)); li.append(b); ol.append(li);
        });
        tab.hidden = false; ticks(); paint();
        v.addEventListener("durationchange", ticks); v.addEventListener("timeupdate", paint);
      }).catch(() => {});
      onDoc("keydown", (e) => {
        if (!chs.length || (e.key !== "PageUp" && e.key !== "PageDown") || e.target.closest("input, textarea, select, dialog, .vov-panel")) return;
        e.preventDefault();
        const k = at(v.currentTime);
        go(e.key === "PageDown" ? k + 1 : v.currentTime - (chs[k]?.start || 0) > 3 ? k : Math.max(0, k - 1));
      });
    })();
    // ---- every line of the subtitles, to read, search and jump to ----
    (() => {
      const ol = $("#vLines"), find = $("#vLineFind"), note = $("#vLineNote");
      if (!ol) return;
      let rows = [], from = null, on = null;
      const track = () => { const t = Array.from(v.textTracks).filter((x) => x.kind === "subtitles" || x.kind === "captions"); return t.find((x) => x.mode === "showing") || t.find((x) => x.mode === "hidden") || t[0]; };
      const plain = (c) => { const d = c.getCueAsHTML ? c.getCueAsHTML().textContent : c.text.replace(/<[^>]*>/g, ""); return d.replace(/\s+/g, " ").trim(); };
      const clock = (t) => { t = Math.max(0, Math.floor(t)); const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60; return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(t % 60).padStart(2, "0"); };
      const filter = () => {
        const q = find.value.trim().toLowerCase(); let n = 0;
        rows.forEach((r) => { r.li.hidden = !!q && !r.text.toLowerCase().includes(q); if (!r.li.hidden) n++; });
        note.textContent = !rows.length ? "" : q ? (n ? T("%s of %s lines", n, rows.length) : T("Nobody says that in these subtitles")) : "";
      };
      const fill = () => {
        const t = track();
        if (!t) { note.textContent = T("This video has no subtitles. Load a file first."); return; }
        if (t.mode === "disabled") t.mode = "hidden"; // loads the lines without showing them
        if (!t.cues || !t.cues.length) { note.textContent = T("Loading the lines…"); return void setTimeout(() => { if (!ol.closest("[hidden]")) fill(); }, 500); }
        if (from === t && rows.length === t.cues.length) return;
        from = t; ol.replaceChildren(); rows = [];
        let last = "";
        Array.from(t.cues).forEach((c) => {
          const text = plain(c); if (!text || text === last) return; last = text;
          const li = document.createElement("li"), b = document.createElement("button"), s = document.createElement("span");
          b.type = "button"; s.className = "num"; s.textContent = clock(c.startTime); b.append(s, text);
          b.addEventListener("click", () => { v.currentTime = c.startTime + 0.01; });
          li.append(b); ol.append(li); rows.push({ li, c, text });
        });
        filter(); follow(true);
      };
      const follow = (force) => {
        if (!rows.length || ol.closest("[hidden]")) return;
        let r = null; for (const x of rows) { if (x.c.startTime <= v.currentTime + 0.05) r = x; else break; }
        if (r === on && !force) return;
        on?.li.classList.remove("on"); on = r; r?.li.classList.add("on");
        if (r && !find.value && !ol.matches(":hover")) r.li.scrollIntoView({ block: "center", behavior: force ? "auto" : window.gtSmooth() });
      };
      $("#vLinesOpen")?.addEventListener("click", () => { window.gtPlayerPanel?.("lines"); fill(); });
      find.addEventListener("input", filter);
      find.addEventListener("keydown", (e) => { e.stopPropagation(); if (e.key === "Enter") rows.find((r) => !r.li.hidden)?.li.firstChild.click(); });
      v.addEventListener("timeupdate", () => follow(false));
      // R: the line just said, again
      onDoc("keydown", (e) => {
        if ((e.key !== "r" && e.key !== "R") || e.ctrlKey || e.metaKey || e.altKey || e.target.closest("input, textarea, select, dialog")) return;
        e.preventDefault();
        const t = track(); let c = null;
        if (t && t.cues) for (const x of t.cues) if (x.startTime <= v.currentTime - 0.4 && (!c || x.startTime > c.startTime)) c = x;
        v.currentTime = Math.max(0, c && v.currentTime - c.startTime < 20 ? c.startTime - 0.2 : v.currentTime - 5);
        window.gtSeekFlash?.(0, T("Again"));
      });
    })();
    // the file itself, also while another quality plays
    const fileURL = () => v.dataset.file || v.currentSrc || v.src;
    // the "Continue?" box over the picture
    const neverAsk = async () => {
      try { await post("/settings/player-auto-skip", { on: "", part: "ask" }); vp.dataset.ask = ""; toast(T("Won't ask again. Settings, Video player turns it back on")); } catch (e) { toast(e.message); }
    };
    const showContinue = (text, go, other, yesText, noText, never) => {
      $(".v-continue")?.remove();
      const box = document.createElement("div"); box.className = "v-continue"; box.setAttribute("role", "status");
      const t = document.createElement("span"); t.textContent = text;
      const yes = document.createElement(other ? "a" : "button"); yes.className = "btn small primary"; yes.textContent = yesText || (other ? T("Go there") : T("Continue"));
      if (other) yes.href = other; else { yes.type = "button"; yes.addEventListener("click", () => { go(); box.remove(); }); }
      const no = document.createElement("button"); no.type = "button"; no.className = "btn small ghost"; no.textContent = noText || T("Stay here"); no.addEventListener("click", () => box.remove());
      // it goes by itself after 10 s; the bar along its bottom and the seconds
      // show when (resting the pointer on it holds the count)
      const secs = document.createElement("span"); secs.className = "vc-secs"; secs.setAttribute("aria-hidden", "true"); secs.textContent = "10 s";
      const bar = document.createElement("i"); bar.className = "vc-bar"; bar.setAttribute("aria-hidden", "true");
      const acts = document.createElement("span"); acts.className = "vc-acts"; acts.append(yes, no);
      if (never) { const nv = document.createElement("button"); nv.type = "button"; nv.className = "btn small ghost never"; nv.textContent = T("Don't ask again"); nv.addEventListener("click", () => { box.remove(); never(); }); acts.append(nv); }
      acts.append(secs); // the choices stay together on one row
      box.append(t, acts, bar); $("#vStage")?.append(box);
      // sit just above the player's controls, however tall they are
      const stg = $("#vStage"), ctl = stg?.querySelector(".vov-bottom");
      if (stg && ctl && !stg.dataset.ctlWatch) {
        stg.dataset.ctlWatch = "1";
        const put = () => stg.style.setProperty("--vctl-h", Math.ceil(stg.getBoundingClientRect().bottom - ctl.getBoundingClientRect().top) + "px");
        put(); new ResizeObserver(put).observe(ctl); new ResizeObserver(put).observe(stg);
      }
      const total = 10000; let left = total, last = performance.now(), held = false;
      box.addEventListener("pointerenter", () => { held = true; }); box.addEventListener("pointerleave", () => { held = false; last = performance.now(); });
      box.addEventListener("focusin", () => { held = true; }); box.addEventListener("focusout", () => { held = false; last = performance.now(); });
      const tick = () => {
        if (!box.isConnected) return;
        const now = performance.now();
        if (!held) left -= now - last;
        last = now;
        if (left <= 0) { box.remove(); return; }
        secs.textContent = Math.ceil(left / 1000) + " s";
        bar.style.transform = `scaleX(${left / total})`;
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    };
    // resume (kept under the file's name)
    const spotKey = `pos-${page.dataset.entry}-${page.dataset.fileRel}`;
    let spotSaved = 0;
    try {
      spotSaved = parseFloat(localStorage.getItem(spotKey) || "") || 0;
      // (this browser forgot, or an older version kept it by the file's number, which changes when files are added)
      if (!spotSaved && page.dataset.spotDev && page.dataset.spotDev === localStorage.getItem("gt-device-id")) spotSaved = parseFloat(page.dataset.spot) || 0;
      const saved = spotSaved;
      const fmtR = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;
      const reloaded = performance.getEntriesByType?.("navigation")?.[0]?.type === "reload";
      const qs = new URLSearchParams(location.search);
      if (saved > 30 && !qs.has("start") && !qs.has("t")) { // "Play at start" skips it
        const whenReady = (fn) => (v.readyState >= 1 ? fn() : v.addEventListener("loadedmetadata", fn, { once: true }));
        whenReady(() => {
          if (saved >= v.duration - 30) return;
          // Admin → Streaming: too early, or too near the end, starts over
          const pc = v.duration > 0 ? (saved / v.duration) * 100 : 0;
          if (pc < (+vp.dataset.resumeMin || 0) || pc > (+vp.dataset.resumeMax || 100)) return;
          // Settings → Previews & sounds → "Continue where I stopped": straight there
          if (vp.dataset.resume) {
            v.currentTime = saved;
            const r = $("#vResume"); r.hidden = false; r.textContent = T("Resumed at %s", fmtR(saved));
            if (reloaded) showContinue(T("Resumed where you left off (%s).", fmtR(saved)), () => { v.currentTime = 0; v.play().catch(() => {}); }, null, T("Start over"), "OK");
          } else if (reloaded || vp.dataset.ask === "1") {
            // it starts from the beginning, so offer the spot it was left at
            showContinue(T("Resume where you left off (%s)?", fmtR(saved)), () => { v.currentTime = saved; v.play().catch(() => {}); }, null, T("Resume"), T("Start over"), reloaded ? null : neverAsk);
          }
        });
      }
    } catch (e) {}
    const startAt = parseFloat(new URLSearchParams(location.search).get("t") || "0");
    if (startAt > 0) v.addEventListener("loadedmetadata", () => { if (startAt < v.duration) v.currentTime = startAt; }, { once: true });
    let lastSave = 0;
    v.addEventListener("timeupdate", () => {
      if (Date.now() - lastSave <= 5000) return;
      lastSave = Date.now();
      if (v.currentTime < 30 && spotSaved > 30) return; // only looked at again: the spot stays
      try { localStorage.setItem(spotKey, String(v.currentTime)); localStorage.setItem(key, String(v.currentTime)); } catch (e) {} // (the preview on hover knows files by number)
    });
    v.addEventListener("ended", () => { spotSaved = 0; try { localStorage.removeItem(spotKey); localStorage.removeItem(key); } catch (e) {} });
    window.gtNowPlaying?.(v, { title: $(".vov-show")?.textContent || document.title, sub: $(".vov-title")?.textContent || "", url: location.pathname + location.search });
    // ---- continue on another device: where you stopped is saved for every device ----
    window.gtPlayPos?.({ v, entry: page.dataset.entry, file: page.dataset.fileRel, f: (key.split("-")[2] || "0"), ep: page.dataset.episode || "0", tv: false, ask: vp.dataset.ask === "1",
      skip: new URLSearchParams(location.search).has("start") || new URLSearchParams(location.search).has("t"),
      show: (text, go, other) => showContinue(text, go, other, null, null, neverAsk) });
    // volume above 100% (up to 200%): the sound goes through a Web Audio gain;
    // the boost is made on the first use (it needs a click or key press) and
    // isn't remembered, so a page never opens louder than 100%
    // (another audio track plays beside the silent video, as v.gtSound: muting
    // and the volume are about that one then)
    const isMuted = () => (v.gtSound || v).muted;
    const setMuted = (on) => { (v.gtSound || v).muted = on; if (v.gtSound) v.dispatchEvent(new Event("volumechange")); };
    const boost = (() => {
      let ctx = null, gain = null, src = null, fx = [];
      const make = () => {
        if (gain) return true;
        try {
          ctx = new (window.AudioContext || window.webkitAudioContext)();
          gain = ctx.createGain();
          src = ctx.createMediaElementSource(v);
          src.connect(gain).connect(ctx.destination);
          return true;
        } catch (e) { return false; }
      };
      return {
        level: () => (isMuted() ? 0 : v.volume * (gain && !v.gtSound ? gain.gain.value : 1)),
        set(x) {
          x = Math.max(0, Math.min(2, Math.round(x * 100) / 100));
          if (x > 1 && (v.gtSound || !make())) x = 1;
          if (gain) gain.gain.value = Math.max(1, x);
          if (ctx && ctx.state === "suspended") ctx.resume().catch(() => {});
          (v.gtSound || v).muted = x === 0;
          if (x > 0) v.volume = Math.min(1, x);
          v.dispatchEvent(new Event("volumechange"));
        },
        // sound: "" as recorded, "night" evens out loud and quiet, "speech"
        // takes some bass away and lifts the voices
        sound(mode) {
          if (!mode && !gain) return true;
          if (!make()) return false;
          const node = (type, set) => { const n = ctx["create" + type](); for (const k in set) { if (k === "type") n.type = set[k]; else n[k].value = set[k]; } return n; };
          [src, ...fx].forEach((n) => n.disconnect());
          fx = mode === "night" ? [node("DynamicsCompressor", { threshold: -42, knee: 24, ratio: 8, attack: 0.004, release: 0.3 }), node("Gain", { gain: 1.5 })]
            : mode === "speech" ? [node("BiquadFilter", { type: "highpass", frequency: 110 }), node("BiquadFilter", { type: "lowshelf", frequency: 250, gain: -5 }), node("BiquadFilter", { type: "peaking", frequency: 2600, Q: 0.8, gain: 6 }), node("DynamicsCompressor", { threshold: -26, knee: 18, ratio: 3, attack: 0.005, release: 0.2 })]
              : [];
          [src, ...fx].reduce((a, b) => a.connect(b)).connect(gain);
          if (ctx.state === "suspended") ctx.resume().catch(() => {});
          return true;
        },
      };
    })();
    window.gtVideoBoost = boost;
    // the chosen sound is remembered in this browser. A page may only change its
    // sound once it has been clicked or a key pressed, so it waits for that
    {
      const sel = $("#vSound"), KEY = "gt-vsound";
      if (sel) {
        const put = () => { if (!boost.sound(sel.value)) { sel.value = ""; toast(T("This browser can't change the sound")); } };
        try { sel.value = localStorage.getItem(KEY) || ""; } catch (e) {}
        if (sel.selectedIndex < 0) sel.value = "";
        if (sel.value) {
          if (navigator.userActivation?.hasBeenActive) put();
          else { let once = false; const go = () => { if (!once) { once = true; setTimeout(put, 0); } }; ["pointerdown", "keydown"].forEach((k) => vp.addEventListener(k, go, { once: true })); document.addEventListener("keydown", go, { once: true }); }
        }
        sel.addEventListener("change", () => { put(); try { if (sel.value) localStorage.setItem(KEY, sel.value); else localStorage.removeItem(KEY); } catch (e) {} });
      }
    }
    // volume: remembered in this browser, so it doesn't jump back to 100%
    try {
      const vol = parseFloat(localStorage.getItem("gt-vvol"));
      if (vol >= 0 && vol <= 1) v.volume = vol;
      if (localStorage.getItem("gt-vmuted") === "1") v.muted = true;
    } catch (e) {}
    v.addEventListener("volumechange", () => { try { localStorage.setItem("gt-vvol", String(v.volume)); localStorage.setItem("gt-vmuted", isMuted() ? "1" : "0"); } catch (e) {} });
    // speed
    const sp = $("#vSpeed");
    const setSpeed = (r) => {
      r = Math.round(Math.min(3, Math.max(0.25, r)) * 100) / 100;
      v.playbackRate = r;
      const o = Array.from(sp.options).find((x) => parseFloat(x.value) === r);
      sp.value = o ? o.value : "custom";
      try { localStorage.setItem("vspeed", String(r)); } catch (e) {}
    };
    window.gtSetSpeed = setSpeed;
    try { const s = parseFloat(localStorage.getItem("vspeed")); if (s > 0) setSpeed(s); } catch (e) {}
    sp.addEventListener("change", () => { if (sp.value !== "custom") setSpeed(parseFloat(sp.value)); });
    // subtitles
    const subs = $("#vSubs");
    // the subtitles button gets a dot when this file has subtitles (filled while they show)
    const paintCC = () => {
      const st = $("#vStage"), tt = Array.from(v.textTracks);
      if (!st) return;
      st.classList.toggle("has-subs", tt.length > 0);
      st.classList.toggle("subs-on", tt.some((t) => t.mode === "showing"));
      const b = $('[data-v="cc"]', st);
      if (b) b.title = tt.length ? T("Subtitles: %s found%s — track, file, size, colours, position (C cycles tracks)", tt.length, tt.some((t) => t.mode === "showing") ? " (showing)" : " (off)") : T("Subtitles: none found for this file — load one, or change how they look");
    };
    const fillSubs = () => {
      subs.innerHTML = `<option value="-1">${TH("Off")}</option>`;
      Array.from(v.textTracks).forEach((t, i) => { const o = document.createElement("option"); o.value = i; o.textContent = t.label || t.language || T("Track %s", i + 1); if (t.mode === "showing") o.selected = true; subs.appendChild(o); });
      paintCC();
    };
    v.textTracks.addEventListener?.("addtrack", fillSubs);
    v.textTracks.addEventListener?.("change", paintCC);
    setTimeout(fillSubs, 300);
    // the track you pick (or Off) is remembered for this title, in this browser (the TV player shares it)
    const pickKey = "gt-subpick:" + (page.dataset.entry || "");
    const savePick = () => {
      const t = Array.from(v.textTracks).find((x) => x.mode === "showing");
      try { localStorage.setItem(pickKey, JSON.stringify(t ? { label: t.label || "", lang: t.language || "" } : { off: 1 })); } catch (e) {}
    };
    subs.addEventListener("change", () => { Array.from(v.textTracks).forEach((t, i) => (t.mode = String(i) === subs.value ? "showing" : "disabled")); paintCC(); savePick(); });
    $("#vSubFile").addEventListener("change", async (e) => {
      const f = e.target.files[0];
      if (!f) return;
      let txt = await f.text();
      if (!/^WEBVTT/.test(txt)) txt = "WEBVTT\n\n" + txt.replace(/\r/g, "").replace(/(\d\d:\d\d:\d\d),(\d\d\d)/g, "$1.$2");
      const tr = document.createElement("track");
      tr.kind = "subtitles"; tr.label = f.name; tr.src = URL.createObjectURL(new Blob([txt], { type: "text/vtt" }));
      v.appendChild(tr);
      setTimeout(() => { Array.from(v.textTracks).forEach((t) => (t.mode = t.label === f.name ? "showing" : "disabled")); fillSubs(); }, 200);
      toast(T("Subtitles loaded: %s", f.name));
    });
    // how subtitles look (kept in this browser and saved with the account, see base.html)
    {
      const style = document.createElement("style");
      document.head.appendChild(style);
      const ids = { size: "vsSize", color: "vsColor", bg: "vsBg", bgColor: "vsBgColor", edge: "vsEdge", pos: "vsPos", font: "vsFont", bold: "vsBold", keep: "vsKeep", x: "vsX", y: "vsY", dedupe: "vsDedupe" };
      const defaults = { size: "100", color: "#ffffff", bg: "0.8", bgColor: "#000000", edge: "outline", pos: "bottom", font: "", bold: false, keep: true, x: "50", y: "85", dedupe: true };
      let st = {};
      try { st = JSON.parse(localStorage.getItem("gt-subs") || "{}"); } catch (_) { st = {}; }
      st = Object.assign({}, defaults, st);
      const el = (k) => $("#" + ids[k]);
      // the TV player keeps the same position, background and size (its own simpler steps)
      const toTV = () => {
        try {
          const y = +st.y || 85;
          localStorage.setItem("gt-tv-subpos", { bottom: "bottom", raised: "higher", middle: "higher", top: "top" }[st.pos] || (y < 35 ? "top" : y < 75 ? "higher" : "bottom"));
          const bg = parseFloat(st.bg) || 0;
          localStorage.setItem("gt-tv-subbg", bg < 0.15 ? "none" : bg < 0.7 ? "soft" : "solid");
          const sz = parseInt(st.size, 10) || 100;
          localStorage.setItem("gt-tv-subsize", String([80, 100, 130, 160].reduce((b, x) => (Math.abs(x - sz) < Math.abs(b - sz) ? x : b), 100)));
        } catch (e) { /* private mode */ }
      };
      const rgba = (hex, a) => { const n = parseInt(hex.slice(1), 16); return `rgba(${n >> 16 & 255},${n >> 8 & 255},${n & 255},${a})`; };
      const lineFor = { bottom: "auto", raised: -3, middle: 50, top: 0 };
      // where the control bar starts, as a % of the video's height (subtitles end just above it)
      const barLine = () => {
        const stg = $("#vStage"), bar = $(".vov-bottom", stg || document);
        if (!stg || !bar || !stg.offsetHeight) return 70;
        return Math.max(40, Math.min(90, Math.floor((bar.offsetTop - 8) / stg.offsetHeight * 100)));
      };
      const placeCues = () => Array.from(v.textTracks).forEach((t) => { if (t.cues) Array.from(t.cues).forEach((c) => {
        try {
          // the box a line wraps in stays inside the picture: centred on x, it may
          // be at most twice the distance to the nearer edge wide (else it runs off)
          if (st.pos === "custom") { const x = Math.min(95, Math.max(5, +st.x || 50)); c.snapToLines = false; c.line = Math.min(95, Math.max(5, +st.y || 85)); c.position = x; c.align = "center"; c.size = Math.min(96, 2 * Math.min(x, 100 - x) - 2); return; }
          c.position = "auto";
          if (c.size > 96 || c.size <= 0) c.size = 96; // a little room at the sides, and long lines wrap
          // while the controls show, low subtitles move up above them (as in the TV player)
          const up = !!$("#vStage")?.matches(".awake, .paused:not(.paused-idle)");
          if (st.pos === "middle") { c.snapToLines = false; c.line = 50; }
          else if (up && (st.pos === "bottom" || st.pos === "raised")) { c.snapToLines = false; c.line = barLine(); c.lineAlign = "end"; }
          else { c.snapToLines = true; c.lineAlign = "start"; c.line = lineFor[st.pos] ?? "auto"; }
        } catch (_) { /* a cue the browser won't move */ }
      }); });
      // Repeated lines (setting "Show a repeated line once"): some subtitle files
      // say the same words twice, in one cue ("Hey there!" over "Hey there!") or
      // in two cues at the same time. Shown once; turning it off brings them back.
      const subOrig = new WeakMap(), subGone = new Map(), subSeen = new Map();
      // the words of a subtitle line, for spotting repeats (never shown): markup such as
      // <i>…</i> is skipped character by character, so nothing of a tag is left
      const textOnly = (s) => { let out = "", tag = false; for (const ch of s) { if (ch === "<") tag = true; else if (ch === ">") tag = false; else if (!tag) out += ch; } return out; };
      const norm = (s) => textOnly(s).replace(/\{[^}]*\}/g, "").replace(/\s+/g, " ").trim().toLowerCase();
      const oneOf = (text) => { const seen = new Set(); return text.split("\n").filter((l) => { const k = norm(l); if (!k) return true; if (seen.has(k)) return false; seen.add(k); return true; }).join("\n"); };
      const dedupeTrack = (t, force) => {
        if (!t.cues) return;
        const n = t.cues.length, key = `${n}|${!!st.dedupe}`;
        if (!force && subSeen.get(t) === key) return;
        const gone = subGone.get(t) || [];
        if (!st.dedupe) { gone.forEach((c) => { try { t.addCue(c); } catch (_) {} }); subGone.set(t, []); }
        Array.from(t.cues).forEach((c) => {
          if (typeof c.text !== "string") return;
          if (!subOrig.has(c)) subOrig.set(c, c.text);
          const want = st.dedupe ? oneOf(subOrig.get(c)) : subOrig.get(c);
          if (c.text !== want) { try { c.text = want; } catch (_) {} }
        });
        if (st.dedupe) {
          const list = Array.from(t.cues).sort((a, b) => a.startTime - b.startTime);
          let prev = null;
          list.forEach((c) => {
            if (prev && typeof c.text === "string" && c.startTime < prev.endTime + 0.05 && norm(c.text) === norm(prev.text)) {
              try { prev.endTime = Math.max(prev.endTime, c.endTime); t.removeCue(c); gone.push(c); return; } catch (_) {}
            }
            prev = c;
          });
          subGone.set(t, gone);
        }
        subSeen.set(t, `${t.cues.length}|${!!st.dedupe}`);
      };
      const dedupeAll = () => Array.from(v.textTracks).forEach((t) => dedupeTrack(t));
      Array.from(v.textTracks).forEach((t) => t.addEventListener("cuechange", () => dedupeTrack(t)));
      v.textTracks.addEventListener?.("addtrack", (e) => e.track.addEventListener("cuechange", () => dedupeTrack(e.track)));
      // Custom: a dotted box on the picture to drag the subtitles to a spot
      const handle = document.createElement("div");
      handle.className = "vsub-handle"; handle.hidden = true; handle.textContent = T("Subtitles");
      handle.title = T("Drag to move the subtitles");
      $("#vStage")?.append(handle);
      const paintHandle = () => {
        const pane = $('[data-vp-pane="subs"]'), open = !!pane && !pane.hidden && !$("#vPanel")?.hidden;
        handle.hidden = !(st.pos === "custom" && open);
        handle.style.left = (+st.x || 50) + "%"; handle.style.top = (+st.y || 85) + "%";
      };
      const panelEl = $("#vPanel");
      if (panelEl) new MutationObserver(paintHandle).observe(panelEl, { attributes: true, subtree: true, attributeFilter: ["hidden"] });
      handle.addEventListener("click", (e) => e.stopPropagation());
      handle.addEventListener("pointerdown", (e) => {
        e.preventDefault(); e.stopPropagation();
        handle.setPointerCapture(e.pointerId);
        const r = v.getBoundingClientRect();
        const move = (ev) => {
          st.x = String(Math.round(Math.min(95, Math.max(5, (ev.clientX - r.left) / r.width * 100))));
          st.y = String(Math.round(Math.min(95, Math.max(5, (ev.clientY - r.top) / r.height * 100))));
          const ix = el("x"), iy = el("y"); if (ix) ix.value = st.x; if (iy) iy.value = st.y;
          apply();
        };
        const up = () => { handle.removeEventListener("pointermove", move); handle.removeEventListener("pointerup", up); localStorage.setItem("gt-subs", JSON.stringify(st)); };
        handle.addEventListener("pointermove", move); handle.addEventListener("pointerup", up);
      });
      const apply = () => {
        const edge = { none: "none", outline: "-1px -1px 0 #000, 1px -1px 0 #000, -1px 1px 0 #000, 1px 1px 0 #000, 0 0 3px #000", shadow: "2px 2px 4px rgba(0,0,0,.9)", raised: "0 1px 0 #444, 0 2px 0 #222" }[st.edge] || "none";
        style.textContent = `video::cue{font-size:${parseInt(st.size, 10) || 100}%;color:${st.color};background-color:${rgba(st.bgColor, st.bg)};text-shadow:${edge};${st.font ? `font-family:${st.font};` : ""}font-weight:${st.bold ? 700 : 400}}video::cue(b){font-weight:700}video::cue(i){font-style:italic}video::cue(u){text-decoration:underline}`;
        document.documentElement.classList.toggle("subs-plain", !st.keep);
        const out = $("#vsSizeOut"); if (out) out.textContent = st.size + "%";
        const bo = $("#vsBgOut"); if (bo) bo.textContent = Math.round((parseFloat(st.bg) || 0) * 100) + "%";
        const xo = $("#vsXOut"); if (xo) xo.textContent = st.x + "%";
        const yo = $("#vsYOut"); if (yo) yo.textContent = st.y + "%";
        const cu = $("#vsCustom"); if (cu) cu.hidden = st.pos !== "custom";
        dedupeAll(); placeCues(); paintHandle();
      };
      Object.keys(ids).forEach((k) => {
        const i = el(k); if (!i) return;
        if (i.type === "checkbox") i.checked = !!st[k]; else i.value = st[k];
        i.addEventListener("input", () => { st[k] = i.type === "checkbox" ? i.checked : i.value; localStorage.setItem("gt-subs", JSON.stringify(st)); toTV(); apply(); });
      });
      const reset = $("#vsReset");
      if (reset) reset.addEventListener("click", () => { st = Object.assign({}, defaults); localStorage.removeItem("gt-subs"); Object.keys(ids).forEach((k) => { const i = el(k); if (i) { if (i.type === "checkbox") i.checked = !!st[k]; else i.value = st[k]; } }); apply(); });
      // the controls coming and going moves low subtitles out of their way
      { const stg = $("#vStage"); if (stg) new MutationObserver(placeCues).observe(stg, { attributes: true, attributeFilter: ["class"] }); }
      // cues load after the track does: place them as they arrive
      Array.from(v.textTracks).forEach((t) => t.addEventListener("cuechange", placeCues));
      v.textTracks.addEventListener?.("addtrack", (e) => e.track.addEventListener("cuechange", placeCues));
      apply();
    }
    // the "Aa" button on the video opens the subtitle look (works in fullscreen too)
    $("#vSubQuick")?.addEventListener("click", (e) => {
      e.stopPropagation();
      const d = $(".vsubstyle"); if (!d) return;
      d.open = !d.open;
      if (d.open) d.scrollIntoView({ block: "nearest" });
    });
    // subtitle sync: every track's cues move by the offset, also tracks whose
    // cues load later; remembered for this title, in this browser
    {
      const shiftKey = "gt-subshift:" + (page.dataset.entry || ""), shiftIn = $("#vSubShift"), moved = new WeakMap();
      let want = 0;
      try { want = parseFloat(localStorage.getItem(shiftKey)) || 0; } catch (e) {}
      shiftIn.value = want;
      const applyShift = () => Array.from(v.textTracks).forEach((t) => {
        if (!t.cues || !t.cues.length) return;
        const d = want - (moved.get(t) || 0);
        if (!d) return;
        Array.from(t.cues).forEach((c) => { c.startTime = Math.max(0, c.startTime + d); c.endTime = Math.max(0, c.endTime + d); });
        moved.set(t, want);
      });
      shiftIn.addEventListener("change", () => {
        want = parseFloat(shiftIn.value) || 0;
        try { if (want) localStorage.setItem(shiftKey, String(want)); else localStorage.removeItem(shiftKey); } catch (e) {}
        applyShift();
      });
      $$("track", v).forEach((tr) => tr.addEventListener("load", applyShift));
      Array.from(v.textTracks).forEach((t) => t.addEventListener("cuechange", applyShift));
      v.textTracks.addEventListener?.("addtrack", (e) => e.track.addEventListener("cuechange", applyShift));
      v.textTracks.addEventListener?.("change", () => setTimeout(applyShift, 300));
    }
    $("#vType")?.addEventListener("change", (e) => {
      try { localStorage.setItem(key, String(v.currentTime)); } catch (err) {}
      const sel = e.target, to = String(sel.value), label = sel.selectedOptions[0]?.dataset.label || "";
      // remember the type, so the next episodes start with it
      post(`/entry/${sel.dataset.entry}/variants`, { prefer: label }).catch(() => {}).finally(() => { if (/^\/play\/\d+\?f=\d+$/.test(to)) goPlay(to); });
    });
    $("#vVersion")?.addEventListener("change", (e) => { try { localStorage.setItem(key, String(v.currentTime)); } catch (err) {} const to = String(e.target.value); if (/^\/play\/\d+\?f=\d+$/.test(to)) goPlay(to); });
    $("#vPip")?.addEventListener("click", () => { if (document.pictureInPictureElement) document.exitPictureInPicture(); else v.requestPictureInPicture?.(); });
    // Quality: what the file really is (size, frame rate, bit rate), measured as it plays
    {
      const info = $("#vqInfo");
      if (info) {
        let fps = 0, bitrate = 0;
        const label = (h) => h >= 4000 ? "8K" : h >= 2000 ? "4K" : h >= 1400 ? "1440p" : h >= 1000 ? "1080p" : h >= 700 ? "720p" : h >= 560 ? "576p" : h >= 460 ? "480p" : h ? h + "p" : "";
        const paint = () => {
          if (!v.videoHeight) return;
          const conv = window.gtQuality?.converted();
          const parts = [`${conv ? T("Converted") : T("Original")} · ${label(Math.max(v.videoHeight, v.videoWidth * 9 / 16))} (${v.videoWidth}×${v.videoHeight})`];
          if (fps) parts.push(`${fps} fps`);
          if (bitrate && !conv) parts.push(bitrate >= 1e6 ? `${(bitrate / 1e6).toFixed(1)} Mbit/s` : T("%s kbit/s", Math.round(bitrate / 1e3)));
          info.textContent = parts.join(" · ");
        };
        v.addEventListener("loadedmetadata", paint);
        // bit rate: the file's size over its length
        v.addEventListener("loadedmetadata", () => {
          fetch(fileURL(), { method: "HEAD", credentials: "same-origin" }).then((r) => {
            const n = parseInt(r.headers.get("Content-Length") || "0", 10);
            if (n && v.duration && isFinite(v.duration)) { bitrate = n * 8 / v.duration; paint(); }
          }).catch(() => {});
        }, { once: true });
        // frame rate: count frames over about a second of playback
        if (v.requestVideoFrameCallback) {
          let first = null, frames = 0;
          const tick = (now, m) => {
            if (first === null) first = m.mediaTime;
            frames++;
            const span = m.mediaTime - first;
            if (span >= 1 && frames > 5) {
              const raw = (frames - 1) / span, common = [23.976, 24, 25, 29.97, 30, 48, 50, 59.94, 60, 120];
              const near = common.reduce((a, b) => Math.abs(b - raw) < Math.abs(a - raw) ? b : a);
              fps = Math.abs(near - raw) < 1.5 ? near : Math.round(raw);
              paint(); return;
            }
            v.requestVideoFrameCallback(tick);
          };
          v.addEventListener("seeking", () => { first = null; frames = 0; });
          v.requestVideoFrameCallback(tick);
        }
        paint();
      }
    }
    const theater = () => document.body.classList.toggle("theater");
    $("#vTheater")?.addEventListener("click", theater);
    v.addEventListener("ended", (e) => { if (!$("#vAuto").checked) e.stopImmediatePropagation(); }, true);
    const o = vp.dataset;
    // picture: brightness, contrast, colour and fit, remembered on this device
    let pic = {};
    try { pic = JSON.parse(localStorage.getItem("vpic") || "{}") || {}; } catch (e) {}
    const vb = $("#vBright"), vc = $("#vContrast"), vs = $("#vSat"), va = $("#vAmbient");
    // shape and zoom, remembered for this title
    const SHAPES = { "16:9": 16 / 9, "4:3": 4 / 3, "16:10": 1.6, "2.35:1": 2.35 }, shapeKey = "gt-vshape:" + (page.dataset.entry || "");
    let shape = {};
    try { shape = JSON.parse(localStorage.getItem(shapeKey) || "{}") || {}; } catch (e) {}
    const shapeNow = () => (SHAPES[shape.r] ? shape.r : pic.fit || o.fit || "contain");
    const zoomNow = () => Math.min(200, Math.max(50, +shape.z || 100));
    function applyShape() {
      const now = shapeNow(), r = SHAPES[now], z = zoomNow() / 100, W = v.clientWidth, H = v.clientHeight;
      let sx = z, sy = z;
      v.style.objectFit = r ? "fill" : now;
      if (r && W && H) { if (W / H > r) sx *= H * r / W; else sy *= W / r / H; }
      v.style.transform = sx === 1 && sy === 1 ? "" : `scale(${sx.toFixed(4)}, ${sy.toFixed(4)})`;
      cueLayer(sx !== 1 || sy !== 1);
      $$("#vShape [data-shape]").forEach((b) => { const on = b.dataset.shape === now; b.setAttribute("aria-pressed", on); if (on) $("#vShapeOut").textContent = b.textContent; });
      const zi = $("#vZoom"); if (zi) { zi.value = z * 100; $("#vZoomOut").textContent = Math.round(z * 100) + "%"; $("#vZoomReset").disabled = z === 1; }
    }
    const saveShape = () => { try { if (shape.r || (shape.z && shape.z !== 100)) localStorage.setItem(shapeKey, JSON.stringify(shape)); else localStorage.removeItem(shapeKey); } catch (e) {} };
    // The browser draws subtitles inside the video, so they would be stretched
    // and cut off with it. While the picture has another shape or size they are
    // hidden there and shown in a layer of their own over it.
    let cues = null;
    const paintCues = () => {
      if (!cues) return;
      cues.textContent = "";
      const st = JSON.parse(localStorage.getItem("gt-subs") || "{}");
      for (const t of v.textTracks) {
        if (t.mode !== "showing" || !t.activeCues) continue;
        for (const c of t.activeCues) { const d = document.createElement("div"), s = document.createElement("span"); s.append(c.getCueAsHTML ? c.getCueAsHTML() : c.text || ""); d.append(s); cues.append(d); }
      }
      cues.dataset.pos = st.pos || "bottom";
      cues.style.left = cues.style.top = "";
      if (st.pos === "custom") { cues.style.left = (+st.x || 50) + "%"; cues.style.top = (+st.y || 85) + "%"; }
      const px = Math.max(12, (v.closest(".vstage")?.clientHeight || 400) * 0.05) * (parseInt(st.size, 10) || 100) / 100;
      cues.style.fontSize = px + "px"; cues.style.color = st.color || "#fff"; cues.style.fontWeight = st.bold ? 700 : 400; cues.style.fontFamily = st.font || "";
      const h = /^#[0-9a-f]{6}$/i.test(st.bgColor || "") ? st.bgColor : "#000000", a = Math.round((st.bg === undefined ? 0.8 : +st.bg || 0) * 255).toString(16).padStart(2, "0");
      cues.style.setProperty("--cue-bg", h + a);
    };
    function cueLayer(on) {
      const stg = $("#vStage"); if (!stg) return;
      stg.classList.toggle("own-cues", on);
      if (on && !cues) { cues = document.createElement("div"); cues.className = "v-cues"; stg.append(cues); }
      if (!on && cues) { cues.remove(); cues = null; }
      paintCues();
    }
    const watchCues = (t) => t.addEventListener("cuechange", paintCues, { signal: life });
    [...v.textTracks].forEach(watchCues); v.textTracks.addEventListener?.("addtrack", (e) => watchCues(e.track)); v.textTracks.addEventListener?.("change", paintCues);
    $("#vShape")?.addEventListener("click", (e) => {
      const b = e.target.closest("[data-shape]"); if (!b) return;
      if (SHAPES[b.dataset.shape]) shape.r = b.dataset.shape; else { delete shape.r; pic.fit = b.dataset.shape; }
      saveShape(); applyPic();
    });
    $("#vZoom")?.addEventListener("input", (e) => { shape.z = +e.target.value; saveShape(); applyShape(); });
    $("#vZoomReset")?.addEventListener("click", () => { delete shape.z; saveShape(); applyShape(); });
    if (window.ResizeObserver) { const ro = new ResizeObserver(() => applyShape()); ro.observe(v); life.addEventListener("abort", () => ro.disconnect()); }
    const applyPic = () => {
      // (no filter at all when nothing is changed: one takes HDR away and costs work on every frame)
      const plain = (pic.b ?? 100) === 100 && (pic.c ?? 100) === 100 && (pic.s ?? 100) === 100;
      v.style.filter = plain ? "" : `brightness(${pic.b ?? 100}%) contrast(${pic.c ?? 100}%) saturate(${pic.s ?? 100}%)`;
      applyShape();
      vp.classList.toggle("ambient", pic.amb ?? vp.classList.contains("ambient"));
      for (const [id, val] of [["vBrightOut", pic.b], ["vContrastOut", pic.c], ["vSatOut", pic.s], ["vUiScaleOut", pic.ui]]) { const out = document.getElementById(id); if (out) out.textContent = (val ?? 100) + "%"; }
      vp.style.setProperty("--vui", String((pic.ui ?? 100) / 100));
      try { localStorage.setItem("vpic", JSON.stringify(pic)); } catch (e) {}
    };
    if (vb) {
      vb.value = pic.b ?? 100; vc.value = pic.c ?? 100; vs.value = pic.s ?? 100; va.checked = pic.amb ?? vp.classList.contains("ambient");
      vb.addEventListener("input", () => { pic.b = +vb.value; applyPic(); });
      vc.addEventListener("input", () => { pic.c = +vc.value; applyPic(); });
      vs.addEventListener("input", () => { pic.s = +vs.value; applyPic(); });
      va.addEventListener("change", () => { pic.amb = va.checked; applyPic(); });
      // Controls size: buttons, not a slider (a slider would move under the pointer as the panel grows)
      $$("[data-ui]").forEach((b) => b.addEventListener("click", () => { pic.ui = Math.min(130, Math.max(70, (pic.ui ?? 100) + (+b.dataset.ui))); applyPic(); }));
      $("#vPicReset").addEventListener("click", () => { pic = {}; shape = {}; saveShape(); vb.value = vc.value = vs.value = 100; applyPic(); });
    }
    applyPic();
    // ambient light: a tiny, blurred copy of the picture behind the player
    const glow = document.createElement("canvas");
    glow.className = "vglow"; glow.width = 32; glow.height = 18; glow.setAttribute("aria-hidden", "true");
    vp.prepend(glow);
    // the glow covers the whole picture: it follows the video's box whenever
    // that changes (metadata, theatre mode, window size, full screen). It used
    // to be sized once, so a video whose metadata came before this ran kept
    // the browser's default 150px and only the top was lit.
    const sizeGlow = () => {
      const a = v.getBoundingClientRect(), b = vp.getBoundingClientRect();
      glow.style.top = Math.max(0, a.top - b.top) + "px";
      glow.style.height = a.height + "px";
    };
    v.addEventListener("loadedmetadata", sizeGlow);
    onWin("resize", sizeGlow);
    onDoc("fullscreenchange", sizeGlow);
    if (window.ResizeObserver) new ResizeObserver(sizeGlow).observe(v);
    sizeGlow();
    const gctx = glow.getContext("2d");
    every(() => { if (!v.paused && vp.classList.contains("ambient") && !document.hidden) { try { gctx.drawImage(v, 0, 0, 32, 18); } catch (e) {} } }, 200);
    // fullscreen shows just the video (the player's settings are hidden, see
    // .vplayer:fullscreen). The player box goes fullscreen rather than the
    // video itself: a fullscreen <video> hands the keyboard to the browser's
    // own controls, so F (and the other keys) never reached the page again.
    // F again, or Esc, leaves it.
    const videoFull = () => {
      if (document.fullscreenElement || document.webkitFullscreenElement) return Promise.resolve((document.exitFullscreen || document.webkitExitFullscreen).call(document));
      const go = vp.requestFullscreen || vp.webkitRequestFullscreen;
      if (go) return Promise.resolve(go.call(vp));
      if (v.webkitEnterFullscreen) return Promise.resolve(v.webkitEnterFullscreen()); // iPhone: only the video can
      return Promise.reject(new Error("no fullscreen"));
    };
    // double-clicking the picture does the same (the browser's own would fullscreen the bare video)
    v.addEventListener("dblclick", (e) => { e.preventDefault(); videoFull().catch(() => {}); });
    // fullscreen when you start playing (Settings → Previews & sounds, or
    // the switch in the player's settings). A video that starts by itself
    // can't go full screen (browsers only allow it after a click or a key),
    // so then the first click on the picture or key press does it.
    let fsDone = false;
    const fsLater = () => {
      toast(T("Click the video or press any key for full screen"));
      const go = (e) => {
        if (e.type === "keydown" && ["Escape", "f", "F"].includes(e.key)) return;
        removeEventListener("keydown", go, true); v.removeEventListener("click", go, true);
        if (!o.fs || document.fullscreenElement) return;
        videoFull().catch(() => {});
      };
      onWin("keydown", go, true); v.addEventListener("click", go, true);
    };
    v.addEventListener("play", () => {
      if (!o.fs || fsDone || document.fullscreenElement) return;
      fsDone = true;
      if (navigator.userActivation && !navigator.userActivation.isActive) { fsLater(); return; }
      videoFull().catch(fsLater);
    });
    $("#vAutoFs")?.addEventListener("change", async (e) => {
      if (e.target.checked) o.fs = "1"; else delete o.fs;
      try { await post("/settings/player-fullscreen", { on: e.target.checked ? "1" : "" }); toast(e.target.checked ? T("Full screen when you press play: on") : T("Full screen when you press play: off")); }
      catch (err) { toast(err.message); }
    });
    // subtitles: off, the first track, or a preferred language
    setTimeout(() => {
      const tt = Array.from(v.textTracks);
      if (!tt.length) return;
      let pick = -1, mem = null;
      try { mem = JSON.parse(localStorage.getItem("gt-subpick:" + (page.dataset.entry || "")) || "null"); } catch (e) { mem = null; }
      if (mem && mem.off) pick = -1;
      else if (mem && (pick = tt.findIndex((t) => (t.label || "") === mem.label)) < 0 && mem.lang) pick = tt.findIndex((t) => (t.language || "") === mem.lang);
      if (mem && (mem.off || pick >= 0)) { /* your own choice for this title */ }
      else {
      pick = -1;
      if (o.sublang) { const want = o.sublang.toLowerCase(); pick = tt.findIndex((t) => (t.language || "").toLowerCase() === want || (t.label || "").toLowerCase().includes(want)); }
      if (pick < 0 && o.subs === "on") pick = 0;
      if (o.subs === "off") pick = -1;
      else if (pick < 0 && !o.sublang) { fillSubs(); return; } // the browser's own default
      }
      tt.forEach((t, i) => (t.mode = i === pick ? "showing" : "disabled"));
      fillSubs();
    }, 400);
    // skip intro
    // skip intro: where the season's intro really is (found by listening, see
    // intro_marks.go), else the fixed jump from Settings; "Next episode" at the credits
    const skipBtn = $("#vSkip"), nextEp = $("#vNextEp"), skipBy = parseInt(o.skip, 10) || 0;
    const lead = Math.max(0, Math.min(30, parseInt(vp.dataset.skipLead ?? "3", 10) || 0)); // seconds early (Settings → Video player)
    let marks = null, autoDone = false;
    // Cancel, beside a skip button that is counting down
    const noSkip = document.createElement("button");
    let countOwner = null, endCount = null;
    const offerCancel = (btn, end) => { countOwner = btn; endCount = end; noSkip.hidden = false; };
    const dropCancel = (btn) => { if (countOwner !== btn) return; countOwner = endCount = null; noSkip.hidden = true; };
    const cancelCount = () => { const end = endCount; if (!end) return false; if (countOwner === nextEp) nextEp.dataset.stay = "1"; end(); return true; };
    noSkip.addEventListener("click", (e) => { e.stopPropagation(); if (cancelCount()) toast(T("Not skipping")); });
    // the skip buttons show even with the controls hidden, and step aside after
    // 10 s without the mouse moving (while counting down they stay)
    {
      const stage = vp.querySelector(".vstage") || v.parentElement;
      let moved = Date.now();
      const shown = new Map();
      if (stage) {
        const row = document.createElement("div"); row.className = "vov-skips";
        noSkip.type = "button"; noSkip.className = "vov-skip vov-noskip"; noSkip.hidden = true;
        noSkip.title = T("Don't skip: keep playing this part (Esc)"); noSkip.innerHTML = svgIcon("x") + ` ${TH("Cancel")}`;
        row.append(noSkip); [skipBtn, nextEp].forEach((b) => { if (b) { row.append(b); b.classList.add("skip-free"); } });
        stage.append(row);
      }
      stage?.addEventListener("pointermove", () => { moved = Date.now(); });
      onDoc("keydown", () => { moved = Date.now(); });
      const iv = setInterval(() => {
        if (life.aborted) { clearInterval(iv); return; }
        [skipBtn, nextEp].forEach((b) => {
          if (!b) return;
          if (b.hidden) { shown.delete(b); b.classList.remove("shy"); return; }
          if (!shown.has(b)) shown.set(b, Date.now());
          const quiet = Date.now() - Math.max(moved, shown.get(b)) > 10000;
          b.classList.toggle("shy", quiet && !b.dataset.count && !stage.classList.contains("awake"));
        });
      }, 500);
    }
    const doSkip = () => {
      if (marks && marks.intro_end > 0 && v.currentTime < marks.intro_end) { v.currentTime = marks.intro_end; toast(T("Intro skipped")); }
      else if (skipBy > 0) { v.currentTime = Math.min((v.duration || 1e9) - 1, v.currentTime + skipBy); toast(T("Skipped %s s", skipBy)); }
      if (skipBtn) skipBtn.hidden = true;
    };
    skipBtn?.addEventListener("click", doSkip);
    window.gtSkipIntro = doSkip;
    // auto-skip: a 5-second countdown on the button first ("Skipping intro in
    // 5 s"); clicking it skips now, Esc / pausing / leaving that part stops it
    const countOn = (btn, text, ok, done) => {
      if (!btn || btn.dataset.count) return;
      const label = btn.innerHTML; let n = 5;
      btn.dataset.count = "1"; btn.classList.add("counting");
      const stop = () => { delete btn.dataset.count; btn.innerHTML = label; btn.classList.remove("counting"); btn.style.removeProperty("--count"); dropCancel(btn); };
      offerCancel(btn, stop);
      const tick = () => {
        if (!btn.dataset.count) { stop(); return; }
        if (!ok() || v.paused) { stop(); return; }
        if (n <= 0) { stop(); done(); return; }
        btn.innerHTML = `${text} in ${n} s ` + svgIcon("chevron");
        btn.style.setProperty("--count", `${((5 - n) / 5) * 100}%`);
        n--; setTimeout(tick, 1000);
      };
      tick();
    };
    let creditsDone = false;
    v.addEventListener("timeupdate", () => {
      const t = v.currentTime;
      if (marks && marks.intro_start >= 0) {
        const inIntro = t >= marks.intro_start - Math.max(1, lead) && t < marks.intro_end - 2;
        if (skipBtn) skipBtn.hidden = !inIntro && !skipBtn.dataset.count;
        if (inIntro && vp.dataset.autoSkip && !autoDone && !v.paused) {
          autoDone = true;
          countOn(skipBtn, T("Skipping intro"), () => { const x = v.currentTime; return x >= marks.intro_start - Math.max(1, lead) && x < marks.intro_end - 2; }, doSkip);
        }
      } else if (skipBtn && !skipBtn.dataset.off) skipBtn.hidden = t > 600;
      const atCredits = !!(marks && marks.credits > 0 && t >= marks.credits - lead && t < (v.duration || 1e9) - 1);
      // auto-skip the end credits: to the next episode, or to the end of the last one
      if (atCredits && vp.dataset.autoCredits && !creditsDone && !v.paused) {
        creditsDone = true;
        const stillCredits = () => v.currentTime >= marks.credits - lead - 1;
        if (nextEp) { nextEp.hidden = false; countOn(nextEp, T("Skipping credits"), stillCredits, () => goPlay(nextEp.href)); }
        else if (skipBtn) { skipBtn.hidden = false; delete skipBtn.dataset.off; countOn(skipBtn, T("Skipping credits"), stillCredits, () => { v.currentTime = Math.max(0, (v.duration || 0) - 0.3); }); }
      }
      if (nextEp && vp.dataset.autoCredits && nextEp.dataset.count) return; // the credits countdown owns the button
      if (nextEp) {
        nextEp.hidden = !atCredits;
        // "Play the next episode on its own": a countdown on the button; going back before the credits, or Esc, stops it
        if (atCredits && $("#vAuto")?.checked && !nextEp.dataset.count && !nextEp.dataset.stay && !v.paused) {
          let n = 8;
          nextEp.dataset.count = "1";
          nextEp.style.setProperty("--count", "0%");
          const label = nextEp.innerHTML;
          const stop = () => { delete nextEp.dataset.count; nextEp.innerHTML = label; nextEp.classList.remove("counting"); dropCancel(nextEp); };
          offerCancel(nextEp, stop);
          const tick = () => {
            if (!nextEp.dataset.count || nextEp.hidden || v.paused) { stop(); return; } // stopped (Cancel, Esc, or switched off)
            if (n <= 0) { goPlay(nextEp.href); return; }
            nextEp.innerHTML = label.replace(TH("Next episode"), TH("Next episode in %s", n));
            nextEp.classList.add("counting");
            nextEp.style.setProperty("--count", `${((8 - n) / 8) * 100}%`);
            n--; setTimeout(tick, 1000);
          };
          tick();
        }
      }
    });
    onDoc("keydown", (e) => {
      if (e.key !== "Escape") return;
      cancelCount();
    });
    $("#vAutoCredits")?.addEventListener("change", async (e) => {
      if (e.target.checked) vp.dataset.autoCredits = "1"; else { delete vp.dataset.autoCredits; if (nextEp) delete nextEp.dataset.count; }
      try { await post("/settings/player-auto-skip", { on: e.target.checked ? "1" : "", part: "credits" }); toast(e.target.checked ? T("End credits are skipped on their own") : T("End credits: Next episode button only")); }
      catch (err) { toast(err.message); }
    });
    $("#vAutoSkip")?.addEventListener("change", async (e) => {
      if (e.target.checked) vp.dataset.autoSkip = "1"; else delete vp.dataset.autoSkip;
      try { await post("/settings/player-auto-skip", { on: e.target.checked ? "1" : "" }); toast(e.target.checked ? T("Intros are skipped on their own") : T("Intros: Skip intro button only")); }
      catch (err) { toast(err.message); }
    });
    $("#vAuto")?.addEventListener("change", async (e) => {
      if (!e.target.checked && nextEp) { nextEp.dataset.stay = "1"; delete nextEp.dataset.count; }
      try { await post("/settings/player-auto-next", { on: e.target.checked ? "1" : "" }); toast(e.target.checked ? T("Next episode on its own: on") : T("Next episode on its own: off")); }
      catch (err) { toast(err.message); }
    });
    // the intro and the credits, shown on the seek bar
    const paintMarks = () => {
      if (!marks || !(v.duration > 0)) return;
      const d = v.duration, pct = (x) => `${Math.max(0, Math.min(100, (x / d) * 100))}%`;
      const mi = $(".vov-mark-intro"), mc = $(".vov-mark-credits");
      if (mi) mi.hidden = true;
      if (mc) mc.hidden = true;
      if (mi && marks.intro_start >= 0 && marks.intro_end > marks.intro_start) { mi.style.left = pct(marks.intro_start); mi.style.width = `calc(${pct(marks.intro_end)} - ${pct(marks.intro_start)})`; mi.hidden = false; }
      if (mc && marks.credits > 0) { mc.style.left = pct(marks.credits); mc.style.width = `calc(100% - ${pct(marks.credits)})`; mc.hidden = false; }
    };
    v.addEventListener("loadedmetadata", () => {
      const out = $("[data-vlen]");
      if (!out || !(v.duration > 0) || !isFinite(v.duration)) return;
      const mins = Math.round(v.duration / 60), h = Math.floor(mins / 60);
      out.textContent = h ? T("%s h %s min", h, mins % 60) : T("%s min", Math.max(1, mins));
      out.hidden = false;
    });
    v.addEventListener("loadedmetadata", paintMarks);
    v.addEventListener("durationchange", paintMarks);
    {
      const [, entryId, fileIdx] = (vp.dataset.key || "").split("-");
      let tries = 0;
      const ask = () => fetch(`/play/${entryId}/intro?f=${fileIdx}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)).then((j) => {
        if (!j) return;
        if (j.found) { marks = j; paintMarks(); vp.gtIntroMarks = j; }
        else if (j.pending && ++tries < 120) setTimeout(ask, tries < 12 ? 5000 : 15000); // the season is being listened to (a long season takes minutes)
        else if (j.error && !sessionStorage.getItem("gt-intro-err")) { sessionStorage.setItem("gt-intro-err", "1"); window.gtToast?.(j.error); }
      }).catch(() => {});
      if (entryId) ask();
    }
    // ---- the player's own controls, drawn over the picture (Apple TV / Netflix style) ----
    {
      const ov = $("#vOv"), stage = $("#vStage");
      if (ov && stage) {
        const seek = $("#vSeek"), done = $(".vov-done", ov), buf = $(".vov-buf", ov), knob = $(".vov-knob", ov), tip = $(".vov-tip", ov);
        const cur = $("#vCur"), left = $("#vLeft"), vol = $("#vVol"), volPct = $("#vVolPct"), speedBtn = $(".vov-speed", ov), list = $("#vOvList"), panel = $("#vPanel");
        // the settings panel inside the player (works in fullscreen too)
        const openPanel = (tab) => {
          if (!panel) return;
          if (!panel.hidden && (!tab || panel.dataset.tab === tab)) { panel.hidden = true; return; }
          tab = tab || panel.dataset.tab || "subs";
          panel.dataset.tab = tab;
          $$("[data-vp]", panel).forEach((b) => b.classList.toggle("on", b.dataset.vp === tab));
          $$("[data-vp-pane]", panel).forEach((p) => { p.hidden = p.dataset.vpPane !== tab; });
          panel.hidden = false;
          if (list) list.hidden = true;
          stage.classList.add("awake");
        };
        window.gtPlayerPanel = openPanel;
        // resting on the subtitles or settings button opens its panel; it closes
        // again when the mouse leaves both, unless it was clicked or used
        // (after a short rest, so passing over the buttons doesn't pop it open)
        let hoverClose = 0, hoverWait = 0;
        const hoverOpen = (tab) => {
          clearTimeout(hoverClose); clearTimeout(hoverWait);
          if (!panel || (!panel.hidden && !panel.dataset.hover)) return;
          if (!panel.hidden && panel.dataset.tab === tab) return;
          hoverWait = setTimeout(() => {
            if (!panel.hidden && !panel.dataset.hover) return;
            openPanel(tab); panel.dataset.hover = "1";
          }, panel.hidden ? 400 : 150);
        };
        const hoverLeave = () => {
          clearTimeout(hoverClose); clearTimeout(hoverWait);
          if (panel?.dataset.hover) hoverClose = setTimeout(() => { if (panel.dataset.hover) { panel.hidden = true; delete panel.dataset.hover; } }, 450);
        };
        const pin = () => { if (panel) delete panel.dataset.hover; clearTimeout(hoverClose); clearTimeout(hoverWait); };
        [["cc", "subs"], ["settings", ""]].forEach(([k, tab]) => {
          const b = ov.querySelector(`[data-v="${k}"]`);
          if (!b) return;
          b.addEventListener("mouseenter", () => hoverOpen(tab || (panel?.dataset.tab && panel.dataset.tab !== "subs" ? panel.dataset.tab : "pic")));
          b.addEventListener("mouseleave", hoverLeave);
        });
        panel?.addEventListener("mouseenter", () => clearTimeout(hoverClose));
        panel?.addEventListener("mouseleave", hoverLeave);
        panel?.addEventListener("pointerdown", pin);
        panel?.addEventListener("focusin", pin);
        panel?.addEventListener("click", (e) => {
          e.stopPropagation();
          const b = e.target.closest("[data-vp]");
          if (b) openPanel(b.dataset.vp);
          else if (e.target.closest("[data-vp-close]")) panel.hidden = true;
        });
        panel?.addEventListener("keydown", (e) => { if (e.key === "Escape") { e.stopPropagation(); panel.hidden = true; } });
        const fmtT = (t) => { t = Math.max(0, Math.floor(t || 0)); const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60, x = t % 60; return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(x).padStart(2, "0"); };
        // every stretch that is loaded, where it is: after a jump there can be
        // several, and the last of them may lie behind the one playing
        const paintBuf = () => {
          const d = v.duration;
          if (!d || !isFinite(d)) return;
          const st = [];
          try { for (let i = 0; i < v.buffered.length; i++) { const a = v.buffered.start(i) / d * 100, b = Math.max(a + 0.4, v.buffered.end(i) / d * 100); st.push(`transparent ${a}%, var(--buf) ${a}%, var(--buf) ${b}%, transparent ${b}%`); } } catch (e) { /* not yet */ }
          buf.style.background = st.length ? `linear-gradient(90deg, ${st.join(", ")})` : "none";
        };
        const paintTime = () => {
          const d = v.duration || 0, p = d ? v.currentTime / d : 0;
          done.style.width = knob.style.left = (p * 100) + "%";
          cur.textContent = fmtT(v.currentTime);
          if (left) { left.textContent = "−" + fmtT(d - v.currentTime); left.title = T("Time left of %s", fmtT(d)); }
          seek.setAttribute("aria-valuenow", Math.round(p * 100));
          paintBuf();
        };
        ["timeupdate", "durationchange", "progress", "seeking", "seeked"].forEach((ev) => v.addEventListener(ev, paintTime));
        // "progress" stops coming once the browser has loaded enough for now
        ["loadeddata", "canplay", "canplaythrough", "suspend", "stalled"].forEach((ev) => v.addEventListener(ev, paintBuf));
        const paintPlay = () => { stage.classList.toggle("paused", v.paused); };
        ["play", "pause", "ended"].forEach((ev) => v.addEventListener(ev, () => { paintPlay(); wake(); }));
        v.addEventListener("waiting", () => stage.classList.add("buffering"));
        ["playing", "canplay", "seeked"].forEach((ev) => v.addEventListener(ev, () => stage.classList.remove("buffering")));
        // A damaged part of a file (broken frames or sound) makes browsers stop
        // there for good: the picture freezes and it "buffers" forever, even
        // after pausing or seeking back. Step over it instead: when the time
        // hasn't moved for 3 s although the data after it has already arrived,
        // or the browser gives up with a decode error, jump a little further on
        // (2 s, then 4, then 8) and say so. A slow network (nothing buffered
        // ahead yet) is only waited for.
        {
          let lastT = -1, still = 0, hop = 2, skips = 0, hopAt = -1;
          const fmtS = (t) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, "0")}`;
          const ahead = () => { try { for (let i = 0; i < v.buffered.length; i++) if (v.buffered.start(i) <= v.currentTime + 0.1 && v.buffered.end(i) > v.currentTime + 1) return true; } catch (e) {} return false; };
          const skipFrom = (t, reload) => {
            if (skips >= 12 || !isFinite(v.duration) || t + hop >= v.duration - 0.5) return;
            if (Math.abs(t - hopAt) > 20) hop = 2; // a new damaged spot starts small again
            const to = Math.min(v.duration - 0.5, t + hop); hopAt = t; hop = Math.min(hop * 2, 16); skips++;
            const go = () => { v.currentTime = to; v.play().catch(() => {}); };
            if (reload && window.gtQuality?.converted()) return; // (its player asks again by itself)
            if (reload) { const src = v.currentSrc || v.src; v.addEventListener("loadedmetadata", go, { once: true }); v.src = src; v.load(); } else go();
            flash(0, T("Skipped a damaged part of the file (%s to %s)", fmtS(t), fmtS(to)));
            // logged, and a notification says the file may be corrupted
            const pg = document.querySelector(".player-page"), csrf = document.body.dataset.csrf || "";
            if (pg?.dataset.entry && pg.dataset.fileRel) fetch("/play/damaged", { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf },
              body: new URLSearchParams({ csrf, entry: pg.dataset.entry, file: pg.dataset.fileRel, f: new URLSearchParams(location.search).get("f") || "0", at: String(t), to: String(to) }) }).catch(() => {});
          };
          every(() => {
            if (v.paused || v.ended || v.seeking || document.hidden) { lastT = v.currentTime; still = 0; return; }
            if (Math.abs(v.currentTime - lastT) > 0.05) { lastT = v.currentTime; still = 0; return; }
            still++;
            if (still >= 3 && ahead()) { still = 0; skipFrom(v.currentTime, false); }
          }, 1000);
          v.addEventListener("error", () => { const e = v.error; if (e && e.code === 3) skipFrom(lastT >= 0 ? lastT : v.currentTime, true); });
        }
        // changing the volume shows the percentage next to the slider for a few seconds
        let volT = 0, volReady = false;
        setTimeout(() => { volReady = true; }, 1200); // not for the saved volume set at the start
        const paintVol = () => {
          const lv = window.gtVideoBoost ? window.gtVideoBoost.level() : (v.muted ? 0 : v.volume);
          vol.value = lv; stage.dataset.vol = lv === 0 ? "0" : lv < 0.5 ? "1" : "2";
          stage.classList.toggle("boosted", lv > 1);
          if (!volPct || !volReady) return;
          volPct.textContent = isMuted() ? T("Muted") : Math.round(lv * 100) + "%";
          volPct.hidden = false; stage.classList.add("vol-shown");
          if (document.activeElement === vol || stage.matches(":hover")) wake(); else flash(0, isMuted() ? T("Muted") : T("Volume %s%%", Math.round(lv * 100)));
          clearTimeout(volT); volT = setTimeout(() => { volPct.hidden = true; stage.classList.remove("vol-shown"); }, 2500);
        };
        v.addEventListener("volumechange", paintVol);
        // the wheel over the volume turns it up and down instead of scrolling the
        // page: 5% a notch (a touchpad's small steps add up), resting at 100%
        let wheelSum = 0;
        vol.closest(".vov-vol")?.addEventListener("wheel", (e) => {
          if (e.ctrlKey || !e.deltaY) return;
          e.preventDefault(); e.stopPropagation(); wake();
          const px = -e.deltaY * (e.deltaMode ? 33 : 1);
          if (px * wheelSum < 0) wheelSum = 0;
          wheelSum += Math.max(-100, Math.min(100, px)) / 2000;
          const d = Math.trunc(wheelSum * 100) / 100;
          if (!d) return;
          wheelSum -= d;
          const now = window.gtVideoBoost.level();
          let to = Math.max(0, now + d);
          // past 100% needs a click or key press first: the browser keeps the boosted sound silent until then
          if (to > 1 && (now < 0.995 || (navigator.userActivation && !navigator.userActivation.hasBeenActive))) to = 1;
          window.gtVideoBoost.set(to);
        }, { passive: false });
        vol.addEventListener("input", () => { if (window.gtVideoBoost) window.gtVideoBoost.set(parseFloat(vol.value)); else { v.volume = Math.min(1, parseFloat(vol.value)); v.muted = v.volume === 0; } });
        const paintSpeed = () => { if (!window.gtInParty) speedBtn.textContent = (v.playbackRate || 1) + "×"; };
        v.addEventListener("ratechange", paintSpeed);
        // the controls fade away while the video plays and the mouse rests
        let idle = 0;
        // 2 seconds without moving the mouse in fullscreen, 5 in the window.
        // A control you clicked keeps the focus, so only keyboard focus (Tab)
        // and an open panel or episode list keep them up.
        // Only focus that came by Tab counts: a slider clicked earlier turns
        // :focus-visible once any key is pressed (the arrows for volume or
        // seeking), which would otherwise keep the controls up for good.
        let tabbed = false;
        onDoc("keydown", (e) => { if (e.key === "Tab") tabbed = true; }, true);
        onDoc("pointerdown", () => { tabbed = false; }, true);
        const keyFocus = () => { const a = document.activeElement; return tabbed && !!a && ov.contains(a) && a.matches(":focus-visible") && !a.matches("button"); };
        const wake = () => {
          stage.classList.add("awake"); clearTimeout(idle);
          idle = setTimeout(() => { if (!v.paused && !keyFocus() && list?.hidden !== false && panel?.hidden !== false) stage.classList.remove("awake"); }, document.fullscreenElement ? 2000 : 5000);
        };
        ["mousemove", "touchstart", "focusin"].forEach((ev) => stage.addEventListener(ev, wake, { passive: true }));
        // paused with no mouse movement for 10 seconds: the controls fade and
        // the title shows on the middle left (any movement brings them back)
        let pausedIdle = 0;
        const armPaused = () => {
          clearTimeout(pausedIdle);
          stage.classList.remove("paused-idle");
          if (v.paused && !v.ended) pausedIdle = setTimeout(() => { if (v.paused && panel?.hidden !== false && list?.hidden !== false) { stage.classList.add("paused-idle"); stage.classList.remove("awake"); } }, 10000);
        };
        ["mousemove", "touchstart", "focusin"].forEach((ev) => stage.addEventListener(ev, armPaused, { passive: true }));
        // the paused card's description gets as many lines as the picture has room
        // for (cut with … only then); a short picture drops the small cover first
        {
          const card = $(".vov-paused", stage), desc = card && $("p", card);
          const fit = () => {
            if (!card || !desc || !stage.classList.contains("paused-idle")) return;
            card.classList.remove("no-cover"); desc.style.setProperty("--vp-lines", "99");
            const lh = parseFloat(getComputedStyle(desc).lineHeight) || 20, room = stage.clientHeight - 56;
            let lines = Math.floor((room - (card.scrollHeight - desc.offsetHeight)) / lh);
            if (lines < 4 && $(".vp-cover", card)) { card.classList.add("no-cover"); lines = Math.floor((room - (card.scrollHeight - desc.offsetHeight)) / lh); }
            desc.style.setProperty("--vp-lines", String(Math.max(2, Math.min(lines, 14))));
          };
          new MutationObserver(fit).observe(stage, { attributes: true, attributeFilter: ["class"] });
          onWin("resize", fit);
        }
        onDoc("keydown", (e) => { if (!/^(ArrowLeft|ArrowRight|ArrowUp|ArrowDown|j|l|J|L)$/.test(e.key)) armPaused(); });
        ["pause", "play", "seeked"].forEach((ev) => v.addEventListener(ev, armPaused));
        // the keys that only step through the video show their own small badge
        onDoc("keydown", (e) => { if (!/^(ArrowLeft|ArrowRight|ArrowUp|ArrowDown|j|l|J|L|\[|\])$/.test(e.key)) wake(); });
        stage.addEventListener("mouseleave", () => { if (!v.paused && panel?.hidden !== false) { clearTimeout(idle); idle = setTimeout(() => stage.classList.remove("awake"), 600); } });
        // paused: holding the mouse button down on the picture hides everything
        // (controls, subtitles' box, skip buttons), so the still frame can be
        // seen or captured whole; letting go brings it back and doesn't play
        let holdT = 0, held = false;
        ov.addEventListener("pointerdown", (e) => {
          if (e.button !== 0 || !v.paused || e.target.closest(".vov-bottom, .vov-list, .vov-btn, .vov-panel, .vov-skip, a")) return;
          held = false;
          holdT = setTimeout(() => { held = true; stage.classList.add("clean"); }, 300);
        });
        const letGo = () => { clearTimeout(holdT); stage.classList.remove("clean"); };
        ["pointerup", "pointercancel", "pointerleave"].forEach((ev) => ov.addEventListener(ev, letGo));
        ov.addEventListener("click", (e) => { if (held) { held = false; e.stopImmediatePropagation(); } }, true);
        // clicking the picture plays / pauses (the buttons and the bar do their own thing)
        ov.addEventListener("click", (e) => {
          if (e.target.closest(".vov-bottom, .vov-list, .vov-btn, .vov-panel, .vov-skip, a")) return;
          if (list && !list.hidden) { list.hidden = true; return; }
          if (panel && !panel.hidden) { panel.hidden = true; return; }
          v.paused ? v.play() : v.pause();
        });
        ov.addEventListener("dblclick", (e) => { if (!e.target.closest(".vov-bottom, .vov-list, .vov-panel, .vov-skip")) { e.preventDefault(); videoFull().catch(() => {}); } });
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
        fitRow(ov.querySelector(".vov-row"));
        const act = {
          play: () => (v.paused ? v.play() : v.pause()),
          back: () => { v.currentTime = Math.max(0, v.currentTime - 10); },
          fwd: () => { v.currentTime = Math.min(v.duration || 1e9, v.currentTime + 10); },
          mute: () => { setMuted(!isMuted()); if (!isMuted() && v.volume === 0) v.volume = 0.5; },
          cc: () => { if (panel?.dataset.hover && panel.dataset.tab === "subs") { pin(); return; } pin(); openPanel("subs"); },
          settings: () => { if (panel?.dataset.hover && panel.dataset.tab !== "subs") { pin(); return; } pin(); openPanel(panel?.dataset.tab && panel.dataset.tab !== "subs" ? panel.dataset.tab : "pic"); },
          cycleSubs: () => { const tt = Array.from(v.textTracks); if (!tt.length) { toast(T("No subtitles for this file — load one under the video")); return; } const on = tt.findIndex((t) => t.mode === "showing"); const nx = (on + 1) % (tt.length + 1); tt.forEach((t, i) => (t.mode = i === nx ? "showing" : "disabled")); fillSubs(); savePick(); toast(nx < tt.length ? T("Subtitles: %s", tt[nx].label || tt[nx].language || "on") : T("Subtitles off")); },
          speed: () => toggleSpeedPop(),
          rate: () => toggleRatePop(),
          info: () => cycleInfo(),
          pip: () => { if (document.pictureInPictureElement) document.exitPictureInPicture(); else v.requestPictureInPicture?.(); },
          full: () => videoFull().catch(() => toast(T("Fullscreen isn't available here"))),
          list: () => { if (panel) panel.hidden = true; if (list) { list.hidden = !list.hidden; if (!list.hidden) list.querySelector("li.on a, a")?.focus(); } },
        };
        ov.querySelectorAll("[data-v]").forEach((b) => b.addEventListener("click", (e) => { e.stopPropagation(); act[b.dataset.v]?.(); wake(); }));
        // the seek bar: click or drag; hovering shows the time
        const at = (e) => { const r = seek.getBoundingClientRect(); return Math.min(1, Math.max(0, ((e.touches ? e.touches[0].clientX : e.clientX) - r.left) / r.width)); };
        let drag = false;
        const go = (e) => { if (v.duration) { v.currentTime = at(e) * v.duration; paintTime(); } };
        seek.addEventListener("pointerdown", (e) => { if (e.button !== 0) return; // right-click edits the intro and credits times
          drag = true; seek.setPointerCapture(e.pointerId); stage.classList.add("seeking"); go(e); });
        // hovering the bar shows a small picture of that moment: a second,
        // silent copy of the video jumps there and its frame is drawn. Frames
        // are kept, so going back over the same part is instant.
        const tipT = $(".vov-tipt", tip), thumb = $(".vov-thumb", tip);
        const shots = new Map();
        let probe = null, want = -1, busyProbe = false, probeDead = false, tipP = 0;
        const step = () => Math.max(1, Math.round((v.duration || 0) / 300));
        const slot = (t) => Math.round(t / step()) * step();
        const drawShot = (src) => {
          if (!thumb || !src) return;
          const g = thumb.getContext("2d");
          g.imageSmoothingEnabled = true;
          g.drawImage(src, 0, 0, thumb.width, thumb.height);
          thumb.hidden = false; tip.classList.add("has-thumb"); tip.classList.remove("thumb-wait");
        };
        // while the picture for that moment loads: the nearest one already
        // taken, softly blurred, under a loading ring (a dark box and the
        // ring when there's none yet), so it never looks stuck
        let spin = null;
        const drawWait = (t) => {
          if (!thumb) return;
          let best = null, gap = Infinity;
          for (const [k, c] of shots) { const d = Math.abs(k - t); if (d < gap) { gap = d; best = c; } }
          const g = thumb.getContext("2d");
          if (best) { g.imageSmoothingEnabled = true; g.drawImage(best, 0, 0, thumb.width, thumb.height); }
          else { g.fillStyle = "#111318"; g.fillRect(0, 0, thumb.width, thumb.height); }
          thumb.hidden = false; tip.classList.add("has-thumb", "thumb-wait");
          if (!spin) { spin = document.createElement("span"); spin.className = "vov-thumb-spin"; spin.setAttribute("aria-hidden", "true"); tip.append(spin); }
          spin.style.top = (thumb.offsetTop + thumb.offsetHeight / 2) + "px";
        };
        life.addEventListener("abort", () => { probe?.remove(); probe = null; });
        // scrubbing previews made ahead of time (strips of small pictures, see
        // strips.go): used once they're there; asked for again while they're made
        let strip = null;
        const sheets = new Map();
        const loadStrips = (tries) => {
          const base = (() => { try { return new URL(fileURL(), location.href).pathname.replace(/\/$/, ""); } catch (e) { return ""; } })();
          if (!/^\/media\/\d+\/\d+$/.test(base)) return;
          fetch(base + "/strips", { signal: life, credentials: "same-origin" }).then(async (r) => {
            if (r.status === 202) { if (tries < 20) setTimeout(() => !life.aborted && loadStrips(tries + 1), 15000); return; }
            if (!r.ok) return;
            const j = await r.json();
            if (j && j.sheets > 0) strip = j;
          }).catch(() => {});
        };
        const sheetImg = (i) => {
          if (!sheets.has(i)) { const im = new Image(); im.decoding = "async"; im.src = strip.base + i; sheets.set(i, im); }
          return sheets.get(i);
        };
        const drawStrip = (t) => {
          if (!strip || !thumb) return false;
          const per = strip.cols * strip.rows, k = Math.max(0, Math.round(t / strip.interval));
          const sheet = Math.min(strip.sheets, Math.floor(k / per) + 1), cell = Math.min(k - (sheet - 1) * per, per - 1);
          const im = sheetImg(sheet);
          if (!im.complete || !im.naturalWidth) { im.addEventListener("load", () => { if (!tip.hidden) drawStrip(tipP * (v.duration || 0)); }, { once: true }); return false; }
          const tw = im.naturalWidth / strip.cols, th = im.naturalHeight / strip.rows;
          const g = thumb.getContext("2d");
          g.imageSmoothingEnabled = true;
          g.drawImage(im, (cell % strip.cols) * tw, Math.floor(cell / strip.cols) * th, tw, th, 0, 0, thumb.width, thumb.height);
          thumb.hidden = false; tip.classList.add("has-thumb"); tip.classList.remove("thumb-wait");
          return true;
        };
        if (v.readyState > 0) loadStrips(0); else v.addEventListener("loadedmetadata", () => loadStrips(0), { once: true, signal: life });
        const nextProbe = () => {
          if (busyProbe || want < 0 || probeDead) return;
          if (shots.has(want)) { drawShot(shots.get(want)); return; }
          if (!probe) {
            probe = document.createElement("video");
            probe.muted = true; probe.preload = "auto"; probe.playsInline = true;
            // kept in the page (invisible): a video outside it isn't always given a
            // decoded frame, and the picture drawn from it came out black
            probe.setAttribute("aria-hidden", "true"); probe.tabIndex = -1;
            probe.style.cssText = "position:fixed;left:0;top:0;width:2px;height:2px;opacity:0;pointer-events:none;z-index:-1";
            document.body.append(probe);
            probe.src = fileURL();
            probe.addEventListener("error", () => { probeDead = true; });
            // a frame that's (almost) all black is tried again a little later and
            // a hair further on; only a real picture is kept for that spot
            const dark = (c) => {
              try {
                const d = c.getContext("2d").getImageData(0, 0, c.width, c.height).data;
                const stepPx = Math.max(4, Math.floor(d.length / 4 / 64)) * 4;
                for (let i = 0; i < d.length; i += stepPx) if (d[i] + d[i + 1] + d[i + 2] > 36) return false;
                return true;
              } catch (e) { return false; }
            };
            const capture = () => {
              const at = +probe.dataset.at, tries = +(probe.dataset.tries || 0);
              try {
                const c = document.createElement("canvas");
                c.width = thumb.width; c.height = thumb.height;
                c.getContext("2d").drawImage(probe, 0, 0, c.width, c.height);
                if (dark(c) && tries < 2) {
                  probe.dataset.tries = String(tries + 1);
                  probe.currentTime = Math.min(at + 0.25 * (tries + 1), (probe.duration || at + 1) - 0.1);
                  return; // seeked comes again
                }
                busyProbe = false; probe.dataset.tries = "0";
                if (!dark(c)) {
                  shots.set(at, c);
                  if (shots.size > 400) shots.delete(shots.keys().next().value);
                }
                if (at === want && !tip.hidden) drawShot(c);
              } catch (err) { busyProbe = false; probeDead = true; }
              nextProbe();
            };
            probe.addEventListener("seeked", () => {
              // draw once the frame is really there (not just the seek reported)
              let done = false;
              const once = () => { if (!done) { done = true; capture(); } };
              if (probe.requestVideoFrameCallback) probe.requestVideoFrameCallback(once);
              setTimeout(once, 180);
            });
          }
          if (probe.readyState < 1) { probe.addEventListener("loadedmetadata", nextProbe, { once: true }); return; }
          busyProbe = true; probe.dataset.at = String(want); probe.dataset.tries = "0";
          probe.currentTime = Math.min(want, (probe.duration || want) - 0.1);
        };
        const fitThumb = () => {
          if (!thumb || !v.videoWidth) return;
          const w = document.fullscreenElement ? 256 : 192;
          const h = Math.round(w * v.videoHeight / v.videoWidth);
          if (thumb.width !== w || thumb.height !== h) { thumb.width = w; thumb.height = h; shots.clear(); }
        };
        v.addEventListener("loadedmetadata", fitThumb);
        onDoc("fullscreenchange", fitThumb);
        const placeTip = () => {
          const r = seek.getBoundingClientRect(), half = tip.offsetWidth / 2;
          tip.style.left = Math.min(r.width - half, Math.max(half, tipP * r.width)) + "px";
        };
        seek.addEventListener("pointermove", (e) => {
          if (v.duration) {
            tipP = at(e); tip.hidden = false;
            // over the highlighted intro, credits or looped part: say so
            {
              const t = tipP * v.duration, m = vp.gtIntroMarks, ab = vp.gtLoop;
              const what = ab && ab.b > ab.a && t >= ab.a && t <= ab.b ? T("Loop")
                : m && m.intro_start >= 0 && m.intro_end > m.intro_start && t >= m.intro_start && t < m.intro_end ? T("Detected intro")
                : m && m.credits > 0 && t >= m.credits ? T("Detected credits") : "";
              { const ch = what ? "" : vp.gtChapterAt?.(t); tipT.textContent = fmtT(t) + (what ? ` (${what})` : ch ? ` ${ch}` : ""); }
              tip.classList.toggle("has-what", !!what);
            }
            fitThumb();
            want = slot(tipP * v.duration);
            if (drawStrip(tipP * v.duration)) { /* a picture from the strips made ahead */ }
            else if (shots.has(want)) drawShot(shots.get(want)); else { drawWait(want); nextProbe(); }
            placeTip();
          }
          if (drag) go(e);
        });
        seek.addEventListener("pointerup", () => { drag = false; stage.classList.remove("seeking"); });
        // right-click the bar (the highlighted intro or credits) to type their times
        seek.addEventListener("contextmenu", (e) => {
          if (!v.duration) return;
          e.preventDefault();
          const t = at(e) * v.duration, m = marks || {};
          const onCredits = m.credits > 0 && t >= m.credits;
          $("#vMarkPop")?.remove();
          const fmtIn = (x) => (x >= 0 ? fmtT(x) : "");
          const pop = document.createElement("form");
          pop.id = "vMarkPop"; pop.className = "vov-markpop"; pop.setAttribute("role", "dialog"); pop.setAttribute("aria-label", T("Intro and credits times"));
          pop.innerHTML = `<b>${TH("Intro and credits")}</b>
            <label>${TH("Intro starts")} <span class="vmp-in"><input name="intro_start" inputmode="decimal" placeholder="0:00" autocomplete="off"><button type="button" data-now="intro_start" title="${TH("Use the current time")}">${TH("Now")}</button></span></label>
            <label>${TH("Intro ends")} <span class="vmp-in"><input name="intro_end" inputmode="decimal" placeholder="1:30" autocomplete="off"><button type="button" data-now="intro_end" title="${TH("Use the current time")}">${TH("Now")}</button></span></label>
            <label>${TH("Credits start")} <span class="vmp-in"><input name="credits" inputmode="decimal" placeholder="22:40" autocomplete="off"><button type="button" data-now="credits" title="${TH("Use the current time")}">${TH("Now")}</button></span></label>
            <p class="vmp-note">${TH("Like 1:30 or 90. Empty a box to clear it. Times you type are kept and not looked for again.")}</p>
            <div class="vmp-acts"><button type="button" data-x>${TH("Cancel")}</button><button type="submit" class="on">${TH("Save")}</button></div>`;
          pop.intro_start.value = fmtIn(m.intro_start); pop.intro_end.value = fmtIn(m.intro_end); pop.credits.value = fmtIn(m.credits);
          ov.append(pop);
          (onCredits ? pop.credits : pop.intro_start).focus();
          const close = () => pop.remove();
          pop.addEventListener("click", (ev) => {
            const b = ev.target.closest("[data-now]");
            if (b) pop[b.dataset.now].value = fmtT(v.currentTime);
            if (ev.target.closest("[data-x]")) close();
          });
          pop.addEventListener("keydown", (ev) => { ev.stopPropagation(); if (ev.key === "Escape") close(); });
          pop.addEventListener("submit", async (ev) => {
            ev.preventDefault();
            const [, entryId, fileIdx] = (vp.dataset.key || "").split("-");
            const val = (x) => x.value.trim() || "-";
            try {
              const j = await post(`/play/${entryId}/intro`, { f: fileIdx, intro_start: val(pop.intro_start), intro_end: val(pop.intro_end), credits: val(pop.credits) });
              marks = j; vp.gtIntroMarks = j; paintMarks(); close(); toast(T("Intro and credits saved"));
            } catch (err) { toast(err.message); }
          });
        });
        seek.addEventListener("pointerleave", () => { tip.hidden = true; want = -1; });
        seek.addEventListener("keydown", (e) => {
          if (e.key === "ArrowLeft" || e.key === "ArrowRight") { e.preventDefault(); e.stopPropagation(); const d = e.key === "ArrowLeft" ? -5 : 5; v.currentTime = Math.max(0, v.currentTime + d); flash(d); }
        });
        // ---- the speed panel (a dial and the usual speeds) ----
        const spPop = $("#vSpeedPop"), dial = $("#vSpeedDial"), spOut = $("#vSpeedOut");
        const paintDial = () => {
          if (!dial) return;
          const r = v.playbackRate || 1;
          dial.value = String(r); spOut.textContent = r + "×";
          dial.style.setProperty("--p", ((r - 0.25) / 2.75 * 100) + "%");
          $$("[data-speed]", spPop).forEach((b) => b.classList.toggle("on", parseFloat(b.dataset.speed) === r));
        };
        const toggleSpeedPop = (show) => {
          if (!spPop) return;
          spPop.hidden = show === undefined ? !spPop.hidden : !show;
          stage.classList.toggle("speed-open", !spPop.hidden);
          if (!spPop.hidden) { if (panel) panel.hidden = true; if (list) list.hidden = true; if ($("#vRatePop")) $("#vRatePop").hidden = true; paintDial(); dial.focus(); }
        };
        dial?.addEventListener("input", () => { window.gtSetSpeed(parseFloat(dial.value)); });
        spPop?.addEventListener("click", (e) => { e.stopPropagation(); const b = e.target.closest("[data-speed]"); if (b) window.gtSetSpeed(parseFloat(b.dataset.speed)); });
        spPop?.addEventListener("keydown", (e) => { if (e.key === "Escape") { e.stopPropagation(); toggleSpeedPop(false); } else e.stopPropagation(); });
        v.addEventListener("ratechange", paintDial);
        // ---- rate this episode ----
        const rtPop = $("#vRatePop"), rtDial = $("#vRateDial"), rtBtn = ov.querySelector("[data-v=rate]");
        const toggleRatePop = (show) => {
          if (!rtPop) return;
          rtPop.hidden = show === undefined ? !rtPop.hidden : !show;
          stage.classList.toggle("speed-open", !rtPop.hidden);
          if (!rtPop.hidden) { if (panel) panel.hidden = true; if (list) list.hidden = true; if (spPop) spPop.hidden = true; rtDial.focus(); }
        };
        if (rtPop) {
          const max = parseFloat(rtDial.max) || 10;
          const paintRate = () => {
            const n = parseFloat(rtDial.value) || 0;
            $("#vRateOut").textContent = n || "–"; $("#vRateOn").textContent = n || ""; rtBtn?.classList.toggle("has", n > 0);
            rtDial.style.setProperty("--p", (n / max) * 100 + "%");
            $$("[data-rate]", rtPop).forEach((b) => b.classList.toggle("on", n > 0 && parseFloat(b.dataset.rate) === n));
          };
          let saveT = 0;
          const saveRate = () => { clearTimeout(saveT); const d = { episode: rtPop.dataset.episode, score: parseFloat(rtDial.value) || "" }, id = rtPop.dataset.entry;
            saveT = setTimeout(async () => { try { await post(`/entry/${id}/episode`, d); toast(d.score ? T("Episode %s rated %s", d.episode, d.score) : T("Episode %s: score cleared", d.episode)); } catch (err) { toast(err.message); } }, 500); };
          rtDial.addEventListener("input", () => { paintRate(); saveRate(); });
          rtPop.addEventListener("click", (e) => { e.stopPropagation(); const b = e.target.closest("[data-rate]"); if (b) { rtDial.value = b.dataset.rate; paintRate(); saveRate(); } });
          rtPop.addEventListener("keydown", (e) => { e.stopPropagation(); if (e.key === "Escape") { toggleRatePop(false); rtBtn?.focus(); } });
          onDoc("click", (e) => { if (!rtPop.hidden && !e.target.closest("#vRatePop, [data-v=rate]")) toggleRatePop(false); });
          paintRate();
        }
        onDoc("click", (e) => { if (spPop && !spPop.hidden && !e.target.closest("#vSpeedPop, [data-v=speed]")) { spPop.hidden = true; stage.classList.remove("speed-open"); } });
        // ---- details: off → shown with the controls → kept on screen → off ----
        const info = $("#vInfo"), infoList = $(".vi-list", info);
        let infoMode = "off", fi = null, infoT = 0;
        try { infoMode = localStorage.getItem("gt-vinfo") || "off"; } catch (e) {}
        const kbps = (n) => (n >= 1000 ? (n / 1000).toFixed(n >= 10000 ? 0 : 1) + ` ${T("Mb/s")}` : T("%s kb/s", Math.round(n)));
        const quality = (h, hdr) => (h ? (h >= 2000 ? "4K" : h >= 1400 ? "1440p" : h >= 1000 ? "1080p" : h >= 700 ? "720p" : h >= 560 ? "576p" : h >= 470 ? "480p" : h + "p") : "") + (hdr ? " HDR" : "");
        let fps = 0;
        if (v.requestVideoFrameCallback) {
          let last = null;
          const tick = (now, m) => { if (last && m.presentedFrames > last.f && !v.paused) { const x = (m.presentedFrames - last.f) / ((m.mediaTime - last.t) || 1); if (x > 1 && x < 300) fps = fps ? fps * 0.9 + x * 0.1 : x; } last = { f: m.presentedFrames, t: m.mediaTime }; v.requestVideoFrameCallback(tick); };
          v.requestVideoFrameCallback(tick);
        }
        const paintInfo = () => {
          if (!info || info.hidden) return;
          const p = fi?.probe || {}, rows = [];
          const add = (k, val) => { if (val) rows.push([k, val]); };
          const w = p.width || v.videoWidth, h = p.height || v.videoHeight;
          add(T("File"), fi?.name);
          add(T("Quality"), quality(h, p.hdr));
          add(T("Resolution"), w && h ? `${w} × ${h}` : "");
          add(T("Frame rate"), p.fps ? p.fps + " fps" : fps ? fps.toFixed(2) + " fps" : "");
          add(T("Video"), [p.video_codec, p.pix_fmt].filter(Boolean).join(" · "));
          const total = p.total_kbps || (fi?.size && v.duration ? fi.size * 8 / 1000 / v.duration : 0);
          add(T("Bitrate"), total ? kbps(total) + (p.video_kbps ? ` ${T("(video %s)", kbps(p.video_kbps))}` : "") : "");
          add(T("Audio"), [p.audio_codec, p.channels, p.sample_rate ? (p.sample_rate / 1000) + " kHz" : ""].filter(Boolean).join(" · "));
          add(T("Audio bitrate"), p.audio_kbps ? kbps(p.audio_kbps) : p.audio_codec ? T("not stated by the file") : "");
          add(T("Tracks"), p.audio_tracks > 1 || p.subtitle_tracks ? [p.audio_tracks > 1 ? p.audio_tracks + " audio" : "", p.subtitle_tracks ? p.subtitle_tracks + " subtitle" : ""].filter(Boolean).join(", ") : "");
          add(T("Container"), (p.container || fi?.container_ext || "").toUpperCase());
          add(T("Size"), fi?.size ? (fi.size / 1048576 >= 1024 ? (fi.size / 1073741824).toFixed(2) + " GB" : Math.round(fi.size / 1048576) + " MB") : "");
          add(T("Speed"), (v.playbackRate || 1) + "×");
          try { const q = v.getVideoPlaybackQuality?.(); if (q) add(T("Dropped frames"), `${q.droppedVideoFrames} of ${q.totalVideoFrames}`); } catch (e) {}
          try { if (v.buffered.length) add(T("Buffered ahead"), (() => { for (let i = 0; i < v.buffered.length; i++) if (v.buffered.start(i) <= v.currentTime + 0.1 && v.buffered.end(i) > v.currentTime) return Math.round(v.buffered.end(i) - v.currentTime); return 0; })() + " s"); } catch (e) {}
          if (fi?.probe_error) add(T("Note"), T("Install ffmpeg for codecs and audio bitrate"));
          infoList.textContent = "";
          rows.forEach(([k, val]) => { const dt = document.createElement("dt"), dd = document.createElement("dd"); dt.textContent = k; dd.textContent = val; infoList.append(dt, dd); });
        };
        const setInfo = (mode) => {
          infoMode = mode;
          try { localStorage.setItem("gt-vinfo", mode); } catch (e) {}
          if (!info) return;
          info.hidden = mode === "off"; info.dataset.mode = mode;
          const b = ov.querySelector('[data-v="info"]');
          if (b) { b.classList.toggle("on", mode !== "off"); b.title = mode === "off" ? T("Details: resolution, bitrate, codecs, file (I)") : mode === "auto" ? T("Details show with the controls — click to keep them on screen (I)") : T("Details stay on screen — click to hide them (I)"); }
          clearInterval(infoT);
          if (mode !== "off") {
            if (!fi) { fi = {}; fetch(`/media/${page.dataset.entry}/${key.split("-")[2] || 0}/info`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).then((j) => { fi = j; paintInfo(); }).catch(() => {}); }
            paintInfo(); infoT = every(paintInfo, 1000);
            if (mode === "pinned") toast(T("Details stay on screen until you hide them"));
          }
        };
        const cycleInfo = () => setInfo(infoMode === "off" ? "auto" : infoMode === "auto" ? "pinned" : "off");
        window.gtVideoInfo = () => { cycleInfo(); wake(); };
        $(".vi-x", info)?.addEventListener("click", (e) => { e.stopPropagation(); setInfo("off"); });
        v.addEventListener("loadedmetadata", paintInfo);
        if (infoMode !== "off") setInfo(infoMode);
        // ---- a step with the keys: just "+10" / "−5" in the middle ----
        const fl = $("#vFlash");
        let flT = 0, flSum = 0;
        const flash = (d, text) => {
          if (!fl) return;
          clearTimeout(flT);
          flSum = text ? 0 : (fl.classList.contains("on") && Math.sign(flSum) === Math.sign(d) ? flSum : 0) + d;
          fl.textContent = "";
          if (!text) {
            const ic = document.createElement("span"); ic.className = "vf-ico " + (flSum < 0 ? "back" : "fwd");
            ic.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 5.5 12 12l-7 6.5zM12.5 5.5 19.5 12l-7 6.5z" fill="currentColor"/></svg>';
            fl.append(ic);
          }
          const t = document.createElement("b"); t.textContent = text || `${flSum > 0 ? "+" : "−"}${Math.abs(flSum)} s`; fl.append(t);
          fl.classList.toggle("back", !text && flSum < 0);
          fl.classList.remove("on"); void fl.offsetWidth; fl.classList.add("on");
          flT = setTimeout(() => { fl.classList.remove("on"); flSum = 0; }, 700);
        };
        window.gtSeekFlash = flash;
        onDoc("fullscreenchange", () => stage.classList.toggle("is-full", !!document.fullscreenElement));
        stage.classList.toggle("is-full", !!document.fullscreenElement);
        paintTime(); paintPlay(); paintVol(); paintSpeed(); wake();
      }
    }
    onDoc("keydown", (e) => { if (e.key.toLowerCase() === "s" && !/INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName)) doSkip(); });
    onDoc("keydown", (e) => {
      if (/INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName)) return;
      const k = e.key.toLowerCase();
      if (k === " " || k === "k") { e.preventDefault(); v.paused ? v.play() : v.pause(); }
      // arrows: 5 seconds; J and L: 10 seconds
      else if (k === "arrowright" || k === "l") { e.preventDefault(); const d = k === "l" ? 10 : 5; v.currentTime = Math.min(v.duration || 1e9, v.currentTime + d); window.gtSeekFlash?.(d); }
      else if (k === "arrowleft" || k === "j") { e.preventDefault(); const d = k === "j" ? 10 : 5; v.currentTime = Math.max(0, v.currentTime - d); window.gtSeekFlash?.(-d); }
      else if (k === "arrowup") { e.preventDefault(); v.muted = false; window.gtVideoBoost ? window.gtVideoBoost.set(window.gtVideoBoost.level() + 0.05) : (v.volume = Math.min(1, Math.round((v.volume + 0.05) * 100) / 100)); }
      else if (k === "arrowdown") { e.preventDefault(); window.gtVideoBoost ? window.gtVideoBoost.set(Math.max(0, window.gtVideoBoost.level() - 0.05)) : (v.volume = Math.max(0, Math.round((v.volume - 0.05) * 100) / 100)); }
      else if (k === "i") { e.preventDefault(); window.gtVideoInfo?.(); }
      else if (k === "f") { e.preventDefault(); videoFull(); }
      else if (k === "m") setMuted(!isMuted());
      else if (k === "s") { window.gtPlayerPanel?.("subs"); }
      else if (k === "t") theater();
      else if (k === "c") { const tt = Array.from(v.textTracks); const on = tt.findIndex((t) => t.mode === "showing"); tt.forEach((t, i) => (t.mode = i === (on + 1) % (tt.length + 1) ? "showing" : "disabled")); fillSubs(); }
      else if (k === "]" || k === "[") { const steps = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3], r = v.playbackRate || 1; const nx = k === "]" ? steps.find((x) => x > r + 0.001) : steps.slice().reverse().find((x) => x < r - 0.001); if (nx) setSpeed(nx); window.gtSeekFlash?.(0, `${v.playbackRate}×`); }
      else if (k === "n") { const n = e.shiftKey ? ($("#vPrev") || $("a[title=Previous]")) : $("#nextLink"); if (n) goPlay(n.href); }
    });
  }
  // mark watched (Admin → Streaming → Counts as watched at, 85% unless changed)
  {
  const pp = $(".player-page");
  const vid = $("#video");
  if (pp && vid) {
    let marked = false;
    const ep = parseInt(pp.dataset.episode, 10) || 0;
    vid.addEventListener("timeupdate", async () => {
      if (marked || !vid.duration || vid.currentTime / vid.duration < (+($("#vplayer")?.dataset.watchedAt) || 85) / 100) return;
      marked = true;
      const prog = parseInt(pp.dataset.progress, 10) || 0;
      try {
        if (ep > prog) { const j = await post(`/entry/${pp.dataset.entry}/quick`, { action: "progress", value: ep }); pp.dataset.progress = String(j.progress); window.gtQuickSync?.(j); toast(T("Marked episode %s as watched", ep)); }
        else if (!ep) { window.gtQuickSync?.(await post(`/entry/${pp.dataset.entry}/quick`, { action: "inc" })); toast(T("Progress +1")); }
      } catch (e) { toast(e.message); }
    });
    vid.addEventListener("ended", () => { const n = $("#nextLink"); if (n) setTimeout(() => goPlay(n.href), 1500); });
  }
  }
  };
  // another file of this title: in place when the player is full screen
  // (a new page can't stay full screen), otherwise as a new page
  const swapPlay = async (url) => {
    const r = await fetch(url, { credentials: "same-origin" });
    if (!r.ok) throw new Error("HTTP " + r.status);
    const doc = new DOMParser().parseFromString(await r.text(), "text/html");
    const oldVp = $("#vplayer"), newVp = doc.getElementById("vplayer"), oldPage = $(".player-page"), newPage = doc.querySelector(".player-page");
    if (!oldVp || !newVp || !oldPage || !newPage || !oldPage.contains(oldVp) || !newPage.contains(newVp)) throw new Error("not a video");
    const ov = $("#video");
    try { ov.pause(); ov.removeAttribute("src"); ov.load(); } catch (e) {}
    const attrs = (to, from) => { for (const a of [...to.attributes]) to.removeAttribute(a.name); for (const a of from.attributes) to.setAttribute(a.name, a.value); };
    // everything around the player box is replaced; the box itself stays (it is what is full screen)
    let o = oldVp, n = newVp;
    while (o !== oldPage) {
      const op = o.parentElement, np = n.parentElement;
      if (!op || !np) throw new Error("layout");
      [...op.childNodes].forEach((c) => { if (c !== o) c.remove(); });
      let before = true;
      for (const c of [...np.childNodes]) {
        if (c === n) { before = false; continue; }
        const k = document.importNode(c, true);
        if (before) op.insertBefore(k, o); else op.append(k);
      }
      attrs(op, np);
      o = op; n = np;
    }
    attrs(oldVp, newVp);
    oldVp.replaceChildren(...[...newVp.childNodes].map((c) => document.importNode(c, true)));
    document.title = doc.title;
    history.pushState({ gtPlay: 1 }, "", url);
    playSwapped = true;
    initQuickbar(true);
    initPlayer();
    document.dispatchEvent(new Event("gt-player"));
  };
  const goPlay = (url) => {
    const full = document.fullscreenElement || document.webkitFullscreenElement;
    if (full && /^\/play\/\d+\?f=\d+(&party=[a-z0-9]+)?$/.test(new URL(url, location.href).pathname + new URL(url, location.href).search)) swapPlay(url).catch(() => { location.href = url; });
    else location.href = url;
  };
  // the player's own Next/Previous links and its episode list, while full screen
  document.addEventListener("click", (e) => {
    const a = e.target.closest?.("#vplayer a[href^='/play/']");
    if (!a || e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    if (!(document.fullscreenElement || document.webkitFullscreenElement)) return;
    e.preventDefault(); goPlay(a.href);
  }, true);
  addEventListener("popstate", () => { if (playSwapped) location.reload(); });
  initPlayer();

  // ---------- entry page: watch order, finish by ----------
  (() => {
    // your order / release order
    document.querySelectorAll("[data-wo-show]").forEach((b) => b.addEventListener("click", () => {
      document.querySelectorAll("[data-wo-show]").forEach((x) => x.classList.toggle("on", x === b));
      document.querySelectorAll(".wo-list").forEach((l) => (l.hidden = l.dataset.wo !== b.dataset.woShow));
    }));
    // make / edit a watch order
    const dlg = $("#woDlg"), raw = $("#woData");
    if (dlg) {
      let d = {}; try { d = JSON.parse(raw?.textContent || "{}") || {}; } catch (e) {}
      const pageD = d;
      const ol = $("#woItems"), find = $("#woFind"), hits = $("#woHits");
      let items = [];
      const draw = () => {
        ol.textContent = "";
        items.forEach((it, i) => {
          const li = document.createElement("li");
          const t = document.createElement("span"); t.className = "clamp1"; t.textContent = it.title; t.title = it.title;
          const btn = (icon, label, fn, off) => { const b = document.createElement("button"); b.type = "button"; b.className = "mini"; b.innerHTML = svgIcon(icon); b.title = label; b.setAttribute("aria-label", label); b.disabled = !!off; b.addEventListener("click", fn); return b; };
          li.append(t,
            btn("arrow-up", T("Earlier"), () => { [items[i - 1], items[i]] = [items[i], items[i - 1]]; draw(); }, i === 0),
            btn("arrow-down", T("Later"), () => { [items[i + 1], items[i]] = [items[i], items[i + 1]]; draw(); }, i === items.length - 1),
            btn("x", T("Take out"), () => { items.splice(i, 1); draw(); }));
          ol.append(li);
        });
        $("#woSave").disabled = items.length < 2;
      };
      const open = (given) => {
        d = given && given.items ? given : pageD;
        items = (d.items || []).map((x) => ({ id: x.ID, title: x.Title }));
        if (!items.length && d.entry) {
          items = [{ id: d.entry, title: d.title }, ...(d.suggest || []).map((x) => ({ id: x.id, title: x.title }))];
        }
        $("#woName").value = d.name || ""; $("#woDelete").hidden = !d.id;
        find.value = ""; hits.textContent = ""; draw(); dlg.showModal();
      };
      document.querySelectorAll("[data-wo-edit]").forEach((b) => b.addEventListener("click", () => open()));
      document.querySelectorAll("[data-wo-open]").forEach((b) => b.addEventListener("click", () => { try { open(JSON.parse(b.dataset.woOpen)); } catch (e) {} }));
      let tm = 0;
      find.addEventListener("input", () => {
        clearTimeout(tm);
        tm = setTimeout(async () => {
          const q = find.value.trim(); hits.textContent = "";
          if (q.length < 2) return;
          const r = await fetch("/find/titles?q=" + encodeURIComponent(q), { credentials: "same-origin" }).then((r) => r.json()).catch(() => []);
          r.filter((h) => !items.some((x) => x.id === h.id)).forEach((h) => {
            const b = document.createElement("button"); b.type = "button";
            const s1 = document.createElement("b"); s1.textContent = h.title;
            const s2 = document.createElement("span"); s2.className = "muted small"; s2.textContent = " " + (h.sub || "");
            b.append(s1, s2);
            b.addEventListener("click", () => { items.push({ id: h.id, title: h.title }); find.value = ""; hits.textContent = ""; draw(); find.focus(); });
            hits.append(b);
          });
        }, 200);
      });
      find.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); hits.querySelector("button")?.click(); } });
      const post = async (extra) => {
        const fd = new FormData();
        fd.append("csrf", document.body.dataset.csrf || ""); fd.append("id", d.id || 0); fd.append("back", location.pathname);
        fd.append("name", $("#woName").value.trim()); fd.append("items", items.map((x) => x.id).join(","));
        if (extra) fd.append(extra, "1");
        const r = await fetch("/watch-orders", { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) { toast(j.error || r.statusText); return; }
        if (location.pathname === "/watch-orders") { location.hash = "mine"; location.reload(); return; }
        location.hash = "watch-order"; location.reload();
      };
      dlg.addEventListener("close", () => { if (dlg.returnValue === "ok" && items.length >= 2) post(); });
      $("#woDelete").addEventListener("click", () => { dlg.close(); post("delete"); });
    }
    // finish by a date: how many a day
    const fb = $("#finishBy"), fd = $("#finishDate"), out = $("#finishOut");
    if (fb && fd && out) {
      const today = new Date(); today.setHours(0, 0, 0, 0);
      const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
      fd.min = iso(new Date(today.getTime() + 864e5));
      fd.addEventListener("input", () => {
        const end = new Date(fd.value + "T00:00:00");
        const days = Math.round((end - today) / 864e5);
        if (!fd.value || isNaN(days) || days < 1) { out.textContent = ""; return; }
        const left = +fb.dataset.left, per = left / days, unit = fb.dataset.unit, mins = +fb.dataset.min;
        let txt = per >= 1 ? `${Math.ceil(per * 10) / 10} ${unit} a day` : `${Math.ceil(per * 7 * 10) / 10} ${unit} a week`;
        if (mins) { const m = Math.round(per * mins); txt += m >= 60 ? ` ${T("(about %s h %s min a day)", Math.floor(m / 60), m % 60)}` : ` ${T("(about %s min a day)", m)}`; }
        out.textContent = T("That's %s.", txt);
      });
    }
  })();

  // ---------- tier list and backlog cleanup ----------
  const postForm = async (url, fields) => {
    const fd = new FormData(); fd.append("csrf", document.body.dataset.csrf || "");
    Object.entries(fields).forEach(([k, v]) => fd.append(k, v));
    const r = await fetch(url, { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.statusText);
    return j;
  };
  (() => {
    const list = $("#tierList"); if (!list) return;
    const drops = () => Array.from(document.querySelectorAll(".tier-drop"));
    const rowOf = (el) => el.closest("[data-tier]");
    const saveRow = (drop) => {
      const tier = rowOf(drop).dataset.tier;
      const ids = Array.from(drop.querySelectorAll(".tier-cover")).map((c) => c.dataset.id);
      // the pool only takes the moved cover off the list (its order is by score)
      return postForm(list.dataset.save || "/tiers", { tier, ids: tier ? ids.join(",") : "" }).catch((e) => toast(e.message));
    };
    const move = (cover, drop, before) => {
      const from = cover.parentElement;
      if (before) drop.insertBefore(cover, before); else drop.append(cover);
      if (!rowOf(drop).dataset.tier) postForm(list.dataset.save || "/tiers", { tier: "", ids: cover.dataset.id }).catch((e) => toast(e.message));
      else saveRow(drop);
      if (from !== drop && rowOf(from).dataset.tier) saveRow(from);
    };
    let dragged = null;
    document.addEventListener("dragstart", (e) => { const c = e.target.closest?.(".tier-cover"); if (!c) return; dragged = c; c.classList.add("dragging"); e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", c.dataset.id); });
    document.addEventListener("dragend", () => { dragged?.classList.remove("dragging"); dragged = null; drops().forEach((d) => d.classList.remove("over")); });
    const beforeAt = (drop, x, y) => Array.from(drop.querySelectorAll(".tier-cover:not(.dragging)")).find((c) => { const r = c.getBoundingClientRect(); return y < r.bottom && (y < r.top || x < r.left + r.width / 2); }) || null;
    drops().forEach((d) => {
      d.addEventListener("dragover", (e) => { if (!dragged) return; e.preventDefault(); d.classList.add("over"); });
      d.addEventListener("dragleave", () => d.classList.remove("over"));
      d.addEventListener("drop", (e) => { if (!dragged) return; e.preventDefault(); d.classList.remove("over"); move(dragged, d, beforeAt(d, e.clientX, e.clientY)); });
    });
    // keyboard: focus a cover, press S A B C D (0 or Delete: off the list)
    document.addEventListener("keydown", (e) => {
      const c = document.activeElement?.closest?.(".tier-cover"); if (!c || e.ctrlKey || e.metaKey || e.altKey) return;
      const k = e.key.toUpperCase();
      const to = k === "0" || k === "DELETE" ? document.querySelector(".tier-pool") : document.querySelector(`.tier-row[data-tier="${k}"] .tier-drop`);
      if (!to) return;
      e.preventDefault(); move(c, to, to.classList.contains("tier-pool") ? to.firstElementChild : null); c.focus();
    });
    // save as a picture (covers come through this server, so the canvas can be saved)
    $("#tierShot")?.addEventListener("click", async () => {
      const rows = Array.from(list.querySelectorAll(".tier-row"));
      const W = 1200, label = 110, cw = 84, ch = 120, gap = 6, per = Math.floor((W - label - gap) / (cw + gap));
      const heights = rows.map((r) => Math.max(1, Math.ceil(r.querySelectorAll(".tier-cover").length / per)) * (ch + gap) + gap);
      const cv = document.createElement("canvas"); cv.width = W; cv.height = heights.reduce((a, b) => a + b, 0) + 40;
      const g = cv.getContext("2d"); const cs = getComputedStyle(document.body);
      g.fillStyle = cs.getPropertyValue("--bg").trim() || "#111"; g.fillRect(0, 0, W, cv.height);
      const load = (src) => new Promise((res) => { const im = new Image(); im.onload = () => res(im); im.onerror = () => res(null); im.src = src; });
      let y = 0;
      for (let i = 0; i < rows.length; i++) {
        const r = rows[i], h = heights[i];
        g.fillStyle = getComputedStyle(r.querySelector(".tier-name")).backgroundColor; g.fillRect(0, y, label, h - 2);
        g.fillStyle = "#111"; g.font = "700 44px system-ui, sans-serif"; g.textAlign = "center"; g.textBaseline = "middle"; g.fillText(r.dataset.tier, label / 2, y + h / 2);
        const covers = Array.from(r.querySelectorAll(".tier-cover"));
        for (let j = 0; j < covers.length; j++) {
          const x = label + gap + (j % per) * (cw + gap), yy = y + gap + Math.floor(j / per) * (ch + gap);
          const src = covers[j].querySelector("img")?.src; const im = src ? await load(src) : null;
          if (im) { const s = Math.max(cw / im.width, ch / im.height), sw = cw / s, sh = ch / s; g.drawImage(im, (im.width - sw) / 2, (im.height - sh) / 2, sw, sh, x, yy, cw, ch); }
          else { g.fillStyle = "#333"; g.fillRect(x, yy, cw, ch); g.fillStyle = "#ddd"; g.font = "12px system-ui"; g.textAlign = "left"; g.fillText((covers[j].title || "").slice(0, 12), x + 4, yy + ch / 2); }
        }
        y += h;
      }
      g.fillStyle = "#888"; g.font = "14px system-ui"; g.textAlign = "right"; g.textBaseline = "middle"; g.fillText("GoTracker", W - 12, cv.height - 20);
      try {
        cv.toBlob((b) => { if (!b) { toast(T("Couldn't make the picture")); return; } const a = document.createElement("a"); a.href = URL.createObjectURL(b); a.download = "tier-list.png"; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 4000); }, "image/png");
      } catch (e) { toast(T("Some covers come straight from other sites, so the picture can't be saved. Turn on the picture cache in Settings.")); }
    });
  })();
  (() => {
    const ul = $("#backlog"); if (!ul) return;
    ul.addEventListener("click", async (e) => {
      const b = e.target.closest("[data-bl]"); if (!b) return;
      const li = b.closest("li"); li.querySelectorAll("button").forEach((x) => (x.disabled = true));
      try {
        await postForm("/backlog", { id: li.dataset.id, act: b.dataset.bl });
        toast({ keep: T("Kept"), remind: T("A reminder in three months"), drop: T("Dropped") }[b.dataset.bl]);
        li.classList.add("gone"); setTimeout(() => li.remove(), window.gtMotionOff?.() ? 0 : 240);
      } catch (err) { toast(err.message); li.querySelectorAll("button").forEach((x) => (x.disabled = false)); }
    });
  })();

  // ---------- a status change that would keep (or replace) a date ----------
  function askDates(field, dateText) {
    const mode = document.body.dataset.dateMode || "";
    if (mode === "keep" || mode === "today") return Promise.resolve(mode);
    return new Promise((resolve) => {
      const what = field === "start" ? "start date" : "finish date";
      const d = document.createElement("dialog");
      d.className = "modal ask-dates";
      d.innerHTML = `<div class="ask-pad"><h3></h3><p class="muted"></p><div class="row gap wrap"><button type="button" class="btn primary" data-v="keep"></button><button type="button" class="btn" data-v="today">${TH("Use today")}</button><button type="button" class="btn ghost" data-v="">${TH("Cancel")}</button></div><label class="check small"><input type="checkbox"> ${TH("Always do this (change it in Settings → Preferences)")}</label></div>`;
      d.querySelector("h3").textContent = T("It already has a %s", what);
      d.querySelector("p").textContent = T("The %s is %s. Keep it, or replace it with today's date?", what, dateText);
      d.querySelector('[data-v="keep"]').textContent = T("Keep %s", dateText);
      let done = false;
      const finish = (v) => {
        if (done) return;
        done = true;
        if (v && d.querySelector("input").checked) {
          document.body.dataset.dateMode = v;
          post("/settings/date-mode", { mode: v }).then(() => toast(T("Saved — change it in Settings → Preferences"))).catch((err) => toast(err.message));
        }
        d.close(); d.remove(); resolve(v || null);
      };
      d.addEventListener("click", (e) => { const b = e.target.closest("[data-v]"); if (b) finish(b.dataset.v); else if (e.target === d) finish(""); });
      d.addEventListener("cancel", (e) => { e.preventDefault(); finish(""); });
      document.body.append(d);
      d.showModal();
      d.querySelector("[data-v]").focus();
    });
  }
  async function quickStatus(id, value) {
    let j = await post(`/entry/${id}/quick`, { action: "status", value });
    if (j.ask_dates) {
      const c = await askDates(j.ask_dates, j.date_text || j.date);
      if (!c) return null;
      j = await post(`/entry/${id}/quick`, { action: "status", value, dates: c });
    }
    return j;
  }

  // ---------- the tab a library opens on ----------
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-default-tab]");
    if (!b) return;
    try {
      await post("/library/default-tab", { path: b.dataset.path, status: b.dataset.defaultTab });
      toast(b.dataset.defaultTab === "all" ? T("This library opens on All again") : T("This library now opens on this tab"));
      setTimeout(() => location.reload(), 500);
    } catch (err) { toast(err.message); }
  });

  // ---------- cover / background from the clipboard ----------
  const uploadImg = async (entry, kind, blob) => {
    if (!/^\d+$/.test(String(entry))) return;
    const ext = (blob.type.split("/")[1] || "png").replace(/[^a-z0-9]/g, "") || "png";
    const fd = new FormData();
    fd.set("csrf", csrf); fd.set("kind", kind === "backdrop" ? "backdrop" : "cover"); fd.set("file", blob, "clipboard." + ext);
    toast(T("Uploading…"));
    const r = await fetch(`/entry/${entry}/upload`, { method: "POST", body: fd, headers: { "X-CSRF-Token": csrf }, credentials: "same-origin" });
    if (!r.ok) throw new Error(r.statusText);
    toast(kind === "backdrop" ? T("Background replaced") : T("Cover replaced"));
    setTimeout(() => location.reload(), 400);
  };
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-paste-img]");
    if (!b) return;
    if (!navigator.clipboard?.read) { toast(T("This browser can't read the clipboard from a button here — press Ctrl+V while this menu is open")); return; }
    try {
      for (const it of await navigator.clipboard.read()) {
        const t = it.types.find((x) => x.startsWith("image/"));
        if (t) { await uploadImg(b.dataset.entry, b.dataset.pasteImg, await it.getType(t)); return; }
      }
      toast(T("There's no picture on the clipboard"));
    } catch (err) { toast(T("Couldn't read the clipboard — press Ctrl+V while this menu is open")); }
  });
  document.addEventListener("paste", (e) => {
    const b = document.querySelector("details.img-pop[open] [data-paste-img]");
    if (!b) return;
    const f = Array.from(e.clipboardData?.files || []).find((x) => x.type.startsWith("image/"));
    if (!f) { toast(T("There's no picture on the clipboard")); return; }
    e.preventDefault();
    uploadImg(b.dataset.entry, b.dataset.pasteImg, f).catch((err) => toast(err.message));
  });

  // ---------- Admin → Console: follow the log as it's written ----------
  const con = $("#consoleOut");
  if (con) {
    let total = 0, stick = true;
    con.addEventListener("scroll", () => { stick = con.scrollTop + con.clientHeight >= con.scrollHeight - 30; });
    const load = async () => {
      if (document.hidden || !con.isConnected) return;
      try {
        const r = await fetch(`/admin/console?after=${total}`, { credentials: "same-origin" });
        const j = await r.json();
        if (j.total < total) { con.textContent = ""; total = 0; return load(); }
        if (j.lines && j.lines.length) { con.textContent += (con.textContent ? "\n" : "") + j.lines.join("\n"); total = j.total; if (stick) con.scrollTop = con.scrollHeight; }
      } catch (e) {}
    };
    load();
    setInterval(load, 2000);
  }

  // ---------- performance: no animations while the tab isn't visible ----------
  const vis = () => document.body.classList.toggle("page-hidden", document.hidden);
  document.addEventListener("visibilitychange", vis);
  vis();

  // keyboard: "/" focuses search
  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && !/INPUT|TEXTAREA|SELECT/.test(document.activeElement.tagName)) {
      const q = $(".search input"); if (q) { e.preventDefault(); q.focus(); }
    }
  });
})();

// ---------- Wrapped: save as a picture / share ----------
(() => {
  const card = document.getElementById("wrCard");
  if (!card) return;
  const draw = () => {
    const d = card.dataset, W = 1080, H = 1350;
    const c = document.createElement("canvas"); c.width = W; c.height = H;
    const g = c.getContext("2d");
    const bg = g.createLinearGradient(0, 0, W, H);
    bg.addColorStop(0, "#4b2bd4"); bg.addColorStop(.55, "#7c5cff"); bg.addColorStop(1, "#e2569f");
    g.fillStyle = bg; g.fillRect(0, 0, W, H);
    const font = (w, px) => w + " " + px + "px system-ui, -apple-system, Segoe UI, sans-serif";
    const fit = (txt, w, px, max) => { g.font = font(w, px); while (g.measureText(txt).width > max && px > 18) { px -= 2; g.font = font(w, px); } return px; };
    g.fillStyle = "#fff"; g.textBaseline = "top";
    g.globalAlpha = .85; g.font = font(700, 30);
    g.fillText(((d.year || "") + " WRAPPED" + (d.lib ? " · " + d.lib.toUpperCase() : "")), 80, 80);
    g.globalAlpha = 1;
    fit(d.time || "", 800, 92, W - 160); g.fillText(d.time || "", 80, 130);
    fit(d.persona || "", 800, 64, W - 160); g.fillText(d.persona || "", 80, 260);
    g.globalAlpha = .9; g.font = font(400, 30);
    // wrap the blurb
    let y = 350, line = "";
    for (const w of (d.blurb || "").split(" ")) {
      if (g.measureText(line + w).width > W - 160) { g.fillText(line, 80, y); y += 40; line = ""; }
      line += w + " ";
    }
    if (line) { g.fillText(line, 80, y); y += 40; }
    g.globalAlpha = 1;
    // stat tiles
    const st = (d.stats || "").split("|"); y += 30;
    for (let i = 0; i < st.length / 2 && i < 4; i++) {
      const x = 80 + (i % 2) * 470, ty = y + Math.floor(i / 2) * 150;
      g.fillStyle = "rgba(255,255,255,.14)"; g.beginPath(); g.roundRect ? g.roundRect(x, ty, 450, 130, 22) : g.rect(x, ty, 450, 130); g.fill();
      g.fillStyle = "#fff"; g.font = font(850, 56); g.fillText(st[i * 2], x + 28, ty + 18);
      g.font = font(500, 26); g.globalAlpha = .85; g.fillText(st[i * 2 + 1], x + 28, ty + 84); g.globalAlpha = 1;
    }
    y += 320;
    const top = (d.top || "").split("|").filter(Boolean);
    if (top.length) {
      g.font = font(700, 28); g.globalAlpha = .85; g.fillText("TOP " + top.length, 80, y); g.globalAlpha = 1; y += 46;
      top.forEach((t, i) => { fit((i + 1) + ".  " + t, 650, 38, W - 160); g.fillText((i + 1) + ".  " + t, 80, y); y += 54; });
    }
    if (d.genres) { y += 16; g.globalAlpha = .9; fit(d.genres, 500, 28, W - 160); g.fillText(d.genres, 80, y); g.globalAlpha = 1; }
    g.globalAlpha = .7; g.font = font(600, 24); g.fillText("GoTracker", 80, H - 80); g.globalAlpha = 1;
    return c;
  };
  const blob = () => new Promise(res => draw().toBlob(res, "image/png"));
  const name = () => "gotracker-wrapped-" + (card.dataset.year || "") + (card.dataset.lib ? "-" + card.dataset.lib.toLowerCase().replace(/\W+/g, "-") : "") + ".png";
  const save = async () => {
    const b = await blob(); if (!b) return;
    const a = document.createElement("a"); a.href = URL.createObjectURL(b); a.download = name();
    document.body.appendChild(a); a.click(); setTimeout(() => { URL.revokeObjectURL(a.href); a.parentNode && a.parentNode.removeChild(a); }, 500);
  };
  document.querySelector("[data-wr-save]")?.addEventListener("click", save);
  document.querySelector("[data-wr-share]")?.addEventListener("click", async (ev) => {
    const btn = ev.currentTarget;
    try {
      const b = await blob();
      const f = b && new File([b], name(), { type: "image/png" });
      if (f && navigator.canShare && navigator.canShare({ files: [f] })) {
        await navigator.share({ files: [f], title: (card.dataset.year || "") + ` ${T("Wrapped")}` });
        return;
      }
      if (b && navigator.clipboard && window.ClipboardItem) {
        await navigator.clipboard.write([new ClipboardItem({ "image/png": b })]);
        const old = btn.innerHTML; btn.innerHTML = `${svgIcon("check")} ${TH("Picture copied — paste it anywhere")}`;
        setTimeout(() => { btn.innerHTML = old; }, 2500);
        return;
      }
    } catch (e) { if (e && e.name === "AbortError") return; }
    save(); // no share sheet or clipboard: download it instead
  });
})();

// ---------- Unsaved changes bar ----------
// Long settings forms keep one Save button at the bottom; once something in
// one changes, a bar at the bottom of the window offers Save / Discard, and
// leaving the page asks first.
(() => {
  const forms = [...document.querySelectorAll("form[method=post]")].filter((f) =>
    f.hasAttribute("data-savebar") ||
    (!f.hasAttribute("data-autosubmit") && !f.hasAttribute("data-no-savebar") && f.closest("section.panel") &&
     f.querySelectorAll("input:not([type=hidden]):not([type=file]),select,textarea").length >= 8 &&
     [...f.querySelectorAll("button:not([type=button])")].some((b) => b.classList.contains("primary"))));
  if (!forms.length) return;
  const dirty = new Set();
  let submitting = false;
  const bar = document.createElement("div");
  bar.className = "savebar"; bar.hidden = true; bar.setAttribute("role", "region"); bar.setAttribute("aria-label", T("Unsaved changes"));
  bar.innerHTML = `<span class="savebar-msg"></span><button type="button" class="btn ghost small" data-sb-discard>${TH("Discard")}</button><button type="button" class="btn primary small" data-sb-save>${TH("Save")}</button>`;
  document.body.append(bar);
  const nameOf = (f) => f.closest("section.panel")?.querySelector("h2")?.textContent.trim().replace(/\s+/g, " ").replace(/\(.*$/, "").trim() || "this form";
  const update = () => {
    bar.hidden = !dirty.size;
    const list = [...dirty].map(nameOf);
    bar.querySelector(".savebar-msg").textContent = T("Unsaved changes in %s", list.length > 1 ? list.length + " sections" : list[0] || "");
    document.body.classList.toggle("has-savebar", !!dirty.size);
  };
  forms.forEach((f) => {
    const mark = (e) => { if (e.target.closest("[data-setting-find]")) return; dirty.add(f); update(); };
    f.addEventListener("input", mark);
    f.addEventListener("change", mark);
    if (f.id) document.querySelectorAll(`[form="${f.id}"]`).forEach((x) => x.addEventListener("change", mark));
    f.addEventListener("submit", () => { submitting = true; });
    f.addEventListener("reset", () => setTimeout(() => { dirty.delete(f); update(); }, 0));
  });
  const first = () => [...dirty][0];
  bar.querySelector("[data-sb-save]").addEventListener("click", () => {
    const f = first(); if (!f) return;
    // show the section being saved, then submit it with its own Save button
    const sec = f.closest("section.panel[id]");
    if (sec && sec.hidden) { history.replaceState(null, "", "#" + sec.id); window.dispatchEvent(new HashChangeEvent("hashchange")); }
    const btn = [...f.querySelectorAll("button:not([type=button])")].find((b) => b.classList.contains("primary"));
    submitting = true;
    if (f.requestSubmit) f.requestSubmit(btn || undefined); else f.submit();
  });
  bar.querySelector("[data-sb-discard]").addEventListener("click", () => { const f = first(); if (f) f.reset(); });
  window.addEventListener("beforeunload", (e) => { if (dirty.size && !submitting) { e.preventDefault(); e.returnValue = ""; } });
  document.addEventListener("submit", (e) => { if (!forms.includes(e.target)) submitting = false; }, true);
})();

// ---------- TV view: big, and moved around with arrow keys, a TV remote or a game controller ----------
(() => {
  const root = document.documentElement;
  const pick = document.querySelector("[data-view-pick]");
  const isTV = () => root.classList.contains("tv-view");
  if (pick) {
    pick.value = isTV() ? "tv" : "pc";
    pick.addEventListener("change", () => {
      try { localStorage.setItem("gt-view", pick.value); } catch (e) {}
      root.classList.toggle("tv-view", pick.value === "tv");
      if (pick.value === "tv") { try { localStorage.setItem("gt-tv-fs", "1"); } catch (e) {} goTV(true); }
    });
  }
  // the TV pages for this page (home, a library, an entry), else the TV home
  // Switching to TV view goes full screen: the TV pages open in a full-screen
  // frame over this page. A frame stays full screen while its pages change
  // (a page of its own would leave full screen at every page change), and the
  // TV view's sounds play from here, so a page change can't cut them off.
  // Choosing PC view, or leaving full screen, closes the frame.
  let leavingTV = false;
  function goTV(full) {
    const p = location.pathname;
    const url = /^\/library\/[a-z0-9_-]+$/.test(p) ? "/tv" + p + location.search : /^\/entry\/\d+$/.test(p) ? "/tv" + p : "/tv";
    if (!full || !document.documentElement.requestFullscreen) { location.href = url; return; }
    const f = document.createElement("iframe");
    f.className = "tv-shell"; f.title = T("GoTracker TV"); f.src = url;
    f.allow = "fullscreen; autoplay; encrypted-media; gamepad; clipboard-read"; f.allowFullscreen = true;
    document.body.append(f);
    f.requestFullscreen({ navigationUI: "hide" }).then(() => { f.focus(); }).catch(() => { f.remove(); location.href = url; });
    f.addEventListener("load", () => { try { document.title = f.contentDocument.title; f.contentWindow.focus(); } catch (e) {} });
  }
  window.addEventListener("message", (e) => {
    if (e.origin !== location.origin || !e.data || typeof e.data !== "object") return;
    const shell = document.querySelector(".tv-shell");
    if (!shell || e.source !== shell.contentWindow) return;
    if (e.data.gt === "sound" && typeof e.data.name === "string" && /^[a-z0-9-]{1,32}$/.test(e.data.name)) {
      const a = new Audio(`/sounds/${e.data.name}`);
      a.volume = Math.min(1, Math.max(0, +e.data.vol || 0.4));
      a.play().catch(() => {});
    } else if (e.data.gt === "leave-tv") {
      const to = typeof e.data.url === "string" && e.data.url.startsWith("/") && !e.data.url.startsWith("//") ? e.data.url : "/";
      try { localStorage.setItem("gt-view", "pc"); } catch (er) {}
      // leaving on purpose: the "left full screen yourself" handler below must
      // not send this page back to the TV view
      leavingTV = true;
      root.classList.remove("tv-view");
      (document.fullscreenElement ? document.exitFullscreen() : Promise.resolve()).catch(() => {}).finally(() => { shell.remove(); location.href = to; });
    }
  });
  // leaving full screen yourself (Esc, F11): carry on in the TV view without the frame
  document.addEventListener("fullscreenchange", () => {
    const shell = document.querySelector(".tv-shell");
    if (!shell || document.fullscreenElement || leavingTV) return;
    let at = "/tv";
    try { at = shell.contentWindow.location.pathname + shell.contentWindow.location.search; } catch (e) {}
    location.href = at;
  });
  const FOCUSABLE = 'a[href], button:not([disabled]), input:not([type=hidden]):not([disabled]), select:not([disabled]), textarea, summary, [tabindex]:not([tabindex="-1"])';
  const visible = (el) => {
    if (el.closest("[hidden], .gt-far")) return false;
    const r = el.getBoundingClientRect();
    if (r.width < 4 || r.height < 4) return false;
    const cs = getComputedStyle(el);
    return cs.visibility !== "hidden" && cs.display !== "none" && parseFloat(cs.opacity) > 0.05;
  };
  // what an arrow press moves between: inside an open dialog only, else the whole page
  const scope = () => document.querySelector("dialog[open]") || document.querySelector(".adv-filters:not([hidden])") || document.body;
  const candidates = () => Array.from(scope().querySelectorAll(FOCUSABLE)).filter(visible);
  function focusFirst() {
    const el = document.querySelector(".grid .card .poster, .player-page .vov-btn, main a.btn, .content a[href]");
    if (el && visible(el)) { el.focus({ preventScroll: false }); }
  }
  // the nearest element in the direction pressed (centre to centre, favouring straight lines)
  function move(dir) {
    const cur = document.activeElement && document.activeElement !== document.body ? document.activeElement : null;
    if (!cur) { focusFirst(); return; }
    const a = cur.getBoundingClientRect(), ax = a.left + a.width / 2, ay = a.top + a.height / 2;
    let best = null, bestD = Infinity;
    for (const el of candidates()) {
      if (el === cur || cur.contains(el) || el.contains(cur)) continue;
      const b = el.getBoundingClientRect(), bx = b.left + b.width / 2, by = b.top + b.height / 2;
      const dx = bx - ax, dy = by - ay;
      let main, side;
      if (dir === "left") { if (b.right > a.left + 1 && dx >= -1) continue; main = -dx; side = Math.abs(dy); }
      else if (dir === "right") { if (b.left < a.right - 1 && dx <= 1) continue; main = dx; side = Math.abs(dy); }
      else if (dir === "up") { if (b.bottom > a.top + 1 && dy >= -1) continue; main = -dy; side = Math.abs(dx); }
      else { if (b.top < a.bottom - 1 && dy <= 1) continue; main = dy; side = Math.abs(dx); }
      if (main <= 0) continue;
      const d = main + side * 2.2;
      if (d < bestD) { bestD = d; best = el; }
    }
    if (best) {
      best.focus({ preventScroll: true }); best.scrollIntoView({ block: "nearest", inline: "nearest", behavior: gtSmooth() });
      tvSound(best.closest(".card, .rec, .drow, .up-item, .ft-slide") ? "tv-hover" : "tv-move");
    } else tvSound("tv-error");
  }
  const typing = (el) => el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) && el.type !== "checkbox" && el.type !== "radio" && el.type !== "range" || el.isContentEditable);
  // TV view sounds (Settings → Appearance → Sound effects; replaceable files)
  const tvSound = (k) => { if (isTV()) window.gtSfx?.(k); };
  document.addEventListener("click", (e) => {
    if (!isTV()) return;
    const el = e.target.closest("a[href], button, summary, input[type=checkbox], input[type=radio]");
    if (!el) return;
    if (el.matches("input[type=checkbox], input[type=radio], [data-qb]")) tvSound("tv-toggle");
    else if (el.matches('a[href^="/entry/"]')) tvSound("tv-open");
    else tvSound("tv-select");
  }, true);
  document.addEventListener("change", (e) => { if (isTV() && e.target.matches(".score-input, select[name=score], [name=score]")) tvSound("tv-rate"); }, true);
  const back = () => {
    tvSound("tv-back");
    const open = document.querySelector("dialog[open]");
    if (open) { open.close(); return; }
    const det = document.activeElement?.closest("details[open]") || document.querySelector("details.pop[open]");
    if (det) { det.open = false; det.querySelector("summary")?.focus(); return; }
    if (history.length > 1) history.back();
  };
  const onPlayer = () => !!document.querySelector(".player-page #vOv");
  document.addEventListener("keydown", (e) => {
    if (!isTV() || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
    const t = document.activeElement;
    const dir = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" }[e.key];
    if (dir) {
      if (typing(t) && (dir === "left" || dir === "right")) return; // moving the caret
      if (t && t.tagName === "SELECT" && (dir === "up" || dir === "down") && t.matches(":focus-within") && t.size > 1) return;
      // on the player, ← → seek and ↑ ↓ change the volume unless a control has focus
      if (onPlayer() && (!t || t === document.body || t.id === "video")) return;
      e.preventDefault(); move(dir);
    } else if ((e.key === "Backspace" && !typing(t)) || e.key === "BrowserBack" || e.key === "GoBack") {
      e.preventDefault(); back();
    }
  });
  // game controllers (and remotes that show up as one): polled only while one is connected
  let polling = false, last = {}, lastAxis = 0;
  const press = (key) => {
    const t = document.activeElement;
    if (key === "enter") {
      if (t && t !== document.body) { if (t.tagName === "SUMMARY" || t.tagName === "A" || t.tagName === "BUTTON") t.click(); else if (t.type === "checkbox") t.click(); else t.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true })); }
      else focusFirst();
    } else if (key === "back") back();
    else if (key === "play") { const v = document.getElementById("video"); if (v) v.paused ? v.play() : v.pause(); }
    else if (key === "pgup" || key === "pgdn") window.scrollBy({ top: (key === "pgdn" ? 1 : -1) * innerHeight * 0.8, behavior: gtSmooth() });
    else if (key === "search") document.querySelector(".search input[name=q]")?.focus();
    else move(key);
  };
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
  const map = { 12: "up", 13: "down", 14: "left", 15: "right", 0: "enter", 1: "back", 9: "search", 4: "pgup", 5: "pgdn", 2: "play" };
  let stickFree = false;
  function poll() {
    if (document.querySelector(".tv-shell")) { requestAnimationFrame(poll); return; } // the TV frame reads the controller itself
    if (!polling) return;
    const st = padState(), now = performance.now();
    if (!document.hidden && st.n) {
      for (const [i, key] of Object.entries(map)) {
        const down = !!st.b[i];
        if (down && wasUp(last, i, now)) {
          last[i] = true;
          // a controller press switches to the TV pages (unless watching something)
          if (!isTV() && !onPlayer()) { try { localStorage.setItem("gt-view", "tv"); localStorage.setItem("gt-tv-fs", "1"); } catch (e) {} polling = false; goTV(true); return; }
          press(key);
        }
        last[i] = down;
      }
      const mag = Math.max(Math.abs(st.x), Math.abs(st.y));
      if (mag < 0.3) stickFree = true;
      if (stickFree && mag > 0.6 && now - lastAxis > 220) {
        lastAxis = now;
        press(Math.abs(st.x) > Math.abs(st.y) ? (st.x > 0 ? "right" : "left") : (st.y > 0 ? "down" : "up"));
      }
    }
    requestAnimationFrame(poll);
  }
  function start() {
    if (polling || !navigator.getGamepads) return;
    polling = true; requestAnimationFrame(poll);
  }
  window.addEventListener("gamepadconnected", start);
  window.addEventListener("gamepaddisconnected", () => { if (!padState().n) { polling = false; last = {}; } });
  if (Array.from(navigator.getGamepads?.() || []).some(Boolean)) start();
  if (isTV()) setTimeout(() => { if (!document.activeElement || document.activeElement === document.body) focusFirst(); }, 300);
})();

// ---------- Play now: pick a title, then the episode / track to play ----------
(() => {
  const dlg = document.getElementById("playDlg");
  if (!dlg) return;
  const list = document.getElementById("playFiles"), title = document.getElementById("playDlgTitle");
  dlg.querySelector("[data-close]").addEventListener("click", () => dlg.close());
  dlg.addEventListener("click", (e) => { if (e.target === dlg) dlg.close(); });
  document.querySelectorAll("[data-playnow]").forEach((b) => b.addEventListener("click", async () => {
    const id = b.dataset.playnow;
    try {
      const r = await fetch(`/playnow/${encodeURIComponent(id)}?html=1`, { credentials: "same-origin" });
      const j = await r.json();
      const files = j.files || [];
      if (files.length === 1) { location.href = `/play/${id}?f=${files[0].index}`; return; }
      title.textContent = j.title;
      list.textContent = "";
      dlg.querySelector(".play-cont")?.remove();
      if (j.cont) {
        const a = document.createElement("a"); a.className = "play-cont"; a.href = j.cont.url;
        a.innerHTML = '<span class="pc-ic">' + svgIcon("play") + "</span>";
        const t = document.createElement("span"), h = document.createElement("b"), w = document.createElement("small");
        h.textContent = j.cont.title; w.textContent = j.cont.text; t.append(h, w); a.append(t);
        list.before(a);
      }
      // the server's list: as beside the video player (pictures, lengths, groups)
      if (j.html) {
        list.hidden = true;
        dlg.querySelector(".pl-dlg")?.remove();
        list.insertAdjacentHTML("afterend", j.html);
        const box = dlg.querySelector(".pl-dlg");
        box.querySelectorAll("img.ep-img[data-alt]").forEach((im) => im.addEventListener("error", () => { if (im.dataset.alt) { im.src = im.dataset.alt; delete im.dataset.alt; } }, { once: true }));
        const sub = document.getElementById("playDlgSub"); if (sub) sub.textContent = box.dataset.sub || "";
        window.gtEpShow(box);
        dlg.showModal();
        const on = box.querySelector("li.on");
        on?.scrollIntoView({ block: "center" });
        (dlg.querySelector(".play-cont") || on?.querySelector("a") || box.querySelector("a"))?.focus({ preventScroll: true });
        return;
      }
      list.hidden = false;
      dlg.querySelector(".pl-dlg")?.remove();
      files.forEach((f) => {
        const li = document.createElement("li");
        if (f.seen) li.className = "seen";
        if (f.next) li.classList.add("next");
        const a = document.createElement("a");
        a.href = `/play/${id}?f=${f.index}`;
        if (f.episode) { const n = document.createElement("b"); n.textContent = f.episode; a.append(n); }
        const s = document.createElement("span"); s.textContent = f.name; a.append(s);
        if (f.subs) { const c = document.createElement("i"); c.className = "sub-ic"; c.title = f.subs > 1 ? T("%s subtitle files", f.subs) : T("Subtitle file"); c.setAttribute("aria-label", T("Has subtitles")); c.innerHTML = svgIcon("subtitles"); a.append(c); }
        if (f.next) { const t = document.createElement("em"); t.textContent = T("Up next"); a.append(t); }
        else if (f.seen) { const t = document.createElement("em"); t.className = "muted"; t.textContent = T("Watched"); a.append(t); }
        li.append(a); list.append(li);
      });
      dlg.showModal();
      (list.querySelector("li.next a") || list.querySelector("a"))?.focus();
      list.querySelector("li.next")?.scrollIntoView({ block: "center" });
    } catch (e) { location.href = b.dataset.next; }
  }));
})();

// ---------- library: the status tabs stay at the top while scrolling (without the banner) ----------
(() => {
  // (in the Workbench design they are in the filters down the side, which stay; the bar still
  // comes, with the buttons from the top of the page, once that top has scrolled away)
  const side = document.querySelector(".lw-facets .status-tabs");
  const tabs = document.querySelector(".lib-head .status-tabs") || side;
  if (!tabs || !("IntersectionObserver" in window)) return;
  const bar = document.createElement("div");
  bar.className = "stuck-tabs";
  bar.setAttribute("aria-hidden", "true");
  const copy = tabs.cloneNode(true);
  copy.querySelectorAll(".tab-edit").forEach((b) => b.remove());
  // the clean-up filters (orange "fix this" tabs, Unrated) stay in the header only: with them
  // the row is far wider than the bar and the statuses get cut off. The open one is kept.
  copy.querySelectorAll("a.warn-tab:not(.active), a:not(.active):not(:has(em, .st-tab, .dotc))").forEach((a) => a.remove());
  copy.querySelectorAll("a").forEach((a) => a.setAttribute("tabindex", "-1"));
  bar.append(copy);
  document.body.append(bar); // not inside .content: its fade-in transform would pin the bar to it
  // in the Pill layout the bar hangs from the pill, as wide as it: the two read as one bar
  const pill = () => document.body.classList.contains("side-pill") && innerWidth > 860;
  // a top bar that scrolls away with the page (Settings → Appearance) leaves the tabs the edge of the window
  const still = document.body.classList.contains("bar-static");
  const top = () => (still ? 0 : pill()
    ? (document.getElementById("sidebar")?.getBoundingClientRect().bottom || 0) - 1
    // (with one bar at the top, the search and buttons are inside the menu's bar and lower than it)
    : (document.querySelector("body.side-top.top-merged .sidebar") || document.querySelector(".topbar"))?.getBoundingClientRect().bottom || 0);
  // the page's own filter box, to hand while scrolling: it filters this list
  // (the search in the top bar looks elsewhere too), and both boxes say the same
  const q = document.querySelector("#libFilters input[name=q]");
  let q2 = null;
  if (q) {
    const lab = document.createElement("div"); lab.className = "stuck-find"; lab.title = T("Filter this list by title"); lab.innerHTML = window.gtSvg("filter");
    q2 = document.createElement("input"); q2.type = "text"; q2.placeholder = T("Filter by title…"); q2.setAttribute("aria-label", T("Filter this list by title")); q2.autocomplete = "off"; q2.tabIndex = -1; q2.value = q.value;
    lab.append(q2); bar.append(lab);
    lab.addEventListener("click", () => q2.focus());
    q2.addEventListener("input", () => { q.value = q2.value; q.dispatchEvent(new Event("input", { bubbles: true })); });
    q2.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); q.form.requestSubmit(); } });
    q.addEventListener("input", (e) => { if (e.isTrusted) q2.value = q.value; });
    new MutationObserver(() => {
      const on = bar.classList.contains("on");
      q2.tabIndex = on ? 0 : -1;
      if (on) bar.setAttribute("aria-hidden", "false");
      // few titles left: the page is short again and the bar goes. Typing carries on in the box on the page
      else if (document.activeElement === q2) { q.focus({ preventScroll: true }); q.setSelectionRange(q2.selectionStart, q2.selectionEnd); }
    }).observe(bar, { attributes: true, attributeFilter: ["class"] });
  }
  const place = () => {
    const c = (pill() ? document.getElementById("sidebar") : document.querySelector(".content")).getBoundingClientRect();
    if (side) document.body.style.setProperty("--stuck-b", Math.round(top() + bar.offsetHeight + (still && pill() ? 10 : 0)) + "px"); // the columns move below it
    bar.style.top = top() + "px"; bar.style.left = c.left + "px"; bar.style.width = c.width + "px";
    edge();
  };
  // tabs that don't all fit fade out at the edge, until scrolled to the end
  const edge = () => {
    copy.classList.toggle("clipped", copy.scrollWidth > copy.clientWidth + 1);
    copy.classList.toggle("at-end", copy.scrollLeft + copy.clientWidth >= copy.scrollWidth - 1);
  };
  copy.addEventListener("scroll", edge, { passive: true });
  new IntersectionObserver(([en]) => {
    const show = !en.isIntersecting && en.boundingClientRect.top < top() + 1;
    if (show) place();
    bar.classList.toggle("on", show);
    if (side) document.body.classList.toggle("lw-stuck", show);
    document.body.classList.toggle("pill-ext", show && pill() && !still);
  }, { rootMargin: `-${Math.round(top())}px 0px 0px 0px` }).observe(side ? side.closest(".lw")?.previousElementSibling || tabs : tabs);
  addEventListener("resize", () => bar.classList.contains("on") && place());
})();

// ---------- Add / Edit metadata: tabs, live preview, Fetch metadata ----------
(() => {
  const form = document.getElementById("metaForm");
  if (!form) return;
  const tabs = [...form.querySelectorAll("[data-me-tab]")];
  const panes = [...form.querySelectorAll("[data-me-pane]")];
  const show = (k) => {
    if (!panes.some((p) => p.dataset.mePane === k)) k = "overview";
    window.gtTabMove(tabs[0]?.closest(".tabs"), () => tabs.forEach((t) => t.classList.toggle("active", t.dataset.meTab === k)));
    panes.forEach((p) => { const was = p.hidden; p.hidden = p.dataset.mePane !== k; if (was && !p.hidden) window.gtPaneIn(p); });
  };
  tabs.forEach((t) => t.addEventListener("click", (e) => { e.preventDefault(); show(t.dataset.meTab); history.replaceState(null, "", "#me-" + t.dataset.meTab); }));
  const fromHash = () => { const m = /^#me-(\w+)/.exec(location.hash); if (m) show(m[1]); else if (location.hash === "#seasons") show("progress"); };
  fromHash();
  // a required field left empty on a hidden tab: show its tab
  form.addEventListener("invalid", (e) => { const p = e.target.closest("[data-me-pane]"); if (p && p.hidden) show(p.dataset.mePane); }, true);
  const F = (n) => form.elements.namedItem(n);
  const typeSel = F("type");
  const gameTypes = ["game", "vn", "mod"];
  const paintGame = () => { const g = form.querySelector("[data-game-tab]"); if (g) g.hidden = !gameTypes.includes(typeSel?.value); };
  // live preview
  const $$ = (s) => document.querySelectorAll(s);
  // only a web link (through the picture cache) or one of GoTracker's own
  // pictures; anything else typed in the box shows no preview
  const imgURL = (u) => {
    u = String(u || "").trim();
    if (/^https?:\/\/[^\s"'<>]+$/i.test(u)) return "/cache?u=" + encodeURIComponent(u);
    const m = /^\/img\/([\w.\-]+(?:\/[\w.\-]+)*)$/.exec(u);
    return m && !m[1].split("/").some((x) => x === ".." || x === ".") ? "/img/" + m[1].split("/").map(encodeURIComponent).join("/") : "";
  };
  const prev = () => {
    const title = F("title")?.value.trim() || T("Untitled");
    $$("[data-prev-title]").forEach((x) => { x.textContent = title; });
    const y = F("year")?.value || (F("release_date")?.value || "").slice(0, 4);
    $$("[data-prev-year]").forEach((x) => { x.textContent = y; });
    $$("[data-prev-type]").forEach((x) => { x.textContent = typeSel?.selectedOptions[0]?.textContent || ""; });
    $$("[data-prev-genres]").forEach((x) => { x.textContent = (F("genres")?.value || "").split(",").map((s) => s.trim()).filter(Boolean).join(" · "); });
    $$("[data-prev-desc]").forEach((x) => { x.textContent = F("description")?.value || ""; });
  };
  const prevImg = () => {
    const u = F("cover_url")?.value.trim(), im = document.querySelector("[data-prev-img]"), no = document.querySelector("[data-prev-noimg]");
    const src = imgURL(u);
    if (im) { if (src) { im.src = src; im.hidden = false; no.hidden = true; } else { im.removeAttribute("src"); im.hidden = true; no.hidden = false; } }
    const b = imgURL(F("backdrop_url")?.value), bd = document.querySelector("[data-prev-bd]");
    if (bd) bd.style.backgroundImage = b ? `url("${b}")` : "";
  };
  form.addEventListener("input", prev);
  form.addEventListener("change", (e) => { prev(); if (e.target.name === "cover_url" || e.target.name === "backdrop_url") prevImg(); if (e.target === typeSel) { paintGame(); loadProviders(); } });
  form.addEventListener("reset", () => setTimeout(() => { prev(); prevImg(); paintGame(); }, 0));
  document.querySelectorAll("[data-prev]").forEach((b) => b.addEventListener("click", () => {
    document.querySelectorAll("[data-prev]").forEach((x) => x.classList.toggle("on", x === b));
    document.querySelectorAll("[data-prev-pane]").forEach((p) => { p.hidden = p.dataset.prevPane !== b.dataset.prev; });
  }));
  paintGame();
  // Fetch metadata
  const provSel = document.getElementById("meProv"), q = document.getElementById("meQ"), go = document.getElementById("meGo");
  const res = document.getElementById("meRes"), msg = document.getElementById("meMsg");
  if (!provSel) return;
  const say = (t) => { msg.textContent = t || ""; msg.hidden = !t; };
  async function loadProviders() {
    try {
      const j = await fetch(`/manual/lookup?type=${encodeURIComponent(typeSel?.value || "")}`, { credentials: "same-origin" }).then((r) => r.json());
      const keep = provSel.value;
      provSel.length = 1;
      (j.providers || []).forEach((p) => provSel.add(new Option(p.name, p.key)));
      if ([...provSel.options].some((o) => o.value === keep)) provSel.value = keep;
      if (!(j.providers || []).length) say(T("No metadata site is set up for this type — fill the fields in yourself."));
    } catch (e) {}
  }
  async function search() {
    const text = q.value.trim();
    if (!text) { q.focus(); return; }
    say(T("Searching…")); res.innerHTML = window.gtGhost("rows", 4, T("Searching"));
    try {
      const j = await fetch(`/manual/lookup?type=${encodeURIComponent(typeSel?.value || "")}&provider=${encodeURIComponent(provSel.value)}&q=${encodeURIComponent(text)}`, { credentials: "same-origin" }).then((r) => r.json());
      if (j.error) { say(j.error); return; }
      const list = j.results || [];
      say(list.length ? "" : T("Nothing found. Try another site or spelling."));
      list.forEach((r) => {
        const b = document.createElement("button"); b.type = "button"; b.className = "me-hit";
        if (r.cover) { const im = document.createElement("img"); im.src = imgURL(r.cover); im.alt = ""; im.loading = "lazy"; b.append(im); }
        else { const s = document.createElement("span"); s.className = "me-noimg"; b.append(s); }
        const d = document.createElement("span"); const t = document.createElement("b"); t.textContent = r.title; d.append(t);
        const sm = document.createElement("small"); sm.textContent = [r.year, r.format, r.provider_name].filter(Boolean).join(" · "); d.append(sm);
        b.append(d);
        b.addEventListener("click", () => fill(r, b));
        res.append(b);
      });
    } catch (e) { say(T("The search failed. Check the connection and try again.")); }
  }
  async function fill(r, b) {
    b.classList.add("busy"); say(T("Getting “%s”…", r.title));
    try {
      const j = await fetch(`/manual/fetch?type=${encodeURIComponent(typeSel?.value || "")}&provider=${encodeURIComponent(r.provider)}&id=${encodeURIComponent(r.id)}`, { credentials: "same-origin" }).then((x) => x.json());
      if (j.error) { say(j.error); return; }
      let n = 0;
      for (const [k, v] of Object.entries(j.fields || {})) {
        const el = F(k);
        if (!el || !v || el.type === "file") continue;
        if (el.tagName === "SELECT") {
          if (![...el.options].some((o) => o.value === v)) el.add(new Option(v, v), el.options[el.length - 1]);
          el.value = v;
        } else el.value = v;
        el.dispatchEvent(new Event("change", { bubbles: true }));
        n++;
      }
      if (j.adult && F("is_adult")) F("is_adult").checked = true;
      prev(); prevImg();
      res.querySelectorAll(".me-hit").forEach((x) => x.classList.toggle("on", x === b));
      say(T("Filled %s fields from %s. Check them over, then save.", n, r.provider_name || r.provider));
    } catch (e) { say(T("Couldn't get that title. Try again.")); }
    finally { b.classList.remove("busy"); }
  }
  go.addEventListener("click", search);
  q.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); search(); } });
  loadProviders();
})();

// ---------- lists of episodes: season tabs, search, filter, order (Episodes tab, episode window) ----------
(() => {
  const state = (box) => box.gtEp || (box.gtEp = { tab: box.querySelector("[data-ep-tab].on")?.dataset.epTab ?? null, q: "", filter: "", newest: false });
  const items = (box) => [...box.querySelectorAll("[data-ep-item]")];
  // shows what the tab, search and filter leave; a search looks in every season
  const show = window.gtEpShow = (box) => {
    const st = state(box), words = st.q.toLowerCase().split(/\s+/).filter(Boolean);
    if (st.tab !== null && !box.querySelector(`[data-ep-tab="${CSS.escape(st.tab)}"]`)) st.tab = box.querySelector("[data-ep-tab].on")?.dataset.epTab ?? null;
    let n = 0;
    items(box).forEach((it) => {
      const seen = it.classList.contains("seen"), find = " " + (it.dataset.find || "");
      it.hidden = words.length ? !words.every((w) => (/\d$/.test(w) ? (find + " ").includes(" " + w + " ") : find.includes(w))) : st.tab !== null && it.dataset.tab !== st.tab;
      if (st.filter === "new" && seen || st.filter === "seen" && !seen || st.filter === "file" && !("file" in it.dataset)) it.hidden = true;
      if (!it.hidden) n++;
    });
    box.querySelectorAll("[data-ep-tab]").forEach((b) => { const on = b.dataset.epTab === st.tab && !words.length; b.classList.toggle("on", on); b.setAttribute("aria-pressed", on); });
    const none = box.querySelector(".ep-none"); if (none) none.hidden = n > 0;
    const find = box.querySelector("[data-ep-find]"); if (find && find.value !== st.q) find.value = st.q;
    const sel = box.querySelector("[data-ep-filter]"); if (sel) sel.value = st.filter;
    const ord = box.querySelector("[data-ep-order]"), list = box.querySelector("[data-ep-items]");
    if (ord && st.newest !== (ord.getAttribute("aria-pressed") === "true")) {
      ord.setAttribute("aria-pressed", st.newest); ord.querySelector("span").textContent = st.newest ? T("Newest first") : T("Oldest first");
      list.append(...items(box).reverse());
    }
  };
  document.addEventListener("click", (e) => {
    const box = e.target.closest?.("[data-epbox]");
    if (!box) return;
    const st = state(box), tab = e.target.closest("[data-ep-tab]"), jump = e.target.closest("[data-ep-jump]");
    if (tab) {
      st.tab = tab.dataset.epTab; st.q = "";
      window.gtTabMove(tab.parentElement, () => show(box));
      const list = box.querySelector("[data-ep-items]"); list.scrollTop = 0; window.gtPaneIn(list);
    } else if (e.target.closest("[data-ep-order]")) { st.newest = !st.newest; show(box); }
    else if (e.target.closest("[data-ep-random]")) {
      const links = items(box).filter((it) => !it.hidden).map((it) => it.querySelector("a[href]")).filter(Boolean);
      if (links.length) links[Math.floor(Math.random() * links.length)].click();
    } else if (jump) {
      const row = box.querySelector(`[data-abs="${jump.dataset.epJump}"]`);
      if (!row) return;
      Object.assign(st, { tab: row.dataset.tab || st.tab, q: "", filter: "" }); show(box);
      row.scrollIntoView({ block: "center", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
    }
  });
  document.addEventListener("input", (e) => { const box = e.target.matches?.("[data-ep-find]") && e.target.closest("[data-epbox]"); if (box) { state(box).q = e.target.value.trim(); show(box); } });
  document.addEventListener("change", (e) => { const box = e.target.matches?.("[data-ep-filter]") && e.target.closest("[data-epbox]"); if (box) { state(box).filter = e.target.value; show(box); } });
  // the episode window: the arrow keys go from row to row, Enter in the search plays the first one found
  document.addEventListener("keydown", (e) => {
    const box = e.target.closest?.(".pl-dlg[data-epbox]");
    if (!box || e.target.matches("select, button")) return;
    const links = items(box).filter((it) => !it.hidden).map((it) => it.querySelector("a[href]"));
    if (e.key === "Enter" && e.target.matches("[data-ep-find]")) { e.preventDefault(); if (e.target.value.trim()) links[0]?.click(); return; }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const i = links.indexOf(document.activeElement);
    if (i < 0 && e.key === "ArrowUp") return;
    e.preventDefault();
    if (i === 0 && e.key === "ArrowUp") box.querySelector("[data-ep-find]")?.focus();
    else links[Math.min(links.length - 1, i + (e.key === "ArrowDown" ? 1 : -1))]?.focus();
  });
})();

// ---------- episodes: the Rate button opens the episode's score box ----------
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-ep-rate-btn]");
  if (!b) return;
  const inp = b.parentElement.querySelector(".ep-rate");
  if (!inp) return;
  b.parentElement.classList.add("rating-open");
  inp.focus(); inp.select?.();
});
document.addEventListener("focusout", (e) => {
  const inp = e.target.closest?.(".ep-rate");
  if (!inp) return;
  setTimeout(() => {
    const side = inp.parentElement;
    if (!side.contains(document.activeElement)) {
      side.classList.remove("rating-open");
      side.querySelector("[data-ep-rate-btn]")?.classList.toggle("has", !!inp.value);
    }
  }, 150);
});

// ---------- Settings: "Your own…" fonts ----------
document.querySelectorAll("[data-font-pick]").forEach((sel) => {
  const inp = sel.parentElement.querySelector("[data-font-custom]");
  const upd = () => { if (inp) inp.hidden = sel.value !== "custom"; if (inp && !inp.hidden) inp.focus(); };
  sel.addEventListener("change", upd);
});

// ---------- resting on a tag or genre: a few of your titles with it ----------
(() => {
  if (!matchMedia("(hover: hover)").matches) return;
  let card = null, timer = null, cur = null;
  const cache = new Map();
  const target = (el) => {
    const a = el.closest?.('a[href*="tag="], a[href*="genre="], a.tag[href], a[href^="/tags?name="]');
    if (!a || a.dataset.noPeek || a.closest(".tag-peek")) return null;
    let u;
    try { u = new URL(a.href, location.href); } catch (e) { return null; }
    if (u.origin !== location.origin) return null;
    // Tags & Genres links: /tags?name=…&kind=mine (your tags) or another kind (genres and site tags)
    if (u.pathname === "/tags" && u.searchParams.get("name")) {
      const nm = u.searchParams.get("name"), mine = u.searchParams.get("kind") === "mine";
      return { a, q: `${mine ? "tag" : "genre"}=${encodeURIComponent(nm)}`, type: u.searchParams.get("type") || "", name: nm };
    }
    const tag = u.searchParams.get("tag"), genre = u.searchParams.get("genre");
    if (!tag && !genre) return null;
    const m = /^\/library\/([a-z0-9_-]+)/.exec(u.pathname);
    return { a, q: tag ? `tag=${encodeURIComponent(tag)}` : `genre=${encodeURIComponent(genre)}`, type: m && m[1] !== "all" ? m[1] : "", name: tag || genre };
  };
  const hide = () => { clearTimeout(timer); cur = null; if (card) card.hidden = true; };
  const show = async (t) => {
    const key = t.q + "|" + t.type;
    let d = cache.get(key);
    if (!d) {
      try { d = await fetch(`/tags/peek?${t.q}${t.type ? "&type=" + encodeURIComponent(t.type) : ""}`, { credentials: "same-origin" }).then((r) => r.json()); cache.set(key, d); }
      catch (e) { return; }
    }
    if (cur !== t.a) return;
    if (!card) { card = document.createElement("div"); card.className = "tag-peek"; card.setAttribute("role", "tooltip"); document.body.append(card); card.addEventListener("mouseleave", hide); }
    card.textContent = "";
    const h = document.createElement("div"); h.className = "tp-head";
    const b = document.createElement("b"); b.textContent = d.name; h.append(b);
    const n = document.createElement("span"); n.className = "muted small"; n.textContent = d.total ? T("%s in your library", d.total) : T("Nothing in your library yet"); h.append(n);
    card.append(h);
    if ((d.entries || []).length) {
      const g = document.createElement("div"); g.className = "tp-grid";
      d.entries.forEach((e) => {
        const a = document.createElement("a"); a.href = `/entry/${e.id}`; a.title = e.title + (e.year ? ` (${e.year})` : "");
        if (e.cover) { const im = document.createElement("img"); im.src = e.cover; im.alt = ""; im.loading = "lazy"; a.append(im); }
        else { const s = document.createElement("span"); s.textContent = e.title; a.append(s); }
        g.append(a);
      });
      card.append(g);
    }
    const all = document.createElement("a"); all.className = "tp-all"; all.href = t.a.href; all.textContent = T("See all →"); card.append(all);
    card.hidden = false;
    const r = t.a.getBoundingClientRect(), w = 300;
    let left = Math.min(Math.max(8, r.left), innerWidth - w - 8);
    let top = r.bottom + 6;
    card.style.left = left + "px"; card.style.top = top + "px";
    const ch = card.offsetHeight;
    if (top + ch > innerHeight - 8) card.style.top = Math.max(8, r.top - ch - 6) + "px";
  };
  document.addEventListener("mouseover", (e) => {
    if (card && !card.hidden && card.contains(e.target)) { clearTimeout(timer); return; }
    const t = target(e.target);
    if (!t) return;
    if (t.a === cur) return;
    clearTimeout(timer); cur = t.a;
    timer = setTimeout(() => show(t), 450);
  });
  document.addEventListener("mouseout", (e) => {
    const a = e.target.closest?.("a");
    // moving onto a part of the same link (the count) is not leaving it
    if (a && a === cur && !a.contains(e.relatedTarget) && !(card && card.contains(e.relatedTarget))) { clearTimeout(timer); timer = setTimeout(hide, 250); }
  });
  ["scroll", "mousedown", "keydown"].forEach((ev) => window.addEventListener(ev, (e) => { if (card && e.target instanceof Node && card.contains(e.target)) return; hide(); }, { passive: true, capture: true }));
})();

// ---------- Tags page: covers, small covers or a list ----------
(() => {
  const box = document.querySelector(".tag-results");
  if (!box) return;
  const set = (v) => {
    box.classList.remove("tv-covers", "tv-small", "tv-list"); box.classList.add("tv-" + v);
    document.querySelectorAll("[data-tag-view]").forEach((b) => { b.classList.toggle("on", b.dataset.tagView === v); b.setAttribute("aria-pressed", b.dataset.tagView === v); });
    try { localStorage.setItem("gt-tag-view", v); } catch (e) {}
  };
  let v = "covers"; try { v = localStorage.getItem("gt-tag-view") || "covers"; } catch (e) {}
  set(v);
  document.querySelectorAll("[data-tag-view]").forEach((b) => b.addEventListener("click", () => set(b.dataset.tagView)));
})();

// ---------- Home: the featured banner turns every few seconds; dots and arrows pick ----------
document.querySelectorAll("[data-featured]").forEach((box) => {
  const slides = [...box.querySelectorAll(".ft-slide")], dots = [...box.querySelectorAll(".ft-dots button")];
  if (slides.length < 2) return;
  let i = 0, timer = null;
  const go = (n) => {
    i = (n + slides.length) % slides.length;
    const slide = box.hasAttribute("data-slide"), cnt = slides.length;
    slides.forEach((s, k) => {
      const on = k === i; s.classList.toggle("on", on); s.setAttribute("aria-hidden", on ? "false" : "true"); s.tabIndex = on ? 0 : -1;
      if (slide) {
        // slides sit side by side and the row scrolls along; one that wraps
        // round from one end to the other moves there unseen
        let d = k - i;
        if (d > cnt / 2) d -= cnt;
        if (d < -cnt / 2) d += cnt;
        const was = s.dataset.off === undefined ? d : +s.dataset.off;
        s.style.transition = Math.abs(d - was) > 1 ? "none" : "";
        s.style.transform = `translateX(${d * 100}%)`;
        s.dataset.off = String(d);
      }
      const bg = s.querySelector(".ft-bg[data-bg]");
      if (bg && (on || k === (i + 1) % slides.length || k === (i - 1 + slides.length) % slides.length)) { bg.style.backgroundImage = `url("${bg.dataset.bg.replace(/"/g, "%22")}")`; bg.removeAttribute("data-bg"); }
    });
    dots.forEach((d, k) => { d.classList.toggle("on", k === i); d.setAttribute("aria-selected", k === i); });
  };
  const reduce = window.gtMotionOff();
  const play = () => { clearInterval(timer); if (!reduce) timer = setInterval(() => { if (!document.hidden) go(i + 1); }, 7000); };
  dots.forEach((d, k) => d.addEventListener("click", () => { go(k); play(); }));
  box.querySelector(".ft-arrow.prev")?.addEventListener("click", () => { go(i - 1); play(); });
  box.querySelector(".ft-arrow.next")?.addEventListener("click", () => { go(i + 1); play(); });
  box.addEventListener("mouseenter", () => clearInterval(timer));
  box.addEventListener("mouseleave", play);
  go(0); play();
});

// ---------- Home: the visual editor (Customize home) ----------
// The sections on the page are moved, resized and switched on or off where
// they are; the form (also under "Headings, media types…") is what's saved,
// so the page and the form are kept in step both ways.
(() => {
  const grid = document.getElementById("homeGrid"), form = document.getElementById("homeEdit"), list = document.getElementById("homeSort");
  if (!grid || !form || !list || !grid.classList.contains("editing")) return;
  const cells = () => [...grid.querySelectorAll(":scope > .hcell")];
  const row = (k) => list.querySelector(`li[data-key="${CSS.escape(k)}"]`);
  // the form's rows follow the page's order (sections never drawn keep their place at the end)
  const toForm = () => {
    const keys = cells().map((c) => c.dataset.key);
    const rows = keys.map(row).filter(Boolean);
    const rest = [...list.children].filter((li) => !keys.includes(li.dataset.key));
    [...rows, ...rest].forEach((li) => list.append(li));
  };
  const toPage = () => {
    [...list.children].forEach((li) => {
      const c = grid.querySelector(`:scope > .hcell[data-key="${CSS.escape(li.dataset.key)}"]`);
      if (!c) return;
      grid.append(c);
      const on = li.querySelector("input[name=enabled]")?.checked;
      c.classList.toggle("off", !on);
      const w = li.querySelector("select[name^=width_]")?.value || "";
      setW(c, w, false);
    });
  };
  const setW = (c, w, sync = true) => {
    c.classList.remove("w-third", "w-half", "w-twothird");
    if (w) c.classList.add("w-" + w);
    c.querySelectorAll(".hcell-w [data-w]").forEach((b) => b.classList.toggle("on", b.dataset.w === w));
    if (sync) { const sel = row(c.dataset.key)?.querySelector("select[name^=width_]"); if (sel) sel.value = w; }
  };
  grid.addEventListener("click", (e) => {
    const c = e.target.closest(".hcell");
    if (!c) return;
    const wb = e.target.closest("[data-w]");
    if (wb && wb.closest(".hcell-bar")) { e.preventDefault(); setW(c, wb.dataset.w); return; }
    if (e.target.closest("[data-hshow]")) {
      const box = row(c.dataset.key)?.querySelector("input[name=enabled]");
      const on = c.classList.contains("off");
      c.classList.toggle("off", !on);
      if (box) box.checked = on;
      return;
    }
    const mv = e.target.closest("[data-hmove]");
    if (mv) {
      if (mv.dataset.hmove === "-1" && c.previousElementSibling) grid.insertBefore(c, c.previousElementSibling);
      if (mv.dataset.hmove === "1" && c.nextElementSibling) grid.insertBefore(c.nextElementSibling, c);
      toForm(); c.querySelector("[data-hmove]")?.focus(); return;
    }
    // links and slides don't open while editing
    if (e.target.closest("a") && !e.target.closest(".hcell-bar")) e.preventDefault();
  });
  // dragging a section by its handle: it goes before or after the one under
  // the mouse (left / right when they sit side by side, above / below otherwise)
  let dragging = null;
  grid.addEventListener("dragstart", (e) => {
    const h = e.target.closest?.(".hcell-grip");
    if (!h) { if (e.target.closest?.(".hcell")) e.preventDefault(); return; }
    dragging = h.closest(".hcell");
    dragging.classList.add("dragging");
    e.dataTransfer.effectAllowed = "move";
    try { e.dataTransfer.setData("text/plain", dragging.dataset.key); e.dataTransfer.setDragImage(dragging, 20, 20); } catch (err) {}
  });
  // while dragging only a marker moves (before / after the section under the
  // mouse); the section itself moves once, on drop, so a long way is one jump
  let target = null; // { over, after }
  const mark = (t) => {
    grid.querySelectorAll(".drop-before, .drop-after").forEach((x) => x.classList.remove("drop-before", "drop-after"));
    if (t) t.over.classList.add(t.after ? "drop-after" : "drop-before");
  };
  grid.addEventListener("dragover", (e) => {
    if (!dragging) return;
    e.preventDefault();
    const over = e.target.closest(".hcell");
    if (!over || over === dragging) return;
    const r = over.getBoundingClientRect(), g = grid.getBoundingClientRect();
    const sideBySide = r.width < g.width * 0.9;
    const after = sideBySide ? e.clientX > r.left + r.width / 2 : e.clientY > r.top + r.height / 2;
    if (target && target.over === over && target.after === after) return;
    target = { over, after, side: sideBySide };
    grid.classList.toggle("drop-side", sideBySide);
    mark(target);
  });
  const endDrag = (drop) => {
    if (!dragging) return;
    if (drop && target) grid.insertBefore(dragging, target.after ? target.over.nextSibling : target.over);
    mark(null); target = null;
    dragging.classList.remove("dragging"); dragging = null; toForm();
  };
  grid.addEventListener("drop", (e) => { e.preventDefault(); endDrag(true); });
  grid.addEventListener("dragend", () => endDrag(false));
  // changes in the form show on the page straight away
  list.addEventListener("change", toPage);
  list.addEventListener("click", (e) => { if (e.target.closest("[data-move]")) setTimeout(toPage, 0); });
  list.addEventListener("dragend", () => setTimeout(toPage, 0));
  // the order is saved as the form's rows, so line them up before saving
  form.addEventListener("submit", toForm);
})();

// Settings: play a sound effect to hear it (even with sound effects off)
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-sound-try]");
  if (!b) return;
  const had = document.body.dataset.sounds;
  if (had === undefined) document.body.dataset.sounds = "40";
  window.gtSfx?.(b.dataset.soundTry, b.dataset.soundTry === "score" ? 0.7 : 0);
  if (had === undefined) setTimeout(() => { delete document.body.dataset.sounds; }, 50);
});

// ---------- install as an app (PWA) ----------
if ("serviceWorker" in navigator && (location.protocol === "https:" || location.hostname === "localhost" || location.hostname === "127.0.0.1")) {
  window.addEventListener("load", () => navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => {}));
}

// ---------- the network button: no internet, this computer only, or hosting for other devices ----------
(() => {
  const b = document.querySelector("[data-net-status]");
  if (!b) return;
  const label = b.querySelector(".net-label");
  const base = b.title;
  const show = (d) => {
    if (!d) return;
    b.dataset.mode = d.mode;
    b.closest(".netmenu")?.setAttribute("data-mode", d.mode === "hosting" ? "server" : d.mode);
    const hosting = d.mode === "hosting", n = d.others || 0;
    if (label) label.textContent = hosting ? `${T("Hosting")} · ${n}` : T("Local PC");
    b.title = T("%s Click to change.", (hosting ? `Hosting as a server on ${d.address}: ${n} other device${n === 1 ? "" : "s"} connected in the last 5 minutes (${d.devices} in all).` : "For this computer only: other devices can't connect.") +
      (d.online ? " Online services are on." : " Online services are off: nothing goes to or comes from the internet."));
    b.setAttribute("aria-label", b.title);
    b.dataset.online = d.online ? "1" : "0";
    // two icons: who can open it (a screen for this computer, a TV for hosting),
    // and the internet (a globe, crossed out without it)
    const put = (box, want) => { const el = b.querySelector(box); if (el && el.dataset.ic !== want && window.gtSvg) { el.innerHTML = window.gtSvg(want); el.dataset.ic = want; } };
    put(".net-who", hosting ? "tv" : "monitor"); put(".net-web", d.online ? "globe" : "globe-off");
  };
  const poll = () => { if (!document.hidden) fetch("/net/status", { credentials: "same-origin" }).then((r) => r.ok ? r.json() : null).then(show).catch(() => {}); };
  poll(); setInterval(poll, 30000);
})();

// ---------- parts of the player that start again with the next episode ----------
// In full screen the next episode takes the player's place without a new page
// ("gt-player"); fn runs for each one and gets a signal that ends with it.
function gtOnPlayer(fn) {
  let ac = null;
  const run = () => { ac?.abort(); ac = new AbortController(); fn(ac.signal); };
  run(); document.addEventListener("gt-player", run);
}

// ---------- converted video or sound (HLS, fragmented MP4) ----------
// GoTracker cuts a converted file into pieces of 6 seconds (see convert.go).
// This plays them with the browser's Media Source, or hands the list to a
// browser that plays HLS itself (iPhone).
window.gtStream = (el, o) => {
  const SEG = 6, AHEAD = 36, me = Array.from(crypto.getRandomValues(new Uint8Array(6)), (b) => b.toString(16).padStart(2, "0")).join("");
  const q = `?c=${me}&a=${o.track || 0}`, pieces = Math.ceil(o.secs / SEG);
  const type = o.sound ? 'audio/mp4; codecs="mp4a.40.2"' : `video/mp4; codecs="avc1.6400${o.height > 1080 ? "34" : "2a"},mp4a.40.2"`;
  const MS = window.ManagedMediaSource || window.MediaSource;
  const life = new AbortController(), on = (t, ev, fn) => t.addEventListener(ev, fn, { signal: life.signal });
  let get = null, url = "";
  const stop = () => { life.abort(); get?.abort(); if (url) URL.revokeObjectURL(url); };
  if (!MS || !MS.isTypeSupported(type)) { el.src = `${o.base}/index.m3u8${q}`; on(el, "error", () => o.fail?.()); return { stop }; }
  const ms = new MS(); url = URL.createObjectURL(ms);
  if (window.ManagedMediaSource) el.disableRemotePlayback = true;
  let sb = null, busy = false, bad = 0, wantInit = true;
  const end = (t) => { for (let i = 0; i < sb.buffered.length; i++) if (sb.buffered.start(i) <= t + 0.25 && sb.buffered.end(i) > t) return sb.buffered.end(i); return t; };
  const done = () => new Promise((ok, no) => { sb.addEventListener("updateend", ok, { once: true }); sb.addEventListener("error", no, { once: true }); });
  const load = async (name) => {
    get = new AbortController();
    const r = await fetch(`${o.base}/${name}${q}`, { credentials: "same-origin", signal: get.signal });
    if (!r.ok) { const e = new Error((await r.text()).slice(0, 300) || r.statusText); e.status = r.status; throw e; }
    return r.arrayBuffer();
  };
  const cut = async (from, to) => { if (to > from) { const p = done(); sb.remove(from, to); await p; } };
  const pump = async () => {
    if (busy || !sb || life.signal.aborted || ms.readyState === "closed") return;
    busy = true;
    try {
      while (!life.signal.aborted) {
        const t = el.currentTime, to = end(t), n = Math.floor((to + 0.3) / SEG);
        if (n >= pieces || to >= o.secs - 0.1) { if (ms.readyState === "open" && !sb.updating) ms.endOfStream(); break; }
        if (to - t > AHEAD) break;
        if (wantInit) { const b = await load("init.mp4"), p = done(); sb.appendBuffer(b); await p; wantInit = false; }
        const b = await load(String(n).padStart(5, "0") + ".m4s");
        if (Math.abs(end(el.currentTime) - to) > SEG * 2) continue; // moved away while it loaded
        if (sb.buffered.length && sb.buffered.start(0) < el.currentTime - 60) await cut(0, el.currentTime - 30);
        const p = done(); sb.appendBuffer(b); await p;
        bad = 0;
        if (end(el.currentTime) <= to + 0.1 && Math.abs(el.currentTime - t) < 1) { if (n + 1 >= pieces) { ms.endOfStream(); break; } throw new Error("empty piece"); }
      }
    } catch (e) {
      if (life.signal.aborted) return;
      if (e.name === "AbortError") { busy = false; setTimeout(pump, 0); return; }
      if (e.name === "QuotaExceededError") await cut(0, Math.max(0, el.currentTime - 5)).catch(() => {});
      else if (e.status === 429 || e.status === 403 || ++bad > 3) { stop(); o.fail?.(e); return; }
      setTimeout(pump, 1200);
    }
    busy = false;
  };
  on(ms, "sourceopen", () => { if (sb) return; ms.duration = o.secs; sb = ms.addSourceBuffer(type); pump(); });
  on(el, "timeupdate", pump); on(el, "waiting", pump);
  on(el, "seeking", () => { if (sb && end(el.currentTime) - el.currentTime < 0.5) get?.abort(); pump(); });
  el.src = url;
  return { stop };
};

// ---------- the player's Quality list ----------
gtOnPlayer((life) => {
  const vp = document.getElementById("vplayer"), v = document.getElementById("video"), box = document.getElementById("vQuality");
  const m = /^pos-(\d+)-(\d+)$/.exec(vp?.dataset.key || "");
  window.gtQuality = null;
  if (!vp || !v || !m) return;
  const base = `/media/${m[1]}/${m[2]}`, KEY = "gt-vquality", file = v.getAttribute("src");
  const note = document.getElementById("vQualityNote"), hdrNote = document.getElementById("vHdr");
  let list = [], secs = 0, hdr = false, now = 0, track = 0, stream = null;
  v.dataset.file = file;
  const say = (t) => window.gtToast?.(t);
  life.addEventListener("abort", () => stream?.stop());
  const paint = () => {
    if (!box) return;
    box.hidden = !list.length; box.textContent = "";
    [{ height: 0, label: T("Original") }, ...list].forEach((c) => {
      const b = document.createElement("button"); b.type = "button"; b.dataset.q = c.height; b.setAttribute("aria-pressed", c.height === now);
      b.textContent = c.label; b.title = c.height ? T("Up to %s Mbit/s", (c.kbps / 1000).toFixed(1)) : T("The file as it is, without converting");
      box.append(b);
    });
    if (note && list.length) note.textContent = now ? (hdr ? T("GoTracker converts it while it plays, with HDR turned into normal colours. The file isn't changed.") : T("GoTracker converts it while it plays. The file isn't changed.")) : T("The original has the best picture. A smaller one helps on a slow connection.");
    if (hdrNote) {
      const wide = matchMedia("(dynamic-range: high)").matches;
      hdrNote.hidden = !hdr && !wide;
      hdrNote.querySelector("span").textContent = !hdr ? T("Your screen supports HDR.") : now ? T("HDR video, shown in normal colours at this quality.") : wide ? T("HDR video, and your screen shows HDR.") : T("HDR video, but this screen or browser isn't showing HDR. If the colours look pale, pick another quality.");
    }
  };
  const put = (h) => {
    const at = v.currentTime, play = !v.paused || (v.autoplay && at < 1), speed = v.playbackRate;
    stream?.stop(); stream = null;
    v.addEventListener("loadedmetadata", () => { if (at > 0.5) v.currentTime = at; v.playbackRate = speed; if (play) v.play().catch(() => {}); paint(); }, { once: true });
    now = h;
    if (h) {
      const k = window.gtAudioDrop?.(); if (k) track = k; // the track that was picked comes with the new quality
      stream = window.gtStream(v, { base: `${base}/hls/${h}`, secs, height: h, track, fail: (e) => { say(e?.message ? T(e.message) : T("This quality didn't work, so the original plays")); put(0); } });
    } else { v.src = file; if (track) track = 0; window.gtAudioBack?.(); }
    paint();
  };
  // what plays by itself when the browser can't play the file
  const rescue = () => { if (now || !list.length) return false; put((list.find((c) => c.height <= 1080) || list[list.length - 1]).height); say(T("This browser can't play this file, so GoTracker converts it while it plays")); return true; };
  window.gtQuality = {
    converted: () => now > 0, can: () => list.length > 0, secs: () => secs,
    track: (k) => { track = k; if (now) put(now); },
    ready: fetch(`${base}/info`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).then((j) => {
      if (life.aborted) return;
      list = j.qualities || []; secs = j.probe?.duration || 0; hdr = !!j.probe?.hdr;
      paint();
      let want = 0; try { want = +localStorage.getItem(KEY) || 0; } catch (e) {}
      const src = Math.max(j.probe?.height || 0, (j.probe?.width || 0) * 9 / 16);
      if (v.error?.code === 4 || (v.readyState > 0 && !v.videoWidth)) rescue();
      else if (want && want < src * 0.95 && list.some((c) => c.height === want)) put(want); // the size picked last, for larger files
    }).catch(() => {}),
  };
  v.addEventListener("error", () => { if (v.error?.code === 4) rescue(); });
  v.addEventListener("loadeddata", () => { if (!v.videoWidth) rescue(); });
  box?.addEventListener("click", (e) => {
    const b = e.target.closest("[data-q]"); if (!b || +b.dataset.q === now) return;
    try { if (+b.dataset.q) localStorage.setItem(KEY, b.dataset.q); else localStorage.removeItem(KEY); } catch (err) {}
    put(+b.dataset.q);
  });
});

// ---------- Cast: TVs on this network, and the browser's own casting ----------
gtOnPlayer((life) => {
  const v = document.getElementById("video"), box = document.querySelector(".vov-cast"), page = document.querySelector(".player-page");
  if (!v || !box || !page) return;
  const btn = box.querySelector("button"), pop = box.querySelector(".vov-audiopop"), stage = document.getElementById("vStage");
  const say = (t) => window.gtToast?.(t), csrf = document.body.dataset.csrf || "";
  const file = (document.getElementById("vplayer").dataset.key || "").split("-")[2] || "0";
  const post = (u, d) => fetch(u, { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, body: new URLSearchParams({ ...d, csrf }) })
    .then(async (r) => { const j = await r.json().catch(() => ({})); if (!r.ok) throw new Error(j.error ? T(j.error) : T("Failed")); return j; });
  const item = (text, small, go) => { const b = document.createElement("button"); b.type = "button"; b.setAttribute("role", "menuitem"); b.textContent = text; if (small) { const s = document.createElement("small"); s.textContent = small; b.append(s); } b.addEventListener("click", (e) => { e.stopPropagation(); pop.hidden = true; go(); }); return b; };
  const line = (text) => { const p = document.createElement("p"); p.textContent = text; return p; };
  let own = false, on = null, timer = 0, moving = 0, bar = null;
  // the browser's own: AirPlay in Safari, Chromecast in Chrome and Edge
  const airplay = !!v.webkitShowPlaybackTargetPicker;
  if (airplay) own = true;
  else if (v.remote) { v.remote.watchAvailability((ok) => { own = ok; }).catch(() => { own = true; }); ["connect", "disconnect"].forEach((e) => v.remote.addEventListener(e, () => btn.classList.toggle("on", v.remote.state === "connected"))); }
  const browserCast = () => {
    if (window.gtQuality?.converted()) { say(T("Pick the original quality first: a converted video can't be cast from the browser")); return; }
    if (airplay) v.webkitShowPlaybackTargetPicker(); else v.remote.prompt().catch((e) => { if (e.name !== "AbortError") say(T("Couldn't find a device to cast to on this network")); });
  };
  const open = async () => {
    pop.textContent = ""; pop.hidden = false;
    if (on) { pop.append(item(T("Stop playing on %s", on.name), "", stopTV)); return; }
    if (own) pop.append(item(airplay ? T("AirPlay…") : T("Chromecast, with this browser…"), "", browserCast));
    else pop.append(line(T("Chromecast and AirPlay: this browser found no device, or can't cast here. It works in Chrome, Edge and Safari, over HTTPS or on this computer.")));
    if (box.dataset.tv !== "1") return;
    const wait = line(T("Looking for TVs on this network…")); pop.append(wait);
    let j = {}; try { j = await fetch("/cast/devices", { credentials: "same-origin" }).then((r) => r.json()); } catch (e) { j = { error: T("Failed") }; }
    if (pop.hidden || life.aborted) return;
    wait.remove();
    (j.devices || []).forEach((d) => pop.append(item(d.name, d.model, () => startTV(d))));
    if (j.error) pop.append(line(T(j.error))); else if (!j.devices?.length) pop.append(line(T("No TV answered. It has to be on, on the same network, and support DLNA.")));
  };
  const startTV = async (d) => {
    say(T("Starting on %s…", d.name)); btn.classList.add("busy"); v.pause();
    try {
      await post("/cast/play", { device: d.id, entry: page.dataset.entry, f: file, pos: v.currentTime.toFixed(1) });
      begin(d); try { sessionStorage.setItem("gt-cast", JSON.stringify(d)); } catch (e) {}
    } catch (e) { say(e.message); }
    btn.classList.remove("busy");
  };
  const quit = () => { clearInterval(timer); bar?.remove(); bar = null; on = null; btn.classList.remove("on"); };
  const stopTV = async () => { quit(); try { sessionStorage.removeItem("gt-cast"); } catch (e) {} try { await post("/cast/do", { action: "stop" }); } catch (e) { say(e.message); } };
  // while it plays on the TV this page is its remote: play, pause and the bar
  // move the TV, and the position comes back from it (so it is remembered and
  // the episode is marked as watched like any other)
  const begin = (d) => {
    on = { ...d, playing: true, seen: false }; btn.classList.add("on");
    bar = document.createElement("div"); bar.className = "v-castbar"; bar.setAttribute("role", "status");
    const t = document.createElement("span"), pp = document.createElement("button"), x = document.createElement("button");
    t.textContent = T("Playing on %s", d.name); pp.type = x.type = "button"; pp.className = x.className = "btn small"; pp.textContent = T("Pause"); x.textContent = T("Stop");
    pp.addEventListener("click", (e) => { e.stopPropagation(); toggle(); }); x.addEventListener("click", (e) => { e.stopPropagation(); stopTV(); });
    bar.append(t, pp, x); stage.append(bar); on.pp = pp;
    timer = setInterval(poll, 2000);
  };
  const toggle = () => { if (!on) return; on.playing = !on.playing; on.hold = Date.now(); on.pp.textContent = on.playing ? T("Pause") : T("Play"); post("/cast/do", { action: on.playing ? "play" : "pause" }).catch((e) => say(e.message)); };
  const poll = async () => {
    const j = await fetch("/cast/state", { credentials: "same-origin" }).then((r) => r.json()).catch(() => null);
    if (!on || !j || life.aborted) return;
    if (!j.casting) { quit(); return; }
    const s = j.state; if (!s) return;
    if (s.playing) on.seen = true;
    if (s.stopped && on.seen) { // finished, or stopped with the TV's remote
      const next = document.getElementById("nextLink"), over = v.duration && v.currentTime > v.duration * 0.9 && document.getElementById("vAuto")?.checked;
      quit();
      if (over && next) location.href = next.href; else { try { sessionStorage.removeItem("gt-cast"); } catch (e) {} say(T("Playing on the TV has ended")); }
      return;
    }
    if (Date.now() - (on.hold || 0) > 3000 && on.playing !== s.playing && !s.stopped) { on.playing = s.playing; on.pp.textContent = s.playing ? T("Pause") : T("Play"); }
    if (s.pos > 0 && Date.now() - (on.hold || 0) > 3000) { moving = Date.now(); v.currentTime = s.pos; }
  };
  v.addEventListener("play", () => { if (on) { v.pause(); toggle(); } });
  v.addEventListener("seeked", () => { if (on && Date.now() - moving > 1500) { on.hold = Date.now(); post("/cast/do", { action: "seek", pos: v.currentTime.toFixed(1) }).catch((e) => say(e.message)); } });
  btn.addEventListener("click", (e) => { e.stopPropagation(); if (pop.hidden) open(); else pop.hidden = true; });
  document.addEventListener("click", (e) => { if (!pop.hidden && !e.target.closest(".vov-cast")) pop.hidden = true; }, { signal: life });
  life.addEventListener("abort", quit);
  // the next episode goes on on the same TV
  try { const d = JSON.parse(sessionStorage.getItem("gt-cast") || "null"); if (d?.id && box.dataset.tv === "1") startTV(d); } catch (e) {}
});

// spoiler protection: click an unwatched episode to show it
document.addEventListener("click", (e) => {
  if (!document.body.classList.contains("spoil-guard")) return;
  const row = e.target.closest(".ep-row:not(.seen):not(.revealed)");
  if (!row || e.target.closest("button, a, input")) return;
  e.preventDefault(); e.stopPropagation();
  row.classList.add("revealed");
}, true);

// ---------- your score for a whole season (saved as you leave the box) ----------
document.addEventListener("change", async (e) => {
  const f = e.target.closest("form[data-season-rate]");
  if (!f || e.target.name !== "score") return;
  const fd = new FormData(f);
  const tok = document.querySelector('meta[name="csrf"]')?.content || document.querySelector("input[name=csrf]")?.value || "";
  fd.set("csrf", tok);
  try {
    const r = await fetch(`/entry/${encodeURIComponent(f.dataset.seasonRate)}/season-score`, { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json" } });
    const d = await r.json();
    if (!r.ok) throw new Error(d.error || "failed");
    let out = f.querySelector(".sc-myscore");
    if (!out) { out = document.createElement("span"); out.className = "small sc-myscore"; (e.target.closest(".sc-rate-box") || e.target.closest("label")).after(out); }
    out.textContent = d.display || "";
    f.classList.toggle("rated", !!d.display);
    const lb = f.querySelector(".sc-rate-label");
    if (lb) lb.textContent = d.display ? T("Your score") : T("Rate season %s", fd.get("season"));
    window.gtToast?.(d.display ? T("Season score: %s", d.display) : T("Season score cleared"));
  } catch (err) { window.gtToast?.(T("Couldn't save the season score")); }
});
document.addEventListener("submit", (e) => { if (e.target.matches("form[data-season-rate]")) e.preventDefault(); });
// clicking anywhere on the season score pill puts the cursor in its box
document.addEventListener("click", (e) => { const b = e.target.closest(".sc-rate-box"); if (b && e.target.tagName !== "INPUT") b.querySelector("input")?.focus(); });
// a comment marked as a spoiler shows when clicked
document.addEventListener("click", (e) => { const c = e.target.closest(".comment.spoiler:not(.shown)"); if (c && !e.target.closest("button, a")) c.classList.add("shown"); });

// Next up: Collected (owned) in one click; after Watched, the card shows the next one
document.addEventListener("click", async (e) => {
  const b = e.target.closest(".nu-owned");
  if (!b) return;
  e.preventDefault();
  try {
    const tok = document.querySelector("input[name=csrf]")?.value || "";
    const r = await fetch(`/entry/${b.dataset.entry}/quick`, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/x-www-form-urlencoded" }, body: new URLSearchParams({ action: "owned", csrf: tok }) });
    const j = await r.json();
    if (!r.ok) throw new Error(j.error || "failed");
    b.classList.toggle("on", !!j.owned);
    b.lastChild.textContent = j.owned ? ` ${T("Owned")}` : ` ${T("I own it")}`;
    window.gtToast?.(j.owned ? T("Marked as owned") : T("No longer marked as owned"));
  } catch (err) { window.gtToast?.(T("Couldn't change it")); }
});

// ---------- Connect Trakt / Simkl: wait for the code to be entered ----------
(() => {
  const box = document.querySelector("[data-connect]");
  if (!box) return;
  const state = box.querySelector("[data-connect-state]");
  const every = Math.max(2, parseInt(box.dataset.every, 10) || 5) * 1000;
  const tick = async () => {
    try {
      const fd = new FormData(); fd.set("csrf", box.querySelector("input[name=csrf]")?.value || "");
      const r = await fetch(box.dataset.connect, { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json" } });
      const j = await r.json();
      if (j.ok) { state.textContent = T("Connected! Taking you back…"); setTimeout(() => { location.href = "/data#sync"; }, 900); return; }
      if (!r.ok) { state.textContent = j.error || T("Something went wrong"); return; }
    } catch (e) { /* try again */ }
    setTimeout(tick, every);
  };
  setTimeout(tick, every);
})();

// ---------- sidebar: libraries with no entries sit behind "Show N empty" ----------
(() => {
  const b = document.querySelector("[data-show-empty]");
  if (!b) return;
  const g = b.closest(".nav-group"), label = b.querySelector("[data-se-label]"), text = label.textContent;
  let on = false;
  try { on = localStorage.getItem("gt-show-empty") === "1"; } catch (e) { /* private mode */ }
  const paint = () => { g.classList.toggle("show-empty", on); b.setAttribute("aria-expanded", String(on)); label.textContent = on ? T("Hide empty") : text; };
  paint();
  b.addEventListener("click", () => { on = !on; try { localStorage.setItem("gt-show-empty", on ? "1" : "0"); } catch (e) { /* private mode */ } paint(); });
})();

// ---------- sidebar groups fold (remembered in this browser) ----------
(() => {
  const groups = Array.from(document.querySelectorAll(".sidebar .nav-group"));
  if (!groups.length || document.body.classList.contains("side-top")) return;
  const keyOf = (g) => g.querySelector(".nav-label span")?.textContent.trim() || "";
  let folded;
  try { folded = JSON.parse(localStorage.getItem("gt-nav-folded") || "null"); } catch (e) { folded = null; }
  if (!Array.isArray(folded)) folded = groups.slice(-1).map(keyOf); // Tools starts folded
  const save = () => { try { localStorage.setItem("gt-nav-folded", JSON.stringify(folded)); } catch (e) { /* private mode */ } };
  groups.forEach((g) => {
    const label = g.querySelector(".nav-label"), k = keyOf(g);
    if (!label || !k) return;
    label.setAttribute("role", "button");
    const paint = () => { const f = folded.includes(k) && !g.querySelector("a.active"); g.classList.toggle("folded", f); label.setAttribute("aria-expanded", String(!f)); };
    const flip = () => { folded = folded.includes(k) ? folded.filter((x) => x !== k) : folded.concat(k); save(); paint(); };
    label.addEventListener("click", (e) => { if (e.target.closest("a, button")) return; flip(); });
    label.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); flip(); } });
    paint();
  });
})();

// ---------- library: "Playable first" (the server remembers it for each library, like the sort) ----------
document.addEventListener("click", (e) => {
  const b = e.target.closest?.("[data-playable-toggle]"), f = b && b.closest("form"), i = f && f.querySelector("input[name=playable]");
  if (!i) return;
  const on = i.value !== "1";
  i.value = on ? "1" : "0";
  b.classList.toggle("on", on); b.setAttribute("aria-pressed", on ? "true" : "false");
  f.requestSubmit();
});

// ---------- pick one of your titles: cover, kind and description as you type ----------
(() => {
  // picked(id, title): instead of sending the form it is in
  window.gtTitlePick = (box, picked) => {
    const hid = box.querySelector("input[type=hidden]"), q = box.querySelector(".title-pick-q"), list = box.querySelector(".title-pick-list");
    if (!hid || !q || !list) return;
    let t = 0, seq = 0;
    const choose = (id, title) => { hid.value = id; q.value = title; list.hidden = true; if (picked) picked(id, title); else hid.form?.requestSubmit(); };
    const el = (tag, cls, text) => { const n = document.createElement(tag); if (cls) n.className = cls; if (text) n.textContent = text; return n; };
    q.addEventListener("input", () => {
      clearTimeout(t);
      const v = q.value.trim();
      if (!v) { list.hidden = true; if (hid.value) choose("", ""); return; }
      if (v.length < 2) return;
      t = setTimeout(async () => {
        const my = ++seq;
        const hits = await fetch(`/find/titles?q=${encodeURIComponent(v)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : [])).catch(() => []);
        if (my !== seq) return;
        list.textContent = "";
        hits.forEach((h) => {
          const b = el("button", "tp-hit"); b.type = "button";
          if (h.img) { const im = new Image(); im.src = h.img; im.alt = ""; im.loading = "lazy"; b.append(im); } else b.append(el("span", "tp-noimg"));
          const txt = el("span", "tp-text");
          txt.append(el("b", "", h.title), el("small", "", h.sub));
          if (h.desc) txt.append(el("span", "tp-desc", h.desc));
          b.append(txt);
          b.addEventListener("click", () => choose(h.id, h.title));
          list.append(b);
        });
        if (!hits.length) list.append(el("p", "muted small tp-none", T("None of your titles match “%s”.", v)));
        list.hidden = false;
      }, 200);
    });
    q.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); list.querySelector("button")?.click(); }
      if (e.key === "Escape") list.hidden = true;
      if (e.key === "ArrowDown" && !list.hidden) { e.preventDefault(); list.querySelector("button")?.focus(); }
    });
    list.addEventListener("keydown", (e) => {
      const items = [...list.querySelectorAll("button")], i = items.indexOf(document.activeElement);
      if (e.key === "ArrowDown") { e.preventDefault(); items[Math.min(i + 1, items.length - 1)]?.focus(); }
      if (e.key === "ArrowUp") { e.preventDefault(); if (i <= 0) q.focus(); else items[i - 1].focus(); }
      if (e.key === "Escape") { list.hidden = true; q.focus(); }
    });
    document.addEventListener("click", (e) => { if (!box.contains(e.target)) list.hidden = true; });
  };
  document.querySelectorAll("[data-title-pick]").forEach((box) => window.gtTitlePick(box));
})();

// ---------- add / edit entry: cast & characters, with pictures as you type ----------
(() => {
  const box = document.querySelector("[data-cast-edit]");
  if (box) {
    const rows = box.querySelector(".cast-rows");
    const el = (tag, cls, text) => { const n = document.createElement(tag); if (cls) n.className = cls; if (text) n.textContent = text; return n; };
    const setFace = (row, shown) => {
      const face = row.querySelector(".cast-face");
      face.textContent = "";
      if (shown) { const im = new Image(); im.alt = ""; im.src = shown; face.append(im); }
    };
    const wire = (row) => {
      row.querySelector("[data-cast-remove]").addEventListener("click", () => row.remove());
      row.querySelectorAll("[data-person-pick]").forEach((inp) => {
        const list = inp.parentElement.querySelector(".pick-list");
        let t = 0, seq = 0;
        inp.addEventListener("input", () => {
          clearTimeout(t);
          const v = inp.value.trim();
          if (v.length < 2) { list.hidden = true; return; }
          t = setTimeout(async () => {
            const my = ++seq;
            const hits = await fetch(`/find/people?kind=${inp.dataset.personPick}&q=${encodeURIComponent(v)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : [])).catch(() => []);
            if (my !== seq) return;
            list.textContent = "";
            hits.forEach((h) => {
              const b = el("button", "tp-hit"); b.type = "button";
              if (h.img) { const im = new Image(); im.src = h.img; im.alt = ""; b.append(im); } else b.append(el("span", "tp-noimg"));
              const txt = el("span", "tp-text"); txt.append(el("b", "", h.name));
              if (h.other) txt.append(el("small", "", (h.kind === "character" ? `${T("Played by")} ` : `${T("Plays")} `) + h.other));
              if (h.desc) txt.append(el("span", "tp-desc", h.desc));
              b.append(txt);
              b.addEventListener("click", () => {
                inp.value = h.name; list.hidden = true;
                const img = row.querySelector("[name=cast_img]"), act = row.querySelector("[name=cast_actimg]");
                if (h.kind === "character") {
                  if (h.src) { if (img.value && !act.value) act.value = img.value; img.value = h.src; }
                  const person = row.querySelector("[name=cast_name]");
                  if (!person.value && h.other) person.value = h.other;
                  if (h.img) setFace(row, h.img);
                } else if (h.src) {
                  if (img.value && row.querySelector("[name=cast_char]").value) act.value = h.src;
                  else { img.value = h.src; setFace(row, h.img); }
                }
              });
              list.append(b);
            });
            list.hidden = !hits.length;
          }, 200);
        });
        inp.addEventListener("keydown", (e) => { if (e.key === "Escape") list.hidden = true; if (e.key === "ArrowDown" && !list.hidden) { e.preventDefault(); list.querySelector("button")?.focus(); } });
        document.addEventListener("click", (e) => { if (!inp.parentElement.contains(e.target)) list.hidden = true; });
      });
    };
    rows.querySelectorAll(".cast-row").forEach(wire);
    box.querySelector("[data-cast-add]").addEventListener("click", () => {
      const tpl = rows.querySelector(".cast-row");
      let row;
      if (tpl) {
        row = tpl.cloneNode(true);
        row.querySelectorAll("input").forEach((i) => { i.value = i.name === "cast_idx" ? "-1" : ""; });
        row.querySelector(".cast-face").textContent = "";
        row.querySelectorAll(".pick-list").forEach((l) => { l.textContent = ""; l.hidden = true; });
      } else {
        row = el("div", "cast-row");
        row.innerHTML = `<input type="hidden" name="cast_idx" value="-1"><span class="cast-face"></span><span class="cast-field"><input name="cast_name" placeholder="${TH("Person (actor, voice)")}" aria-label="${TH("Person")}" autocomplete="off" data-person-pick="person"><span class="pick-list" hidden></span></span><span class="cast-field"><input name="cast_char" placeholder="${TH("Character")}" aria-label="${TH("Character")}" autocomplete="off" data-person-pick="character"><span class="pick-list" hidden></span></span><input name="cast_role" placeholder="${TH("Main, Supporting…")}" aria-label="${TH("Role")}" class="cast-role"><input type="hidden" name="cast_img"><input type="hidden" name="cast_actimg"><button type="button" class="icon-btn" data-cast-remove aria-label="${TH("Remove")}" title="${TH("Remove")}">${svgIcon("x")}</button>`;
      }
      rows.append(row); wire(row);
      row.querySelector("[name=cast_name]").focus();
    });
  }
  // the year follows the release date; type one only when there's no date
  const rel = document.querySelector("input[name=release_date]"), yr = document.querySelector("input[name=year]");
  if (rel && yr) {
    const sync = () => {
      const y = /^(\d{4})/.exec(rel.value || "");
      yr.readOnly = !!y; yr.title = y ? T("Comes from the release date") : T("Only when the exact release date isn't known");
      if (y) yr.value = y[1];
    };
    rel.addEventListener("input", sync); rel.addEventListener("change", sync); sync();
  }
})();

// ---------- add / edit entry: a cover or background from the clipboard ----------
(() => {
  const put = (input, blob) => {
    const ext = (blob.type.split("/")[1] || "png").replace("jpeg", "jpg");
    const dt = new DataTransfer();
    dt.items.add(new File([blob], `pasted.${ext}`, { type: blob.type }));
    input.files = dt.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
    window.gtToast?.(T("Picture pasted — it's used when you save"));
  };
  document.querySelectorAll("[data-paste-into]").forEach((b) => b.addEventListener("click", async () => {
    const input = b.form?.querySelector(`input[name="${b.dataset.pasteInto}"]`);
    if (!input) return;
    try {
      const items = await navigator.clipboard.read();
      for (const it of items) {
        const type = it.types.find((t) => t.startsWith("image/"));
        if (type) { put(input, await it.getType(type)); return; }
      }
      window.gtToast?.(T("There's no picture on the clipboard. Copy one first."));
    } catch (e) { window.gtToast?.(T("The browser didn't allow reading the clipboard. Press Ctrl+V on the page instead.")); }
  }));
  // Ctrl+V with a picture while the Media part of the form is open: the cover
  const pane = document.querySelector('[data-me-pane="media"]');
  if (pane) document.addEventListener("paste", (e) => {
    if (pane.hidden || e.target.closest("input:not([type=file]), textarea")) return;
    const f = [...(e.clipboardData?.files || [])].find((x) => x.type.startsWith("image/"));
    const input = pane.querySelector('input[name="cover_file"]');
    if (f && input) { e.preventDefault(); put(input, f); }
  });
})();

// ---------- command palette (Ctrl+K / ⌘K): jump to anything, or run an action ----------
(() => {
  if (document.body.classList.contains("tv-body") || !document.querySelector(".sidebar")) return;
  const csrf = document.body.dataset.csrf || "";
  const norm = (t) => String(t || "").toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "");
  let dlg = null, inp = null, list = null, items = [], sel = 0, seq = 0, timer = 0;
  const quick = async (id, body, say) => {
    const r = await fetch(`/entry/${id}/quick`, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": csrf },
      body: new URLSearchParams({ csrf, ...body }) });
    if (!r.ok) { window.gtToast?.(T("That didn't work: %s", r.status)); return; }
    window.gtToast?.(say);
    if (location.pathname === `/entry/${id}`) setTimeout(() => location.reload(), 500);
  };
  // what you can do on this page
  const actions = () => {
    const out = [];
    const qb = document.getElementById("quickbar");
    if (qb && qb.dataset.entry) {
      const id = qb.dataset.entry, name = (document.querySelector(".entry-head h1, h1")?.textContent || "this title").trim();
      out.push({ label: T("Mark the next episode / chapter done"), sub: name, ic: "plus", run: () => quick(id, { action: "inc" }, T("+1 progress")) });
      out.push({ label: T("Undo one episode / chapter"), sub: name, ic: "minus", run: () => quick(id, { action: "dec" }, "−1 progress") });
      out.push({ label: T("Toggle favourite"), sub: name, ic: "heart", run: () => quick(id, { action: "favorite" }, T("Favourite changed")) });
      out.push({ label: T("Toggle owned"), sub: name, ic: "box", run: () => quick(id, { action: "owned" }, T("Owned changed")) });
      let sts = [];
      try { sts = JSON.parse(document.getElementById("gtStatuses")?.textContent || "[]") || []; } catch (e) { sts = []; }
      sts.forEach((s) => out.push({ label: T("Set status: %s", s.l.trim()), sub: name, ic: "flag", run: () => quick(id, { action: "status", value: s.v }, T("Status: %s", s.l.trim())) }));
      const play = document.querySelector('a[href^="/play/"]');
      if (play) out.push({ label: T("Play"), sub: (play.textContent || "").trim() || name, ic: "play", url: play.getAttribute("href") });
      out.push({ label: T("Find similar titles"), sub: name, ic: "layers", url: `/library/all?similar=${id}` });
      const meta = document.querySelector('a[href$="/meta"], a[href*="/metadata"]');
      if (meta) out.push({ label: T("Edit metadata"), sub: name, ic: "edit", url: meta.getAttribute("href") });
    }
    const pickBtn = [...document.querySelectorAll("a, button")].find((b) => /^\s*Pick one for me\s*$/i.test(b.textContent));
    if (pickBtn) out.push({ label: T("Pick one for me"), sub: T("A random title from this tab"), ic: "shuffle", run: () => pickBtn.click() });
    out.push({ label: T("Add an entry"), sub: T("Look it up, or type it in"), ic: "plus", url: "/manual" });
    const vp = document.querySelector("[data-view-pick]");
    if (vp) out.push({ label: T("Switch to the TV view"), sub: T("Full screen, for a remote or a controller"), ic: "tv", run: () => { vp.value = "tv"; vp.dispatchEvent(new Event("change")); } });
    const st = document.getElementById("sideToggle");
    if (st) out.push({ label: T("Collapse / expand the sidebar"), sub: "", ic: "sidebar", run: () => st.click() });
    return out.map((a) => ({ ...a, group: T("Actions") }));
  };
  // every page in the sidebar and the user menu
  const pages = () => {
    const seen = new Set(), out = [];
    document.querySelectorAll(".sidebar nav a[href], .user-menu a[href], .menu a[href^='/']").forEach((a) => {
      const href = a.getAttribute("href"), label = (a.querySelector("span")?.textContent || a.textContent || "").trim();
      if (!href || href.startsWith("#") || !label || seen.has(href)) return;
      seen.add(href); out.push({ label, sub: href, url: href, group: T("Pages"), ic: "arrow" });
    });
    return out;
  };
  const score = (it, q) => { const l = norm(it.label), s = norm(it.sub); if (!q) return 1; if (l.startsWith(q)) return 3; if (l.includes(q)) return 2; return q.split(/\s+/).every((w) => l.includes(w) || s.includes(w)) ? 1 : 0; };
  const paint = () => {
    list.textContent = "";
    let group = "";
    items.forEach((it, i) => {
      if (it.group !== group) { group = it.group; const h = document.createElement("div"); h.className = "cp-head"; h.textContent = group; list.append(h); }
      const row = document.createElement(it.url ? "a" : "button");
      row.className = "cp-item" + (i === sel ? " on" : ""); row.setAttribute("role", "option"); row.setAttribute("aria-selected", i === sel);
      if (it.url) row.href = it.url; else row.type = "button";
      if (it.img) { const im = document.createElement("img"); im.src = it.img; im.alt = ""; im.loading = "lazy"; row.append(im); }
      else { const ic = document.createElement("span"); ic.className = "cp-ic"; ic.setAttribute("aria-hidden", "true"); { const k = { arrow: "arrow-right" }[it.ic] || it.ic; ic.innerHTML = svgIcon(ICONS[k] ? k : "info"); } row.append(ic); }
      const t = document.createElement("span"); t.className = "cp-text";
      const b = document.createElement("b"); b.textContent = it.label; t.append(b);
      if (it.sub) { const sm = document.createElement("small"); sm.textContent = it.sub; t.append(sm); }
      row.append(t);
      if (it.entry) {
        const plus = document.createElement("button"); plus.type = "button"; plus.className = "cp-mini"; plus.textContent = "+1"; plus.title = T("Mark the next episode / chapter done");
        plus.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); quick(it.entry, { action: "inc" }, "+1 · " + it.label); });
        row.append(plus);
      }
      row.addEventListener("click", (e) => { if (!it.url) { e.preventDefault(); close(); it.run?.(); } else close(); });
      row.addEventListener("mousemove", () => { if (sel !== i) { sel = i; mark(); } });
      list.append(row);
    });
    if (!items.length) { const p = document.createElement("p"); p.className = "cp-empty muted"; p.textContent = T("Nothing found. Try other words."); list.append(p); }
  };
  const mark = () => { list.querySelectorAll(".cp-item").forEach((r, i) => { r.classList.toggle("on", i === sel); r.setAttribute("aria-selected", i === sel); }); list.querySelectorAll(".cp-item")[sel]?.scrollIntoView({ block: "nearest" }); };
  const update = () => {
    const q = norm(inp.value.trim());
    const local = [...actions(), ...pages()].map((it) => ({ it, s: score(it, q) })).filter((x) => x.s > 0);
    local.sort((a, b) => b.s - a.s);
    const byGroup = (g, n) => local.filter((x) => x.it.group === g).slice(0, q ? n : (g === T("Actions") ? 8 : 6)).map((x) => x.it);
    items = [...byGroup(T("Actions"), 8), ...byGroup(T("Pages"), 6)]; sel = 0; paint();
    clearTimeout(timer);
    if (q.length < 2) return;
    const my = ++seq;
    timer = setTimeout(async () => {
      const [found, sets] = await Promise.all([
        fetch(`/find?q=${encodeURIComponent(inp.value.trim())}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).catch(() => ({})),
        fetch(`/settings/find?q=${encodeURIComponent(inp.value.trim())}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)).catch(() => null),
      ]);
      if (my !== seq) return;
      const more = [];
      (found.titles || []).slice(0, 6).forEach((x) => { const m = /^\/entry\/(\d+)/.exec(x.url || ""); more.push({ label: x.label, sub: x.sub, img: x.img, url: x.url, group: T("Your titles"), entry: m && !x.done ? m[1] : "" }); });
      [["people", T("People")], ["characters", T("Characters")], ["studios", T("Studios")], ["tags", T("Genres & tags")]].forEach(([k, g]) => (found[k] || []).slice(0, 3).forEach((x) => more.push({ label: x.label, sub: x.sub, img: x.img, url: x.url, group: g })));
      (sets?.results || []).slice(0, 5).forEach((x) => more.push({ label: x.label, sub: x.where, url: x.url, group: T("Settings"), ic: "settings" }));
      const keepSel = items[sel];
      items = [...items.filter((x) => x.group === T("Actions")), ...more, ...items.filter((x) => x.group === T("Pages"))];
      sel = Math.max(0, items.indexOf(keepSel)); paint();
    }, 160);
  };
  const close = () => { if (dlg?.open) dlg.close(); };
  const open = () => {
    if (!dlg) {
      dlg = document.createElement("dialog"); dlg.className = "cpal"; dlg.setAttribute("aria-label", T("Command palette"));
      dlg.innerHTML = `<div class="cp-box"><input type="search" class="cp-input" placeholder="${TH("Search titles, pages, settings and actions…")}" aria-label="${TH("Command")}" autocomplete="off" spellcheck="false"><div class="cp-list" role="listbox"></div><div class="cp-foot muted small"><span><kbd>↑</kbd><kbd>↓</kbd> ${TH("move")}</span><span><kbd>Enter</kbd> ${TH("open")}</span><span><kbd>${TH("Esc")}</kbd> ${TH("close")}</span></div></div>`;
      document.body.append(dlg);
      inp = dlg.querySelector(".cp-input"); list = dlg.querySelector(".cp-list");
      inp.addEventListener("input", update);
      inp.addEventListener("keydown", (e) => {
        if (e.key === "ArrowDown") { e.preventDefault(); sel = Math.min(items.length - 1, sel + 1); mark(); }
        else if (e.key === "ArrowUp") { e.preventDefault(); sel = Math.max(0, sel - 1); mark(); }
        else if (e.key === "Enter") { e.preventDefault(); const it = items[sel]; if (!it) return; close(); if (it.url) { if (e.ctrlKey || e.metaKey) window.open(it.url, "_blank"); else location.href = it.url; } else it.run?.(); }
      });
      dlg.addEventListener("click", (e) => { if (e.target === dlg) close(); });
    }
    inp.value = ""; update();
    dlg.showModal(); inp.focus();
  };
  window.gtPalette = open;
  document.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "k") { e.preventDefault(); if (dlg?.open) close(); else open(); }
  });
})();

// ---------- smart lists: "Save as smart list" on library pages ----------
(() => {
  const dlg = document.getElementById("smartDlg");
  if (!dlg) return;
  document.querySelector("[data-smart-open]")?.addEventListener("click", () => { dlg.showModal(); dlg.querySelector("input[name=name]")?.focus(); });
  dlg.querySelector("[data-close]")?.addEventListener("click", () => dlg.close());
  dlg.addEventListener("click", (e) => { if (e.target === dlg) dlg.close(); });
})();

// ---------- seasonal chart: one click to Plan to watch ----------
document.addEventListener("click", async (e) => {
  const b = e.target.closest("[data-season-plan], [data-radar-add]");
  if (!b) return;
  b.disabled = true; const was = b.innerHTML; b.textContent = T("Adding…");
  const csrf = document.body.dataset.csrf || "";
  try {
    const r = await fetch("/add", { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": csrf },
      body: new URLSearchParams({ csrf, provider: b.dataset.provider || "anilist", id: b.dataset.id, type: b.dataset.type || "anime", status: "planned" }) });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.status);
    const a = document.createElement("a"); a.className = "btn small ghost on"; a.href = j.url; a.innerHTML = `${svgIcon("check")} ${TH("Plan to watch")}`;
    b.replaceWith(a); window.gtToast?.(T("Added “%s” to Planned", b.dataset.title));
  } catch (err) { b.disabled = false; b.innerHTML = was; window.gtToast?.(T("Couldn't add it: %s", err.message)); }
});

// ---------- every page answers at once: ghost placeholders while things load ----------
// ---------- library: its main buttons stay at the top while scrolling ----------
(() => {
  const pins = [...document.querySelectorAll(".content [data-pin]")].sort((a, b) => a.dataset.pin - b.dataset.pin);
  const bar = document.querySelector(".topbar");
  if (!pins.length || !bar || !window.IntersectionObserver) return;
  const box = document.createElement("div");
  box.className = "top-pins";
  box.setAttribute("aria-label", T("Library actions"));
  box.setAttribute("aria-hidden", "true");
  const copies = pins.map((o) => {
    const c = document.createElement(o.tagName === "A" ? "a" : "button");
    if (o.tagName === "A") c.href = o.getAttribute("href"); else c.type = "button";
    c.className = o.className.replace(/\bon\b/, "") + " small";
    c.innerHTML = o.innerHTML;
    c.title = o.title || o.textContent.trim();
    c.tabIndex = -1; // hidden until pinned
    if (o.tagName !== "A") c.addEventListener("click", (e) => {
      e.preventDefault();
      // a menu (Owned's Add) opens where it is
      if (o.tagName === "SUMMARY") { o.scrollIntoView({ block: "center", behavior: gtSmooth() }); o.parentElement.open = true; return; }
      o.click();
    });
    // Select shows its state (Done / Select) like the button it copies
    new MutationObserver(() => { c.innerHTML = o.innerHTML; c.classList.toggle("on", o.classList.contains("on")); }).observe(o, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["class"] });
    box.append(c);
    return c;
  });
  // with status tabs, the buttons sit at the end of the tab bar that stays at
  // the top (they belong to the library, not to the whole app); without, in the top bar
  const stuck = document.querySelector(".stuck-tabs");
  if (stuck) {
    stuck.append(box);
    box.classList.add("on");
    const sync = () => {
      const on = stuck.classList.contains("on");
      copies.forEach((c) => (c.tabIndex = on ? 0 : -1));
      stuck.setAttribute("aria-hidden", on ? "false" : "true");
    };
    new MutationObserver(sync).observe(stuck, { attributes: true, attributeFilter: ["class"] });
    sync();
    return;
  }
  if (document.body.classList.contains("bar-static")) { box.remove(); return; } // the bar isn't there to hold them
  const search = bar.querySelector("form");
  (search || bar.firstElementChild)?.after(box);
  const row = pins[0].closest(".page-head, .page-actions, .row") || pins[0].parentElement;
  new IntersectionObserver(([en]) => {
    const pinned = !en.isIntersecting && en.boundingClientRect.top < 0;
    box.classList.toggle("on", pinned);
    copies.forEach((c) => (c.tabIndex = pinned ? 0 : -1));
    box.setAttribute("aria-hidden", pinned ? "false" : "true");
  }, { rootMargin: `-${bar.offsetHeight || 60}px 0px 0px 0px` }).observe(row);
})();

// gtGhost: placeholder markup — "rows" (lists), "cards" (cover grids), "page" (a whole page)
window.gtGhost = (kind, n, label) => {
  const lab = ` role="status" aria-busy="true" aria-label="${(label || T("Loading")).replace(/"/g, "")}"`;
  const rows = (k) => Array.from({ length: k }, () => '<div class="gh-row"><i class="gh gh-line"></i><i class="gh gh-line short"></i></div>').join("");
  const cards = (k) => '<div class="gh-grid">' + Array.from({ length: k }, () => '<div><i class="gh gh-card"></i><i class="gh gh-line"></i><i class="gh gh-line short"></i></div>').join("") + "</div>";
  if (kind === "rows") return `<div class="gh-list"${lab}>${rows(n || 5)}</div>`;
  if (kind === "cards") return `<div${lab}>${cards(n || 6)}</div>`;
  // an entry page: cover and title, the status bar, the text, then the side column
  if (kind === "entry") return `<div class="gh-entry${document.body.dataset.entryDesign ? " gh-ent-" + document.body.dataset.entryDesign : ""}"${lab}><div class="gh-e-top"><i class="gh gh-card"></i><div><i class="gh gh-title"></i><i class="gh gh-line short"></i><div class="gh-e-chips"><i class="gh"></i><i class="gh"></i><i class="gh"></i></div><i class="gh gh-bar"></i><i class="gh gh-line"></i><i class="gh gh-line"></i><i class="gh gh-line short"></i></div></div>` +
    `<div class="gh-e-grid"><div><i class="gh gh-e-h"></i>${'<i class="gh gh-line"></i>'.repeat(4)}<i class="gh gh-e-h"></i><div class="gh-e-people">${'<div><i class="gh gh-card"></i><i class="gh gh-line"></i></div>'.repeat(6)}</div></div><div class="gh-e-side">${rows(5)}</div></div></div>`;
  if (kind === "list") return `<div class="gh-page"${lab}><i class="gh gh-title"></i>${rows(n || 8)}</div>`;
  return `<div class="gh-page"${lab}><i class="gh gh-title"></i><i class="gh gh-bar"></i>${cards(n || 12)}</div>`;
};
(() => {
  const html = document.documentElement, content = document.querySelector(".content");
  // pictures: a shimmering box until they've loaded
  // the picture itself shimmers (its box keeps its size), so text beside it stays readable
  const still = html.classList.contains("gt-still"); // the same page again: its pictures are at hand, no shimmer
  const wait = (img) => { if (!img.complete && !still) img.classList.add("img-wait"); };
  document.querySelectorAll(".content img, .side img").forEach(wait);
  new MutationObserver((ms) => ms.forEach((m) => m.addedNodes.forEach((n) => {
    if (n.nodeType !== 1) return;
    if (n.tagName === "IMG") wait(n); else n.querySelectorAll?.("img").forEach(wait);
  }))).observe(document.body, { childList: true, subtree: true });
  // a picture that had to wait fades in when it arrives (studios, people, covers)
  const done = (e) => { const im = e.target; if (im.tagName === "IMG" && im.classList.contains("img-wait")) { im.classList.remove("img-wait"); if (e.type === "load") im.classList.add("img-in"); } };
  document.addEventListener("load", done, true);
  document.addEventListener("error", done, true);
  if (!content) return;
  // going to another page: its outline shows straight away while it loads
  let timer = 0, undo = 0;
  // the outline matches the page being opened: an entry, a list, or covers
  const kindOf = (u) => {
    const p = u ? u.pathname : "";
    if (/^\/(tv\/)?entry\/\d+\/?$/.test(p)) return "entry";
    if (/^\/(library|owned|local|favourites|seasonal|seasons|upcoming|search|people|characters|person|lists\/\d)/.test(p) || p === "/") return "page";
    if (/^\/(settings|history|plays|tags|lists|reminders|duplicates|enrich|scanner|admin|profile|notifications|calendar)/.test(p)) return "list";
    return "page";
  };
  const show = (u) => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      content.querySelector(":scope > .nav-ghost")?.remove();
      {
        const g = document.createElement("div"); g.className = "nav-ghost"; g.innerHTML = window.gtGhost(kindOf(u), 12, T("Loading the page"));
        // over the visible part of the page, not scrolled to the top: the page
        // you leave keeps its scroll position for Back
        const r = content.getBoundingClientRect(), cs = getComputedStyle(content);
        const bar = document.querySelector(".topbar")?.getBoundingClientRect().bottom || 0;
        const pl = parseFloat(cs.paddingLeft) || 0, pr = parseFloat(cs.paddingRight) || 0;
        const want = { x: r.left + pl, y: Math.max(r.top + (parseFloat(cs.paddingTop) || 0), bar + 16) };
        Object.assign(g.style, { left: want.x + "px", width: r.width - pl - pr + "px", top: want.y + "px", height: innerHeight - want.y + "px" });
        content.append(g);
        // the page's own fade-in can make "fixed" relative to the page: move it by what's off
        html.classList.add("gt-nav");
        const got = g.getBoundingClientRect();
        if (Math.abs(got.top - want.y) > 1 || Math.abs(got.left - want.x) > 1) Object.assign(g.style, { top: want.y * 2 - got.top + "px", left: want.x * 2 - got.left + "px" });
      }
      html.classList.add("gt-nav");
      clearTimeout(undo); undo = setTimeout(hide, 15000); // a download or a cancelled load: the page comes back
    }, 700); // nothing at all has come back by then; a page on its way shows as it is, with only its pictures shimmering
  };
  const hide = () => { clearTimeout(timer); html.classList.remove("gt-nav"); };
  window.addEventListener("pageshow", hide);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") hide(); });
  const skip = (u) => /^\/(?:media|img|static|export|backup|download|api)\b/i.test(u.pathname) || /\.(?:zip|json|csv|xml|db)$/i.test(u.pathname);
  // window listeners run after the page's own: links and forms they handle are left alone
  window.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = e.target.closest?.("a[href]");
    if (!a || a.hasAttribute("download") || a.hasAttribute("data-no-ghost") || (a.target && a.target !== "_self")) return;
    let u; try { u = new URL(a.href, location.href); } catch (err) { return; }
    if (u.origin !== location.origin || skip(u) || (u.pathname === location.pathname && u.search === location.search)) return;
    show(u);
  });
  window.addEventListener("submit", (e) => {
    const f = e.target;
    if (e.defaultPrevented || !(f instanceof HTMLFormElement) || f.hasAttribute("data-busy") || f.hasAttribute("data-no-ghost") || (f.target && f.target !== "_self")) return;
    // a dialog's own buttons (method="dialog": Save, Cancel) only close it; nothing loads
    const method = ((e.submitter && e.submitter.getAttribute("formmethod")) || f.getAttribute("method") || "").toLowerCase();
    if (method === "dialog") return;
    let u; try { u = new URL(f.action, location.href); } catch (err) { return; }
    if (u.origin !== location.origin || skip(u)) return;
    show(f.method.toLowerCase() === "post" ? new URL(location.href) : u); // a saved form usually comes back to this page
  });
})();

// ---------- first setup: which metadata sites to turn on ----------
(() => {
  const f = document.querySelector("[data-provs]");
  if (!f) return;
  const boxes = [...f.querySelectorAll('input[name="provider"][type=checkbox]')], agree = f.querySelector("[data-provs-agree]"), go = f.querySelector("[data-provs-go]");
  const count = () => {
    const n = boxes.filter((b) => b.checked).length;
    f.querySelectorAll("[data-provs-n]").forEach((x) => (x.textContent = n));
    go.disabled = n === 0 || !agree.checked;
  };
  f.querySelector("[data-provs-rec]").addEventListener("click", () => { boxes.forEach((b) => (b.checked = b.hasAttribute("data-rec"))); count(); });
  f.querySelector("[data-provs-none]").addEventListener("click", () => { boxes.forEach((b) => (b.checked = false)); agree.checked = false; count(); });
  // "Keep them all off": nothing ticked goes with it
  f.querySelector("[data-provs-skip]").addEventListener("click", () => { boxes.forEach((b) => (b.checked = false)); agree.checked = false; });
  f.addEventListener("change", count);
  count();
})();

// ---------- slow pages: shown at once, filled in when the lookup is done ----------
(() => {
  const box = document.querySelector("[data-fill]");
  if (!box) return;
  const slow = setTimeout(() => { const s = box.querySelector(".pl-slow"); if (s) s.hidden = false; }, 8000);
  fetch(location.href, { credentials: "same-origin", headers: { "X-GT-Fill": "1" } })
    .then((r) => { if (!r.ok) throw new Error(r.status); location.replace(location.href); })
    .catch((e) => {
      clearTimeout(slow); box.removeAttribute("aria-busy"); box.querySelector(".pl-bar")?.remove();
      const p = box.querySelector(".pl-err"); if (p) { p.hidden = false; p.textContent = `${T("Couldn't load it (%s).", e.message)} `; const a = document.createElement("a"); a.href = location.href; a.textContent = T("Try again"); p.append(a); }
    });
})();

// ---------- search opened from Scan a barcode: what you add is owned ----------
(() => {
  const own = new URLSearchParams(location.search).get("own");
  if (!own || own.length > 60 || !document.querySelector('form[action="/search"]')) return;
  const keep = (f) => { if (f.querySelector('[name="owned_format"],[name="own"]')) return; const i = document.createElement("input"); i.type = "hidden"; i.name = f.matches('[action="/add"]') ? "owned_format" : "own"; i.value = own; f.append(i); };
  document.querySelectorAll('form[action="/search"]').forEach(keep);
  document.addEventListener("submit", (e) => { if (e.target.matches?.('form[action="/add"], form[action="/search"]')) keep(e.target); }, true);
  const note = document.createElement("div"); note.className = "flash info"; note.setAttribute("role", "status");
  note.textContent = T("From Scan a barcode: the title you add is marked owned, as %s.", own);
  document.querySelector(".page-head")?.after(note);
})();

// ---------- barcode scanning (/scan) ----------
(() => {
  const form = document.getElementById("scanForm");
  if (!form) return;
  const code = document.getElementById("scanCode"), out = document.getElementById("scanResult"), log = document.getElementById("scanLog");
  const note = document.getElementById("scanNote"), view = document.getElementById("scanView"), video = document.getElementById("scanVideo");
  const csrf = document.body.dataset.csrf || "";
  const detector = "BarcodeDetector" in window ? new window.BarcodeDetector({ formats: ["ean_13", "ean_8", "upc_a", "upc_e", "code_128"] }) : null;
  if (!detector) note.textContent = (T("%s This browser can't read barcodes itself: type the number under the barcode instead.", note.textContent)).trim();
  let busy = false, last = "", stream = null;
  const say = (html, cls) => { out.className = "scan-result " + (cls || ""); out.textContent = ""; out.append(html); };
  const submit = async () => {
    const v = code.value.trim(); if (!v || busy) return;
    busy = true; say(document.createTextNode(T("Looking it up…")));
    try {
      const r = await fetch("/scan", { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": csrf }, body: new URLSearchParams({ csrf, code: v, format: form.format.value }) });
      const j = await r.json();
      if (j.ok) {
        const a = document.createElement("a"); a.href = j.url; a.textContent = T("Added “%s”%s to Owned", j.title, j.format ? " (" + j.format + ")" : "");
        say(a, "good"); const li = document.createElement("li"); li.append(a.cloneNode(true)); log.prepend(li);
        navigator.vibrate?.(80); code.value = "";
      } else {
        const p = document.createElement("span"); p.textContent = j.message + " ";
        const s = document.createElement("a"); s.href = "/search?q=" + encodeURIComponent(v); s.textContent = T("Search instead");
        if (!j.isbn) { s.href = /^\/search\?/.test(j.search || "") ? j.search : "/manual"; s.textContent = T("Find the title"); s.className = "btn small primary"; }
        p.append(s); say(p, "warn");
      }
    } catch (e) { say(document.createTextNode(T("Couldn't reach GoTracker: %s", e.message)), "warn"); }
    busy = false;
  };
  form.addEventListener("submit", (e) => { e.preventDefault(); submit(); });
  const found = (v) => { if (!v || v === last) return; last = v; code.value = v; submit(); setTimeout(() => { last = ""; }, 4000); };
  document.getElementById("scanPhoto")?.addEventListener("change", async (e) => {
    const f = e.target.files?.[0]; if (!f) return;
    if (!detector) { say(document.createTextNode(T("This browser can't read barcodes from photos: type the number instead.")), "warn"); return; }
    try { const bmp = await createImageBitmap(f); const hits = await detector.detect(bmp); if (hits[0]) found(hits[0].rawValue); else say(document.createTextNode(T("No barcode found in that photo. Try closer, with more light.")), "warn"); }
    catch (err) { say(document.createTextNode(T("Couldn't read the photo: %s", err.message)), "warn"); }
  });
  document.getElementById("scanStart")?.addEventListener("click", async (e) => {
    if (stream) { stream.getTracks().forEach((t) => t.stop()); stream = null; view.hidden = true; e.currentTarget.lastChild.textContent = ` ${T("Use the camera")}`; return; }
    if (!navigator.mediaDevices?.getUserMedia) { say(document.createTextNode(T("The live camera needs HTTPS here. Use “Take a photo of it”, or type the number.")), "warn"); return; }
    if (!detector) { say(document.createTextNode(T("This browser can't read barcodes: type the number instead.")), "warn"); return; }
    try {
      stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" }, audio: false });
      video.srcObject = stream; await video.play(); view.hidden = false; e.currentTarget.lastChild.textContent = ` ${T("Stop the camera")}`;
      const tick = async () => { if (!stream) return; try { const hits = await detector.detect(video); if (hits[0]) found(hits[0].rawValue); } catch (err) { /* next frame */ } setTimeout(tick, 250); };
      tick();
    } catch (err) { stream = null; say(document.createTextNode(T("No camera: %s", err.message)), "warn"); }
  });
})();

// ---------- entry page: where to watch, the film's collection, theme videos ----------
document.querySelectorAll("[data-xsrc]").forEach(function load(sec) { loadExtra(sec, () => load(sec)); });
async function loadExtra(sec, again) {
  let j = {};
  try { const r = await fetch(sec.dataset.xsrc, { credentials: "same-origin" }); if (r.ok) j = await r.json(); } catch (e) { return; }
  const el = (tag, cls, text) => { const x = document.createElement(tag); if (cls) x.className = cls; if (text != null) x.textContent = text; return x; };
  const head = (title, src, href) => {
    const h = el("div", "panel-head"); h.append(el("h2", "", title));
    const s = href ? el("a", "src", src) : el("span", "src", src); if (href) { s.href = href; s.target = "_blank"; s.rel = "noopener"; } h.append(s); return h;
  };
  const k = sec.dataset.xkind;
  if (k === "watch" && j.providers) {
    sec.append(head(T("Where to watch (%s)", j.region), T("Data by JustWatch"), j.link || "https://www.justwatch.com"));
    if (!j.providers.length) { sec.append(el("p", "muted small", T("Not streaming, for rent or for sale in this country right now."))); }
    const names = { stream: T("Stream"), free: T("Free"), ads: T("Free with ads"), rent: T("Rent"), buy: T("Buy") };
    const groups = {};
    j.providers.forEach((p) => (groups[p.Kind] = groups[p.Kind] || []).push(p));
    const wrap = el("div", "watch-groups");
    if (j.mine?.length) { // the services you pay for, straight to the title there
      const g = el("div", "watch-group mine"), row = el("div", "watch-row"); g.append(el("h3", "", T("On your subscriptions")), row);
      j.mine.forEach((p) => { const a = el("a", "watch-prov"); a.href = /^https?:/.test(p.URL) ? p.URL : j.link || "#"; a.target = "_blank"; a.rel = "noopener noreferrer"; a.title = T("Watch on %s", p.Name);
        if (p.Logo) { const im = el("img"); im.src = p.Logo; im.alt = ""; a.append(im); } a.append(el("b", "", p.Name)); row.append(a); });
      wrap.append(g);
    }
    Object.keys(names).forEach((kind) => {
      if (!groups[kind]) return;
      const g = el("div", "watch-group"); g.append(el("h3", "", names[kind]));
      const row = el("div", "watch-row");
      groups[kind].forEach((p) => { const a = el("a", "watch-prov"); a.href = j.link || "#"; a.target = "_blank"; a.rel = "noopener"; a.title = p.Name;
        if (p.Logo) { const im = el("img"); im.src = p.Logo; im.alt = ""; im.loading = "lazy"; a.append(im); } a.append(el("span", "", p.Name)); row.append(a); });
      g.append(row); wrap.append(g);
    });
    sec.append(wrap); sec.hidden = false;
  } else if (k === "collection" && j.parts) {
    sec.append(head(j.name || T("Collection"), `${j.done} of ${j.parts.length} watched`));
    const bar = el("div", "goal-bar"); const i = el("i"); i.style.width = (j.done / j.parts.length * 100) + "%"; bar.append(i); sec.append(bar);
    const row = el("div", "recs coll-row");
    j.parts.forEach((p) => {
      const a = el("a", "rec"); a.href = p.entry ? `/entry/${p.entry}` : `/search?q=${encodeURIComponent(p.Title)}&type=movie`;
      const cv = el("span", "rec-cover"); if (p.Poster) { const im = el("img"); im.src = p.Poster; im.alt = ""; im.loading = "lazy"; cv.append(im); }
      if (p.status) { const em = el("em", "rec-have", (p.done ? " " : "") + p.status); if (p.done) em.insertAdjacentHTML("afterbegin", svgIcon("check")); cv.append(em); }
      a.append(cv, el("b", "", p.Title)); if (p.Release) a.append(el("small", "muted", p.Release.slice(0, 4))); row.append(a);
    });
    sec.append(row); sec.hidden = false;
  } else if (k === "themes" && j.themes) {
    // the panel's own heading stays; AnimeThemes' list (with videos) replaces MyAnimeList's
    let h = sec.querySelector(".panel-head");
    if (!h) { h = head(T("Theme songs"), ""); sec.prepend(h); }
    h.querySelector(".src")?.remove();
    const src = el("a", "src", T("AnimeThemes")); src.href = j.page || "https://animethemes.moe"; src.target = "_blank"; src.rel = "noopener"; h.append(src);
    sec.querySelector(".themes")?.remove();
    const box = el("div", "themes");
    [["OP", T("Opening")], ["ED", T("Ending")], ["IN", T("Insert songs")]].forEach(([kind, label]) => {
      const list = j.themes.filter((t) => t.Kind === kind);
      if (!list.length) return;
      const col = el("div"); col.append(el("h3", "", label));
      const ul = el("ul", "theme-videos");
      list.forEach((t) => {
        const li = el("li"); li.append(el("b", "theme-tag", kind + (t.Sequence || "")));
        const txt = el("span", "theme-text", t.Title || T("Untitled"));
        if (t.Artist) txt.append(el("span", "muted", " · " + t.Artist));
        if (t.Episodes) txt.append(el("span", "muted small", ` ${T("(eps %s)", t.Episodes)}`));
        li.append(txt);
        if (t.Video) { const a = el("a", "btn small ghost"); a.innerHTML = (window.gtSvg ? window.gtSvg("play") : "") + ` ${TH("Watch")}`; a.href = t.Video; a.target = "_blank"; a.rel = "noopener"; a.title = t.NSFW ? T("Watch on AnimeThemes (marked NSFW there)") : T("Watch on AnimeThemes"); li.append(a); }
        ul.append(li);
      });
      col.append(ul); box.append(col);
    });
    sec.append(box); sec.hidden = false;
  } else if (k === "themes" && j.error) {
    // say so instead of leaving the panel out, with a way to ask again
    const note = el("p", "muted small row gap wrap themes-err", j.error);
    const btn = el("button", "btn small ghost", T("Try again")); btn.type = "button";
    btn.addEventListener("click", () => { btn.disabled = true; note.remove(); again(); });
    note.append(btn); sec.append(note); sec.hidden = false;
  }
}

// ---------- watch party: play, pause and seeking move everyone ----------
// The host's player (/play/…?party=code) and a guest's party page share this.
// The server sends the room's state on every change (server-sent events);
// this page follows it, and tells the server when you play, pause or seek.
(() => {
  const $ = (s, r = document) => r.querySelector(s);
  const csrf = document.body.dataset.csrf || "";
  // the CSRF token only ever goes to the watch-party addresses, built from a
  // checked room code (never one taken as is from the page or the address bar)
  const okCode = (c) => typeof c === "string" && /^[a-z0-9]{6,16}$/.test(c);
  const okURL = (u) => /^\/party(\/[a-z0-9]{6,16}\/(state|end|file|wait))?$/.test(u);
  const send = (url, data) => !okURL(url) ? Promise.reject(new Error(T("Not a watch party address"))) : fetch(url, { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, body: new URLSearchParams({ ...data, csrf }) })
    .then(async (r) => { const j = await r.json().catch(() => ({})); if (!r.ok) throw new Error(j.error || T("Failed")); return j; });
  const toast = (m) => window.gtToast?.(m);
  const clock = (t) => { t = Math.max(0, Math.floor(t)); const h = Math.floor(t / 3600), m = Math.floor((t % 3600) / 60), s = String(t % 60).padStart(2, "0"); return h ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`; };
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));

  // life ends when the next episode takes the player's place in full screen
  function join(v, code, host, life) {
    if (!okCode(code)) return; // not a room code: nothing is sent anywhere
    const panel = $("#partyPanel");
    let file = parseInt((host ? $("#partyStart")?.dataset.file : v.dataset.file) || "0", 10);
    let applying = 0, last = null, started = false, ended = false, page = "", off = 0, blocked = false;
    const every = (fn, ms) => { const t = setInterval(fn, ms); life?.addEventListener("abort", () => clearInterval(t)); };
    life?.addEventListener("abort", () => { ended = true; });
    // how far this device's clock is from the server's: the quickest of a few answers says it best
    (async () => {
      let best = Infinity;
      for (let i = 0; i < 5 && !ended; i++) {
        const t0 = Date.now(), j = await fetch("/party/clock", { cache: "no-store" }).then((r) => r.json()).catch(() => null), t1 = Date.now();
        if (j?.now && t1 - t0 < best) { best = t1 - t0; off = j.now - (t0 + t1) / 2; }
        await new Promise((ok) => setTimeout(ok, 300));
      }
      apply();
    })();
    if (panel) {
      panel.hidden = false;
      const link = $("#partyLink", panel);
      if (link) link.value = `${location.origin}/party/${code}`;
      $("#partyCopy", panel)?.addEventListener("click", () => { link.select(); navigator.clipboard?.writeText(link.value).then(() => toast(T("Invite link copied")), () => document.execCommand("copy")); });
      $("#partyEnd", panel)?.addEventListener("click", async () => {
        if (!confirm(T("End the watch party for everyone?"))) return;
        try { await send(`/party/${code}/end`, {}); } catch (e) { toast(e.message); }
      });
    }
    const status = (t) => { const s = $("#partyStatus"); if (s) s.textContent = t; };
    // what the room says the position is right now
    const target = () => !last ? 0 : last.pos + (last.playing && !last.held ? Math.max(0, Date.now() + off - last.now) / 1000 : 0);
    const apply = () => {
      if (!last || (!host && v.dataset.loaded !== String(last.file))) return;
      applying = Date.now();
      const t = target();
      if (Math.abs(v.currentTime - t) > 0.75) v.currentTime = t;
      const run = last.playing && !last.held;
      if (run && v.paused) v.play().then(() => { blocked = false; }, (e) => { if (e.name === "NotAllowedError") { blocked = true; status(T("Press play to join in (your browser wants a click first)")); } });
      else if (!run && !v.paused) v.pause();
    };
    // the video ran dry here: the others wait until it can go on
    let dry = 0, asked = false;
    const wait = (on) => { if (!page || asked === on) return; asked = on; fetch(`/party/${code}/wait`, { method: "POST", credentials: "same-origin", headers: { "X-CSRF-Token": csrf }, body: new URLSearchParams({ page, on: on ? 1 : 0, csrf }) }).catch(() => { asked = !on; }); };
    every(() => {
      if (ended || !last) return;
      const need = last.playing && !blocked && !v.ended && !v.error && (v.readyState < 3 || (!host && v.dataset.loaded !== String(last.file)));
      if (!need) { dry = 0; if (asked && (v.readyState >= 3 || !last.playing || blocked || v.error)) wait(false); } else if (++dry >= 3) wait(true); // 0.75 s
    }, 250);
    let settle = 0;
    const tell = (action) => {
      if (ended) return;
      if (Date.now() - applying < 600) { // this page following the room, most likely; if it was you after all, it still counts
        clearTimeout(settle);
        settle = setTimeout(() => { const run = last?.playing && !last.held; if (last && !blocked && !v.ended && v.readyState >= 3 && v.paused === run) tell(v.paused ? "pause" : "play"); }, 700);
        return;
      }
      send(`/party/${code}/state`, { action, pos: v.currentTime.toFixed(3), file }).catch((e) => toast(e.message));
    };
    // pressing play when the party is already playing (joining in after the
    // browser wanted a click) catches up instead of moving everyone back
    v.addEventListener("play", () => { if (last?.playing && !last.held) { blocked = false; if (Date.now() - applying > 600) apply(); return; } tell("play"); });
    v.addEventListener("pause", () => { if (v.ended || (last && (!last.playing || last.held))) return; tell("pause"); });
    v.addEventListener("seeked", () => tell("seek"));
    // keep together: a small gap is closed by playing a little faster or slower,
    // which nobody hears; a jump is for more than a second and a half
    let nudged = false;
    every(() => {
      if (!last?.playing || last.held || v.paused || v.seeking || v.readyState < 3) return;
      const gap = target() - v.currentTime;
      if (Math.abs(gap) > 1.5) { v.playbackRate = 1; nudged = false; apply(); } else if (Math.abs(gap) > (nudged ? 0.04 : 0.12)) { nudged = true; v.playbackRate = 1 + Math.max(-0.06, Math.min(0.06, gap / 2)); } else if (nudged || v.playbackRate !== 1) { nudged = false; v.playbackRate = 1; }
    }, 1000);
    window.gtInParty = true; // everyone plays at normal speed: the title's own speed stays out of it

    const people = (list) => {
      const ul = $("#partyPeople");
      if (!ul) return;
      ul.innerHTML = list.length ? list.map((p) => `<li>${window.gtSvg ? window.gtSvg("user") : ""}<span>${esc(p.name)}</span>${p.host ? ` <span class="chip inline">${TH("Host")}</span>` : ""}${p.pages > 1 ? ` <span class="muted small">${TH("on %s devices", p.pages)}</span>` : ""}</li>`).join("") : `<li class="muted small">${TH("Nobody yet")}</li>`;
    };
    const es = new EventSource(`/party/${code}/events`);
    life?.addEventListener("abort", () => es.close());
    es.onmessage = (ev) => {
      let d; try { d = JSON.parse(ev.data); } catch (e) { return; }
      if (d.type === "hello") { page = d.page; asked = false; return; }
      people(d.people || []);
      if (d.type === "end") { ended = true; es.close(); status(T("The host ended the watch party.")); toast(T("The watch party has ended")); if (panel) panel.querySelector("#partyLast").textContent = T("This watch party has ended."); return; }
      const fileChanged = d.file !== file;
      // the host's video may already be playing (it starts by itself): the party follows it
      if (host && !started && !fileChanged && !d.playing && (!v.paused || (v.autoplay && v.currentTime < 1 && d.pos < 1))) {
        if (v.paused) v.play().catch(() => {});
        started = true; last = d;
        send(`/party/${code}/state`, { action: "play", pos: v.currentTime.toFixed(3), file }).catch(() => {});
        status(T("Joined: %s watching", (d.people || []).length));
        return;
      }
      last = d;
      const lineTxt = d.type === "play" ? T("%s pressed play at %s", d.by, clock(d.pos)) : d.type === "pause" ? T("%s paused at %s", d.by, clock(d.pos)) : d.type === "seek" ? T("%s moved to %s", d.by, clock(d.pos))
        : d.held ? T("Waiting for %s to load. Press play to go on without them.", d.waiting.join(", ")) : d.type === "ready" ? T("Everyone is ready") : "";
      if (lineTxt) { const l = $("#partyLast"); if (l) l.textContent = lineTxt; status(lineTxt); }
      if (fileChanged) {
        file = d.file;
        if (host) { location.href = `${location.pathname}?f=${d.file}&party=${code}`; return; }
        v.dataset.loaded = "";
        const n = $("#partyFileName"); if (n) n.textContent = d.fileName || "";
      }
      if (!host && v.dataset.loaded !== String(d.file)) {
        v.src = `/party/${code}/media?f=${d.file}&v=${d.seq}`;
        v.addEventListener("loadedmetadata", () => { v.dataset.loaded = String(d.file); apply(); }, { once: true });
        if (!started) { started = true; status(T("Joined: %s watching", (d.people || []).length)); }
        return;
      }
      if (!started) { started = true; status(T("Joined: %s watching", (d.people || []).length)); }
      apply();
    };
    es.onerror = () => { if (!ended) status(T("Reconnecting…")); };
    // the host's links to other files keep the party
    if (host) {
      document.querySelectorAll(`a[href^="/play/"]`).forEach((a) => {
        const u = new URL(a.href, location.origin);
        if (u.pathname === location.pathname && u.searchParams.has("f")) { u.searchParams.set("party", code); a.href = u.pathname + u.search; }
      });
    }
    return { es };
  }

  // a guest's party page
  const pv = $("#partyVideo");
  if (pv) join(pv, pv.dataset.party, false);

  // the host's video player
  if (document.getElementById("video")) gtOnPlayer((life) => {
    const v = document.getElementById("video"), startBtn = $("#partyStart");
    if (!v || !startBtn) return;
    const params = new URLSearchParams(location.search);
    const go = (code) => {
      startBtn.hidden = true;
      join(v, code, true, life);
    };
    const code = params.get("party");
    if (okCode(code)) {
      // tell the party which file is playing (after Next episode…)
      send(`/party/${code}/file`, { f: startBtn.dataset.file }).then(() => go(code)).catch((e) => { toast(e.message); params.delete("party"); history.replaceState(null, "", location.pathname + "?" + params); });
    }
    startBtn.addEventListener("click", async () => {
      try {
        const j = await send("/party", { entry: startBtn.dataset.entry, f: startBtn.dataset.file });
        if (!okCode(j.code)) throw new Error(T("The server sent an unexpected room code"));
        params.set("party", j.code); history.replaceState(null, "", location.pathname + "?" + params);
        go(j.code);
        toast(T("Watch party started: copy the invite link and send it"));
        $("#partyPanel")?.scrollIntoView({ behavior: gtSmooth(), block: "nearest" });
      } catch (e) { toast(e.message); }
    });
  });
})();

// ---------- scan results: typing in a row's "Link to" box ticks the row ----------
document.addEventListener("change", (e) => {
  const to = e.target.closest?.(".scan-to");
  if (!to) return;
  const box = to.closest("tr")?.querySelector('input[type="checkbox"]');
  if (box && to.value.trim()) box.checked = true;
});

// ---------- Settings: how far "Find intros now" has got ----------
(() => {
  const el = document.querySelector("[data-intro-state]");
  if (!el) return;
  const first = el.textContent;
  let wasBusy = false, waits = 0;
  const poll = () => fetch("/settings/intros.json", { credentials: "same-origin" }).then((r) => r.json()).then((j) => {
    if (j.total > 0) {
      wasBusy = true;
      el.textContent = T("Listening to %s: %s of %s seasons done.", j.now || "a season", j.done, j.total);
      setTimeout(poll, 4000);
    } else {
      el.textContent = wasBusy ? T("Done: every season of your linked videos has been listened to.") : first;
      if (!wasBusy && (new URLSearchParams(location.search).get("ok") || "").startsWith("Looking for intros") && ++waits < 10) setTimeout(poll, 3000); // the list is still being made
    }
  }).catch(() => {});
  poll();
})();

// ---------- loading state: a button that sends a form shows a spinner until the next page ----------
(() => {
  window.addEventListener("submit", (e) => {
    const f = e.target;
    if (e.defaultPrevented || !(f instanceof HTMLFormElement) || f.hasAttribute("data-no-busy") || (f.target && f.target !== "_self")) return;
    const b = e.submitter || f.querySelector("button:not([type=button]), [type=submit]");
    if (!b || !b.classList.contains("btn")) return;
    // after this tick, so the button's own name/value still goes with the form
    setTimeout(() => { b.classList.add("loading"); b.setAttribute("aria-busy", "true"); }, 0);
    // a form that answers with a download leaves the page as it is: ready again after a while
    setTimeout(() => { b.classList.remove("loading"); b.removeAttribute("aria-busy"); }, 10000);
  });
  // back to the page (Back button, a download): the buttons are ready again
  addEventListener("pageshow", () => document.querySelectorAll(".btn.loading").forEach((b) => { b.classList.remove("loading"); b.removeAttribute("aria-busy"); }));
})();

// ---------- Metadata Quality: ignoring an issue for many entries ----------
(() => {
  const f = document.getElementById("ignoreForm");
  if (!f) return;
  const boxes = () => [...document.querySelectorAll('input[name="id"][form="ignoreForm"]')];
  const scope = f.querySelector("[data-ignore-scope]");
  const count = () => {
    const n = boxes().filter((b) => b.checked).length;
    const o = scope.querySelector('option[value="selected"]');
    o.textContent = T("the entries I tick (%s)", n);
    if (n) scope.value = "selected";
    else if (scope.value === "selected") scope.value = "filter";
  };
  document.addEventListener("change", (e) => {
    if (e.target.matches?.("[data-tick-all]")) boxes().forEach((b) => { b.checked = e.target.checked; });
    if (e.target.matches?.('input[name="id"][form="ignoreForm"], [data-tick-all]')) count();
  });
  f.addEventListener("submit", (e) => {
    if (f.querySelector('[name="undo"]')) return;
    const issue = f.issue.selectedOptions[0].textContent, what = scope.selectedOptions[0].textContent;
    const ok = confirm(T("Ignore %s for %s?\n\nUse this only for entries that really have no such data anywhere: those entries stop showing the issue here, and the bulk scanner stops offering fixes for it. Undo it from “Show ignored”.", issue, what));
    if (!ok) e.preventDefault();
  });
})();

// ---------- entry Local files: rename a file in place ----------
(() => {
  const csrf = document.body.dataset.csrf || "";
  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-rename-file]");
    if (!b) return;
    const li = b.closest("li"), fn = li?.querySelector(".fn");
    if (!fn || li.querySelector(".f-rename")) return;
    const old = b.dataset.name, dot = old.lastIndexOf(".");
    const form = document.createElement("form"); form.className = "f-rename row gap";
    const inp = document.createElement("input"); inp.value = old; inp.setAttribute("aria-label", T("New file name")); inp.className = "grow";
    const ok = document.createElement("button"); ok.className = "btn small primary"; ok.textContent = T("Rename");
    const no = document.createElement("button"); no.type = "button"; no.className = "btn small ghost"; no.textContent = T("Cancel");
    const msg = document.createElement("span"); msg.className = "small warn"; msg.setAttribute("role", "status");
    form.append(inp, ok, no, msg);
    fn.hidden = true; fn.after(form);
    inp.focus(); inp.setSelectionRange(0, dot > 0 ? dot : old.length); // the name, not its type
    const close = () => { form.remove(); fn.hidden = false; b.focus(); };
    no.addEventListener("click", close);
    inp.addEventListener("keydown", (k) => { if (k.key === "Escape") { k.preventDefault(); k.stopPropagation(); close(); } });
    form.addEventListener("submit", async (s) => {
      s.preventDefault();
      if (inp.value.trim() === old) return close();
      ok.classList.add("loading"); msg.textContent = "";
      try {
        const body = new URLSearchParams({ name: inp.value, csrf });
        const r = await fetch(`/entry/${encodeURIComponent(b.dataset.renameFile)}/files/rename?f=${encodeURIComponent(b.dataset.f)}`, { method: "POST", body, headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(j.error || r.statusText);
        location.reload(); // the list, its numbers and episodes are read again
      } catch (err) { msg.textContent = err.message; ok.classList.remove("loading"); }
    });
  });
})();

// ---------- Wrapped: play it as a story, one slide at a time ----------
(() => {
  const btn = document.querySelector("[data-wr-story]"), card = document.getElementById("wrCard");
  if (!btn || !card) return;
  let i = 0, timer = 0, bar = null, close = null, back = null;
  const slides = () => [...card.querySelectorAll(":scope > .slide")];
  const show = (n) => {
    const all = slides();
    if (n >= all.length) return stop();
    i = Math.max(0, n);
    all.forEach((s, k) => s.classList.toggle("on", k === i));
    [...bar.children].forEach((b, k) => { b.className = k < i ? "done" : k === i ? "on" : ""; void b.offsetWidth; });
    clearTimeout(timer); timer = setTimeout(() => show(i + 1), 7000);
  };
  const key = (e) => {
    if (e.key === "Escape") { e.preventDefault(); stop(); }
    else if (e.key === "ArrowRight" || e.key === " ") { e.preventDefault(); show(i + 1); }
    else if (e.key === "ArrowLeft") { e.preventDefault(); show(i - 1); }
  };
  const click = (e) => {
    if (e.target.closest("a, button")) return;
    show(e.clientX < innerWidth / 3 ? i - 1 : i + 1);
  };
  function stop() {
    clearTimeout(timer);
    card.classList.remove("story"); document.body.classList.remove("wr-story");
    slides().forEach((s) => s.classList.remove("on"));
    bar?.remove(); close?.remove();
    document.removeEventListener("keydown", key, true);
    card.removeEventListener("click", click);
    document.documentElement.style.overflow = "";
    back?.focus();
  }
  btn.addEventListener("click", () => {
    back = btn;
    bar = document.createElement("div"); bar.className = "wr-story-bar"; bar.setAttribute("aria-hidden", "true");
    slides().forEach(() => bar.appendChild(document.createElement("i")));
    close = document.createElement("button"); close.type = "button"; close.className = "icon-btn wr-story-close"; close.setAttribute("aria-label", T("Stop the story")); close.innerHTML = svgIcon("x");
    close.addEventListener("click", stop);
    document.body.append(bar, close);
    card.classList.add("story"); document.body.classList.add("wr-story");
    document.documentElement.style.overflow = "hidden";
    document.addEventListener("keydown", key, true);
    card.addEventListener("click", click);
    show(0);
    close.focus();
  });
})();

// ---------- entry page: the quick status bar names its parts when there's room ----------
// (Status, Progress, Your rating, Rewatches next to their icons); when the bar would
// wrap or overflow, only the icons stay and the names are in the tooltips
(() => {
  const q = document.getElementById("quickbar");
  if (!q || !window.ResizeObserver || q.closest(".ent-new")) return;
  const fit = () => {
    q.classList.remove("qb-tight");
    const items = [...q.querySelectorAll(":scope > .qb-item")].filter((c) => c.offsetParent);
    // items on one line are centred, so their tops differ by a few pixels: a new
    // line starts below the first item's middle
    const first = items[0];
    const wrapped = first && items.some((c) => c.offsetTop > first.offsetTop + first.offsetHeight / 2);
    const parent = q.parentElement;
    if (wrapped || q.scrollWidth > q.clientWidth + 1 || (parent && q.getBoundingClientRect().right > parent.getBoundingClientRect().right + 1)) q.classList.add("qb-tight");
  };
  new ResizeObserver(fit).observe(q.parentElement || q);
  fit();
})();

// ---------- page messages: an × to close them; "Saved" and the like go away after 10 seconds ----------
(() => {
  document.querySelectorAll(".main .flash.ok, .main .flash.err, .main .flash.info").forEach((f) => {
    if (f.closest("form, .pop-body, dialog") || f.querySelector(".flash-x")) return;
    const x = document.createElement("button");
    x.type = "button"; x.className = "flash-x"; x.setAttribute("aria-label", T("Close this message")); x.title = T("Close");
    x.innerHTML = window.gtSvg ? window.gtSvg("x") : "×";
    const close = () => { f.classList.add("flash-gone"); setTimeout(() => f.remove(), 250); };
    x.addEventListener("click", close);
    f.append(x);
    if (f.hasAttribute("data-flash-auto")) {
      let t = setTimeout(close, 10000);
      // kept while the mouse is on it, so it can be read
      f.addEventListener("mouseenter", () => clearTimeout(t));
      f.addEventListener("mouseleave", () => { t = setTimeout(close, 4000); });
    }
  });
})();

// Settings → Home background: show only the fields the chosen kind uses, and the
// sliders' values beside them
(() => {
  const mode = document.querySelector("select[data-hb-mode]");
  if (!mode) return;
  const form = mode.form;
  const paint = () => form.querySelectorAll("[data-hb-for]").forEach((el) => { el.hidden = el.dataset.hbFor !== mode.value; });
  mode.addEventListener("change", paint); paint();
  form.querySelectorAll("input[type=range][data-out]").forEach((r) => {
    const o = document.getElementById(r.dataset.out);
    r.addEventListener("input", () => { if (o) o.textContent = r.value + (r.dataset.unit || "%"); });
  });
})();

// ---------- video player: other audio tracks (a dub, commentary…) ----------
// Shown when the file has more than one. Browsers (but Safari) can't switch a
// file's own track, so the chosen one is fetched as its own file and plays
// beside the muted video, kept in step with it.
gtOnPlayer((life) => {
  const vp = document.getElementById("vplayer"), v = document.getElementById("video");
  if (!vp || !v) return;
  const m = /^pos-(\d+)-(\d+)$/.exec(vp.dataset.key || "");
  const box = vp.querySelector(".vov-audio:not(.vov-cast)");
  if (!m || !box) return;
  const base = `/media/${m[1]}/${m[2]}/audio`;
  const btn = box.querySelector("[data-v=audio]"), pop = box.querySelector(".vov-audiopop");
  const toast = (t) => window.gtToast?.(t);
  let tracks = [], cur = 0, au = null, stream = null, userMuted = v.muted, native = true; // native: the browser can play the first track
  const label = (t) => {
    const langs = { jpn: T("Japanese"), eng: T("English"), spa: T("Spanish"), fre: T("French"), fra: T("French"), ger: T("German"), deu: T("German"), ita: T("Italian"), por: T("Portuguese"), rus: T("Russian"), kor: T("Korean"), chi: T("Chinese"), zho: T("Chinese") };
    const lang = langs[t.lang] || (t.lang && t.lang !== "und" ? t.lang.toUpperCase() : "");
    return [t.title, lang && (!t.title || !t.title.toLowerCase().includes(lang.toLowerCase())) ? lang : "", t.channels].filter(Boolean).join(" · ") || T("Track %s", t.index + 1);
  };
  const paint = () => {
    pop.textContent = "";
    tracks.forEach((t) => {
      const b = document.createElement("button");
      b.type = "button"; b.setAttribute("role", "menuitemradio"); b.setAttribute("aria-checked", t.index === cur);
      b.className = t.index === cur ? "on" : ""; b.textContent = label(t); b.dataset.k = t.index;
      pop.append(b);
    });
    btn.classList.toggle("on", cur !== 0);
    btn.title = T("Audio: %s (A cycles the tracks)", label(tracks[cur] || { index: 0 }));
  };
  const sync = (hard) => {
    if (!au) return;
    au.playbackRate = v.playbackRate;
    if (hard || Math.abs(au.currentTime - v.currentTime) > 0.3) au.currentTime = v.currentTime;
    if (v.paused) au.pause(); else au.play().catch(() => {});
  };
  ["play", "pause", "seeked", "ratechange", "waiting", "playing"].forEach((ev) => v.addEventListener(ev, () => sync(ev === "seeked")));
  // the video stays muted while another track plays: its mute button (M) mutes that track instead
  v.addEventListener("volumechange", () => { if (!au) return; au.volume = v.volume; if (!v.muted) { au.muted = false; v.muted = true; } });
  const every = setInterval(() => { if (au && !v.paused) sync(false); }, 2000);
  const drop = () => { stream?.stop(); stream = null; if (au) { userMuted = au.muted; au.pause(); au.remove(); } au = v.gtSound = null; };
  life.addEventListener("abort", () => { clearInterval(every); drop(); });
  const use = async (k, first) => {
    if (k === cur && !first) return;
    // another quality is made with the track in it
    if (window.gtQuality?.converted()) { cur = k; window.gtQuality.track(k); paint(); toast(T("Audio: %s", label(tracks[k]))); return; }
    if (k === 0 && native) { drop(); v.muted = userMuted; cur = 0; paint(); toast(T("Audio: %s", label(tracks[0]))); return; }
    // sound the browser can't play is converted while it plays; AAC is only taken out of the file
    if (window.gtQuality?.can() && !/^aac/i.test(tracks[k].codec || "")) {
      if (!au) userMuted = v.muted;
      drop();
      au = v.gtSound = document.createElement("audio"); au.hidden = true; au.volume = v.volume; au.muted = userMuted; vp.append(au);
      stream = window.gtStream(au, { base: `/media/${m[1]}/${m[2]}/hls/sound`, secs: window.gtQuality.secs(), track: k, sound: true, fail: () => toast(T("Couldn't switch the audio: %s", T("FFmpeg can't convert it"))) });
      v.muted = true; cur = k; paint(); sync(true);
      toast(first ? T("This browser can't play %s sound, so GoTracker converts it while it plays", (tracks[k].codec || "").toUpperCase()) : T("Audio: %s", label(tracks[k])));
      return;
    }
    toast(T("Getting the audio track… (the first time takes a moment)"));
    btn.classList.add("busy");
    try {
      const r = await fetch(`${base}/${k}?ready=1`, { credentials: "same-origin" });
      if (!r.ok) throw new Error((await r.text()) || r.statusText);
      if (!au) userMuted = v.muted;
      drop();
      au = v.gtSound = document.createElement("audio"); au.muted = userMuted;
      au.preload = "auto"; au.src = `${base}/${k}`; au.volume = v.volume; au.hidden = true;
      vp.append(au);
      v.muted = true; // the video's own sound gives way to the chosen track
      cur = k; paint(); sync(true);
      toast(T("Audio: %s", label(tracks[k])));
    } catch (e) { toast(T("Couldn't switch the audio: %s", e.message)); }
    btn.classList.remove("busy");
  };
  btn.addEventListener("click", (e) => { e.stopPropagation(); pop.hidden = !pop.hidden; });
  pop.addEventListener("click", (e) => { const b = e.target.closest("[data-k]"); if (!b) return; e.stopPropagation(); pop.hidden = true; use(+b.dataset.k); });
  document.addEventListener("click", (e) => { if (!pop.hidden && !e.target.closest(".vov-audio")) pop.hidden = true; }, { signal: life });
  document.addEventListener("keydown", (e) => {
    if ((e.key === "v" || e.key === "V") && !e.ctrlKey && !e.metaKey && !e.altKey && tracks.length > 1 && !e.target.closest?.("input, textarea, select, [contenteditable]")) { e.preventDefault(); use((cur + 1) % tracks.length); }
  }, { signal: life });
  fetch(base, { credentials: "same-origin" }).then((r) => r.json()).then((j) => {
    tracks = j.tracks || [];
    // Dolby TrueHD and DTS play in no browser, AC-3 in some
    const need = { truehd: "mlpa", mlp: "mlpa", dts: "dtsc", ac3: "ac-3", eac3: "ec-3" }[(tracks[0]?.codec || "").toLowerCase()];
    native = !need || (need !== "mlpa" && !!v.canPlayType(`audio/mp4; codecs="${need}"`));
    if (tracks.length > 1) { box.hidden = false; paint(); }
    if (!native) window.gtQuality?.ready.then(() => { if (!life.aborted && window.gtQuality.can() && !window.gtQuality.converted()) use(0, true); });
    window.gtAudioBack = () => { if (!native && !life.aborted) use(cur, true); }; // the original quality again
    window.gtAudioDrop = () => { if (au) { drop(); v.muted = userMuted; } const k = cur; cur = 0; return k; };
  }).catch(() => {});
});

// ---------- undo a bulk edit (survives the page reload that follows it) ----------
(() => {
  const KEY = "gt-undo";
  window.gtKeepUndo = (j) => { if (j && j.undo) try { sessionStorage.setItem(KEY, JSON.stringify({ t: j.undo, text: j.ok, until: Date.now() + 60000 })); } catch (e) {} };
  let u = null; try { u = JSON.parse(sessionStorage.getItem(KEY) || "null"); } catch (e) {}
  if (!u || !u.t || Date.now() > u.until) return;
  const bar = document.createElement("div"); bar.className = "undo-bar"; bar.setAttribute("role", "status");
  const msg = document.createElement("span"); msg.textContent = u.text || T("Changed");
  const btn = document.createElement("button"); btn.type = "button"; btn.className = "btn small"; btn.textContent = T("Undo");
  const x = document.createElement("button"); x.type = "button"; x.className = "mini"; x.setAttribute("aria-label", T("Close")); x.textContent = "\u00d7";
  const close = () => { bar.remove(); try { sessionStorage.removeItem(KEY); } catch (e) {} };
  x.addEventListener("click", close);
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    const fd = new FormData(); fd.append("csrf", document.body.dataset.csrf || ""); fd.append("token", u.t);
    const r = await fetch("/entries/bulk/undo", { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } });
    const j = await r.json().catch(() => ({}));
    close();
    window.gtToast?.(j.ok || j.error || T("Undo failed"));
    if (r.ok) setTimeout(() => location.reload(), 600);
  });
  bar.append(msg, btn, x); document.body.append(bar);
  setTimeout(close, Math.max(1000, u.until - Date.now()));
})();

// ---------- video player: speed per title, skipped parts ----------
(() => {
  const vp = document.getElementById("vplayer"), v = document.getElementById("video");
  if (!vp || !v) return;
  const rail = vp.querySelector(".vov-rail");
  const key = () => vp.dataset.key || "";                       // pos-ENTRY-FILE
  const entry = () => (/^pos-(\d+)-/.exec(key()) || [])[1] || "";
  const clock = (s) => { s = Math.max(0, Math.floor(s)); const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, x = String(s % 60).padStart(2, "0"); return h ? `${h}:${String(m).padStart(2, "0")}:${x}` : `${m}:${x}`; };
  const band = (cls, a, b, title) => {
    if (!rail || !v.duration) return null;
    const i = document.createElement("i"); i.className = cls;
    i.style.left = (a / v.duration * 100) + "%"; i.style.width = (Math.max(0, b - a) / v.duration * 100) + "%";
    if (title) i.title = title;
    rail.append(i); return i;
  };

  // the speed is remembered for each title (a talky show at 1.25×, a film at 1×)
  const spKey = () => entry() ? "vspeed-e" + entry() : "";
  let applying = false;
  const applySpeed = () => {
    const k = spKey(); if (!k || window.gtInParty) return;
    let r = 0; try { r = parseFloat(localStorage.getItem(k)); } catch (e) {}
    if (r > 0 && Math.abs((v.playbackRate || 1) - r) > 0.001) { applying = true; (window.gtSetSpeed || ((x) => (v.playbackRate = x)))(r); applying = false; }
  };
  v.addEventListener("ratechange", () => { if (applying || window.gtInParty) return; const k = spKey(); if (k) try { localStorage.setItem(k, String(v.playbackRate || 1)); } catch (e) {} });

  // the parts you skipped: what you watched is kept per file; the gaps before
  // the furthest point you reached are marked on the seek bar
  const seenKey = () => "gt-seen-" + key();
  let seen = [], seg = null, lastSave = 0, skipEls = [];
  const merge = (list) => {
    list = list.filter((r) => r[1] > r[0]).sort((a, b) => a[0] - b[0]);
    const out = [];
    for (const r of list) { const l = out[out.length - 1]; if (l && r[0] <= l[1] + 3) l[1] = Math.max(l[1], r[1]); else out.push([r[0], r[1]]); }
    return out;
  };
  const save = () => {
    const all = merge(seg ? [...seen, seg] : seen.slice());
    try { localStorage.setItem(seenKey(), JSON.stringify(all.map((r) => [Math.round(r[0]), Math.round(r[1])]).slice(0, 200))); } catch (e) {}
  };
  const paintSkips = () => {
    skipEls.forEach((x) => x.remove()); skipEls = [];
    if (!v.duration || vp.dataset.markSkips !== "1") return;
    // only stretches that were really watched count: hopping around the video
    // to find something leaves seconds here and there, and isn't skipping
    const all = merge(seg ? [...seen, seg] : seen.slice()).filter((r) => r[1] - r[0] >= 30);
    if (!all.length) return;
    let at = 0;
    for (const r of all) {
      if (r[0] - at >= 20) { const el = band("vov-gap", at, r[0], T("Skipped %s–%s", clock(at), clock(r[0]))); if (el) skipEls.push(el); }
      at = Math.max(at, r[1]);
    }
  };
  const load = () => {
    seen = []; seg = null;
    try { seen = JSON.parse(localStorage.getItem(seenKey()) || "[]").filter((r) => Array.isArray(r) && r.length === 2); } catch (e) {}
    paintSkips();
  };
  v.addEventListener("timeupdate", () => {
    if (v.paused || v.seeking) return;
    const t = v.currentTime;
    if (seg && t >= seg[1] - 0.5 && t - seg[1] < 3 * (v.playbackRate || 1)) seg[1] = t;
    else { if (seg) seen = merge([...seen, seg]); seg = [t, t]; }
    if (Date.now() - lastSave > 5000) { lastSave = Date.now(); save(); paintSkips(); }
  });
  v.addEventListener("seeking", () => { if (seg) { seen = merge([...seen, seg]); seg = null; } });
  v.addEventListener("pause", () => { save(); paintSkips(); });
  addEventListener("pagehide", save);
  // a new file (also when Next swaps it in place)
  let shown = "";
  v.addEventListener("loadedmetadata", () => {
    shown = key(); load(); applySpeed();
  });
  if (v.readyState >= 1) { shown = key(); load(); applySpeed(); }
})();

// copy what an address returns (a shared watch order…) to the clipboard
document.addEventListener("click", async (e) => {
  const b = e.target.closest?.("[data-copy-url]"); if (!b) return;
  const u = b.dataset.copyUrl; if (!u.startsWith("/") || u.startsWith("//")) return;
  try { const t = await fetch(u, { credentials: "same-origin" }).then((r) => { if (!r.ok) throw new Error(r.statusText); return r.text(); }); await navigator.clipboard.writeText(t); window.gtToast?.(T("Copied")); }
  catch (err) { window.gtToast?.(T("Couldn't copy: %s", err.message)); }
});

// a colour picker that saves when a colour is chosen (tag colours)
document.addEventListener("change", (e) => { const c = e.target.closest?.("input[type=color][data-autosave]"); if (c) c.form?.requestSubmit(); });

// ---------- Rank by picking: a binary insertion sort, one question at a time ----------
(() => {
  const box = document.getElementById("rank"); if (!box) return;
  let items = []; try { items = JSON.parse(box.dataset.items || "[]"); } catch (e) {}
  if (items.length < 2) return;
  const byId = new Map(items.map((x) => [x.id, x]));
  const KEY = "gt-rank-" + box.dataset.key + "-" + items.map((x) => x.id).join(".").slice(0, 400);
  // state: order (sorted so far, best first), next (index of the item being placed), lo/hi (search window), picks (for undo)
  let st = null;
  const fresh = () => ({ order: [items[0].id], next: 1, lo: 0, hi: 1, hist: [] });
  try { st = JSON.parse(localStorage.getItem(KEY) || "null"); } catch (e) {}
  if (!st || !Array.isArray(st.order)) st = fresh();
  const save = () => { try { localStorage.setItem(KEY, JSON.stringify(st)); } catch (e) {} };
  const $id = (x) => document.getElementById(x);
  const cards = box.querySelectorAll(".rank-card");
  const fill = (card, it) => {
    const cv = card.querySelector(".rank-cover"); cv.textContent = "";
    if (it.cover) { const im = new Image(); im.src = it.cover; im.alt = ""; im.decoding = "async"; cv.append(im); }
    card.querySelector("b").textContent = it.title; card.querySelector("small").textContent = it.sub || "";
    card.title = it.title;
  };
  const est = () => { let n = 0; for (let k = 2; k <= items.length; k++) n += Math.ceil(Math.log2(k)); return Math.max(1, n); };
  const draw = () => {
    if (st.next >= items.length) return finish();
    const cand = items[st.next], mid = Math.floor((st.lo + st.hi) / 2), other = byId.get(st.order[mid]);
    fill(cards[0], cand); fill(cards[1], other);
    cards[0].dataset.id = cand.id; cards[1].dataset.id = other.id;
    $id("rankLeft").textContent = `${T("Placing %s of %s", st.next + 1, items.length)} · ${T("%s picks so far", st.hist.length)}`;
    $id("rankBar").style.width = Math.min(100, st.hist.length / est() * 100) + "%";
    $id("rankUndo").disabled = !st.hist.length;
  };
  // better = the new title beats the one in the middle of the window
  const pick = (better) => {
    if (st.next >= items.length) return;
    st.hist.push(JSON.stringify({ order: st.order, next: st.next, lo: st.lo, hi: st.hi }));
    if (st.hist.length > 400) st.hist.shift();
    const mid = Math.floor((st.lo + st.hi) / 2);
    if (better) st.hi = mid; else st.lo = mid + 1;
    if (st.lo >= st.hi) {
      st.order.splice(st.lo, 0, items[st.next].id);
      st.next++; st.lo = 0; st.hi = st.order.length;
    }
    save(); draw();
  };
  cards[0].addEventListener("click", () => pick(true));
  cards[1].addEventListener("click", () => pick(false));
  $id("rankTie").addEventListener("click", () => pick(false));
  $id("rankUndo").addEventListener("click", () => { const h = st.hist.pop(); if (!h) return; const o = JSON.parse(h); Object.assign(st, o); save(); $id("rankDone").hidden = true; $id("rankPair").hidden = false; $id("rankTie").hidden = false; draw(); });
  $id("rankRestart").addEventListener("click", () => { if (st.hist.length && !confirm(T("Start the ranking over?"))) return; st = fresh(); save(); $id("rankDone").hidden = true; $id("rankPair").hidden = false; $id("rankTie").hidden = false; draw(); });
  document.addEventListener("keydown", (e) => {
    if (/INPUT|SELECT|TEXTAREA/.test(document.activeElement?.tagName || "") || $id("rankPair").hidden) return;
    if (e.key === "ArrowLeft") { e.preventDefault(); pick(true); }
    else if (e.key === "ArrowRight") { e.preventDefault(); pick(false); }
    else if (e.key === "ArrowDown") { e.preventDefault(); pick(false); }
  });
  const csrf = () => document.body.dataset.csrf || "";
  const send = async (url, fields) => {
    const fd = new FormData(); fd.append("csrf", csrf()); Object.entries(fields).forEach(([k, v]) => fd.append(k, v));
    const r = await fetch(url, { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": csrf() } });
    const j = await r.json().catch(() => ({})); if (!r.ok) throw new Error(j.error || r.statusText); return j;
  };
  async function finish() {
    $id("rankPair").hidden = true; $id("rankTie").hidden = true;
    $id("rankLeft").textContent = T("All %s in order after %s picks", items.length, st.hist.length); $id("rankBar").style.width = "100%";
    $id("rankUndo").disabled = !st.hist.length;
    let j; try { j = await send("/rank/suggest", { ids: st.order.join(",") }); } catch (e) { window.gtToast?.(e.message); return; }
    const tb = $id("rankRows"); tb.textContent = "";
    j.rows.forEach((r) => {
      const tr = document.createElement("tr"); if (!r.changed) tr.className = "faint";
      const td = (t) => { const c = document.createElement("td"); c.textContent = t; return c; };
      const a = document.createElement("a"); a.href = "/entry/" + r.id; a.textContent = r.title;
      const t2 = document.createElement("td"); t2.append(a);
      const cb = document.createElement("input"); cb.type = "checkbox"; cb.checked = r.changed; cb.disabled = !r.changed; cb.dataset.id = r.id; cb.dataset.score = r.score; cb.setAttribute("aria-label", T("Change the score of %s", r.title));
      const t5 = document.createElement("td"); t5.append(cb);
      const nw = td(r.new); if (r.changed) nw.className = "strong";
      tr.append(td(r.pos), t2, td(r.old), nw, t5); tb.append(tr);
    });
    $id("rankDone").hidden = false;
  }
  $id("rankAll").addEventListener("change", (e) => box.querySelectorAll("#rankRows input:not(:disabled)").forEach((c) => (c.checked = e.target.checked)));
  $id("rankApply").addEventListener("click", async () => {
    const pairs = [...box.querySelectorAll("#rankRows input:checked:not(:disabled)")].map((c) => c.dataset.id + ":" + c.dataset.score);
    if (!pairs.length) return window.gtToast?.(T("Nothing ticked"));
    try { const j = await send("/rank/apply", { scores: pairs.join(",") }); window.gtToast?.(j.ok); try { localStorage.removeItem(KEY); } catch (e) {} setTimeout(() => location.reload(), 900); }
    catch (e) { window.gtToast?.(e.message); }
  });
  draw();
})();

// ---------- 3×3 grid: nine covers, saved / copied / shared as a picture ----------
(() => {
  const root = document.getElementById("grid3"); if (!root) return;
  const $id = (x) => document.getElementById(x);
  const KEY = "gt-grid3";
  let st = { title: "", names: true, cells: Array(9).fill(null) };
  try { const s = JSON.parse(localStorage.getItem(KEY) || "null"); if (s && Array.isArray(s.cells) && s.cells.length === 9) st = s; } catch (e) {}
  const save = () => { try { localStorage.setItem(KEY, JSON.stringify(st)); } catch (e) { window.gtToast?.(T("This browser's storage is full: use smaller pictures")); } };
  const grid = $id("g3Grid"), title = $id("g3Title"), names = $id("g3Names");
  title.value = st.title || ""; names.checked = st.names !== false;
  let editing = -1, dragFrom = -1;
  const draw = () => {
    grid.textContent = "";
    st.cells.forEach((c, i) => {
      const b = document.createElement("button"); b.type = "button"; b.className = "g3-cell" + (c ? "" : " empty"); b.draggable = !!c; b.dataset.i = i;
      b.setAttribute("aria-label", c ? T("Square %s: %s", i + 1, c.title) : T("Square %s: empty, choose a title", i + 1));
      if (c && c.img) { const im = new Image(); im.src = c.img; im.alt = ""; im.decoding = "async"; b.append(im); }
      else if (!c) { const s = document.createElement("span"); s.className = "g3-plus"; s.textContent = "+"; b.append(s); }
      if (c && names.checked) { const t = document.createElement("span"); t.className = "g3-name"; t.textContent = c.title; b.append(t); }
      b.addEventListener("click", () => open(i));
      b.addEventListener("keydown", (e) => { if ((e.key === "Delete" || e.key === "Backspace") && st.cells[i]) { e.preventDefault(); st.cells[i] = null; save(); draw(); grid.children[i]?.focus(); } });
      b.addEventListener("dragstart", (e) => { dragFrom = i; e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", String(i)); b.classList.add("dragging"); });
      b.addEventListener("dragend", () => b.classList.remove("dragging"));
      b.addEventListener("dragover", (e) => { if (dragFrom >= 0) { e.preventDefault(); b.classList.add("over"); } });
      b.addEventListener("dragleave", () => b.classList.remove("over"));
      b.addEventListener("drop", (e) => { e.preventDefault(); if (dragFrom < 0 || dragFrom === i) return; [st.cells[dragFrom], st.cells[i]] = [st.cells[i], st.cells[dragFrom]]; dragFrom = -1; save(); draw(); });
      grid.append(b);
    });
  };
  // choosing a square
  const dlg = $id("g3Dlg"), find = $id("g3Find"), hits = $id("g3Hits"), file = $id("g3File"), nm = $id("g3Name");
  const open = (i) => { editing = i; $id("g3N").textContent = i + 1; find.value = ""; hits.textContent = ""; file.value = ""; nm.value = st.cells[i]?.title || ""; dlg.showModal(); find.focus(); };
  const set = (cell) => { st.cells[editing] = cell; save(); draw(); };
  nm.addEventListener("input", () => { if (st.cells[editing]) { st.cells[editing].title = nm.value; save(); draw(); } });
  let tm = 0;
  find.addEventListener("input", () => {
    clearTimeout(tm);
    tm = setTimeout(async () => {
      const q = find.value.trim(); hits.textContent = ""; if (q.length < 2) return;
      const r = await fetch("/find/titles?q=" + encodeURIComponent(q), { credentials: "same-origin" }).then((x) => x.json()).catch(() => []);
      r.forEach((h) => {
        const b = document.createElement("button"); b.type = "button"; b.className = "g3-hit";
        if (h.img) { const im = new Image(); im.src = h.img; im.alt = ""; b.append(im); }
        const t = document.createElement("span"); const s1 = document.createElement("b"); s1.textContent = h.title; const s2 = document.createElement("small"); s2.className = "muted"; s2.textContent = h.sub || ""; t.append(s1, s2); b.append(t);
        b.addEventListener("click", () => { set({ id: h.id, title: h.title, img: h.img || "" }); dlg.close(); });
        hits.append(b);
      });
      if (!r.length) { const p = document.createElement("p"); p.className = "muted small"; p.textContent = T("Nothing in your library by that name."); hits.append(p); }
    }, 200);
  });
  find.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); hits.querySelector("button")?.click(); } });
  // your own picture: made smaller and kept in this browser
  file.addEventListener("change", () => {
    const f = file.files?.[0]; if (!f || !f.type.startsWith("image/")) return;
    const url = URL.createObjectURL(f), im = new Image();
    im.onload = () => {
      const W = 360, H = 540, cv = document.createElement("canvas"); cv.width = W; cv.height = H;
      const g = cv.getContext("2d"), s = Math.max(W / im.width, H / im.height);
      g.drawImage(im, (W - im.width * s) / 2, (H - im.height * s) / 2, im.width * s, im.height * s);
      URL.revokeObjectURL(url);
      set({ id: 0, title: nm.value.trim() || f.name.replace(/\.[^.]+$/, ""), img: cv.toDataURL("image/jpeg", 0.82) }); dlg.close();
    };
    im.onerror = () => { URL.revokeObjectURL(url); window.gtToast?.(T("That picture couldn't be read")); };
    im.src = url;
  });
  title.addEventListener("input", () => { st.title = title.value; save(); });
  names.addEventListener("change", () => { st.names = names.checked; save(); draw(); });
  root.querySelectorAll("[data-g3-title]").forEach((b) => b.addEventListener("click", () => { title.value = st.title = b.dataset.g3Title; save(); }));
  $id("g3Clear").addEventListener("click", () => { if (!confirm(T("Empty all nine squares?"))) return; st.cells = Array(9).fill(null); save(); draw(); });
  $id("g3Fill").addEventListener("change", async (e) => {
    if (!e.target.checked) return;
    const top = await fetch("/grid?top=1", { credentials: "same-origin" }).then((x) => x.json()).catch(() => []);
    const have = new Set(st.cells.filter(Boolean).map((c) => c.id));
    for (let i = 0; i < 9; i++) {
      if (st.cells[i]) continue;
      const c = top.find((x) => !have.has(x.id)); if (!c) break;
      have.add(c.id); st.cells[i] = { id: c.id, title: c.title, img: c.img };
    }
    e.target.checked = false; save(); draw();
  });
  // the picture: 3×3 covers, the heading on top
  const render = async () => {
    const cw = 300, ch = 450, gap = 10, pad = 28, head = st.title ? 90 : 0, nameH = names.checked ? 54 : 0;
    const W = pad * 2 + cw * 3 + gap * 2, H = pad * 2 + head + (ch + nameH) * 3 + gap * 2 + 26;
    const cv = document.createElement("canvas"); cv.width = W; cv.height = H;
    const g = cv.getContext("2d"), cs = getComputedStyle(document.body);
    const font = cs.fontFamily || "system-ui, sans-serif";
    g.fillStyle = "#11131a"; g.fillRect(0, 0, W, H);
    if (st.title) { g.fillStyle = "#f2f3f7"; g.font = `700 44px ${font}`; g.textBaseline = "middle"; g.fillText(st.title, pad, pad + head / 2 - 6, W - pad * 2); }
    const load = (src) => new Promise((ok) => { if (!src) return ok(null); const im = new Image(); im.onload = () => ok(im); im.onerror = () => ok(null); im.src = src; });
    for (let i = 0; i < 9; i++) {
      const x = pad + (i % 3) * (cw + gap), y = pad + head + Math.floor(i / 3) * (ch + nameH + gap), c = st.cells[i];
      g.fillStyle = "#1c1f2a"; g.fillRect(x, y, cw, ch);
      const im = c ? await load(c.img) : null;
      if (im) { const s = Math.max(cw / im.width, ch / im.height); g.save(); g.beginPath(); g.rect(x, y, cw, ch); g.clip(); g.drawImage(im, x + (cw - im.width * s) / 2, y + (ch - im.height * s) / 2, im.width * s, im.height * s); g.restore(); }
      if (c && names.checked) {
        g.fillStyle = "#e6e8ef"; g.font = `600 22px ${font}`; g.textBaseline = "top";
        let t = c.title || ""; while (t.length > 1 && g.measureText(t).width > cw) t = t.slice(0, -2) + "…";
        g.fillText(t, x, y + ch + 12, cw);
      }
    }
    g.fillStyle = "#6b7080"; g.font = `500 16px ${font}`; g.textBaseline = "bottom"; g.fillText(T("Made with GoTracker"), pad, H - 10);
    return new Promise((ok, bad) => { try { cv.toBlob((b) => (b ? ok(b) : bad(new Error("no picture"))), "image/png"); } catch (e) { bad(e); } });
  };
  const fileName = () => (st.title || "3x3").replace(/[\\/:*?"<>|]+/g, "_") + ".png";
  $id("g3Save").addEventListener("click", async () => {
    try { const b = await render(); const a = document.createElement("a"); a.href = URL.createObjectURL(b); a.download = fileName(); a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 4000); }
    catch (e) { window.gtToast?.(T("Couldn't make the picture: %s", e.message)); }
  });
  $id("g3Copy").addEventListener("click", async () => {
    try { const b = await render(); await navigator.clipboard.write([new ClipboardItem({ "image/png": b })]); window.gtToast?.(T("Copied: paste it anywhere")); }
    catch (e) { window.gtToast?.(T("This browser can't copy pictures here: use Save picture")); }
  });
  const sh = $id("g3Share");
  if (navigator.canShare && navigator.canShare({ files: [new File([new Blob()], "x.png", { type: "image/png" })] })) {
    sh.hidden = false;
    sh.addEventListener("click", async () => {
      try { const b = await render(); await navigator.share({ files: [new File([b], fileName(), { type: "image/png" })], title: st.title || "3×3" }); }
      catch (e) { if (e.name !== "AbortError") window.gtToast?.(T("Couldn't share: %s", e.message)); }
    });
  }
  draw();
})();

// ---------- entry page: the Play button's link, the franchise editor; studio logos ----------
(() => {
  const by = (id) => document.getElementById(id);
  document.addEventListener("click", (e) => {
    { const o = e.target.closest?.("[data-dlg-open]"); if (o) { o.closest("dialog")?.close(); by(o.dataset.dlgOpen)?.showModal(); } }
    if (e.target.closest?.("[data-dlg-x]")) e.target.closest("dialog")?.close();
    if (e.target.closest?.("[data-link-edit]")) by("linkDlg")?.showModal();
    if (e.target.closest?.("[data-fran-edit]")) by("franDlg")?.showModal();
  });

  document.querySelectorAll("dialog[data-dlg-now]").forEach((d) => d.showModal()); // one the page opens with

  const url = by("linkURL"), site = by("linkSite"), tryIt = by("linkTry");
  if (url && site && tryIt) {
    const asWeb = () => {
      let t = url.value.trim(); if (!t) return "";
      if (!t.includes("://")) t = "https://" + t;
      try { const u = new URL(t); return u.protocol === "https:" || u.protocol === "http:" ? u.href : ""; } catch (e) { return ""; }
    };
    const paint = () => {
      const u = asWeb(); tryIt.hidden = !u;
      if (u) tryIt.href = u; else tryIt.removeAttribute("href");
      document.querySelectorAll("[data-link-url]").forEach((b) => b.classList.toggle("on", b.dataset.linkUrl === url.value));
    };
    let filled = ""; // a name a preset put there: another address may replace it
    document.querySelectorAll("[data-link-url]").forEach((b) => b.addEventListener("click", () => {
      url.value = b.dataset.linkUrl; site.value = filled = b.dataset.linkSite; paint();
    }));
    url.addEventListener("input", () => {
      const u = asWeb(), on = [...document.querySelectorAll("[data-link-url]")].find((b) => { try { return u && new URL(b.dataset.linkUrl).hostname === new URL(u).hostname; } catch (e) { return false; } });
      if (filled && site.value === filled && !on) { site.value = filled = ""; }
      paint();
    });
    paint();
  }

  const rows = by("franRows"), find = by("franFind"), hits = by("franHits");
  if (rows && find && hits) {
    let tm = 0;
    find.addEventListener("input", () => {
      clearTimeout(tm);
      tm = setTimeout(async () => {
        const q = find.value.trim(); hits.textContent = "";
        if (q.length < 2) return;
        const list = await fetch("/find/titles?q=" + encodeURIComponent(q), { credentials: "same-origin" }).then((r) => r.json()).catch(() => []);
        if (q !== find.value.trim()) return;
        hits.textContent = "";
        const self = Number((/^\/entry\/(\d+)/.exec(location.pathname) || [])[1]);
        const have = new Set([...rows.querySelectorAll("input[name=key]")].map((i) => i.value));
        list.filter((h) => h.id !== self && !have.has("e:" + h.id)).forEach((h) => {
          const b = document.createElement("button"); b.type = "button";
          const t = document.createElement("b"); t.textContent = h.title;
          const m = document.createElement("span"); m.className = "muted small"; m.textContent = " " + (h.sub || "");
          b.append(t, m);
          b.addEventListener("click", () => {
            const li = document.createElement("li");
            const k = document.createElement("input"); k.type = "hidden"; k.name = "key"; k.value = "e:" + h.id;
            let pic;
            if (h.img) { pic = new Image(); pic.src = h.img; pic.alt = ""; } else { pic = document.createElement("span"); pic.className = "fran-blank"; }
            const tx = document.createElement("span"); tx.className = "fe-t";
            const tt = document.createElement("b"); tt.className = "clamp1"; tt.textContent = h.title;
            const ts = document.createElement("small"); ts.className = "muted"; ts.textContent = T("%syou're adding it", h.sub ? h.sub + " · " : "");
            tx.append(tt, ts);
            const sel = document.createElement("select"); sel.name = "place"; sel.setAttribute("aria-label", T("Where %s goes", h.title));
            [["after", T("After")], ["before", T("Before")], ["beside", T("Beside it")], ["auto", T("Don't add it")]].forEach(([v, l]) => sel.add(new Option(l, v)));
            li.append(k, pic, tx, sel); rows.append(li); li.scrollIntoView({ block: "nearest" });
            find.value = ""; hits.textContent = ""; sel.focus();
          });
          hits.append(b);
        });
        if (!hits.childElementCount) { const p = document.createElement("span"); p.className = "muted small"; p.textContent = T("Nothing else in your library matches"); hits.append(p); }
      }, 200);
    });
    find.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); hits.querySelector("button")?.click(); } });
  }

  // logos are looked up in the background the first time: show them as they come
  let tries = 0, logoTimer = 0;
  const logos = async () => {
    const want = [...document.querySelectorAll("[data-studio-logo]")];
    if (!want.length || tries++ > 13) return;
    const q = new URLSearchParams(); [...new Set(want.map((x) => x.dataset.studioLogo))].slice(0, 100).forEach((n) => q.append("n", n));
    const got = await fetch("/studios/logos?" + q, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : {})).catch(() => ({}));
    want.forEach((x) => {
      const u = got[x.dataset.studioLogo]; if (!u) return;
      const im = new Image(); im.alt = ""; im.decoding = "async";
      if (x.classList.contains("kv-logo")) im.className = "kv-logo";
      im.onload = () => x.replaceWith(im); im.src = u;
    });
    logoTimer = setTimeout(logos, Math.min(2500 * tries, 10000));
  };
  window.gtLogos = () => { clearTimeout(logoTimer); tries = 0; if (document.querySelector("[data-studio-logo]")) logoTimer = setTimeout(logos, 1500); };
  window.gtLogos();
})();

// ---------- start a game from its card; the titles a person or character is in ----------
(() => {
  const say = (m) => window.gtToast?.(m);
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-game-play]");
    if (!b) return;
    ev.preventDefault(); ev.stopPropagation();
    if (b.disabled) return;
    b.disabled = true;
    try {
      const id = b.dataset.gamePlay;
      const r = await fetch(`/entry/${id}/launch`, { credentials: "same-origin" });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || T("The game couldn't be started"));
      if (j.run) { const o = await window.gtPost(`/entry/${id}/open`, { action: "open" }); say(o.ok || T("Started")); }
      else { say(T("Opening the game's launcher")); window.location.href = j.url; }
    } catch (e) { say(e.message); }
    setTimeout(() => { b.disabled = false; }, 1500); // a second click shouldn't start it twice
  }, true);

  let dlg = null;
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-other-titles]");
    if (!b) return;
    ev.preventDefault();
    const d = b.dataset, el = (tag, cls, text) => { const x = document.createElement(tag); if (cls) x.className = cls; if (text) x.textContent = text; return x; };
    dlg?.remove();
    dlg = el("dialog", "modal ot-dlg");
    dlg.setAttribute("aria-label", T("Other titles with %s", d.name));
    const box = el("div", "stack"), head = el("div", "row between gap"), list = el("div", "ot-list"), find = el("input");
    const x = el("button", "icon-btn"); x.type = "button"; x.setAttribute("aria-label", T("Close")); x.innerHTML = window.gtSvg("x");
    x.addEventListener("click", () => dlg.close());
    head.append(el("b", "", T("Other titles with %s", d.name)), x);
    find.type = "search"; find.placeholder = T("Search these titles"); find.setAttribute("aria-label", T("Search these titles"));
    const more = el("a", "btn small ghost", T("Open %s's page", d.name));
    const q = new URLSearchParams({ kind: d.kind, name: d.name, from: d.from });
    more.href = "/people/view?" + q;
    const foot = el("div", "row"); foot.append(more);
    list.append(el("p", "muted small", T("Looking…")));
    box.append(head, find, list, foot); dlg.append(box); document.body.append(dlg);
    dlg.addEventListener("click", (e) => { if (e.target === dlg) dlg.close(); });
    dlg.showModal(); find.focus();
    let all = [];
    const draw = () => {
      const w = find.value.trim().toLowerCase();
      const hit = all.filter((t) => !w || [t.title, t.as, t.about, t.status].join(" ").toLowerCase().includes(w));
      list.replaceChildren(...hit.map((t) => {
        const a = el("a", "ot-row"); a.href = t.url;
        let pic;
        if (t.cover) { pic = el("img"); pic.src = t.cover; pic.alt = ""; pic.loading = "lazy"; } else pic = el("span", "noimg");
        const tx = el("span"); tx.append(el("b", "", t.title), el("small", "", [t.as, t.about].filter(Boolean).join(". ")));
        const st = el("em", "", t.status); if (t.color) st.style.setProperty("--st", t.color);
        a.append(pic, tx, st); return a;
      }));
      if (!hit.length) list.append(el("p", "muted small", all.length ? T("None of these match") : T("%s isn't in any other title in your library", d.name)));
    };
    find.addEventListener("input", draw);
    try {
      const r = await fetch("/people/titles?" + q, { credentials: "same-origin" });
      if (!r.ok) throw new Error();
      all = (await r.json()).titles || []; draw();
    } catch (e) { list.replaceChildren(el("p", "muted small", T("The list couldn't be loaded. Close this and try again."))); }
  });
})();

// ---------- a DVD, Blu-ray or CD in this computer's drive ----------
(() => {
  document.addEventListener("click", async (ev) => {
    const b = ev.target.closest("[data-disc-play]");
    if (!b || b.disabled) return;
    b.disabled = true;
    try { const j = await window.gtPost("/disc/play", { drive: b.dataset.discPlay }); window.gtToast?.(j.ok); }
    catch (e) { window.gtToast?.(e.message); }
    setTimeout(() => { b.disabled = false; }, 3000);
  });

  const find = document.querySelector("[data-disc-find]");
  if (find) {
    const q = find.querySelector("input[type=search]"), list = find.querySelector(".ot-list");
    let tm = 0, seq = 0;
    q.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); list.querySelector("button")?.click(); } });
    q.addEventListener("input", () => {
      clearTimeout(tm);
      tm = setTimeout(async () => {
        const mine = ++seq, v = q.value.trim();
        if (v.length < 2) { list.textContent = ""; return; }
        const hits = await fetch("/find/titles?q=" + encodeURIComponent(v), { credentials: "same-origin" }).then((r) => r.json()).catch(() => []);
        if (mine !== seq) return;
        list.replaceChildren(...hits.map((h) => {
          const b = document.createElement("button"); b.className = "ot-row"; b.name = "entry"; b.value = h.id;
          let pic; if (h.img) { pic = new Image(); pic.src = h.img; pic.alt = ""; } else { pic = document.createElement("span"); pic.className = "noimg"; }
          const t = document.createElement("span"), n = document.createElement("b"), s = document.createElement("small");
          n.textContent = h.title; s.textContent = h.sub; t.append(n, s); b.append(pic, t); return b;
        }));
        if (!hits.length) { const p = document.createElement("p"); p.className = "muted small"; p.textContent = T("Nothing in your library by that name"); list.append(p); }
      }, 200);
    });
  }

  // say so when a disc is put in (once for each disc), and keep the Disc page current
  if (!document.body.dataset.discDrive) return;
  const stage = document.querySelector("[data-disc-key]"), waiting = document.querySelector("[data-disc-wait]");
  const look = async () => {
    if (document.hidden) return;
    const d = await fetch("/disc/status", { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)).catch(() => null);
    if (!d) return;
    if (waiting) { if (d.key) location.reload(); return; }
    if (stage) return; // looking at a disc: taking it out mustn't lose what's being typed
    const seen = sessionStorage.getItem("gt-disc") || "";
    if ((d.key || "") === seen) return;
    sessionStorage.setItem("gt-disc", d.key || "");
    if (!d.key) return;
    document.querySelector(".disc-note")?.remove();
    const n = document.createElement("div"); n.className = "disc-note"; n.setAttribute("role", "status");
    const t = document.createElement("span"), b = document.createElement("b"); b.textContent = d.name;
    t.append(b, document.createTextNode(d.kind ? ` ${T("(%s) is in the drive", d.kind)}` : " is in the drive"));
    const a = document.createElement("a"); a.className = "btn small"; a.href = "/disc?drive=" + encodeURIComponent(d.drive); a.textContent = T("Open");
    const x = document.createElement("button"); x.type = "button"; x.className = "icon-btn"; x.setAttribute("aria-label", T("Close")); x.innerHTML = window.gtSvg("x");
    x.addEventListener("click", () => n.remove());
    n.append(t, a, x); document.body.append(n);
  };
  setTimeout(look, 1500);
  setInterval(look, waiting ? 4000 : 15000);
})();

// ---------- Edit profile: the background as it will look ----------
(() => {
  const box = document.querySelector("[data-bg-view]");
  if (!box) return;
  const f = box.closest("form"), im = box.querySelector("img"), file = f.elements.banner, y = f.elements.banner_y;
  let url = "";
  const paint = () => {
    const own = f.elements.background.value === "own";
    f.querySelector("[data-bg-own]").hidden = !own;
    f.querySelector("[data-bg-pos]").hidden = f.elements.background.value === "none";
    const src = f.elements.background.value === "auto" ? box.dataset.auto : own ? url || box.dataset.own : "";
    if (src) im.src = src;
    im.hidden = !src;
    box.hidden = im.hidden;
    im.style.objectPosition = `center ${y.value}%`;
  };
  file.addEventListener("change", () => {
    if (url) URL.revokeObjectURL(url);
    url = file.files[0] ? URL.createObjectURL(file.files[0]) : "";
    paint();
  });
  f.addEventListener("change", (e) => { if (e.target.name === "background" && e.target.value !== "own") file.value = ""; paint(); });
  y.addEventListener("input", paint);
  paint();
})();

// "Send to a device": a short address and a code that give out one file for a
// quarter of an hour
document.addEventListener("click", async (e) => {
  const b = e.target.closest("[data-book-send]"); if (!b) return;
  e.preventDefault(); b.disabled = true;
  const el = (tag, text, cls) => { const x = document.createElement(tag); if (text) x.textContent = text; if (cls) x.className = cls; return x; };
  try {
    const j = await window.gtPost("/book/send", { entry: b.dataset.bookSend, f: b.dataset.f || 0 });
    const dlg = el("dialog", "", "modal send-dlg"), base = (j.urls || [])[0] || location.origin;
    const ol = el("ol", "", "steps"), one = el("li", `${T("On the other device, open its web browser and go to")} `), a = el("code", (base + "/get").replace(/^http:\/\//, ""), "big");
    one.append(a);
    if ((j.urls || []).length > 1) one.append(el("small", T("If that doesn't open, try %s", j.urls.slice(1).map((u) => (u + "/get").replace(/^http:\/\//, "")).join(" or ")), "muted"));
    const two = el("li", `${T("Type this code:")} `); two.append(el("code", j.code, "big send-code")); ol.append(one, two);
    dlg.append(el("h2", T("Send to a device")), el("p", j.name, "muted"));
    if (!j.network) dlg.append(el("p", T("GoTracker only answers on this computer right now, so another device can't reach it. An admin can change that under Admin → Server hosting."), "warn"));
    dlg.append(ol, el("p", T("The code works for %s minutes, for this file only, on the same network.", j.minutes), "muted small"));
    if (j.ext !== "azw3" && j.ext !== "mobi") dlg.append(el("p", T("Kindles don't take EPUB files from their browser. Use Amazon's Send to Kindle for those."), "muted small"));
    const row = el("div", "", "form-actions"), copy = el("button", T("Copy the direct link"), "btn small ghost"), ok = el("button", T("Done"), "btn primary");
    copy.type = ok.type = "button";
    copy.addEventListener("click", async () => { try { await navigator.clipboard.writeText(base + "/get/" + j.code); window.gtToast(T("Copied")); } catch (err) { window.gtToast(base + "/get/" + j.code); } });
    ok.addEventListener("click", () => dlg.close()); dlg.addEventListener("close", () => dlg.remove());
    row.append(copy, ok); dlg.append(row); document.body.append(dlg); dlg.showModal();
  } catch (err) { window.gtToast?.(err.message); }
  b.disabled = false;
});

// ---------- a soft picture behind a page ----------
// The blur is made by drawing the picture very small and letting the browser
// stretch it. filter: blur() on something this large is drawn again for every
// frame that anything over it moves, which made these pages stutter.
window.gtSoftArt = (root = document) => root.querySelectorAll(".td-art img").forEach(async (im) => {
  try { await im.decode(); } catch (e) { return; }
  if (!im.isConnected || !im.naturalWidth) return;
  const step = (src, w) => { const c = document.createElement("canvas"); c.width = w; c.height = Math.max(1, Math.round(w * im.naturalHeight / im.naturalWidth)); const g = c.getContext("2d"); g.imageSmoothingQuality = "high"; g.drawImage(src, 0, 0, c.width, c.height); return c; };
  im.replaceWith(step(step(step(im, 256), 36), 180));
});
window.gtSoftArt();

// ---------- tags & genres, studios (Workbench): narrow the list while typing, keep its place ----------
(() => {
  const list = document.querySelector("[data-td-list]"), find = document.querySelector("[data-td-find]");
  if (!list) return;
  list.querySelector(".td-row.on")?.scrollIntoView({ block: "nearest" });
  let at = null;
  try { at = JSON.parse(sessionStorage.getItem("gt.tdesk") || "null"); } catch (e) {}
  if (at && at.p === location.pathname) list.scrollTop = at.y;
  list.addEventListener("click", (e) => { if (e.target.closest(".td-row")) try { sessionStorage.setItem("gt.tdesk", JSON.stringify({ p: location.pathname, y: list.scrollTop })); } catch (err) {} });
  // another tag or studio: the outline slides to it and only what is beside the list changes
  const same = (a, href) => { const x = new URL(a.href).searchParams, y = new URL(href, location.href).searchParams; return x.get("name")?.toLowerCase() === y.get("name")?.toLowerCase() && (x.get("kind") || "") === (y.get("kind") || ""); };
  const rowFor = (href) => [...list.querySelectorAll(".td-row")].find((a) => same(a, href));
  const mark = (to) => {
    const from = list.querySelector(".td-row.on");
    if (from === to) return;
    const spot = (el) => ({ x: el.offsetLeft, y: el.offsetTop, w: el.offsetWidth, h: el.offsetHeight });
    from?.classList.remove("on"); from?.removeAttribute("aria-current");
    to.classList.add("on"); to.setAttribute("aria-current", "true");
    list.querySelector(".td-ink")?.remove(); list.classList.remove("moving");
    if (!from || from.hidden || !from.offsetParent || window.gtMotionOff()) return;
    const a = spot(from), b = spot(to), ink = document.createElement("i");
    ink.className = "td-ink"; ink.setAttribute("aria-hidden", "true"); ink.style.cssText = to.style.cssText;
    Object.assign(ink.style, { left: b.x + "px", top: b.y + "px", width: b.w + "px", height: b.h + "px" });
    list.append(ink); list.classList.add("moving");
    const done = () => { if (ink.isConnected) { ink.remove(); list.classList.remove("moving"); } };
    ink.animate([{ transform: `translate(${a.x - b.x}px, ${a.y - b.y}px)` }, { transform: "none" }], { duration: 260, easing: "cubic-bezier(.3,.7,.2,1)" }).finished.then(done, done);
    setTimeout(done, 600);
  };
  let seq = 0, shown = location.pathname + location.search;
  const home = new URLSearchParams(location.search).has("name") ? null : list.querySelector(".td-row.on"); // the one an address without a name opens
  const show = async (href, row, push) => {
    const my = ++seq;
    mark(row);
    row.scrollIntoView({ block: "nearest", behavior: window.gtMotionOff() ? "auto" : "smooth" });
    const main = document.querySelector(".td-main");
    main.setAttribute("aria-busy", "true");
    let doc;
    try {
      const r = await fetch(href, { credentials: "same-origin" });
      if (!r.ok || r.redirected) throw new Error(r.status);
      doc = new DOMParser().parseFromString(await r.text(), "text/html");
    } catch (e) { if (my === seq) location.href = href; return; }
    if (my !== seq) return; // another one was picked meanwhile
    const got = doc.querySelector(".td-main"), head = doc.querySelector(".content > .page-head");
    if (!got || !head) { location.href = href; return; }
    const next = document.importNode(got, true);
    const tools = main.querySelector(".td-tools"); // the same for every tag: stays as it is, open or not
    if (tools) next.querySelector(".td-tools")?.replaceWith(tools);
    const covers = [...next.querySelectorAll("img:not([loading=lazy])")].slice(0, 12);
    await Promise.race([Promise.allSettled(covers.map((im) => im.decode())), new Promise((ok) => setTimeout(ok, 200))]);
    if (my !== seq) return;
    if (push) { history.pushState({ gtTag: 1 }, "", href); window.gtTrailAdd?.(); }
    shown = location.pathname + location.search;
    document.title = doc.title;
    if (document.body.classList.contains("selecting")) document.body.classList.remove("selecting");
    main.replaceWith(next);
    const oldHead = document.querySelector(".content > .page-head");
    oldHead?.replaceWith(document.importNode(head, true));
    // the picture behind the page fades over to the new one
    const art = doc.querySelector(".td-art"), was = document.querySelectorAll(".td-art");
    if (art) { const nu = document.importNode(art, true); document.querySelector(".content > .page-head").before(nu); if (!window.gtMotionOff()) nu.classList.add("in"); window.gtSoftArt(nu.parentNode); }
    was.forEach((x) => { if (window.gtMotionOff()) { x.remove(); return; } x.classList.add("out"); setTimeout(() => x.remove(), 400); });
    next.querySelectorAll("form[data-autosubmit]").forEach((f) => window.gtAutosubmit?.(f));
    next.querySelectorAll("[data-title-pick]").forEach((b) => { if (!b.closest(".td-tools")) window.gtTitlePick?.(b); });
    window.gtPaneIn?.(next);
    window.gtLogos?.();
    document.dispatchEvent(new CustomEvent("gt:swapped"));
    const top = next.getBoundingClientRect().top;
    if (innerWidth <= 860) next.scrollIntoView({ block: "start" }); else if (top < 0) scrollTo(0, 0);
  };
  document.addEventListener("click", (e) => {
    const a = e.target.closest?.(".td-row, .td-often a");
    if (!a || e.defaultPrevented || e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    const row = a.classList.contains("td-row") ? a : rowFor(a.href);
    if (!row) return;
    e.preventDefault();
    if (row.classList.contains("on") && a === row) return;
    show(row.href, row, true);
  }, true);
  addEventListener("popstate", () => {
    if (location.pathname + location.search === shown || document.documentElement.classList.contains("shelled")) return;
    const row = new URLSearchParams(location.search).has("name") ? rowFor(location.href) : home;
    if (row) show(location.href, row, false); else location.reload();
  });
  const first = find?.value || "";
  find?.addEventListener("input", () => {
    const q = find.value.trim().toLowerCase();
    if (!q && first) { find.form.requestSubmit(); return; }
    let n = 0;
    list.querySelectorAll(".td-row").forEach((r) => { const hit = r.dataset.n.includes(q); r.hidden = !hit; if (hit) n++; });
    const none = list.querySelector("[data-td-none]");
    if (none) none.hidden = n > 0;
  });
})();

// ---------- Owned & inventory: pick rows, change them together, add a copy ----------
(() => {
  const out = document.getElementById("invOut"), add = document.getElementById("invAdd"), bar = document.getElementById("invBulk");
  if (!out || !add) return;
  if (bar) document.body.append(bar); // out of the page area, whose fade-in would pin it there
  const all = (q) => [...document.querySelectorAll(q)];
  const picked = () => all(".inv-sel:checked").map((c) => c.value);
  const say = (t) => window.gtToast?.(t);
  const sync = () => {
    const n = picked().length, head = document.querySelector("[data-inv-all]"), total = all(".inv-sel").length;
    if (bar) { bar.hidden = !n; bar.querySelector("[data-inv-n]").textContent = n; }
    if (head) { head.checked = n > 0 && n === total; head.indeterminate = n > 0 && n < total; }
    all(".inv-sel").forEach((c) => c.closest("tr").classList.toggle("inv-on", c.checked));
  };
  let last = null;
  document.addEventListener("click", (e) => {
    const c = e.target.closest?.(".inv-sel");
    if (!c) return;
    const list = all(".inv-sel"); // Shift+click picks everything between
    if (e.shiftKey && last && list.includes(last)) { const [a, b] = [list.indexOf(last), list.indexOf(c)].sort((x, y) => x - y); list.slice(a, b + 1).forEach((x) => (x.checked = c.checked)); }
    last = c; sync();
  });
  document.querySelector("[data-inv-all]")?.addEventListener("change", (e) => { all(".inv-sel").forEach((c) => (c.checked = e.target.checked)); sync(); });
  const send = async (data) => {
    const fd = new FormData();
    fd.append("csrf", document.body.dataset.csrf || "");
    for (const [k, v] of Object.entries(data)) fd.append(k, v);
    try {
      const r = await fetch("/inventory/bulk", { method: "POST", body: fd, credentials: "same-origin", headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } });
      const j = await r.json();
      if (!r.ok) throw new Error(j.error || T("That didn't work"));
      window.gtKeepUndo?.(j);
      try { sessionStorage.setItem("gt.inv.y", String(scrollY)); } catch (e) {}
      location.reload();
    } catch (e) { say(e.message); }
  };
  try { const y = sessionStorage.getItem("gt.inv.y"); sessionStorage.removeItem("gt.inv.y"); if (y) scrollTo({ top: +y, behavior: "instant" }); } catch (e) {}
  let outIds = [];
  document.addEventListener("click", (e) => {
    const b = e.target.closest?.("[data-inv-do]");
    if (!b) return;
    const row = b.closest("[data-inv-row]"), ids = row ? [row.dataset.invRow] : picked(), act = b.dataset.invDo;
    if (!ids.length) return;
    if (act !== "out") { send({ ids: ids.join(","), do: act }); return; }
    outIds = ids;
    out.querySelector("[data-inv-what]").textContent = row ? row.querySelector("b").textContent : T("%s copies", ids.length);
    out.returnValue = ""; out.showModal(); out.querySelector("[name=lent_to]").focus();
  });
  out.addEventListener("close", () => {
    if (out.returnValue !== "ok") return;
    const f = out.querySelector("form");
    send({ ids: outIds.join(","), do: "out", lent_to: f.elements.lent_to.value, lent_at: f.elements.lent_at.value, due_at: f.elements.due_at.value });
  });
  if (bar) {
    const field = bar.querySelector("[data-inv-field]"), val = bar.querySelector("[data-inv-value]");
    field.addEventListener("change", () => { val.setAttribute("list", "invv-" + field.value); val.placeholder = field.value[0].toUpperCase() + field.value.slice(1); val.value = ""; val.focus(); });
    const apply = () => { if (val.value.trim()) send({ ids: picked().join(","), do: field.value, value: val.value }); else val.focus(); };
    bar.querySelector("[data-inv-set]").addEventListener("click", apply);
    val.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); apply(); } });
    bar.querySelector("[data-inv-clear]").addEventListener("click", () => { all(".inv-sel").forEach((c) => (c.checked = false)); sync(); });
  }
  // removing from the edit window can be undone like everywhere else here
  document.addEventListener("submit", (e) => {
    const m = e.target.closest?.(".inv-dlg") && /^\/inventory\/(\d+)\/delete$/.exec(e.target.getAttribute("action") || "");
    if (!m) return;
    e.preventDefault(); e.stopImmediatePropagation();
    send({ ids: m[1], do: "remove" });
  }, true);
  // Add a copy: a title first, then its details in the window copies are edited in
  const find = add.querySelector("[data-inv-find]"), hits = add.querySelector("[data-inv-hits]");
  const openAdd = () => { add.showModal(); find.focus(); };
  document.addEventListener("click", (e) => { if (e.target.closest?.("[data-inv-add]")) openAdd(); });
  add.querySelector("[data-inv-close]").addEventListener("click", () => add.close());
  let t = 0, seq = 0;
  find.addEventListener("input", () => {
    clearTimeout(t);
    const q = find.value.trim();
    if (q.length < 2) { hits.replaceChildren(); return; }
    t = setTimeout(async () => {
      const my = ++seq;
      const list = await fetch(`/find/titles?q=${encodeURIComponent(q)}`, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : [])).catch(() => []);
      if (my !== seq) return;
      hits.replaceChildren(...list.map((h) => {
        const b = document.createElement("button"); b.type = "button"; b.className = "tp-hit"; b.dataset.invEdit = h.id;
        if (h.img) { const im = new Image(); im.src = h.img; im.alt = ""; b.append(im); } else { const x = document.createElement("span"); x.className = "tp-noimg"; b.append(x); }
        const x = document.createElement("span"), n = document.createElement("b"), sm = document.createElement("small"); x.className = "tp-text"; n.textContent = h.title; sm.textContent = h.sub; x.append(n, sm); b.append(x);
        return b;
      }));
      if (!list.length) hits.textContent = T("None of your titles match \"%s\".", q);
    }, 180);
  });
  find.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); hits.querySelector("button")?.click(); } });
  hits.addEventListener("click", (e) => { if (e.target.closest("[data-inv-edit]")) add.close(); });
  if (document.querySelector("[data-inv-add][data-now]")) {
    openAdd();
    const u = new URL(location.href); u.searchParams.delete("add"); history.replaceState(history.state, "", u); // a reload doesn't ask again
  }
  document.querySelector(".inv-more")?.addEventListener("toggle", (e) => e.target.closest(".inv-side").classList.toggle("open", e.target.open));
  sync();
})();

// ---------- Characters & people: pictures that are missing ----------
// They are looked up when somebody without one is in sight, and put in as they come.
(() => {
  if (!("IntersectionObserver" in window)) return;
  const want = new Map(); // "person|Name" → the empty frames
  let t = 0, busy = false, tries = 0;
  const ask = async () => {
    if (busy || !want.size) return;
    busy = true;
    const keys = [...want.keys()].slice(0, 60), q = new URLSearchParams();
    keys.forEach((k) => q.append("p", k));
    const got = await fetch("/people/pictures?" + q, { credentials: "same-origin" }).then((r) => (r.ok ? r.json() : null)).catch(() => null);
    busy = false;
    Object.entries(got?.pics || {}).forEach(([k, u]) => {
      (want.get(k) || []).forEach((x) => {
        const im = new Image(); im.alt = ""; im.decoding = "async";
        im.onload = () => {
          if (x.classList.contains("fp")) { x.replaceChildren(im); return; }
          if (x.classList.contains("person-pic")) im.className = "person-pic";
          x.replaceWith(im);
        };
        im.src = u;
      });
      want.delete(k);
    });
    if (got?.wait && tries++ < 14) { again(Math.min(1500 * tries, 8000)); return; }
    keys.forEach((k) => want.delete(k)); // nobody has one of them
    if (want.size) again(300);
  };
  const again = (ms) => { clearTimeout(t); t = setTimeout(ask, ms); };
  const io = new IntersectionObserver((list) => list.forEach((en) => {
    if (!en.isIntersecting) return;
    io.unobserve(en.target);
    const k = en.target.dataset.face;
    want.set(k, [...(want.get(k) || []), en.target]);
    tries = 0; again(250);
  }), { rootMargin: "200px" });
  window.gtFaces = (el) => el.querySelectorAll("[data-face]").forEach((x) => io.observe(x));
  window.gtFaces(document);
})();

// ---------- Characters & people (Workbench): the picked one beside the table ----------
// Pressing a row shows them on the right; their name opens the page. On narrow
// windows, where nothing is beside the table, a row opens the page.
(() => {
  const side = document.querySelector(".pw-side");
  if (side && matchMedia("(max-width: 760px)").matches) side.open = false;
  const peek = document.querySelector("[data-person-peek]");
  if (!peek) return;
  const rows = () => [...document.querySelectorAll("tr[data-person]")];
  let seq = 0, t = 0;
  const show = async (row, wait) => {
    rows().forEach((x) => { x.classList.toggle("peeked", x === row); x.tabIndex = x === row ? 0 : -1; });
    const my = ++seq;
    clearTimeout(t); await new Promise((ok) => (t = setTimeout(ok, wait || 0)));
    if (my !== seq) return;
    try {
      const r = await fetch(`/people/peek?${row.dataset.person}&back=${encodeURIComponent(location.pathname + location.search)}`, { credentials: "same-origin" });
      if (!r.ok || r.redirected) throw new Error(r.status);
      const doc = new DOMParser().parseFromString(await r.text(), "text/html");
      if (my === seq) peek.replaceChildren(...[...doc.body.childNodes].map((n) => document.importNode(n, true)));
      if (my === seq) window.gtFaces?.(peek);
    } catch (e) { if (my === seq) peek.textContent = T("They couldn't be shown."); }
  };
  document.addEventListener("click", (e) => {
    const row = e.target.closest("tr[data-person]");
    if (!row || e.ctrlKey || e.metaKey || e.shiftKey || e.button || e.target.closest("a, button")) return;
    if (peek.offsetWidth) show(row); else location.href = "/people/view?" + row.dataset.person;
  });
  document.addEventListener("keydown", (e) => {
    const row = e.target;
    if (!row.matches?.("tr[data-person]")) return;
    if (e.key === "Enter") { location.href = "/people/view?" + row.dataset.person; return; }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const all = rows(), to = all[all.indexOf(row) + (e.key === "ArrowDown" ? 1 : -1)];
    if (to) { show(to, 120); to.focus(); to.scrollIntoView({ block: "nearest" }); }
  });
})();

// ---------- link a scanned title to one you already have ----------
(() => {
  // ids: the entries whose files move over; gone(): takes their cards off the page
  window.gtLinkEntry = (ids, title, gone) => {
    const el = (tag, cls, text) => { const n = document.createElement(tag); if (cls) n.className = cls; if (text) n.textContent = text; return n; };
    const dlg = el("dialog", "modal link-dlg"), box = el("div", "stack"), pick = el("span", "title-pick"), hid = el("input"), q = el("input", "title-pick-q"), hits = el("span", "title-pick-list");
    dlg.setAttribute("aria-label", T("Link to another title"));
    hid.type = "hidden"; q.type = "search"; q.autocomplete = "off"; q.placeholder = T("Find a title you have…"); q.setAttribute("aria-label", q.placeholder); hits.hidden = true;
    pick.append(hid, q, hits);
    const row = el("div", "row gap"), ok = el("button", "btn primary", T("Link")), no = el("button", "btn ghost", T("Cancel"));
    ok.type = no.type = "button"; ok.disabled = true; row.append(ok, no);
    box.append(el("h3", "", ids.length === 1 ? T("Link “%s” to another title", title) : TN(false, "Link %s title to another one", "Link %s titles to another one", ids.length)),
      el("p", "muted small", T("Its files, progress and notes become part of the title you pick, which keeps its own details. Episodes you have twice, such as subbed and dubbed, become types you can switch between. Scans won't add it again, and no file is moved.")), pick, row);
    dlg.append(box); document.body.append(dlg);
    window.gtTitlePick(pick, (id) => { ok.disabled = !id || ids.includes(String(id)); if (id && ok.disabled) window.gtToast(T("Pick another title than the one you are linking")); if (!ok.disabled) ok.focus(); });
    no.addEventListener("click", () => dlg.close());
    dlg.addEventListener("click", (e) => { if (e.target === dlg) dlg.close(); });
    dlg.addEventListener("close", () => dlg.remove());
    ok.addEventListener("click", async () => {
      ok.disabled = true;
      try {
        const body = new URLSearchParams({ to: hid.value }); ids.forEach((id) => body.append("ids", id));
        const r = await fetch("/local/link-to", { method: "POST", credentials: "same-origin", body, headers: { Accept: "application/json", "X-CSRF-Token": document.body.dataset.csrf || "" } });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(j.error || T("That didn't work. Try again."));
        dlg.close();
        if (gone) { gone(); window.gtToast(j.msg); } else location.href = j.url;
      } catch (e) { ok.disabled = false; window.gtToast(e.message); }
    });
    dlg.showModal(); q.focus();
  };
  document.addEventListener("click", (e) => {
    const b = e.target.closest?.("[data-link-entry], [data-link-ticked]");
    if (!b) return;
    if (b.dataset.linkEntry) { const li = b.closest(".scan-added > li"); window.gtLinkEntry([b.dataset.linkEntry], b.dataset.title, li && (() => li.remove())); return; }
    const ids = [...document.querySelectorAll('#localRows input[name="ids"]:checked')].map((x) => x.value);
    if (ids.length) window.gtLinkEntry(ids, document.querySelector('#localRows input[name="ids"]:checked')?.closest("li")?.querySelector(".strong")?.textContent || "");
  });
})();

// ---------- subscriptions: a known service fills in its name, page and kinds ----------
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-sub-service]"), f = b?.closest("form"); if (!f) return;
  f.elements.name.value = b.dataset.subService;
  if (f.elements.url) f.elements.url.value = b.dataset.url;
  const kinds = b.dataset.for.split(",");
  f.querySelectorAll("[name=for]").forEach((c) => { c.checked = kinds.includes(c.value); });
  f.elements.price.focus();
});
