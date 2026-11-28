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
  $$(".stars").forEach((w) => {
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
  });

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

  // keyboard: "/" focuses search
  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && !/INPUT|TEXTAREA|SELECT/.test(document.activeElement.tagName)) {
      const q = $(".search input"); if (q) { e.preventDefault(); q.focus(); }
    }
  });
})();
