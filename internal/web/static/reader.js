// The EPUB reader. The book's pages are shown in a frame that may not run
// scripts; everything here happens from outside it. Where you are is kept on
// the server the way KOReader writes it, so an e-reader opens the book at the
// same place (see books.go and koreader.go).
(() => {
  "use strict";
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => Array.from(r.querySelectorAll(s));
  const ep = $(".epub");
  if (!ep) return;
  const toast = (m) => window.gtToast?.(m);
  const chs = JSON.parse(ep.dataset.chapters), contents = JSON.parse(ep.dataset.contents || "[]") || [];
  const frame = $(".epub-frame", ep), side = $(".rd-side", ep), pop = $(".rd-pop", ep), slider = $(".rd-slider", ep);
  const total = chs.reduce((n, c) => n + c.s, 0) || 1;
  const before = []; chs.reduce((n, c, k) => { before[k] = n; return n + c.s; }, 0);
  const url = ep.dataset.book;
  let dev = "";
  try { dev = localStorage.getItem("gt-device-id") || ""; if (!dev) { dev = Math.random().toString(36).slice(2, 12); localStorage.setItem("gt-device-id", dev); } } catch (e) {}

  // ---------- reading settings, kept in this browser ----------
  const DEF = { flow: "pages", spread: "auto", font: 100, zoom: 100, line: 1.6, family: "", width: "medium", theme: "light", height: "fit", imgsize: "width", align: "center", justify: false, hideside: true,
    bg: "#fdfaf3", fg: "#1f1f1f", link: "#2554c7", aroundmode: "same", around: "#1c1e24" };
  let pr = { ...DEF };
  try {
    const old = JSON.parse(localStorage.getItem("epubPrefs") || "null");
    if (old) {
      if (old.fitimg === false && !old.imgsize) old.imgsize = "none"; // "Scale pictures to fit" off, from before
      delete old.fitimg;
      pr = { ...DEF, flow: "scroll", ...old }; // settings from before there were pages keep scrolling
    }
  } catch (e) {}
  const savePrefs = () => { try { localStorage.setItem("epubPrefs", JSON.stringify(pr)); } catch (e) {} };
  // hide the sidebar for this page only: the saved choice is untouched, so it
  // is back as soon as the reader is left
  const sideWas = document.body.classList.contains("side-mini");
  const themeOf = () => ({ light: ["#fff", "#1a1a1a", "#2554c7"], sepia: ["#f4ecd8", "#3b2f22", "#7a4a12"], dark: ["#16181d", "#d9dde4", "#8fb2ff"], black: ["#000", "#cfcfcf", "#8fb2ff"], custom: [pr.bg, pr.fg, pr.link] }[pr.theme]);

  // ---------- where we are ----------
  let i = 0, page = 0, pages = 1, W = 1, H = 1, ready = false, odd = false, moved = false;
  let marks = [], jumps = [];
  const doc = () => { try { return frame.contentDocument; } catch (e) { return null; } };
  const paged = () => pr.flow === "pages" && !odd;
  const tall = () => !paged() && pr.height === "auto"; // the page itself scrolls
  const scroller = () => doc()?.scrollingElement || doc()?.documentElement;

  // how far into the chapter (0 to 1) the top of the view is
  const frac = () => {
    if (!ready) return 0;
    if (paged()) return pages > 1 ? page / pages : 0;
    if (tall()) { const r = frame.getBoundingClientRect(); return Math.min(1, Math.max(0, -r.top / Math.max(1, r.height - window.innerHeight))); }
    const s = scroller(), room = s.scrollHeight - s.clientHeight;
    return room > 4 ? Math.min(1, s.scrollTop / room) : 0;
  };
  const atEnd = () => {
    if (!ready) return false;
    if (paged()) return page >= pages - 1;
    if (tall()) return frame.getBoundingClientRect().bottom <= window.innerHeight + 80;
    const s = scroller(); return s.scrollTop + s.clientHeight >= s.scrollHeight - 40;
  };
  const bookPct = () => (i === chs.length - 1 && atEnd() ? 1 : (before[i] + frac() * chs[i].s) / total);

  // ---------- places in the book, written like KOReader does ----------
  const solid = (n) => n.nodeType === 3 && /\S/.test(n.data);
  const locOf = (node, off) => {
    const body = doc().body; let out = "";
    if (node.nodeType === 3) {
      const sib = Array.from(node.parentNode.childNodes).filter(solid), k = sib.indexOf(node);
      out = "/text()" + (sib.length > 1 && k >= 0 ? `[${k + 1}]` : "") + "." + off;
      node = node.parentNode;
    }
    for (; node && node !== body; node = node.parentNode) {
      if (node.nodeType !== 1 || !node.parentNode) return `/body/DocFragment[${i + 1}]/body`;
      const same = Array.from(node.parentNode.children).filter((x) => x.localName === node.localName);
      out = "/" + node.localName + (same.length > 1 ? `[${same.indexOf(node) + 1}]` : "") + out;
    }
    out = `/body/DocFragment[${i + 1}]/body` + out;
    return out.length <= 500 ? out : `/body/DocFragment[${i + 1}]/body`;
  };
  const chapterOfLoc = (loc) => { const m = /^\/body\/DocFragment\[(\d+)\]/.exec(loc || ""); return m ? Math.min(chs.length, parseInt(m[1], 10)) - 1 : -1; };
  // the node a place names in the chapter that is open, or the nearest thing to it
  const nodeAt = (loc) => {
    const m = /^\/body\/DocFragment\[\d+\]\/body(.*)$/.exec(loc || "");
    if (!m) return null;
    let at = doc().body, off = 0;
    for (const step of m[1].split("/").filter(Boolean)) {
      const t = /^text\(\)(?:\[(\d+)\])?(?:\.(\d+))?$/.exec(step), e = /^([^[.]+)(?:\[(\d+)\])?(?:\.(\d+))?$/.exec(step);
      if (t) {
        const n = Array.from(at.childNodes).filter(solid)[(parseInt(t[1] || "1", 10)) - 1];
        if (n) { at = n; off = Math.min(parseInt(t[2] || "0", 10), n.data.length); }
        break;
      }
      const n = e && Array.from(at.children).filter((x) => x.localName === e[1])[(parseInt(e[2] || "1", 10)) - 1];
      if (!n) break;
      at = n;
    }
    return { node: at, off };
  };
  const rectAt = (p) => {
    const { node, off } = p;
    if (node.nodeType === 1) return node === doc().body ? null : node.getClientRects()[0] || node.getBoundingClientRect();
    const r = doc().createRange();
    r.setStart(node, Math.min(off, Math.max(0, node.data.length - 1))); r.setEnd(node, Math.min(node.data.length, off + 1));
    return r.getClientRects()[0] || node.parentElement.getBoundingClientRect();
  };
  const texts = () => {
    const w = doc().createTreeWalker(doc().body, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (/^(style|script)$/i.test(n.parentNode.localName) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT) });
    const out = []; while (w.nextNode()) out.push(w.currentNode); return out;
  };
  const viewTop = () => (tall() ? Math.max(0, 90 - frame.getBoundingClientRect().top) : 0);
  const inView = (r) => {
    if (paged()) return r.right > 4 && r.left < W - 4;
    const top = viewTop(), h = tall() ? window.innerHeight - 90 : frame.clientHeight;
    return r.bottom > top + 2 && r.top < top + h;
  };
  // the first letter on screen
  const here = () => {
    if (!doc()?.body) return null;
    const past = (r) => (paged() ? r.right <= 4 : r.bottom <= viewTop() + 2); // is it before the view?
    for (const n of texts()) {
      if (!solid(n)) continue;
      const r = doc().createRange(); r.selectNodeContents(n);
      const rs = r.getClientRects();
      if (!rs.length || past(rs[rs.length - 1])) continue;
      let lo = n.data.length - n.data.trimStart().length, hi = n.data.length - 1;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        r.setStart(n, mid); r.setEnd(n, mid + 1);
        const c = r.getClientRects()[0];
        if (c && past(c)) lo = mid + 1; else hi = mid;
      }
      return { node: n, off: lo };
    }
    return null;
  };

  // ---------- how the page looks ----------
  const css = () => {
    const fam = { serif: "Georgia, 'Times New Roman', serif", sans: "system-ui, -apple-system, 'Segoe UI', sans-serif", mono: "ui-monospace, Consolas, monospace" }[pr.family];
    const em = { narrow: 34, medium: 44, wide: 60, full: 0 }[pr.width] ?? 44, th = themeOf();
    const sideM = { left: "0 auto 0 0", right: "0 0 0 auto" }[pr.align] || "0 auto";
    const around = pr.aroundmode === "own" ? pr.around : th ? th[0] : "";
    let shape, img;
    if (paged()) {
      const cols = pr.spread === "two" || (pr.spread === "auto" && W >= 1100) ? 2 : 1;
      const gap = Math.max(Math.min(56, W * 0.1), W / cols - (em ? em * 16 * pr.font / 100 : 1e5)), inner = H - 56;
      shape = `html{font-size:${pr.font}% !important;overflow:hidden !important;height:${H}px !important;margin:0 !important;padding:0 !important}` +
        `body{position:relative;margin:0 !important;box-sizing:border-box !important;width:${W}px !important;max-width:none !important;height:${H}px !important;min-height:0 !important;padding:28px ${gap / 2}px !important;` +
        `column-width:${Math.floor(W / cols - gap)}px !important;column-gap:${gap}px !important;column-fill:auto !important;overflow:visible !important;line-height:${pr.line} !important;overflow-wrap:break-word;will-change:transform}` +
        `h1,h2,h3,h4{break-after:avoid}figure,tr,img,svg{break-inside:avoid}p{orphans:2;widows:2}`;
      img = `img,svg,image,video{max-width:100% !important;max-height:${inner}px !important;object-fit:contain}` + (pr.imgsize === "none" ? "" : `img,video{height:auto !important}`);
    } else {
      const h = Math.max(120, Math.round((tall() ? window.innerHeight - 170 : frame.clientHeight || H) - 30));
      shape = `html{font-size:${pr.font}% !important;zoom:${pr.zoom / 100}}` +
        `body{max-width:${em ? em + "em" : "none"} !important;margin:${sideM} !important;padding:1.2em 1.6em !important;line-height:${pr.line} !important;box-sizing:border-box;min-height:100vh}`;
      // "height" keeps a whole page on screen (manga); the number is in the
      // book's own pixels, so Zoom still makes it smaller or bigger
      img = pr.imgsize === "height"
        ? `img,video{max-width:100% !important;max-height:${h}px !important;width:auto !important;height:auto !important;object-fit:contain}svg:has(image){height:${h}px !important;width:auto !important;max-width:100% !important}`
        : pr.imgsize === "width" ? `img,svg,image,video{max-width:100% !important;height:auto !important;object-fit:contain}` : "";
      img += pr.imgsize !== "none" ? `img:only-child,svg:has(image){display:block !important;margin:${sideM} !important}` : "";
    }
    return shape + (fam ? `body,body *:not(code):not(pre){font-family:${fam} !important}` : "") +
      (th ? `body{background:${paged() ? "transparent" : th[0]} !important;color:${th[1]} !important}body *{color:inherit !important;background-color:transparent !important}a{color:${th[2]} !important}` : "") +
      (around || th ? `html{background:${paged() && th ? th[0] : around} !important}` : "") + img +
      (pr.justify ? `p{text-align:justify !important;hyphens:auto}` : "") +
      `::highlight(gt-yellow){background-color:rgba(255,214,64,.45)}::highlight(gt-green){background-color:rgba(98,204,120,.4)}::highlight(gt-blue){background-color:rgba(92,164,255,.4)}::highlight(gt-pink){background-color:rgba(255,120,170,.4)}::highlight(gt-hit){background-color:rgba(255,140,0,.65)}`;
  };
  const paintForm = () => {
    ep.dataset.flow = paged() ? "pages" : "scroll";
    ep.dataset.height = tall() ? "auto" : "fit";
    document.body.classList.toggle("side-mini", pr.hideside ? true : sideWas);
    const th = themeOf();
    frame.style.background = pr.aroundmode === "own" && !paged() ? pr.around : th ? th[0] : "#fff";
    $$("[data-show-for]", ep).forEach((x) => { x.hidden = x.dataset.showFor !== pr.theme; });
    $$("[data-flow-for]", ep).forEach((x) => { x.hidden = x.dataset.flowFor !== (paged() ? "pages" : "scroll"); });
    { const a = $("[data-pref=around]", ep); if (a) a.hidden = pr.aroundmode !== "own"; }
    $$("[data-pref]", ep).forEach((el) => { const v = pr[el.dataset.pref]; if (el.type === "checkbox") el.checked = !!v; else if (document.activeElement !== el || el.type !== "range") el.value = v; });
    $$("[data-out]", ep).forEach((o) => { const k = o.dataset.out; o.textContent = k === "line" ? Number(pr.line).toFixed(1) : pr[k] + "%"; });
  };
  const setPage = (n) => {
    page = Math.max(0, Math.min(pages - 1, n));
    const b = doc().body; b.style.setProperty("transform", `translateX(${-page * W}px)`, "important");
    scroller().scrollLeft = 0; scroller().scrollTop = 0;
  };
  // lay the page out, and stay at the same words
  const layout = (keep, was) => {
    const d = doc();
    if (!d || !d.body) return;
    const at = was || (keep === undefined && ready ? here() : null);
    paintForm();
    frame.style.height = "";
    W = frame.clientWidth || 600; H = frame.clientHeight || 600;
    let st = d.getElementById("gt-reader-css");
    if (!st) { st = d.createElement("style"); st.id = "gt-reader-css"; (d.head || d.documentElement).appendChild(st); }
    st.textContent = css();
    if (paged()) {
      setPage(0);
      const r = d.createRange(); r.selectNodeContents(d.body);
      pages = Math.max(1, Math.ceil((r.getBoundingClientRect().right - W * 0.02 - 2) / W));
    } else {
      pages = 1; page = 0;
      d.body.style.removeProperty("transform");
      if (tall()) frame.style.height = Math.max(400, d.documentElement.scrollHeight + 20) + "px";
    }
    if (at) goPlace(at);
    paint();
  };
  const goRect = (r) => {
    if (!r) return;
    if (paged()) setPage(Math.floor((r.left + 2 + page * W) / W));
    else if (tall()) window.scrollTo(0, window.scrollY + frame.getBoundingClientRect().top + r.top - 110);
    else scroller().scrollTop += r.top - 24;
  };
  const goPlace = (p) => { if (p) goRect(rectAt(p)); };
  const goFrac = (f) => {
    if (paged()) setPage(Math.floor(f * pages + 1e-6));
    else if (tall()) window.scrollTo(0, window.scrollY + frame.getBoundingClientRect().top + f * Math.max(0, frame.clientHeight - window.innerHeight) - (f ? 0 : 90));
    else { const s = scroller(); s.scrollTop = f * (s.scrollHeight - s.clientHeight); }
  };

  // ---------- opening chapters ----------
  let want = null;
  const show = (n, to) => {
    n = Math.max(0, Math.min(chs.length - 1, n));
    hidePop();
    if (n === i && ready) { arrive(to); return; }
    i = n; want = to || {}; ready = false;
    ep.classList.add("rd-turning");
    frame.src = ep.dataset.base + chs[i].p.split("/").map(encodeURIComponent).join("/");
    paint();
  };
  const arrive = (to) => {
    to = to || {};
    if (to.loc && nodeAt(to.loc)) goPlace(nodeAt(to.loc));
    else if (to.anchor) { const a = doc().getElementById(to.anchor) || doc().getElementsByName(to.anchor)[0]; if (a) goRect(a.getBoundingClientRect()); else goFrac(0); }
    else if (to.hit) showHit(to.hit);
    else goFrac(to.end ? 1 : to.frac || 0);
    if (to.quiet !== true) touched();
    paint();
  };
  frame.addEventListener("load", () => {
    const d = doc();
    if (!d || !d.body || !frame.contentWindow.location.pathname.startsWith(ep.dataset.base)) return;
    const cs = frame.contentWindow.getComputedStyle(d.body);
    odd = /^vertical/.test(cs.writingMode) || cs.direction === "rtl"; // these don't turn like other pages: they scroll
    layout(false);
    ready = true;
    ep.classList.remove("rd-turning");
    paintMarks();
    arrive(want); const first = want; want = null;
    // letters and pictures arriving later move the text: stay at the same words
    let t = 0;
    const again = () => { clearTimeout(t); t = setTimeout(() => { if (doc() === d) { if (!moved && first) { layout(false); arrive({ ...first, quiet: true }); } else layout(); } }, 120); };
    d.fonts?.ready.then(again);
    d.addEventListener("load", (e) => { if (e.target.localName === "img" || e.target.localName === "image") again(); }, true);
    d.addEventListener("click", click);
    d.addEventListener("keydown", key);
    d.addEventListener("mouseup", () => setTimeout(selected, 10));
    d.addEventListener("touchend", () => setTimeout(selected, 250), { passive: true });
    d.addEventListener("wheel", wheel, { passive: false });
    d.addEventListener("touchstart", (e) => { touch = e.touches.length === 1 ? [e.touches[0].clientX, e.touches[0].clientY] : null; }, { passive: true });
    d.addEventListener("touchend", swipe, { passive: true });
    frame.contentWindow.addEventListener("scroll", () => { if (paged()) { if (scroller().scrollLeft || scroller().scrollTop) { scroller().scrollLeft = 0; scroller().scrollTop = 0; } } else scrolled(); }, { passive: true });
  });
  const scrolled = () => { if (!ready) return; touched(); paint(); };
  window.addEventListener("scroll", () => { if (tall()) scrolled(); }, { passive: true });

  // ---------- turning pages ----------
  const step = (n) => {
    if (!ready) return;
    hidePop();
    if (!paged()) { chapter(n); return; }
    if (page + n < 0) { if (i > 0) show(i - 1, { end: true }); return; }
    if (page + n >= pages) { if (i < chs.length - 1) show(i + 1); else if (n > 0) finished(); return; }
    pace(1 / pages);
    setPage(page + n); touched(); paint();
  };
  const chapter = (n) => { if (i + n >= 0 && i + n < chs.length) { show(i + n, {}); if (tall()) window.scrollTo(0, 0); } };
  let turned = 0;
  const wheel = (e) => {
    if (!paged() || e.ctrlKey) return;
    e.preventDefault();
    const d = Math.abs(e.deltaY) > Math.abs(e.deltaX) ? e.deltaY : e.deltaX;
    if (Math.abs(d) < 8 || Date.now() - turned < 260) return;
    turned = Date.now(); step(d > 0 ? 1 : -1);
  };
  let touch = null;
  const swipe = (e) => {
    if (!touch || !paged() || !e.changedTouches.length) return;
    const dx = e.changedTouches[0].clientX - touch[0], dy = e.changedTouches[0].clientY - touch[1];
    touch = null;
    if (Math.abs(dx) > 50 && Math.abs(dy) < 60 && doc().getSelection().isCollapsed) { turned = Date.now(); step(dx < 0 ? 1 : -1); }
  };
  const key = (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey || e.target?.closest?.("input,select,textarea,[contenteditable]")) return;
    if (document.querySelector("dialog[open]")) return;
    const k = e.key;
    let did = true;
    if (k === "ArrowRight") step(1);
    else if (k === "ArrowLeft") step(-1);
    else if (paged() && (k === "PageDown" || (k === " " && !e.shiftKey && !e.target.closest?.("button,a,summary")))) step(1);
    else if (paged() && (k === "PageUp" || (k === " " && e.shiftKey))) step(-1);
    else if (k === "Home" && paged()) { setPage(0); touched(); paint(); }
    else if (k === "End" && paged()) { setPage(pages - 1); touched(); paint(); }
    else if (k === "b") bookmark();
    else if (k === "c") panel("contents");
    else if (k === "/") panel("search");
    else if (k === "f") full();
    else if (k === "Escape" && (!pop.hidden || !side.hidden)) { hidePop(); if (!side.hidden) panel(""); }
    else did = false;
    if (did) { e.preventDefault(); e.stopImmediatePropagation(); }
  };
  window.addEventListener("keydown", key, true);
  const full = () => { if (document.fullscreenElement) document.exitFullscreen(); else ep.requestFullscreen?.().catch(() => {}); };

  // ---------- how long is left, from your own pace ----------
  let speed = 18, lastTurn = Date.now(); // bytes of the book in a second: about 200 words a minute
  try { speed = parseFloat(localStorage.getItem("gt-readpace")) || speed; } catch (e) {}
  const pace = (part) => {
    const dt = (Date.now() - lastTurn) / 1000; lastTurn = Date.now();
    const v = part * chs[i].s / dt;
    if (dt < 4 || dt > 300 || v < 3 || v > 90) return; // leafing through, or away from the book
    speed = speed * 0.85 + v * 0.15;
    try { localStorage.setItem("gt-readpace", speed.toFixed(1)); } catch (e) {}
  };
  const span = (sec) => { const m = Math.max(1, Math.round(sec / 60)); return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h${m % 60 ? " " + (m % 60) + " min" : ""}`; };

  // ---------- the bars ----------
  const heading = () => {
    let t = chs[i].t;
    if (ready && contents.length) {
      const near = contents.filter((h) => h.p.toLowerCase() === chs[i].p.toLowerCase());
      for (const h of near) {
        const a = h.a && doc().getElementById(h.a);
        if (!h.a || (a && (paged() ? a.getBoundingClientRect().left < W : a.getBoundingClientRect().top < viewTop() + 60))) t = h.t;
      }
      if (!near.length) { for (let k = i - 1; k >= 0; k--) { const h = contents.filter((x) => x.p.toLowerCase() === chs[k].p.toLowerCase()).pop(); if (h) { t = h.t; break; } } }
    }
    return t;
  };
  const isMarked = () => ready && marks.find((m) => !m.end && !m.body && chapterOfLoc(m.loc) === i && (() => { const n = nodeAt(m.loc), r = n && rectAt(n); return r && inView(r); })());
  let raf = 0;
  const paint = () => {
    if (raf) return;
    raf = requestAnimationFrame(() => {
      raf = 0;
      const p = bookPct(), f = frac();
      $(".rd-title", ep).textContent = heading();
      $(".rd-pct", ep).textContent = Math.round(p * 100) + "%";
      $(".rd-left", ep).textContent = p >= 1 ? T("The end") : T("%s left in this chapter", span((1 - f) * chs[i].s / speed));
      $(".rd-left", ep).title = T("About %s left in the book, at your pace", span((1 - p) * total / speed));
      $(".rd-page", ep).textContent = paged() ? T("Page %s of %s", page + 1, pages) : "";
      if (document.activeElement !== slider || !slider.matches(":active")) slider.value = String(Math.round(p * 1000));
      slider.style.setProperty("--p", p * 100 + "%");
      const on = !!isMarked(), b = $("[data-rd=bookmark]", ep);
      b.classList.toggle("on", on); b.setAttribute("aria-pressed", String(on));
      const now = $(".rd-toc a.on", ep), at = tocNow();
      if (now !== at) { now?.classList.remove("on"); at?.classList.add("on"); }
      $("[data-rd=back]", ep).hidden = !jumps.length;
    });
  };
  const tocNow = () => {
    const t = heading(); let hit = null;
    $$(".rd-toc a", ep).forEach((a) => { if (parseInt(a.dataset.c, 10) <= i && (a.textContent === t || !hit || parseInt(a.dataset.c, 10) < i || (parseInt(a.dataset.c, 10) === i && a.dataset.first))) { if (!hit || hit.textContent !== t) hit = a; } });
    return hit;
  };
  slider.addEventListener("input", () => {
    const want = slider.value / 1000 * total;
    let n = chs.findIndex((c, k) => before[k] + c.s > want); if (n < 0) n = chs.length - 1;
    slider.style.setProperty("--p", slider.value / 10 + "%");
    $(".rd-pct", ep).textContent = Math.round(slider.value / 10) + "%"; $(".rd-title", ep).textContent = chs[n].t;
  });
  slider.addEventListener("change", () => {
    const want = slider.value / 1000 * total;
    let n = chs.findIndex((c, k) => before[k] + c.s > want); if (n < 0) n = chs.length - 1;
    leave(); show(n, { frac: Math.min(1, (want - before[n]) / chs[n].s) });
  });

  // ---------- saving where we are ----------
  let saveT = 0, lastSaved = "", ended = false;
  const placeNow = () => { const h = here(); return { pct: bookPct().toFixed(5), loc: h ? locOf(h.node, h.off) : `/body/DocFragment[${i + 1}]/body`, device: dev }; };
  const touched = () => {
    moved = true;
    clearTimeout(saveT); saveT = setTimeout(save, 1500);
    if (i === chs.length - 1 && atEnd()) finished();
  };
  let endT = 0;
  const finished = () => { clearTimeout(endT); endT = setTimeout(() => { if (!ended && i === chs.length - 1 && atEnd()) { ended = true; save(); if (window.gtMarkRead) window.gtMarkRead(true); else toast(T("That's the end of the book")); } }, 2500); };
  const save = async () => {
    if (!ready || !moved) return;
    const p = placeNow(), k = p.pct + p.loc;
    if (k === lastSaved) return;
    try { await window.gtPost(url, p); lastSaved = k; } catch (e) { if (navigator.onLine !== false) toast(T("Your place couldn't be saved: %s", e.message)); }
  };
  const saveNow = () => {
    if (!ready || !moved || !doc()?.body) return;
    clearTimeout(saveT);
    const p = placeNow(), k = p.pct + p.loc;
    if (k === lastSaved) return;
    lastSaved = k;
    navigator.sendBeacon?.(url, new URLSearchParams({ ...p, csrf: document.body.dataset.csrf || "" }));
  };
  window.addEventListener("pagehide", saveNow);
  document.addEventListener("visibilitychange", async () => {
    if (document.visibilityState === "hidden") { saveNow(); return; }
    // back after a while: has another device read on?
    try {
      const st = await (await fetch(url, { credentials: "same-origin" })).json();
      if (st.pos && st.pos.device_id !== dev && Math.abs(st.pos.pct - bookPct()) > 0.004) ask(st);
    } catch (e) {}
  });
  const where = (p) => `${Math.round(p.pct * 100)}%`;
  const ask = (st) => {
    const a = $(".rd-ask", ep);
    $("span", a).textContent = T("%s is at %s.", st.pos.device || T("Another device"), where(st.pos));
    a.hidden = false;
    $("[data-ask=go]", a).onclick = () => { a.hidden = true; leave(); open(st.pos); };
    $("[data-ask=stay]", a).onclick = () => { a.hidden = true; };
  };
  const open = (p) => {
    const c = chapterOfLoc(p.loc);
    if (c >= 0) { show(c, { loc: p.loc, quiet: true }); return; }
    const at = p.pct * total; let n = chs.findIndex((x, k) => before[k] + x.s > at); if (n < 0) n = chs.length - 1;
    show(n, { frac: (at - before[n]) / chs[n].s, quiet: true });
  };

  // ---------- jumping, and going back ----------
  const leave = () => { if (!ready) return; const h = here(); jumps.push({ c: i, loc: h ? locOf(h.node, h.off) : "" }); if (jumps.length > 30) jumps.shift(); };
  const goBack = () => { const j = jumps.pop(); if (j) show(j.c, j.loc ? { loc: j.loc } : {}); };

  // ---------- the panel: contents, marks, search ----------
  const panel = (name) => {
    if (name && !side.hidden && ep.dataset.panel === name) name = "";
    ep.dataset.panel = name; side.hidden = !name;
    $$("[data-rd-tab]", side).forEach((b) => { const on = b.dataset.rdTab === name; b.classList.toggle("on", on); b.setAttribute("aria-selected", String(on)); });
    $$("[data-rd-pane]", side).forEach((x) => { x.hidden = x.dataset.rdPane !== name; });
    if (name === "contents") $(".rd-toc a.on", side)?.scrollIntoView({ block: "center" });
    if (name === "search") $(".rd-find input", side).focus();
    if (!name) frame.focus();
  };
  {
    const list = $(".rd-toc", ep), seen = new Set();
    const lines = contents.length ? contents.map((h) => ({ ...h, c: chs.findIndex((c) => c.p.toLowerCase() === h.p.toLowerCase()) })).filter((h) => h.c >= 0) : chs.map((c, n) => ({ t: c.t, c: n, d: 0 }));
    lines.forEach((h) => {
      const li = document.createElement("li"), a = document.createElement("a");
      a.href = "#"; a.textContent = h.t; a.dataset.c = h.c; a.style.paddingLeft = 12 + 16 * Math.min(4, h.d || 0) + "px";
      if (!seen.has(h.c)) { a.dataset.first = "1"; seen.add(h.c); }
      a.addEventListener("click", (e) => { e.preventDefault(); leave(); show(h.c, h.a ? { anchor: h.a } : {}); if (innerWidth < 800) panel(""); });
      li.append(a); list.append(li);
    });
  }
  const findForm = $(".rd-find", ep), hitsBox = $(".rd-hits", ep), hitsNote = $(".rd-hits-note", ep);
  let findN = 0;
  findForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const q = $("input", findForm).value.trim(), n = ++findN;
    hitsBox.replaceChildren();
    if (!q) { hitsNote.textContent = ""; return; }
    hitsNote.textContent = T("Searching…");
    try {
      const r = await fetch(ep.dataset.base.replace(/zip\/$/, "search") + "?q=" + encodeURIComponent(q), { credentials: "same-origin" }), j = await r.json();
      if (n !== findN) return;
      if (!r.ok) throw new Error(j.error || r.statusText);
      hitsNote.textContent = j.hits.length ? `${j.hits.length}${j.more ? "+" : ""} ${j.hits.length === 1 ? "place" : "places"}` : T("Nothing found. Try fewer words.");
      let ch = -1;
      j.hits.forEach((h) => {
        if (h.c !== ch) { ch = h.c; const t = document.createElement("li"); t.className = "rd-ch"; t.textContent = chs[ch].t; hitsBox.append(t); }
        const li = document.createElement("li"), b = document.createElement("button"), m = document.createElement("mark");
        b.type = "button"; m.textContent = h.m; b.append((h.b.length >= 50 ? "…" : "") + h.b, m, h.a + "…");
        b.addEventListener("click", () => { leave(); show(h.c, { hit: { q, n: h.n } }); if (innerWidth < 800) panel(""); });
        li.append(b); hitsBox.append(li);
      });
    } catch (err) { hitsNote.textContent = err.message; }
  });
  // the n-th match in the chapter, counted the way the server does
  const showHit = ({ q, n }) => {
    const need = q.toLowerCase().split(/\s+/).filter(Boolean).join(" "), at = [];
    let s = "", gap = true;
    for (const t of texts()) for (let k = 0; k < t.data.length; k++) {
      const c = t.data[k];
      if (/\s/.test(c)) { if (!gap) { s += " "; at.push([t, k]); } gap = true; continue; }
      s += c.toLowerCase()[0]; at.push([t, k]); gap = false;
    }
    let p = -1;
    for (let k = 0; k <= n; k++) { p = s.indexOf(need, k ? p + need.length : 0); if (p < 0) break; }
    if (p < 0) { goFrac(0); return; }
    const r = doc().createRange(), z = at[p + need.length - 1];
    r.setStart(at[p][0], at[p][1]); r.setEnd(z[0], z[1] + 1);
    goRect(r.getClientRects()[0]);
    paintSet("gt-hit", [r]);
  };

  // ---------- bookmarks and highlights ----------
  const paintSet = (name, ranges) => {
    const w = frame.contentWindow;
    if (!w.CSS?.highlights || !w.Highlight) return;
    if (ranges.length) w.CSS.highlights.set(name, new w.Highlight(...ranges)); else w.CSS.highlights.delete(name);
  };
  const rangeOf = (m) => {
    const a = nodeAt(m.loc), b = nodeAt(m.end);
    if (!a || !b) return null;
    const r = doc().createRange();
    try { r.setStart(a.node, a.off); r.setEnd(b.node, b.off); } catch (e) { return null; }
    return r.collapsed ? null : r;
  };
  let drawn = [];
  const paintMarks = () => {
    drawn = [];
    if (ready) for (const m of marks) if (m.end && chapterOfLoc(m.loc) === i) { const r = rangeOf(m); if (r) drawn.push([m, r]); }
    if (ready) ["yellow", "green", "blue", "pink"].forEach((c) => paintSet("gt-" + c, drawn.filter(([m]) => (m.colour || "yellow") === c).map(([, r]) => r)));
    // the list
    const box = $(".rd-marks", ep), order = (m) => [chapterOfLoc(m.loc), m.loc];
    const list = marks.slice().sort((a, b) => order(a)[0] - order(b)[0] || order(a)[1].localeCompare(order(b)[1], undefined, { numeric: true }));
    box.replaceChildren(...list.map((m) => {
      const li = document.createElement("li"), b = document.createElement("button"), t = document.createElement("small");
      b.type = "button"; b.className = "rd-mk"; b.dataset.colour = m.end ? m.colour || "yellow" : "";
      t.textContent = chs[Math.max(0, chapterOfLoc(m.loc))]?.t || "";
      const s = document.createElement("span"); s.textContent = m.body || T("Bookmark"); b.append(t, s);
      if (m.note) { const n = document.createElement("em"); n.textContent = m.note; b.append(n); }
      b.addEventListener("click", () => { leave(); show(Math.max(0, chapterOfLoc(m.loc)), { loc: m.loc }); if (innerWidth < 800) panel(""); });
      const x = document.createElement("button"); x.type = "button"; x.className = "rd-mk-x"; x.title = T("Remove"); x.setAttribute("aria-label", T("Remove")); x.append($("#rdTrash").content.cloneNode(true));
      x.addEventListener("click", () => remove(m));
      li.append(b, x); return li;
    }));
    $(".rd-marks-none", ep).hidden = marks.length > 0;
    paint();
  };
  const remove = async (m) => { try { await window.gtPost("/book/marks/" + m.id, { delete: 1 }); marks = marks.filter((x) => x !== m); paintMarks(); hidePop(); } catch (e) { toast(e.message); } };
  const add = async (m) => {
    try { const r = await window.gtPost(url + "/marks", { chapter: i, note: "", colour: "", end: "", body: "", ...m }); marks.push(r); paintMarks(); return r; } catch (e) { toast(e.message); return null; }
  };
  const bookmark = async () => {
    const on = isMarked();
    if (on) { await remove(on); return; }
    const h = here(); if (!h) return;
    if (await add({ loc: locOf(h.node, h.off) })) toast(T("Bookmarked"));
  };
  // the little box over the page: for words you selected, a highlight you
  // clicked, or a footnote
  const hidePop = () => { if (!pop.hidden) { pop.hidden = true; pop.replaceChildren(); } };
  const placePop = (r) => {
    pop.hidden = false;
    const f = frame.getBoundingClientRect(), box = pop.offsetParent.getBoundingClientRect(), w = pop.offsetWidth, h = pop.offsetHeight;
    pop.style.left = Math.max(8, Math.min(box.width - w - 8, f.left - box.left + (r.left + r.right) / 2 - w / 2)) + "px";
    const over = f.top - box.top + r.top - h - 10;
    pop.style.top = Math.max(8, over > 8 ? over : f.top - box.top + r.bottom + 10) + "px";
  };
  const button = (label, fn, cls) => { const b = document.createElement("button"); b.type = "button"; b.className = cls || "btn small"; if (cls && cls.startsWith("rd-dot")) { b.title = label; b.setAttribute("aria-label", label); } else b.textContent = label; b.addEventListener("click", fn); return b; };
  const selected = () => {
    if (!ready) return;
    const sel = doc().getSelection();
    if (!sel || sel.isCollapsed || !/\S/.test(sel.toString())) return;
    const r = sel.getRangeAt(0).cloneRange(), text = sel.toString().replace(/\s+/g, " ").trim();
    if (!doc().body.contains(r.commonAncestorContainer)) return;
    const mk = (colour) => add({ loc: locOf(r.startContainer, r.startOffset), end: locOf(r.endContainer, r.endOffset), body: text, colour });
    const row = document.createElement("div"); row.className = "rd-pop-row";
    ["yellow", "green", "blue", "pink"].forEach((c) => row.append(button(T("Highlight in %s", c), async () => { await mk(c); doc().getSelection().removeAllRanges(); hidePop(); }, "rd-dot rd-" + c)));
    row.append(button(T("Note"), async () => { const m = await mk("yellow"); doc().getSelection().removeAllRanges(); if (m) edit(m, r); }),
      button(T("Copy"), async () => { try { await navigator.clipboard.writeText(text); toast(T("Copied")); } catch (e) { doc().execCommand("copy"); } hidePop(); }));
    pop.replaceChildren(row);
    const rs = r.getClientRects(); placePop(Array.from(rs).find(inView) || rs[0]);
  };
  const edit = (m, r) => {
    const row = document.createElement("div"), ta = document.createElement("textarea"); row.className = "rd-pop-row";
    ta.rows = 3; ta.value = m.note || ""; ta.placeholder = T("Your note"); ta.maxLength = 8000;
    const put = async (ch) => { try { await window.gtPost("/book/marks/" + m.id, { note: ta.value, colour: m.colour || "yellow", ...ch }); m.note = ta.value; Object.assign(m, ch); paintMarks(); return true; } catch (e) { toast(e.message); return false; } };
    ["yellow", "green", "blue", "pink"].forEach((c) => row.append(button(c[0].toUpperCase() + c.slice(1), () => put({ colour: c }), "rd-dot rd-" + c)));
    row.append(button(T("Remove"), () => remove(m), "btn small ghost"), button(T("Save note"), async () => { if (await put({})) hidePop(); }, "btn small primary"));
    pop.replaceChildren(ta, row);
    const rs = r.getClientRects(); placePop(Array.from(rs).find(inView) || rs[0]);
    ta.focus();
  };

  // ---------- clicks in the book ----------
  const click = (e) => {
    const a = e.target.closest?.("a[href]");
    if (a) {
      const raw = a.getAttribute("href") || a.getAttribute("xlink:href") || "";
      let to; try { to = new URL(a.href?.baseVal ?? a.href, frame.contentWindow.location.href); } catch (err) { return; }
      if (to.origin !== location.origin) { // a website: in a new tab, the book's frame may not leave
        e.preventDefault();
        if (/^https?:$/.test(to.protocol)) window.open(to.href, "_blank", "noopener,noreferrer");
        return;
      }
      if (!to.pathname.startsWith(ep.dataset.base)) return;
      e.preventDefault();
      const file = decodeURIComponent(to.pathname.slice(ep.dataset.base.length)), anchor = decodeURIComponent(to.hash.slice(1)), n = chs.findIndex((c) => c.p.toLowerCase() === file.toLowerCase());
      if (n < 0) return;
      const target = n === i && anchor && doc().getElementById(anchor);
      // a footnote opens over the page
      if (target && raw.startsWith("#") && (/noteref/.test(a.getAttribute("epub:type") || "") || /^[\[(]?[\d*†‡]{1,4}[\])]?$/.test(a.textContent.trim()))) {
        const p = document.createElement("p"); p.className = "rd-note"; p.textContent = (target.closest("li,aside,p,div") || target).textContent.replace(/\s+/g, " ").trim().slice(0, 1500);
        if (p.textContent) {
          const row = document.createElement("div"); row.className = "rd-pop-row"; row.append(button(T("Go to the note"), () => { leave(); show(n, { anchor }); }));
          pop.replaceChildren(p, row); placePop(a.getClientRects()[0]); return;
        }
      }
      leave(); show(n, anchor ? { anchor } : {});
      return;
    }
    if (!doc().getSelection().isCollapsed) return;
    const on = drawn.find(([, r]) => Array.from(r.getClientRects()).some((b) => e.clientX >= b.left && e.clientX <= b.right && e.clientY >= b.top && e.clientY <= b.bottom));
    if (on) { edit(on[0], on[1]); return; }
    if (!pop.hidden) { hidePop(); return; }
    if (!paged() || Date.now() - turned < 400) return;
    if (e.clientX < W * 0.28) step(-1); else if (e.clientX > W * 0.72) step(1);
  };
  document.addEventListener("pointerdown", (e) => { if (!pop.hidden && !pop.contains(e.target)) hidePop(); });

  // ---------- controls ----------
  ep.addEventListener("click", (e) => {
    const b = e.target.closest("[data-rd],[data-rd-tab]"); if (!b) return;
    const what = b.dataset.rd;
    if (b.dataset.rdTab) { if (ep.dataset.panel !== b.dataset.rdTab) panel(b.dataset.rdTab); }
    else if (what === "contents" || what === "search") panel(what);
    else if (what === "close") panel("");
    else if (what === "bookmark") bookmark();
    else if (what === "next") step(1);
    else if (what === "prev") step(-1);
    else if (what === "back") goBack();
    else if (what === "full") full();
    else if (what === "bigger" || what === "smaller") { pr.font = Math.max(60, Math.min(250, pr.font + (what === "bigger" ? 10 : -10))); savePrefs(); layout(); }
    else if (what === "reset") { const at = ready ? here() : null; pr = { ...DEF }; savePrefs(); layout(undefined, at); }
  });
  $$("[data-pref]", ep).forEach((el) => el.addEventListener(el.type === "range" ? "input" : "change", () => {
    const at = ready ? here() : null; // before the change: pages and scrolling measure differently
    pr[el.dataset.pref] = el.type === "checkbox" ? el.checked : el.type === "range" ? Number(el.value) : el.value;
    savePrefs(); layout(undefined, at);
  }));
  let rsT = 0, lastW = 0, lastH = 0;
  new ResizeObserver(() => {
    if (tall() ? frame.clientWidth === lastW : frame.clientWidth === lastW && frame.clientHeight === lastH) return;
    lastW = frame.clientWidth; lastH = frame.clientHeight;
    clearTimeout(rsT); rsT = setTimeout(() => { if (ready) layout(); }, 100);
  }).observe(frame);

  // the book fills the window below whatever is above it
  const fit = () => ep.style.setProperty("--rd-top", Math.round(ep.getBoundingClientRect().top + window.scrollY) + "px");
  fit(); window.addEventListener("resize", fit);

  // ---------- open the book where it was left ----------
  paintForm();
  (async () => {
    let st = {};
    try { const r = await fetch(url, { credentials: "same-origin" }); if (r.ok) st = await r.json(); } catch (e) {}
    marks = st.marks || [];
    if (st.pos) {
      ended = st.pos.pct >= 0.98;
      open(st.pos);
      if (st.pos.device_id !== dev) toast(T("Opened at %s, where %s left off", where(st.pos), st.pos.device || "another device"));
    } else {
      let n = 0;
      try { n = parseInt(localStorage.getItem(ep.dataset.key) || "0", 10) || 0; } catch (e) {} // the chapter, from before places were kept on the server
      show(n, { quiet: true });
    }
  })();
})();
