// GoTracker music player: albums from your Music library, a queue, a
// waveform seek bar, a live visualiser and media-key support.
(function () {
  "use strict";
  const root = document.getElementById("musicPlayer");
  if (!root) return;
  const $ = (s) => root.querySelector(s);
  const audio = $("#mpAudio");
  const waveBox = $("#mpWave"), waveCv = $("#mpWaveCanvas"), vizCv = $("#mpViz");
  const store = (k, v) => { try { if (v === undefined) return localStorage.getItem("gt-mp-" + k); localStorage.setItem("gt-mp-" + k, v); } catch (e) { return null; } };

  let album = null;          // the album whose tracks are queued
  let queue = [];            // tracks in play order
  let pos = -1;              // index in queue
  let shuffle = store("shuffle") === "1";
  let repeat = store("repeat") || "off"; // off, all, one
  let peaks = null;          // waveform of the current track (0..1)
  let actx = null, analyser = null, srcNode = null;

  const fmt = (t) => { if (!isFinite(t)) return "0:00"; t = Math.floor(t); const m = Math.floor(t / 60), s = t % 60; return m >= 60 ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(s).padStart(2, "0")}` : `${m}:${String(s).padStart(2, "0")}`; };
  const accent = () => getComputedStyle(document.body).getPropertyValue("--accent").trim() || "#7c5cff";

  // ---------- volume ----------
  const vol = $("#mpVolume");
  vol.value = store("volume") || 80;
  const setVol = () => { audio.volume = Math.max(0, Math.min(1, vol.value / 100)); store("volume", vol.value); };
  vol.addEventListener("input", setVol);
  setVol();

  // ---------- shuffle / repeat ----------
  // GoTracker's own icons (window.gtIconSet, set by the page); app.js isn't loaded yet when this runs
  const ICS = window.gtIconSet || {};
  const mpIcon = (n) => `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICS[n] || ""}</svg>`;
  const shBtn = $("#mpShuffle"), rpBtn = $("#mpRepeat");
  const showModes = () => {
    shBtn.setAttribute("aria-pressed", shuffle ? "true" : "false");
    shBtn.classList.toggle("on", shuffle);
    rpBtn.dataset.mode = repeat;
    rpBtn.classList.toggle("on", repeat !== "off");
    rpBtn.innerHTML = mpIcon(repeat === "one" ? "repeat-one" : "repeat");
    rpBtn.title = T("Repeat: %s (R)", { off: "off", all: T("the album"), one: "this track" }[repeat]);
  };
  shBtn.addEventListener("click", () => {
    shuffle = !shuffle; store("shuffle", shuffle ? "1" : "0");
    if (album) { const cur = queue[pos]; buildQueue(cur); }
    showModes();
  });
  rpBtn.addEventListener("click", () => { repeat = { off: "all", all: "one", one: "off" }[repeat]; store("repeat", repeat); showModes(); });
  showModes();

  // ---------- albums ----------
  const filter = $("#mpFilter");
  filter?.addEventListener("input", () => {
    const q = filter.value.trim().toLowerCase();
    root.querySelectorAll(".mp-album").forEach((b) => (b.hidden = q && !b.dataset.search.includes(q)));
    // an artist's heading shows while any of their albums does
    root.querySelectorAll(".mp-artist").forEach((h) => {
      let n = h.nextElementSibling, any = false;
      while (n && !n.classList.contains("mp-artist")) { if (!n.hidden) any = true; n = n.nextElementSibling; }
      h.hidden = !any;
    });
  });
  root.querySelectorAll(".mp-album").forEach((b) => b.addEventListener("click", () => loadAlbum(b.dataset.album, true)));

  // ---------- views: artists (grouped), albums (sorted), songs; remembered ----------
  const albumsBox = $("#mpAlbums"), songsBox = $("#mpSongs"), sortSel = $("#mpSort"), layoutBtn = $("#mpLayout");
  const original = albumsBox ? [...albumsBox.children] : [];
  let view = store("view") || "artists", layout = store("layout") || "list", songs = null;
  if (sortSel) sortSel.value = store("sort") || "title";
  const cmp = {
    title: (a, b) => a.dataset.title.localeCompare(b.dataset.title),
    artist: (a, b) => (a.dataset.artistKey || "\uffff").localeCompare(b.dataset.artistKey || "\uffff") || a.dataset.title.localeCompare(b.dataset.title),
    year: (a, b) => (+b.dataset.year || 0) - (+a.dataset.year || 0) || a.dataset.title.localeCompare(b.dataset.title),
    added: (a, b) => (b.dataset.added || "").localeCompare(a.dataset.added || ""),
  };
  const fmtArtist = (t) => t.artist || "";
  async function showSongs() {
    if (!songsBox) return;
    if (!songs) {
      songsBox.innerHTML = Array.from({ length: 8 }, () => '<li class="gh-row"><i class="gh gh-line"></i><i class="gh gh-line short"></i></li>').join("");
      try { const r = await fetch("/music/songs", { credentials: "same-origin" }); const j = await r.json(); if (!r.ok) throw new Error(j.error || r.status); songs = j.songs || []; }
      catch (e) { songsBox.textContent = T("Couldn't list the songs: %s", e.message); return; }
      songs.sort((a, b) => a.title.localeCompare(b.title));
    }
    if (view !== "songs") return;
    const q = (filter?.value || "").trim().toLowerCase();
    songsBox.textContent = "";
    let shown = 0;
    for (const s of songs) {
      if (q && !(s.title + " " + fmtArtist(s) + " " + s.album_title).toLowerCase().includes(q)) continue;
      if (++shown > 1500) break;
      const li = document.createElement("li");
      const b = document.createElement("button"); b.type = "button"; b.className = "mp-song";
      const t = document.createElement("b"); t.textContent = s.title;
      const sm = document.createElement("small"); sm.textContent = [fmtArtist(s), s.album_title].filter(Boolean).join(" · ");
      b.append(t, sm);
      b.addEventListener("click", async () => {
        await loadAlbum(s.album, false);
        const i = queue.findIndex((x) => x.src === s.src);
        playAt(i < 0 ? 0 : i);
      });
      li.append(b); songsBox.append(li);
    }
    if (!shown) songsBox.textContent = q ? T("No songs match.") : T("No songs yet.");
  }
  function applyView() {
    root.querySelectorAll("[data-mp-view]").forEach((b) => { const on = b.dataset.mpView === view; b.classList.toggle("on", on); b.setAttribute("aria-selected", on ? "true" : "false"); });
    if (sortSel) sortSel.hidden = view !== "albums";
    if (layoutBtn) layoutBtn.hidden = view === "songs";
    if (albumsBox) {
      albumsBox.hidden = view === "songs";
      albumsBox.classList.toggle("mp-grid", layout === "grid");
      if (view === "albums") {
        const list = original.filter((n) => n.classList.contains("mp-album")).sort(cmp[sortSel?.value] || cmp.title);
        root.querySelectorAll(".mp-artist").forEach((h) => (h.hidden = true));
        albumsBox.replaceChildren(...list);
      } else if (view === "artists") {
        albumsBox.replaceChildren(...original);
        filter?.dispatchEvent(new Event("input"));
      }
    }
    if (songsBox) { songsBox.hidden = view !== "songs"; if (view === "songs") showSongs(); }
    if (layoutBtn) layoutBtn.title = layout === "grid" ? T("Show as a list") : T("Show as covers");
  }
  root.querySelectorAll("[data-mp-view]").forEach((b) => b.addEventListener("click", () => { view = b.dataset.mpView; store("view", view); applyView(); }));
  sortSel?.addEventListener("change", () => { store("sort", sortSel.value); applyView(); });
  layoutBtn?.addEventListener("click", () => { layout = layout === "grid" ? "list" : "grid"; store("layout", layout); applyView(); });
  filter?.addEventListener("input", () => { if (view === "songs") showSongs(); });
  applyView();

  function buildQueue(keep) {
    queue = album.tracks.slice();
    if (shuffle) {
      for (let i = queue.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [queue[i], queue[j]] = [queue[j], queue[i]]; }
      if (keep) { queue = queue.filter((t) => t !== keep); queue.unshift(keep); }
    }
    pos = keep ? queue.indexOf(keep) : 0;
    renderQueue();
  }

  async function loadAlbum(id, play) {
    try {
      const r = await fetch(`/music/album/${encodeURIComponent(id)}`, { credentials: "same-origin" });
      const j = await r.json();
      if (!r.ok) throw new Error(j.error || r.statusText);
      if (!j.tracks || !j.tracks.length) throw new Error(T("No audio files in this album's folder"));
      album = j;
      root.querySelectorAll(".mp-album").forEach((b) => b.classList.toggle("active", b.dataset.album === String(id)));
      $("#mpAlbumName").textContent = j.title + (j.year ? ` · ${j.year}` : "");
      const art = $("#mpArt");
      art.textContent = "";
      if (j.cover) { const im = new Image(); im.src = j.cover; im.alt = ""; art.append(im); }
      root.style.setProperty("--mp-bg", j.cover ? `url("${String(j.backdrop || j.cover).replace(/"/g, "%22")}")` : "none");
      buildQueue(null);
      if (play) playAt(0); else { showTrack(); if (queue[pos]) loadWave(queue[pos].src); } // the waveform shows before you press play
    } catch (e) { toast(e.message); }
  }

  function renderQueue() {
    const ol = $("#mpQueue");
    ol.textContent = "";
    queue.forEach((t, i) => {
      const li = document.createElement("li");
      li.className = i === pos ? "now" : "";
      const b = document.createElement("button");
      b.type = "button";
      const n = document.createElement("span"); n.className = "mp-q-n"; n.textContent = t.track || i + 1;
      const tt = document.createElement("span"); tt.className = "mp-q-t"; tt.textContent = t.title;
      const ar = document.createElement("small"); ar.textContent = t.artist && album && t.artist !== album.artist ? t.artist : "";
      b.append(n, tt, ar);
      b.addEventListener("click", () => playAt(i));
      li.append(b);
      ol.append(li);
    });
    $("#mpQueueInfo").textContent = queue.length ? T("%s of %s%s", pos + 1, queue.length, shuffle ? " · shuffled" : "") : "";
  }

  function showTrack() {
    const t = queue[pos];
    $("#mpTitle").textContent = t ? t.title : T("Nothing playing");
    $("#mpArtist").textContent = t ? (t.artist || album.artist || "") : "";
    document.title = t ? `${t.title} · ${album.title} · GoTracker` : `${T("Music player")} · GoTracker`;
    renderQueue();
    if ("mediaSession" in navigator && t) {
      navigator.mediaSession.metadata = new MediaMetadata({ title: t.title, artist: t.artist || album.artist || "", album: album.title, artwork: album.cover ? [{ src: album.cover, sizes: "512x512" }] : [] });
    }
  }

  function playAt(i, at) {
    if (!queue.length) return;
    pos = Math.max(0, Math.min(queue.length - 1, i));
    const t = queue[pos];
    audio.src = t.src;
    peaks = null;
    drawWave();
    showTrack();
    ensureAnalyser();
    if (at > 0) audio.addEventListener("loadedmetadata", () => { if (at < (audio.duration || 0) - 1) audio.currentTime = at; }, { once: true });
    audio.play().catch(() => {});
    loadWave(t.src);
    store("last", JSON.stringify({ album: album.id, n: t.n }));
    save();
  }

  // ---------- keep playing on other pages ----------
  // What's playing is saved as it plays; the small player at the bottom of
  // every other page carries on from there, and coming back here picks it up.
  function save() {
    const t = queue[pos];
    if (!album || !t) return;
    try {
      localStorage.setItem("gt-mp-state", JSON.stringify({
        album: { id: album.id, title: album.title, artist: album.artist || "", cover: album.cover || "" },
        queue: queue.map((q) => ({ src: q.src, title: q.title, artist: q.artist || "" })),
        pos, t: audio.currentTime || 0, playing: !audio.paused && !audio.ended, ts: Date.now(),
        vol: +vol.value, repeat, shuffle,
      }));
    } catch (e) {}
  }
  setInterval(() => { if (!audio.paused) save(); }, 1000);
  window.addEventListener("pagehide", save);
  audio.addEventListener("pause", save);

  const next = (auto) => {
    if (!queue.length) return;
    if (auto && repeat === "one") { audio.currentTime = 0; audio.play().catch(() => {}); return; }
    if (pos + 1 < queue.length) playAt(pos + 1);
    else if (repeat === "all" || !auto) { if (shuffle) buildQueue(null); playAt(0); }
  };
  const prev = () => { if (audio.currentTime > 3 || pos <= 0) audio.currentTime = 0; else playAt(pos - 1); };

  $("#mpPlay").addEventListener("click", () => {
    if (!audio.src) { if (album) playAt(0); else root.querySelector(".mp-album")?.click(); return; }
    if (audio.paused) audio.play().catch(() => {}); else audio.pause();
  });
  $("#mpNext").addEventListener("click", () => next(false));
  $("#mpPrev").addEventListener("click", prev);
  audio.addEventListener("ended", () => next(true));
  audio.addEventListener("play", () => { $("#mpPlay").innerHTML = mpIcon("pause"); root.classList.add("playing"); });
  audio.addEventListener("pause", () => { $("#mpPlay").innerHTML = mpIcon("play"); root.classList.remove("playing"); });
  audio.addEventListener("error", () => { toast(T("Can't play this file in the browser — skipping")); setTimeout(() => next(true), 800); });
  audio.addEventListener("loadedmetadata", () => { $("#mpDur").textContent = fmt(audio.duration); });
  audio.addEventListener("timeupdate", () => {
    $("#mpCur").textContent = fmt(audio.currentTime);
    const pct = audio.duration ? (audio.currentTime / audio.duration) * 100 : 0;
    waveBox.setAttribute("aria-valuenow", Math.round(pct));
    drawWave();
  });

  if ("mediaSession" in navigator) {
    navigator.mediaSession.setActionHandler("play", () => audio.play());
    navigator.mediaSession.setActionHandler("pause", () => audio.pause());
    navigator.mediaSession.setActionHandler("nexttrack", () => next(false));
    navigator.mediaSession.setActionHandler("previoustrack", prev);
    try { navigator.mediaSession.setActionHandler("seekto", (d) => { audio.currentTime = d.seekTime; }); } catch (e) {}
  }

  // ---------- waveform (worked out from the file itself) ----------
  async function loadWave(src) {
    try {
      const head = await fetch(src, { method: "HEAD", credentials: "same-origin" });
      const size = +head.headers.get("Content-Length") || 0;
      if (size > 80 * 1024 * 1024) return; // very large files: no waveform, the bar still works
      const buf = await fetch(src, { credentials: "same-origin" }).then((r) => r.arrayBuffer());
      if (queue[pos]?.src !== src) return;
      const ctx = new (window.OfflineAudioContext || window.webkitOfflineAudioContext)(1, 2, 44100);
      const data = await ctx.decodeAudioData(buf);
      if (queue[pos]?.src !== src) return;
      const ch = data.getChannelData(0), bars = 220, step = Math.floor(ch.length / bars) || 1;
      const out = new Array(bars).fill(0);
      for (let i = 0; i < bars; i++) {
        let m = 0;
        for (let j = i * step; j < (i + 1) * step && j < ch.length; j += 16) m = Math.max(m, Math.abs(ch[j]));
        out[i] = m;
      }
      const max = Math.max(...out) || 1;
      peaks = out.map((v) => v / max);
      drawWave();
    } catch (e) { /* the plain bar is fine */ }
  }

  function drawWave() {
    const w = waveBox.clientWidth, h = waveBox.clientHeight, dpr = window.devicePixelRatio || 1;
    if (waveCv.width !== w * dpr) { waveCv.width = w * dpr; waveCv.height = h * dpr; }
    const g = waveCv.getContext("2d");
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, w, h);
    const done = audio.duration ? audio.currentTime / audio.duration : 0;
    const col = accent();
    const n = peaks ? peaks.length : Math.max(40, Math.floor(w / 5));
    const bw = w / n;
    for (let i = 0; i < n; i++) {
      const v = peaks ? Math.max(0.06, peaks[i]) : 0.18;
      const bh = v * (h - 4);
      g.fillStyle = i / n <= done ? col : "rgba(160,160,180,.35)";
      g.fillRect(i * bw + 1, (h - bh) / 2, Math.max(1, bw - 2), bh);
    }
  }
  const seekTo = (x) => { const r = waveBox.getBoundingClientRect(); if (audio.duration) audio.currentTime = Math.max(0, Math.min(1, (x - r.left) / r.width)) * audio.duration; };
  let dragging = false;
  waveBox.addEventListener("pointerdown", (e) => { dragging = true; waveBox.setPointerCapture(e.pointerId); seekTo(e.clientX); });
  waveBox.addEventListener("pointermove", (e) => { if (dragging) seekTo(e.clientX); });
  waveBox.addEventListener("pointerup", () => { dragging = false; });
  waveBox.addEventListener("keydown", (e) => {
    if (e.key === "ArrowRight") { audio.currentTime = Math.min(audio.duration || 0, audio.currentTime + 5); e.preventDefault(); }
    if (e.key === "ArrowLeft") { audio.currentTime = Math.max(0, audio.currentTime - 5); e.preventDefault(); }
  });
  window.addEventListener("resize", drawWave);

  // ---------- live visualiser ----------
  function ensureAnalyser() {
    if (analyser || !(window.AudioContext || window.webkitAudioContext)) return;
    try {
      actx = new (window.AudioContext || window.webkitAudioContext)();
      srcNode = actx.createMediaElementSource(audio);
      analyser = actx.createAnalyser();
      analyser.fftSize = 128;
      srcNode.connect(analyser);
      analyser.connect(actx.destination);
      drawViz();
    } catch (e) { analyser = null; }
  }
  function drawViz() {
    requestAnimationFrame(drawViz);
    if (!analyser) return;
    if (actx.state === "suspended" && !audio.paused) actx.resume();
    const w = vizCv.clientWidth, h = vizCv.clientHeight, dpr = window.devicePixelRatio || 1;
    if (vizCv.width !== w * dpr) { vizCv.width = w * dpr; vizCv.height = h * dpr; }
    const g = vizCv.getContext("2d");
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, w, h);
    if (document.body.classList.contains("no-anim")) return;
    const d = new Uint8Array(analyser.frequencyBinCount);
    analyser.getByteFrequencyData(d);
    const n = d.length, bw = w / n, col = accent();
    g.fillStyle = col;
    g.globalAlpha = 0.55;
    for (let i = 0; i < n; i++) { const bh = (d[i] / 255) * h; g.fillRect(i * bw + 1, h - bh, Math.max(1, bw - 2), bh); }
    g.globalAlpha = 1;
  }

  // ---------- keyboard ----------
  document.addEventListener("keydown", (e) => {
    if (e.target.closest("input, textarea, select")) return;
    if (e.key === " ") { e.preventDefault(); $("#mpPlay").click(); }
    else if (e.key === "ArrowRight" && e.target !== waveBox) next(false);
    else if (e.key === "ArrowLeft" && e.target !== waveBox) prev();
    else if (e.key === "ArrowUp") { vol.value = Math.min(100, +vol.value + 5); setVol(); e.preventDefault(); }
    else if (e.key === "ArrowDown") { vol.value = Math.max(0, +vol.value - 5); setVol(); e.preventDefault(); }
    else if (e.key.toLowerCase() === "s") shBtn.click();
    else if (e.key.toLowerCase() === "r") rpBtn.click();
  });

  function toast(msg) {
    const t = document.getElementById("toast");
    if (!t) return;
    t.textContent = msg; t.classList.add("show");
    setTimeout(() => t.classList.remove("show"), 3200);
  }

  // for the small bar other pages show while this page's sound plays on
  window.gtMusicCtl = {
    audio, next: (auto) => next(auto), prev: () => prev(),
    stop: () => { audio.pause(); },
    info: () => { const t = queue[pos]; return t && album && { title: t.title, sub: [t.artist || album.artist, album.title].filter(Boolean).join(" · "), cover: album.cover || "" }; },
  };
  // carry on with what was playing (another page a moment ago, or this page
  // brought back by Back / Forward)
  const resume = (st) => loadAlbum(st.album.id, false).then(() => {
    if (!album) return;
    // the same order as before (shuffled or not)
    const bySrc = new Map(album.tracks.map((t) => [t.src, t]));
    const q = st.queue.map((x) => bySrc.get(x.src)).filter(Boolean);
    if (q.length) { queue = q; pos = Math.max(0, Math.min(q.length - 1, st.pos || 0)); }
    playAt(pos, st.t || 0);
  });
  window.gtMusicResume = (st) => { if (audio.paused) resume(st); };

  // start with ?album=ID (&play=1 starts it), or carry on, or show where you left off
  drawWave();
  const start = root.dataset.start, autoplay = new URLSearchParams(location.search).get("play") === "1";
  let st = null;
  try { st = JSON.parse(localStorage.getItem("gt-mp-state") || "null"); } catch (e) {}
  const carryOn = st && st.playing && Date.now() - (st.ts || 0) < 30000 && Array.isArray(st.queue) && st.queue.length;
  if (start && !(carryOn && String(st.album.id) === String(start))) loadAlbum(start, autoplay);
  else if (carryOn) {
    // music already playing in another tab: show the album here, quiet
    const ch = window.BroadcastChannel ? new BroadcastChannel("gt-mp-own") : null;
    if (!ch) resume(st);
    else {
      let taken = false;
      ch.onmessage = (e) => { if (e.data === "me") taken = true; };
      ch.postMessage("who");
      setTimeout(() => { ch.close(); if (taken) loadAlbum(st.album.id, false); else resume(st); }, 250);
    }
  }
  else { try { const l = JSON.parse(store("last") || "null"); if (l && root.querySelector(`.mp-album[data-album="${l.album}"]`)) loadAlbum(l.album, false); } catch (e) {} }
})();
