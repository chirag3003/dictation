// Shared building blocks for the Hub's screens.
import { Call } from "/wails/runtime.js";

export const svc = (m, ...a) => Call.ByName("main.HubService." + m, ...a);
export const errText = e => String((e && e.message) || e);

export function el(tag, props = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") e.className = v;
    else if (k === "style" || k.startsWith("aria-") || k.startsWith("data-") || k === "role" || k === "for" || k === "list") e.setAttribute(k, v);
    else e[k] = v;
  }
  e.append(...kids.flat().filter(k => k !== null && k !== undefined && k !== false && k !== ""));
  return e;
}

// svg builds an inline icon from path data.
export function icon(d, size = 14) {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  s.setAttribute("viewBox", "0 0 24 24"); s.setAttribute("width", size); s.setAttribute("height", size);
  s.setAttribute("fill", "none"); s.setAttribute("stroke", "currentColor"); s.setAttribute("stroke-width", "1.8");
  s.setAttribute("stroke-linecap", "round"); s.setAttribute("stroke-linejoin", "round"); s.setAttribute("aria-hidden", "true");
  for (const p of d.split("|")) { const e = document.createElementNS(ns, "path"); e.setAttribute("d", p); s.append(e); }
  return s;
}
export const ICONS = {
  copy: "M9 9h11v11H9z|M16 9V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h4",
  insert: "M20 5v7a3 3 0 0 1-3 3H5|M9 11l-4 4 4 4",
  trash: "M4 7h16|M10 11v6|M14 11v6|M6 7l1 13h10l1-13|M9 7V4h6v3",
  x: "M6 6l12 12|M18 6L6 18",
  search: "M16 16l4 4|M11 4.5a6.5 6.5 0 1 1 0 13a6.5 6.5 0 0 1 0-13",
  check: "M5 12l4 4 10-10",
  lock: "M5 11h14v9H5z|M8 11V8a4 4 0 0 1 8 0v3",
  info: "M12 8h.01|M12 11v5|M12 3a9 9 0 1 1 0 18a9 9 0 0 1 0-18",
  grip: "M9 6h.01|M15 6h.01|M9 12h.01|M15 12h.01|M9 18h.01|M15 18h.01",
};

// Toast: a short note, optionally with an Undo action.
const toastEl = () => document.getElementById("toast");
let toastTimer;
export function toast(msg, undo) {
  const t = toastEl();
  clearTimeout(toastTimer);
  t.replaceChildren(el("span", { textContent: msg }),
    undo ? el("button", { textContent: "Undo", onclick: () => { hideToast(); undo(); } }) : "");
  t.classList.add("show");
  toastTimer = setTimeout(hideToast, undo ? 5000 : 2200);
}
function hideToast() { toastEl().classList.remove("show"); }

// deferred removes something visibly now and calls commit after the Undo
// window closes, unless the user undoes it. A pending commit runs at once
// when another deferred action starts, so at most one is ever pending.
let pending = null;
export function deferred(msg, { hide, restore, commit }) {
  flushPending();
  hide();
  const p = { commit, timer: setTimeout(() => { if (pending === p) pending = null; commit(); }, 5000) };
  pending = p;
  toast(msg, () => { clearTimeout(p.timer); if (pending === p) pending = null; restore(); });
}
// flushPending commits the pending removal now and returns its promise.
export function flushPending() {
  if (!pending) return Promise.resolve();
  const p = pending; pending = null; clearTimeout(p.timer); return p.commit();
}
window.addEventListener("beforeunload", flushPending);

// ask shows an in-app confirmation and resolves to true on confirm.
export function ask(title, body, okLabel = "Continue", danger = false) {
  const d = document.getElementById("dialog");
  d.querySelector("h3").textContent = title;
  d.querySelector("p").textContent = body;
  return new Promise(resolve => {
    const done = v => { d.close(); resolve(v); };
    d.querySelector(".acts").replaceChildren(
      el("button", { class: "btn", textContent: "Cancel", onclick: () => done(false) }),
      el("button", { class: "btn primary" + (danger ? " danger-fill" : ""), textContent: okLabel, onclick: () => done(true) }));
    d.oncancel = () => resolve(false);
    d.showModal();
  });
}

// seg is a segmented control; options are [value, label] pairs.
export function seg(options, current, onPick, label, small = false) {
  const g = el("div", { class: "seg" + (small ? " sm" : ""), role: "group", "aria-label": label });
  for (const [v, l] of options) {
    const b = el("button", { textContent: l, "aria-pressed": String(v === current) });
    b.onclick = () => {
      for (const o of g.children) o.setAttribute("aria-pressed", String(o === b));
      onPick(v);
    };
    g.append(b);
  }
  return g;
}

export function toggle(on, onChange, label) {
  const b = el("button", { class: "switch", role: "switch", "aria-checked": String(on), "aria-label": label });
  b.onclick = async () => {
    const next = b.getAttribute("aria-checked") !== "true";
    if (await onChange(next) === false) return;
    b.setAttribute("aria-checked", String(next));
  };
  return b;
}

export function row(title, hint, control, hintClass = "") {
  return el("div", { class: "row" },
    el("div", { class: "label" }, el("div", {}, title), hint ? el("div", { class: "hint " + hintClass }, hint) : ""),
    control);
}

export const empty = (title, detail, ...more) => el("div", { class: "empty" }, el("strong", { textContent: title }), detail, ...more);

export function note(kind, text, iconName) {
  return el("div", { class: "note " + kind }, iconName ? icon(ICONS[iconName], 16) : "", el("span", {}, text));
}

export const mb = n => n >= 1e9 ? (n / 1e9).toFixed(2) + " GB" : (n / 1e6).toFixed(n < 1e7 ? 1 : 0) + " MB";
export const gib = n => "~" + (n / (1 << 30)).toFixed(1) + " GB";
