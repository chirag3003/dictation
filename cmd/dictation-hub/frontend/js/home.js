// Home: the shortcut reminder and the Dictation history.
import { svc, el, icon, ICONS, toast, deferred, empty, errText } from "./ui.js";
import { dayLabel, stagesLine } from "./logic.js";

let query = "", seq = 0, openId = null, shown = "", homeList = null;
const hiddenIds = new Set();

const STATES = {
  "service-down": ["Dictation isn't running", "The background service has stopped, so nothing can be dictated or shown here.", "systemctl --user start dictationd"],
  "history-off": ["History is off", "Turn it on in Settings › History & privacy to keep past dictations here."],
  "loading": ["Getting ready", "The speech model is loading. Your history will appear in a moment."],
};

export async function renderHome(main, opts = {}) {
  if (!opts.keep) query = "";
  const [v] = await Promise.all([svc("Summary").catch(() => ({}))]);
  const greeting = (h => h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening")(new Date().getHours());
  const keys = (v.hotkey || "<Super>z").match(/<[^>]+>|[^<>]+$/g).map(k => k.replace(/[<>]/g, ""))
    .map(k => el("kbd", { textContent: k.length === 1 ? k.toUpperCase() : k }));
  const list = el("div");
  homeList = list;
  shown = "";
  const search = el("input", { value: query, placeholder: "Search your dictations", "aria-label": "Search history",
    oninput: () => { query = search.value; clearTimeout(search.t); search.t = setTimeout(() => load(list), 150); } });
  main.replaceChildren(
    el("h1", { textContent: greeting }),
    el("div", { class: "hotkey" },
      el("div", { class: "keys" }, keys),
      el("p", {}, el("b", { textContent: "Hold to talk" }), ", release to insert. ", el("b", { textContent: "Tap" }),
        " to go hands-free, tap again to stop. Esc cancels."),
      el("button", { class: "btn", textContent: "Change shortcut", onclick: () => import("./app.js").then(m => m.show("settings", { page: "general" })) })),
    el("label", { class: "field" }, icon(ICONS.search, 16), search),
    list);
  await load(list);
}

// refreshHome reloads the history when the window regains focus. It skips
// the rest of Home, whose settings request starts gsettings and lists the
// microphones.
export function refreshHome() {
  if (homeList?.isConnected) load(homeList);
}

async function load(list) {
  const mine = ++seq;
  let page;
  try {
    page = await svc("List", query);
  } catch (e) {
    if (mine === seq) { shown = ""; list.replaceChildren(empty("Couldn't load history", errText(e))); }
    return;
  }
  if (mine !== seq) return;
  // Skip redrawing up to 500 entries when nothing they show has changed.
  const key = JSON.stringify([query, openId, [...hiddenIds], page]);
  if (key === shown && list.childElementCount) return;
  shown = key;
  if (page.state !== "ok") {
    const [t, d, cmd] = STATES[page.state];
    list.replaceChildren(empty(t, d,
      el("div", { style: "margin-top:16px;display:flex;gap:8px;justify-content:center" },
        el("button", { class: "btn", textContent: "Try again", onclick: () => load(list) }),
        cmd ? el("button", { class: "btn", textContent: "Show details", onclick: e => e.target.replaceWith(el("code", { class: "mono", textContent: cmd })) }) : "")));
    return;
  }
  const entries = page.entries.filter(e => !hiddenIds.has(e.id));
  if (!entries.length) {
    list.replaceChildren(query.trim() ? empty("Nothing matches", "Try a different word.") :
      empty("No dictations yet", "Hold your shortcut anywhere you can type, and speak."));
    return;
  }
  const groups = new Map();
  for (const e of entries) {
    const label = dayLabel(new Date(e.timeMs));
    if (!groups.has(label)) groups.set(label, []);
    groups.get(label).push(e);
  }
  list.replaceChildren(...[...groups].flatMap(([label, es]) => [
    el("h2", { class: "group", textContent: label }),
    el("div", { class: "card" }, es.map(e => entryView(e, list))),
  ]));
}

function entryView(e, list) {
  const app = e.targetApp || "Unknown app";
  const time = new Date(e.timeMs).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
  const open = openId === e.id;
  const act = (label, ic, fn, cls = "ghost") => el("button", { class: cls, onclick: fn }, icon(ICONS[ic]), label);
  const view = el("article", { class: "entry" },
    el("div", { class: "app-icon", "aria-hidden": "true", textContent: app[0].toUpperCase() }),
    el("div", { class: "body" },
      el("div", { class: "meta" }, el("b", { textContent: app }), el("span", { class: "faint", textContent: time })),
      el("div", { class: "text", textContent: e.text }),
      open ? el("div", { class: "details" },
        e.transcript && e.transcript !== e.text ? el("div", {}, el("span", { class: "faint", textContent: "What you said · " }), e.transcript) : "",
        el("div", { class: "mono", textContent: [e.model || "unknown model", e.latencyMs + " ms", e.insertionMethod || "not inserted", e.style ? "Style: " + e.style : ""].filter(Boolean).join(" · ") }),
        el("div", { class: "mono", textContent: stagesLine(e) })) : "",
      el("div", { class: "acts" },
        act("Copy", "copy", () => svc("Copy", e.id).then(() => toast("Copied"), err => toast(errText(err)))),
        act("Insert again", "insert", () => svc("Reinsert", e.id).catch(err => toast(errText(err)))),
        e.transcript ? el("button", { class: "ghost", textContent: "Copy what you said", onclick: () => svc("CopyTranscript", e.id).then(() => toast("Copied what you said"), err => toast(errText(err))) }) : "",
        el("button", { class: "ghost", textContent: open ? "Hide details" : "Details", "aria-expanded": String(open), onclick: () => { openId = open ? null : e.id; load(list); } }),
        el("button", { class: "ghost del", "aria-label": "Delete", onclick: () => deferred("Deleted dictation", {
          hide: () => { hiddenIds.add(e.id); load(list); },
          restore: () => { hiddenIds.delete(e.id); load(list); },
          commit: () => svc("Delete", e.id).catch(err => toast(errText(err))).finally(() => hiddenIds.delete(e.id)),
        }) }, icon(ICONS.trash, 15)))));
  return view;
}
