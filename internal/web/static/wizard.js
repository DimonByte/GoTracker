// First-time setup, one step at a time (setup.html and welcome.html). The
// steps are [data-step] sections of [data-wizard]; without this script they
// are all shown under each other and work the same.
(() => {
  const box = document.querySelector("[data-wizard]");
  if (!box) return;
  const steps = [...box.querySelectorAll("[data-step]")];
  const nav = [...document.querySelectorAll(".wiz-nav a")];
  let at = 0;
  const valid = (s) => {
    s.querySelectorAll("[data-need]").forEach((x) => { x.required = !!x.offsetParent; }); // asked for only while it shows
    const p1 = s.querySelector("[data-same]");
    s.querySelectorAll("[data-same]").forEach((x) => x.setCustomValidity(x.value !== s.querySelector(`[name="${x.dataset.same}"]`).value && x.offsetParent ? T("The two don't match") : ""));
    for (const x of s.querySelectorAll("input, select, textarea")) if (x.offsetParent && !x.checkValidity()) { x.reportValidity(); return false; }
    return !p1 || p1.checkValidity() || !p1.offsetParent;
  };
  const show = (i, focus) => {
    at = Math.max(0, Math.min(steps.length - 1, i));
    steps.forEach((s, k) => { s.hidden = k !== at; });
    nav.forEach((a, k) => {
      a.classList.toggle("active", k === at); a.classList.toggle("done", k < at);
      if (k === at) a.setAttribute("aria-current", "step"); else a.removeAttribute("aria-current");
    });
    if (focus) { scrollTo(0, 0); const h = steps[at].querySelector("h1, h2"); if (h) { h.tabIndex = -1; h.focus({ preventScroll: true }); } }
  };
  const form = box.matches("form") ? box : null; // one form for all the steps: each is checked before the next
  const go = (i, focus) => {
    if (form) for (let k = at; k < i; k++) if (!valid(steps[k])) return show(k);
    show(i, focus);
    if (!form) history.replaceState(null, "", "#" + steps[at].id);
  };
  const byHash = () => steps.findIndex((s) => "#" + s.id === location.hash);
  document.addEventListener("click", (e) => {
    const a = e.target.closest("a[href^='#step-'], [data-step-to]");
    if (!a) return;
    const to = a.dataset.stepTo === "next" ? at + 1 : a.dataset.stepTo === "back" ? at - 1 : steps.findIndex((s) => "#" + s.id === a.getAttribute("href"));
    if (to < 0) return;
    e.preventDefault();
    go(to, true);
  });
  if (form) {
    // Enter goes to the next step; only the last one sends the form
    form.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && e.target.matches("input") && at < steps.length - 1) { e.preventDefault(); go(at + 1, true); }
    });
    form.addEventListener("submit", (e) => { for (let k = 0; k < steps.length; k++) { show(k); if (!valid(steps[k])) { e.preventDefault(); return; } } });
    form.noValidate = true;
  }
  addEventListener("hashchange", () => { const i = byHash(); if (i >= 0) show(i); });
  document.documentElement.classList.add("wiz-on");
  show(Math.max(0, byHash()));
})();
