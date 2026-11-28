// GoTracker UI behaviour (no framework, no external requests)
(function () {
  "use strict";
  const csrf = document.body.dataset.csrf || "";
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => Array.from(el.querySelectorAll(s));

  function toast(msg) {
    const t = $("#toast");
    if (!t) return;
    t.textContent = msg;
    t.classList.add("show");
    clearTimeout(t._h);
    t._h = setTimeout(() => t.classList.remove("show"), 2200);
  }

  async function post(url, data) {
    const body = new URLSearchParams(data);
    body.set("csrf", csrf);
    const r = await fetch(url, { method: "POST", body, headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || r.statusText);
    return j;
  }

  // mobile nav
  const menu = $("#menuBtn");
  if (menu) {
    menu.addEventListener("click", () => document.body.classList.toggle("nav-open"));
    $("#scrim").addEventListener("click", () => document.body.classList.remove("nav-open"));
  }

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
      toast(`Progress ${j.progress}${j.total ? " / " + j.total : ""}${j.status === "completed" ? " — completed! 🎉" : ""}`);
    } catch (e) {
      toast("Error: " + e.message);
    } finally {
      b.disabled = false;
    }
  });

  // confirmations
  document.addEventListener("submit", (ev) => {
    const f = ev.target;
    if (f.dataset.confirm && !confirm(f.dataset.confirm)) ev.preventDefault();
  }, true);

  // progress stepper on the detail page
  $$(".stepper [data-step]").forEach((b) =>
    b.addEventListener("click", () => {
      const inp = $("#progressInput");
      inp.value = Math.max(0, (parseInt(inp.value, 10) || 0) + parseInt(b.dataset.step, 10));
    })
  );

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
    paint(parseFloat(input.value) || 0);
  }); }
  wireStars(document);

  // smiley rating
  $$(".smileys").forEach((w) => {
    const input = $("input", w);
    const btns = $$("button", w);
    const paint = () => btns.forEach((b) => b.classList.toggle("on", b.dataset.v === input.value && b.dataset.v !== "0"));
    btns.forEach((b) => b.addEventListener("click", () => { input.value = b.dataset.v === "0" ? "" : b.dataset.v; paint(); }));
    paint();
  });

  // "show more" description
  $$("[data-expand]").forEach((b) => {
    const el = document.getElementById(b.dataset.expand);
    if (!el) return;
    if (el.scrollHeight <= el.clientHeight + 4) { b.remove(); el.classList.add("open"); return; }
    b.addEventListener("click", () => {
      el.classList.toggle("open");
      b.textContent = el.classList.contains("open") ? "Show less" : "Show more";
    });
  });

  // select all / none helpers
  $$("[data-checkall],[data-checknone]").forEach((b) =>
    b.addEventListener("click", () => {
      const name = b.dataset.checkall || b.dataset.checknone;
      const on = !!b.dataset.checkall;
      $$(`input[type=checkbox][name="${name}"], input[type=checkbox][data-group="${name}"]`).forEach((c) => (c.checked = on));
    })
  );

  // async search: every provider loads independently
  $$(".search-group[data-src]").forEach(async (sec) => {
    try {
      const r = await fetch(sec.dataset.src, { credentials: "same-origin" });
      sec.innerHTML = r.ok ? await r.text() : `<div class="flash err small">Search failed (${r.status})</div>`;
    } catch (e) {
      sec.innerHTML = `<div class="flash err small">Search failed: ${e.message}</div>`;
    }
  });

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
        if (st) st.textContent = j.status;
        $(".job-count", job).textContent = `${j.done}/${j.total}`;
        const cur = $(".job-current", job);
        if (cur) cur.textContent = j.status === "running" ? (j.current ? "Currently: " + j.current : "Working…") : "";
        $(".pbar i", job).style.width = (j.total ? Math.min(100, (j.done * 100) / j.total) : 0) + "%";
        const log = $(".log", job);
        const atBottom = log.scrollTop + log.clientHeight >= log.scrollHeight - 10;
        log.textContent = (j.log || []).join("\n");
        if (atBottom) log.scrollTop = log.scrollHeight;
        if (j.status === "running") setTimeout(tick, 1000);
        else {
          const c = $(".job-cancel", job); if (c) c.remove();
          const d = $(".job-done", job); if (d) d.hidden = false;
          if (job.dataset.reload) location.reload();
        }
      } catch (e) { setTimeout(tick, 3000); }
    };
    tick();
  }

  // import format help text
  const helpFor = (sel, out) => {
    const s = $(sel), o = $(out);
    if (!s || !o) return;
    const upd = () => (o.textContent = s.selectedOptions[0]?.dataset.help || "");
    s.addEventListener("change", upd); upd();
  };
  helpFor("#fmtSel", "#fmtHelp");
  helpFor("#onlineSel", "#onlineHelp");

  // copy token
  $$("[data-copy]").forEach((el) => el.addEventListener("click", () => {
    navigator.clipboard?.writeText(el.textContent.trim()).then(() => toast("Copied"));
  }));

  // home section ordering: drag & drop + arrows
  const sort = $("#homeSort");
  if (sort) {
    let dragging;
    sort.addEventListener("dragstart", (e) => { dragging = e.target.closest("li"); dragging.classList.add("dragging"); });
    sort.addEventListener("dragend", () => { dragging && dragging.classList.remove("dragging"); dragging = null; });
    sort.addEventListener("dragover", (e) => {
      e.preventDefault();
      const over = e.target.closest("li");
      if (!over || over === dragging) return;
      const r = over.getBoundingClientRect();
      sort.insertBefore(dragging, e.clientY > r.top + r.height / 2 ? over.nextSibling : over);
    });
    sort.addEventListener("click", (e) => {
      const b = e.target.closest("[data-move]");
      if (!b) return;
      const li = b.closest("li");
      if (b.dataset.move === "-1" && li.previousElementSibling) sort.insertBefore(li, li.previousElementSibling);
      if (b.dataset.move === "1" && li.nextElementSibling) sort.insertBefore(li.nextElementSibling, li);
    });
  }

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
      sel.addEventListener("change", () => {
        const v = sel.value;
        if ((v === "current" || v === "repeating") && start && !start.value) { start.value = today(); flash(start); }
        if (v === "completed") {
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
      const r = await fetch(`/entry/${id}/quickedit${status ? "?status=" + encodeURIComponent(status) : ""}`, { credentials: "same-origin" });
      body.innerHTML = await r.text();
    } catch (e) { body.innerHTML = `<div class="flash err">${e.message}</div>`; return; }
    wireAutoDates(body);
    wireStars(body);
    const form = $("form[data-quickedit]", body);
    $("[data-close]", body)?.addEventListener("click", () => modal.close());
    form.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const fd = new FormData(form);
      try {
        const r = await fetch(form.action, { method: "POST", body: new URLSearchParams(fd), headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" });
        const j = await r.json();
        if (!r.ok) throw new Error(j.error || r.statusText);
        modal.close();
        toast(`Saved — ${j.status_label}`);
        setTimeout(() => location.reload(), 350);
      } catch (e) { toast("Error: " + e.message); }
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
  let dragId = null;
  document.addEventListener("dragstart", (e) => {
    const c = e.target.closest?.(".card[data-id]");
    if (!c) return;
    dragId = c.dataset.id;
    c.classList.add("dragging");
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", dragId);
  });
  document.addEventListener("dragend", () => { $$(".card.dragging").forEach((c) => c.classList.remove("dragging")); $$(".drop-ok").forEach((t) => t.classList.remove("drop-ok")); dragId = null; });
  $$("[data-drop]").forEach((tab) => {
    tab.addEventListener("dragover", (e) => { if (dragId) { e.preventDefault(); tab.classList.add("drop-ok"); } });
    tab.addEventListener("dragleave", () => tab.classList.remove("drop-ok"));
    tab.addEventListener("drop", (e) => {
      e.preventDefault();
      tab.classList.remove("drop-ok");
      const id = e.dataTransfer.getData("text/plain") || dragId;
      if (id && tab.dataset.drop) openEditor(id, tab.dataset.drop);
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
    try { const j = await post(`/entry/${b.dataset.open}/open`, d); toast(j.ok || "Opened"); } catch (e) { toast(e.message); }
  });
  $$("[data-findlocal]").forEach((b) => b.addEventListener("click", async () => {
    b.disabled = true;
    try {
      const r = await fetch(`/entry/${b.dataset.findlocal}/local/find`, { credentials: "same-origin" });
      const hits = await r.json();
      const dl = $("#localHits"), inp = b.form.querySelector("input[name=local_path]");
      dl.innerHTML = "";
      (hits || []).forEach((h) => { const o = document.createElement("option"); o.value = h.Path; dl.appendChild(o); });
      if (hits && hits.length) { inp.value = hits[0].Path; toast(`Found ${hits.length} match${hits.length > 1 ? "es" : ""} — check and press Link`); }
      else toast("Nothing found in the media folders (Admin → Media)");
    } catch (e) { toast(e.message); } finally { b.disabled = false; }
  }));

  // ---------- player: mark watched at 85% ----------
  const pp = $(".player-page");
  const vid = $("#video");
  if (pp && vid) {
    let marked = false;
    const ep = parseInt(pp.dataset.episode, 10) || 0;
    vid.addEventListener("timeupdate", async () => {
      if (marked || !vid.duration || vid.currentTime / vid.duration < 0.85) return;
      marked = true;
      const prog = parseInt(pp.dataset.progress, 10) || 0;
      try {
        if (ep > prog) { await post(`/entry/${pp.dataset.entry}/quick`, { action: "progress", value: ep }); toast(`Marked episode ${ep} as watched`); }
        else if (!ep) { await post(`/entry/${pp.dataset.entry}/quick`, { action: "inc" }); toast("Progress +1"); }
      } catch (e) { toast(e.message); }
    });
    vid.addEventListener("ended", () => { const n = $("#nextLink"); if (n) setTimeout(() => (location.href = n.href), 1500); });
  }
  // EPUB reader
  const ep = $(".epub");
  if (ep) {
    const chs = ep.dataset.chapters.split("|"), frame = $(".epub-frame", ep), pos = $(".epub-pos", ep);
    let i = 0;
    try { i = Math.min(chs.length - 1, parseInt(localStorage.getItem(ep.dataset.key) || "0", 10) || 0); } catch (e) {}
    const show = () => {
      frame.src = ep.dataset.base + chs[i].split("/").map(encodeURIComponent).join("/");
      pos.textContent = `Chapter ${i + 1} of ${chs.length}`;
      try { localStorage.setItem(ep.dataset.key, String(i)); } catch (e) {}
    };
    $$("[data-ch]", ep).forEach((b) => b.addEventListener("click", () => { i = Math.max(0, Math.min(chs.length - 1, i + parseInt(b.dataset.ch, 10))); show(); window.scrollTo(0, 0); }));
    document.addEventListener("keydown", (e) => { if (e.key === "ArrowRight") $("[data-ch='1']", ep).click(); if (e.key === "ArrowLeft") $("[data-ch='-1']", ep).click(); });
    show();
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

  // keyboard: "/" focuses search
  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && !/INPUT|TEXTAREA|SELECT/.test(document.activeElement.tagName)) {
      const q = $(".search input"); if (q) { e.preventDefault(); q.focus(); }
    }
  });
})();
