// Share a list: draws the list on canvases (the picture and the PDF) or builds
// a web page with its covers inside it. Everything happens in this browser.
(() => {
  "use strict";
  const root = document.querySelector("[data-share]"), data = document.getElementById("shareData");
  if (!root || !data) return;
  const items = JSON.parse(data.textContent) || [];
  const form = root.querySelector("[data-share-form]"), prev = root.querySelector("[data-share-canvas]"), say = root.querySelector("[data-share-say]");
  if (!items.length) return;
  root.querySelector("[data-share-list] select").addEventListener("change", (e) => e.target.form.submit());

  const LOOK = {
    dark: { bg: "#141925", panel: "#1e2534", line: "#2b3448", text: T("#eef1f7"), soft: "#97a0b5", star: "#ffc04d" },
    light: { bg: "#ffffff", panel: "#eef0f5", line: "#dde1ea", text: "#171b26", soft: "#5c6579", star: "#9a6200" },
  };
  const FONT = getComputedStyle(document.body).fontFamily || "system-ui, sans-serif";

  // the moment it is made, as 29/12/2026 21:10, in the order your date format has
  const stamp = () => {
    const n = new Date(), p = (x) => String(x).padStart(2, "0"), d = p(n.getDate()), m = p(n.getMonth() + 1), y = n.getFullYear(), f = document.body.dataset.datefmt || "";
    const day = f === "iso" ? `${y}-${m}-${d}` : f === "dmy-dot" ? `${d}.${m}.${y}` : f.startsWith("dmy") ? `${d}/${m}/${y}` : `${m}/${d}/${y}`;
    return `${day} ${p(n.getHours())}:${p(n.getMinutes())}`;
  };

  // your choices are kept in this browser for next time (never the heading, nor adult titles)
  const KEEP = "gt-share", kept = ["layout", "look", "score", "year", "progress", "end", "fav", "group", "user", "when"];
  try {
    const was = JSON.parse(localStorage.getItem(KEEP) || "{}");
    for (const k of kept) { const f = form.elements[k]; if (!(k in was) || !f) continue; if (typeof was[k] === "boolean") f.checked = was[k]; else f.value = was[k]; }
  } catch { /* nothing kept */ }
  const keep = () => { try { localStorage.setItem(KEEP, JSON.stringify(Object.fromEntries(kept.map((k) => { const f = form.elements[k]; return [k, f.type === "checkbox" ? f.checked : f.value]; })))); } catch { /* private window */ } };

  // what is being shared, and how
  const options = () => {
    const f = form.elements, on = (n) => !!f[n]?.checked;
    return { title: f.title.value.trim(), order: f.order.value, list: f.layout.value === "list", look: f.look.value,
      score: on("score"), year: on("year"), progress: on("progress"), end: on("end"), fav: on("fav"), group: on("group"), adult: on("adult"),
      user: on("user") ? root.dataset.user : "", when: on("when") ? T("Date shared: %s", stamp()) : "" };
  };
  const chosen = (o) => {
    const out = items.filter((x) => o.adult || !x.a);
    const by = { title: (a, b) => a.t.localeCompare(b.t), score: (a, b) => (b.n || 0) - (a.n || 0), end: (a, b) => (b.e || "").localeCompare(a.e || ""), year: (a, b) => (b.y || 0) - (a.y || 0) }[o.order];
    if (by) out.sort(by);
    return out;
  };
  const groups = (o) => {
    const list = chosen(o), m = new Map();
    for (const x of list) { const k = o.group ? x.g : ""; if (!m.has(k)) m.set(k, []); m.get(k).push(x); }
    if (m.size < 2) return [["", list]];
    // in the order the menu lists them
    const order = [...root.querySelectorAll("[data-share-list] option")].map((x) => x.textContent.replace(/ \(\d+\)$/, ""));
    const at = (k) => { const i = order.indexOf(k); return i < 0 ? 99 : i; };
    return [...m].sort((a, b) => at(a[0]) - at(b[0]));
  };
  const facts = (x, o) => [o.year && x.y, o.progress && x.p, o.end && x.e && "finished " + x.e].filter(Boolean).join(", ");
  const count = (n) => n + (n === 1 ? " title" : " titles");
  const under = (o, n) => [count(n), o.user && "by " + o.user].filter(Boolean).join(", ");

  // covers: only ones that come through GoTracker can be saved in a file
  let missing = 0;
  const load = (src) => new Promise((ok) => {
    if (!src) return ok(null);
    if (new URL(src, location.href).origin !== location.origin) { missing++; return ok(null); }
    const im = new Image(); im.onload = () => ok(im.width ? im : null); im.onerror = () => ok(null); im.src = src;
  });
  const loadAll = async (list) => { // eight at a time
    const out = new Map(), left = [...list];
    await Promise.all(Array.from({ length: 8 }, async () => { for (let x; (x = left.shift());) out.set(x, await load(x.c)); }));
    return out;
  };

  // ---------- drawing ----------
  const measure = document.createElement("canvas").getContext("2d");
  const wrap = (text, font, width, max) => {
    measure.font = font;
    const fits = (s) => measure.measureText(s).width <= width, lines = [];
    let line = "";
    for (const w of text.split(/(?<=\s)/)) {
      if (fits((line + w).trimEnd())) { line += w; continue; }
      if (line) { lines.push(line.trimEnd()); line = ""; }
      for (const c of w) { if (line && !fits(line + c)) { lines.push(line); line = ""; } line += c; } // long words, Japanese
    }
    if (line.trim()) lines.push(line.trimEnd());
    if (lines.length > max) {
      let last = lines[max - 1];
      while (last && !fits(last + "…")) last = last.slice(0, -1);
      lines.length = max; lines[max - 1] = last.trimEnd() + "…";
    }
    return lines;
  };
  const cover = (g, im, x, y, w, h, r, c, title) => {
    g.save(); g.beginPath(); g.roundRect(x, y, w, h, r); g.clip();
    g.fillStyle = c.panel; g.fillRect(x, y, w, h);
    if (im) { const s = Math.max(w / im.width, h / im.height); g.drawImage(im, x + (w - im.width * s) / 2, y + (h - im.height * s) / 2, im.width * s, im.height * s); }
    else if (title && w > 80) { const f = `600 17px ${FONT}`; g.fillStyle = c.soft; g.font = f; g.textAlign = "left"; wrap(title, f, w - 24, 6).forEach((l, i) => g.fillText(l, x + 12, y + 30 + i * 22)); }
    g.restore();
  };
  const star = (g, x, y, r) => { g.beginPath(); for (let i = 0; i < 10; i++) { const a = -Math.PI / 2 + (i * Math.PI) / 5, q = i % 2 ? r * 0.45 : r; g.lineTo(x + q * Math.cos(a), y + q * Math.sin(a)); } g.closePath(); g.fill(); };

  // pages of at most maxH: each a list of blocks with a height and a way to draw them
  const layout = (o, W, maxH) => {
    const c = LOOK[o.look], pad = 56, inner = W - pad * 2, gs = groups(o), n = gs.reduce((a, x) => a + x[1].length, 0);
    const pages = []; let page = null;
    const add = (h, draw, list = [], keep = 0) => { // keep: how much has to fit after it
      if (!page || (page.h + h + keep + pad > maxH && page.blocks.length)) pages.push((page = { h: pad, blocks: [], items: [] }));
      page.blocks.push([page.h, draw]); page.h += h; page.items.push(...list);
    };
    const cols = Math.max(2, Math.round((inner + 22) / 206)), gap = 22, cw = (inner - gap * (cols - 1)) / cols, ch = cw * 1.5;
    const tf = `600 17px ${FONT}`, anyFact = o.year || o.progress || o.end;
    const rowH = o.list ? 72 : ch + 12 + 44 + (anyFact ? 22 : 0) + 22;
    const hf = `700 44px ${FONT}`, head = o.title ? wrap(o.title, hf, inner, 2) : [];
    add(head.length * 52 + (o.when ? 86 : 58), (g, y) => {
      g.textAlign = "left"; g.fillStyle = c.text; g.font = hf; head.forEach((l, i) => g.fillText(l, pad, y + 40 + i * 52));
      g.fillStyle = c.soft; g.font = `400 19px ${FONT}`; g.fillText(under(o, n), pad, y + head.length * 52 + 22);
      if (o.when) g.fillText(o.when, pad, y + head.length * 52 + 50);
    });
    for (const [name, list] of gs) {
      if (name) add(62, (g, y) => {
        g.textAlign = "left"; g.fillStyle = c.text; g.font = `700 26px ${FONT}`; g.fillText(name, pad, y + 36);
        const w = g.measureText(name).width; g.fillStyle = c.soft; g.font = `400 19px ${FONT}`; g.fillText(String(list.length), pad + w + 12, y + 36);
      }, [], rowH);
      const per = o.list ? 1 : cols;
      for (let i = 0; i < list.length; i += per) {
        const row = list.slice(i, i + per);
        add(rowH, (g, y, im) => row.forEach((x, k) => {
          if (o.list) {
            cover(g, im.get(x), pad, y + 5, 41, 61, 5, c);
            let right = W - pad;
            g.textAlign = "right"; g.fillStyle = c.star; g.font = `700 22px ${FONT}`;
            if (o.score && x.s) { g.fillText(x.s, right, y + 43); right -= g.measureText(x.s).width + 18; }
            if (o.fav && x.f) { star(g, right - 9, y + 35, 10); right -= 34; }
            const f = facts(x, o), lf = `600 20px ${FONT}`; g.textAlign = "left"; g.fillStyle = c.text;
            const l = wrap(x.t, lf, right - pad - 60, 1)[0] || ""; g.font = lf; g.fillText(l, pad + 58, y + (f ? 31 : 43));
            if (f) { g.fillStyle = c.soft; g.font = `400 16px ${FONT}`; g.fillText(f, pad + 58, y + 54); }
            g.fillStyle = c.line; g.fillRect(pad, y + 71, inner, 1);
            return;
          }
          const X = pad + k * (cw + gap);
          cover(g, im.get(x), X, y, cw, ch, 12, c, x.t);
          if (o.score && x.s) {
            g.font = `700 17px ${FONT}`; const w = g.measureText(x.s).width + 18;
            g.fillStyle = "rgba(12,15,24,.82)"; g.beginPath(); g.roundRect(X + cw - w - 8, y + 8, w, 28, 14); g.fill();
            g.fillStyle = "#ffc04d"; g.textAlign = "left"; g.fillText(x.s, X + cw - w + 1, y + 28);
          }
          if (o.fav && x.f) { g.fillStyle = "rgba(12,15,24,.82)"; g.beginPath(); g.arc(X + 22, y + 22, 14, 0, 7); g.fill(); g.fillStyle = "#ffc04d"; star(g, X + 22, y + 22, 9); }
          g.textAlign = "left"; g.fillStyle = c.text; const ls = wrap(x.t, tf, cw, 2); g.font = tf; ls.forEach((l, j) => g.fillText(l, X, y + ch + 28 + j * 21));
          const fl = facts(x, o); if (fl) { const ff = `400 15px ${FONT}`; g.fillStyle = c.soft; const t = wrap(fl, ff, cw, 1)[0]; g.font = ff; g.fillText(t, X, y + ch + 28 + ls.length * 21); }
        }), row);
      }
    }
    return pages;
  };
  const paint = async (cv, page, o, W, H) => {
    const im = await loadAll(page.items);
    cv.width = W; cv.height = Math.ceil(H || page.h + 56);
    const g = cv.getContext("2d", { alpha: false }), c = LOOK[o.look];
    g.fillStyle = c.bg; g.fillRect(0, 0, cv.width, cv.height); g.textBaseline = "alphabetic";
    page.blocks.forEach(([y, draw]) => draw(g, y, im));
    g.fillStyle = c.soft; g.font = `400 15px ${FONT}`; g.textAlign = "right"; g.fillText(T("Made with GoTracker"), W - 56, cv.height - 24);
    return cv;
  };
  const blobOf = (cv, type, q) => new Promise((ok, bad) => cv.toBlob((b) => (b ? ok(b) : bad(new Error(T("the picture is too large for this browser")))), type, q));

  // ---------- the three files ----------
  const PW = 1240, PH = 1754; // A4 at 150 dots an inch
  const makePDF = async (o, step) => {
    const enc = new TextEncoder(), parts = [], at = []; let len = 0;
    const put = (x) => { const b = typeof x === "string" ? enc.encode(x) : x; parts.push(b); len += b.length; };
    const obj = (n, body) => { at[n] = len; put(`${n} 0 obj\n`); body(); put("\nendobj\n"); };
    const pages = layout(o, PW, PH), cv = document.createElement("canvas");
    const utf16 = "FEFF" + [...Array((o.title || T("List")).length).keys()].map((i) => (o.title || T("List")).charCodeAt(i).toString(16).padStart(4, "0")).join("");
    put("%PDF-1.4\n"); put(new Uint8Array([37, 226, 227, 207, 211, 10]));
    obj(1, () => put("<</Type/Catalog/Pages 2 0 R>>"));
    obj(2, () => put(`<</Type/Pages/Count ${pages.length}/Kids[${pages.map((_, i) => `${4 + i * 3} 0 R`).join(" ")}]>>`));
    obj(3, () => put(`<</Title<${utf16}>/Creator(GoTracker)>>`));
    for (let i = 0; i < pages.length; i++) {
      step(T("Making page %s of %s…", i + 1, pages.length));
      await paint(cv, pages[i], o, PW, PH);
      const jpg = new Uint8Array(await (await blobOf(cv, "image/jpeg", 0.9)).arrayBuffer()), n = 4 + i * 3, draw = "q 595.28 0 0 841.89 0 0 cm /I Do Q";
      obj(n, () => put(`<</Type/Page/Parent 2 0 R/MediaBox[0 0 595.28 841.89]/Resources<</XObject<</I ${n + 2} 0 R>>>>/Contents ${n + 1} 0 R>>`));
      obj(n + 1, () => put(`<</Length ${draw.length}>>stream\n${draw}\nendstream`));
      obj(n + 2, () => { put(`<</Type/XObject/Subtype/Image/Width ${PW}/Height ${PH}/ColorSpace/DeviceRGB/BitsPerComponent 8/Filter/DCTDecode/Length ${jpg.length}>>stream\n`); put(jpg); put("\nendstream"); });
    }
    const xref = len;
    put(`xref\n0 ${at.length}\n0000000000 65535 f \n${at.slice(1).map((x) => String(x).padStart(10, "0") + " 00000 n \n").join("")}trailer\n<</Size ${at.length}/Root 1 0 R/Info 3 0 R>>\nstartxref\n${xref}\n%%EOF\n`);
    return [new Blob(parts, { type: "application/pdf" })];
  };
  const makePictures = (type, q) => async (o, step) => {
    const pages = layout(o, 1400, 9000), out = [], cv = document.createElement("canvas");
    for (let i = 0; i < pages.length; i++) { step(pages.length > 1 ? T("Making picture %s of %s…", i + 1, pages.length) : T("Making the picture…")); await paint(cv, pages[i], o, 1400); out.push(await blobOf(cv, type, q)); }
    return out;
  };
  const CSS = (c) => `*{box-sizing:border-box}body{margin:0;background:${c.bg};color:${c.text};font:16px/1.4 "Segoe UI",system-ui,-apple-system,Roboto,sans-serif}main{max-width:1240px;margin:0 auto;padding:40px 24px}h1{font-size:36px;line-height:1.15;margin:0}h2{font-size:21px;margin:36px 0 14px}h2 span,p,small,footer{color:${c.soft};font-weight:400}p{margin:6px 0 0}.gap{height:28px}ul{list-style:none;margin:0;padding:0}b{font-weight:600}small{display:block;font-size:13.5px}img,.no{display:block;width:100%;aspect-ratio:2/3;object-fit:cover;border-radius:10px;background:${c.panel}}.covers{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:22px 18px}.covers li{position:relative;break-inside:avoid}.covers b{display:block;margin-top:8px;line-height:1.3}.covers .s{position:absolute;top:8px;right:8px;background:rgba(12,15,24,.82);color:#ffc04d;border-radius:99px;padding:2px 9px;font-size:14px;font-weight:700}.list li{display:grid;grid-template-columns:42px 1fr auto;gap:14px;align-items:center;padding:6px 0;border-bottom:1px solid ${c.line};break-inside:avoid}.list img,.list .no{border-radius:5px}.list .s{color:${c.star};font-weight:700;font-size:18px}footer{margin-top:40px;font-size:13px}@media print{body{print-color-adjust:exact;-webkit-print-color-adjust:exact}}`;
  const makeHTML = async (o, step) => {
    const doc = document.implementation.createHTMLDocument(o.title || T("List")), c = LOOK[o.look];
    const el = (tag, text, cls) => { const e = doc.createElement(tag); if (text) e.textContent = text; if (cls) e.className = cls; return e; };
    const meta = (k, v, content) => { const m = doc.createElement("meta"); m.setAttribute(k, v); if (content) m.setAttribute("content", content); return m; };
    doc.documentElement.lang = document.documentElement.lang || "en";
    // the file can't run or fetch anything
    doc.head.prepend(meta("charset", "utf-8"), meta("name", "viewport", "width=device-width,initial-scale=1"), meta("http-equiv", "Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'"));
    doc.head.append(el("style", CSS(c)));
    const main = el("main"), gs = groups(o), n = gs.reduce((a, x) => a + x[1].length, 0);
    if (o.title) main.append(el("h1", o.title));
    main.append(el("p", under(o, n))); if (o.when) main.append(el("p", o.when));
    main.append(el("div", "", "gap"));
    const cv = document.createElement("canvas"), g = cv.getContext("2d"); cv.width = o.list ? 84 : 300; cv.height = o.list ? 126 : 450;
    let done = 0;
    for (const [name, list] of gs) {
      if (name) { const h = el("h2", name + " "); h.append(el("span", String(list.length))); main.append(h); }
      const ul = el("ul", "", o.list ? "list" : "covers");
      for (let i = 0; i < list.length; i += 40) {
        const part = list.slice(i, i + 40), ims = await loadAll(part);
        for (const x of part) {
          const li = el("li"), im = ims.get(x); let pic = el("div", "", "no");
          if (im) { const s = Math.max(cv.width / im.width, cv.height / im.height); g.fillStyle = c.panel; g.fillRect(0, 0, cv.width, cv.height); g.drawImage(im, (cv.width - im.width * s) / 2, (cv.height - im.height * s) / 2, im.width * s, im.height * s); pic = el("img"); pic.alt = ""; pic.src = cv.toDataURL("image/jpeg", 0.82); }
          const t = el("div"), f = facts(x, o); t.append(el("b", x.t + (o.fav && x.f ? " ★" : ""))); if (f) t.append(el("small", f));
          li.append(pic, t); if (o.score && x.s) li.append(el("span", x.s, "s"));
          ul.append(li);
        }
        done += part.length; step(T("Adding covers: %s of %s…", done, n));
      }
      main.append(ul);
    }
    main.append(el("footer", T("Made with GoTracker"))); doc.body.append(main);
    return [new Blob(["<!DOCTYPE html>\n" + doc.documentElement.outerHTML], { type: "text/html" })];
  };

  const save = (b, name) => { const a = document.createElement("a"); a.href = URL.createObjectURL(b); a.download = name; document.body.append(a); a.click(); a.remove(); setTimeout(() => URL.revokeObjectURL(a.href), 20000); };
  const buttons = root.querySelectorAll("[data-share-save]");
  root.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-share-save]"); if (!b) return;
    const kind = b.dataset.shareSave, o = options(), step = (t) => { say.textContent = t; };
    if (!chosen(o).length) { step(T("Nothing to save: every title in this list is marked as adult.")); return; }
    buttons.forEach((x) => (x.disabled = true)); missing = 0; step(T("Making the file…"));
    try {
      const files = await { html: makeHTML, pdf: makePDF, png: makePictures("image/png"), jpg: makePictures("image/jpeg", 0.88) }[kind](o, step);
      const name = (o.title || "list").replace(/[\\/:*?"<>|\x00-\x1f]+/g, " ").replace(/\s+/g, " ").trim().slice(0, 80) || "list";
      files.forEach((f, i) => setTimeout(() => save(f, `${name}${files.length > 1 ? " " + (i + 1) : ""}.${kind}`), i * 400));
      const size = files.reduce((a, f) => a + f.size, 0), mb = size > 1e6 ? (size / 1e6).toFixed(1) + " MB" : Math.ceil(size / 1e3) + " KB";
      step(T("Saved %s (%s).%s", files.length > 1 ? files.length + " pictures" : "the file", mb, missing ? ` ${T("%s covers were left out: they come straight from other sites while the picture cache is off.", missing)}` : ""));
    } catch (err) { step(T("Couldn't make the file: %s", err.message)); }
    buttons.forEach((x) => (x.disabled = false));
  });

  // the preview is the first page of the picture
  let turn = 0, timer;
  const draw = async () => {
    const me = ++turn, o = options(), cv = document.createElement("canvas"), page = layout(o, 1400, 1900)[0];
    await paint(cv, page, o, 1400);
    if (me !== turn) return;
    prev.width = cv.width; prev.height = cv.height; prev.getContext("2d").drawImage(cv, 0, 0);
  };
  form.addEventListener("input", () => { keep(); clearTimeout(timer); timer = setTimeout(draw, 150); });
  form.addEventListener("submit", (e) => e.preventDefault());
  draw();
})();
