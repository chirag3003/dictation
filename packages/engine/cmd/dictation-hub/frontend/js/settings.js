// Settings: General, Writing, Models, Providers, History & privacy, Advanced.
import { svc, el, toast, seg, toggle, row, ask, empty, mb, gib, errText } from "./ui.js";
import { accelerator, keepOf, keepSettings } from "./logic.js";
import { show, theme, setTheme } from "./app.js";
import { stageSwitch } from "./stage.js";
import { renderProviders } from "./providers.js";

const PAGES = [["general", "General"], ["writing", "Writing"], ["models", "Models"], ["providers", "Providers"], ["history", "History & privacy"], ["advanced", "Advanced"]];
let page = "general", main, poll, meterTimer;

const RIGHT_CTRL_RISK = "Right Ctrl mode reads your keyboards directly. That needs your account in the \"input\" group (see the udev rule shipped with Dictation), and then any program you run can read every keystroke, including passwords.";

export async function renderSettings(m, opts = {}) {
  main = m;
  if (opts.page) page = opts.page;
  stopTimers();
  let v;
  try { v = await svc("Settings"); } catch (e) { main.replaceChildren(empty("Couldn't load settings", errText(e))); return; }
  const tabs = el("div", { class: "tabs", role: "tablist" }, PAGES.map(([id, l]) =>
    el("button", { role: "tab", textContent: l, "aria-selected": String(id === page), onclick: () => { page = id; renderSettings(main); } })));
  const body = el("div");
  main.replaceChildren(el("h1", { textContent: "Settings" }), tabs, body);
  try { await ({ general, writing, models, providers: b => renderProviders(b, opts), history, advanced })[page](body, v); }
  catch (e) { body.replaceChildren(empty("Couldn't show this page", errText(e))); }
}

export function stopTimers() {
  clearTimeout(poll); clearTimeout(meterTimer); meterTimer = null;
  svc("StopMicTest").catch(() => {});
}

async function set(key, value) {
  try {
    const r = await svc("SetSetting", key, String(value));
    if (r.note) toast(r.note);
    return true;
  } catch (e) { toast(errText(e)); return false; }
}

// ---- General ----

function keysOf(accel) {
  return (accel.match(/<[^>]+>|[^<>]+$/g) || []).map(k => k.replace(/[<>]/g, ""))
    .map(k => el("kbd", { textContent: k.length === 1 ? k.toUpperCase() : k }));
}

function shortcut(v) {
  if (v.hotkeyError) return el("span", { class: "hint", textContent: "Unavailable: " + v.hotkeyError });
  const keys = el("div", { style: "display:flex;gap:4px" }, keysOf(v.hotkey));
  const rec = el("button", { class: "btn rec", textContent: "Record new shortcut", "aria-pressed": "false" });
  const stop = () => { rec.setAttribute("aria-pressed", "false"); rec.textContent = "Record new shortcut"; document.removeEventListener("keydown", onKey, true); };
  const onKey = async e => {
    e.preventDefault(); e.stopPropagation();
    if (e.key === "Escape" && !e.ctrlKey && !e.altKey && !e.metaKey) { stop(); return; }
    const accel = accelerator(e);
    if (!accel) { rec.textContent = "Add a modifier, e.g. Super…"; return; }
    stop();
    try { await svc("SetHotkey", accel); keys.replaceChildren(...keysOf(accel)); toast("Shortcut saved"); }
    catch (err) { toast(errText(err)); }
  };
  rec.onclick = () => {
    if (rec.getAttribute("aria-pressed") === "true") { stop(); return; }
    rec.setAttribute("aria-pressed", "true"); rec.textContent = "Press the new shortcut…";
    document.addEventListener("keydown", onKey, true);
  };
  return el("div", { style: "display:flex;gap:12px;align-items:center" }, keys, rec);
}

function microphone(v) {
  const sel = el("select", { "aria-label": "Microphone", onchange: () => set("device", sel.value).then(() => testing && start()) },
    el("option", { value: "", textContent: "System default" }));
  const names = v.devices.slice();
  if (v.device && !names.includes(v.device)) names.push(v.device);
  for (const n of names) sel.append(el("option", { value: n, textContent: n }));
  sel.value = v.device;
  const bars = Array.from({ length: 12 }, () => el("i"));
  const meter = el("div", { class: "meter", "aria-hidden": "true" }, bars);
  let testing = false;
  const btn = el("button", { class: "btn", textContent: "Test" });
  const tick = async () => {
    if (!testing || !main.isConnected) return;
    const l = await svc("MicLevel").catch(() => 0);
    const n = Math.round(Math.min(1, Math.sqrt(l) * 2.5) * bars.length);
    bars.forEach((b, i) => { b.className = i < n ? "on" : ""; b.style.height = (i < n ? 6 + (i % 4) * 4 : 4) + "px"; });
    meterTimer = setTimeout(tick, 80);
  };
  const start = async () => { try { await svc("StartMicTest", sel.value); } catch (e) { toast(errText(e)); } };
  btn.onclick = async () => {
    testing = !testing; btn.textContent = testing ? "Stop" : "Test";
    if (testing) { await start(); tick(); } else stopTimers();
  };
  return el("div", { style: "display:flex;gap:12px;align-items:center;flex-wrap:wrap" }, meter, sel, btn);
}

function general(body, v) {
  body.replaceChildren(el("div", { class: "card" },
    row("Shortcut", "Hold to talk. Tap once to go hands-free, tap again to stop.", shortcut(v)),
    row("Microphone", v.devicesError ? "Couldn't list microphones: " + v.devicesError : "A change applies after the service restarts.", microphone(v)),
    row("Sounds", "A soft chime when a dictation starts and stops.", toggle(v.sounds, on => set("sounds", on), "Sounds")),
    row("Appearance", "System follows your computer's light or dark setting.",
      seg([["system", "System"], ["light", "Light"], ["dark", "Dark"]], theme(), setTheme, "Appearance"))));
}

// ---- Writing ----

function choice(on, title, hint, onPick, badge) {
  return el("button", { class: "choice", role: "radio", "aria-checked": String(on), onclick: onPick },
    el("span", { class: "radio" }), el("span", {}, el("b", {}, title, badge || ""), el("span", { class: "hint", textContent: hint })));
}

async function writing(body, v) {
  const cms = await svc("CleanupModels").catch(() => []);
  const cleanupStage = await stageSwitch("cleanup", () => renderSettings(main));
  const cm = cms.find(m => m.selected);
  const status = v.cleanupLLM && v.cleanupStatus
    ? el("span", { class: "chip " + (/ready|loaded|running/i.test(v.cleanupStatus) ? "sage" : "apr"), textContent: v.cleanupStatus }) : "";
  const pick = on => async () => { if (on !== v.cleanupLLM && await set("cleanup_llm", on)) renderSettings(main); };
  const opt = (on, title, hint, value, badge) => el("button", { class: "opt", role: "radio", "aria-checked": String(on),
    onclick: async () => { if (!on && await set("live_text_in_app", value)) renderSettings(main); } },
    el("span", { class: "radio" }), el("span", {}, el("div", { style: "display:flex;gap:8px;align-items:center" }, title, badge || ""), hint ? el("div", { class: "hint", textContent: hint }) : ""));
  body.replaceChildren(
    el("h2", { class: "sec", textContent: "Cleanup" }),
    el("p", { class: "hint", style: "margin:0 0 12px", textContent: "What happens to your words before they're inserted. Your phrasing is always kept." }),
    el("div", { class: "choices", role: "radiogroup", "aria-label": "Cleanup" },
      choice(!v.cleanupLLM, "Basic", "Removes filler words and fixes punctuation with rules. Instant, and needs no GPU.", pick(false)),
      choice(v.cleanupLLM, "Smart", "Also fixes grammar and applies your Styles, using an AI model on your GPU or, with your own key, in the Cloud." +
        (cm ? " " + cm.name + " uses " + gib(cm.vram) + " of GPU memory." : ""), pick(true), status)),
    el("div", { style: "margin-top:12px" }, cleanupStage),
    !v.cleanupLLM ? el("p", { class: "hint", style: "margin-top:8px", textContent: "Choosing the Cloud turns on Smart cleanup; no GPU is needed." }) : "",
    v.cleanupLLM && v.cleanupStatus === "llama-server not installed"
      ? el("p", { class: "hint", style: "margin-top:10px" }, "llama-server is missing. From the source tree, run ", el("code", { class: "mono", textContent: "make llama" }), ".") : "",
    el("h2", { class: "sec", textContent: "Live text" }),
    el("p", { class: "hint", style: "margin:0 0 12px", textContent: "Where your words appear while you're still speaking." }),
    el("div", { class: "card", role: "radiogroup", "aria-label": "Live text" },
      opt(!v.liveTextInApp, "In the overlay only", "", false),
      opt(v.liveTextInApp, "Also inside the app", "Shows greyed-out text in the field you're typing in. Some apps show it badly.", true, el("span", { class: "chip apr", textContent: "Experimental" }))),
    el("h2", { class: "sec", textContent: "Styles" }),
    el("div", { class: "card" }, row("Styles", "Give email, chat and social posts their own tone and structure.",
      el("button", { class: "btn", textContent: "Edit Styles", onclick: () => show("styles") }))));
}

// ---- Models ----

function status(m, kind, cleanupOn) {
  const call = async (method, ok) => { try { await svc(method + kind, m.id); if (ok) toast(ok); } catch (e) { toast(errText(e)); } renderSettings(main); };
  if (m.downloading) return progressView(m);
  if (!m.installed) return el("span", { class: "cell-acts" }, m.error ? el("span", { class: "chip rose", title: m.error, textContent: "Download failed" }) : "",
    el("button", { class: "btn sm", textContent: m.error ? "Retry" : "Download", onclick: () => call("Download", null) }));
  const del = el("button", { class: "btn sm danger", textContent: "Delete", onclick: async () => {
    if (await ask("Delete " + m.name + "?", "It is removed from this computer. You can download it again later.", "Delete", true)) call("Delete", "Deleted");
  } });
  if (m.selected) return el("span", { class: "cell-acts" }, el("span", { class: "chip acc", textContent: kind === "CleanupModel" && !cleanupOn ? "Selected" : "In use" }),
    kind === "CleanupModel" && !cleanupOn ? del : "");
  return el("span", { class: "cell-acts" }, el("button", { class: "btn sm", textContent: "Use", onclick: () => call("Use", "Now using " + m.name) }), del);
}

// progressView is a download's progress, found again by pollDownloads.
const progressView = m => el("span", { class: "cell-acts hint", "data-download": m.id },
  el("progress", { max: m.total || 1, value: m.done }), mb(m.done) + " / " + mb(m.total));

// modelsShape changes when a model row needs more than its progress redrawn.
const modelsShape = (ms, cms) => [...ms, ...cms]
  .map(m => [m.id, m.downloading, m.installed, m.selected, m.error].join(":")).join(",");

// pollDownloads moves the progress bars while models download, without
// re-rendering Settings: that asks for the settings, which starts a
// gsettings process and lists the microphones each time.
async function pollDownloads(shape) {
  if (page !== "models" || !main.isConnected) return;
  let ms, cms;
  try { [ms, cms] = await Promise.all([svc("Models"), svc("CleanupModels")]); }
  catch { return renderSettings(main); }
  if (page !== "models" || !main.isConnected) return;
  if (modelsShape(ms, cms) !== shape) return renderSettings(main);
  for (const m of [...ms, ...cms]) {
    const old = m.downloading && main.querySelector(`[data-download="${CSS.escape(m.id)}"]`);
    if (old) old.replaceWith(progressView(m));
  }
  poll = setTimeout(() => pollDownloads(shape), 700);
}

const split = name => { const i = name.indexOf(" ("); return i < 0 ? [name, ""] : [name.slice(0, i), name.slice(i + 2, -1)]; };
const nameCell = m => { const [n, sub] = split(m.name); return el("th", { scope: "row" }, el("div", { textContent: n }), sub ? el("div", { class: "sub", textContent: sub }) : ""); };
const th = (t, cls = "") => el("th", { scope: "col", class: cls, textContent: t });

async function models(body, v) {
  let ms, cms;
  try { [ms, cms] = await Promise.all([svc("Models"), svc("CleanupModels")]); }
  catch (e) { body.replaceChildren(empty("Couldn't load models", errText(e))); return; }
  const yes = b => el("td", { class: b ? "yes" : "no", textContent: b ? "Yes" : "No" });
  const speechStage = await stageSwitch("speech", () => renderSettings(main));
  body.replaceChildren(
    el("h2", { class: "sec", textContent: "Speech model" }),
    el("div", { style: "margin-bottom:12px" }, speechStage),
    el("p", { class: "hint", style: "margin:0 0 12px", textContent: "In the Cloud, Sarvam and OpenAI realtime models (gpt-live-transcribe, gpt-realtime-whisper, gpt-transcribe) show live text; other models show your words after you stop speaking. Your Dictionary words are sent as a hint." }),
    el("p", { class: "hint", style: "margin:0 0 12px" }, "Turns your voice into text, on your CPU. ",
      el("b", { textContent: "Live text" }), ": shows words while you speak. ", el("b", { textContent: "Dictionary" }), ": recognizes your Dictionary words."),
    el("div", { class: "card tbl" }, el("table", {},
      el("thead", {}, el("tr", {}, th("Model"), th("Download", "num"), th("Live text"), th("Dictionary"), th("Status", "end"))),
      el("tbody", {}, ms.map(m => el("tr", {}, nameCell(m), el("td", { class: "num hint", textContent: mb(m.size) }),
        yes(m.streaming), yes(m.streaming), el("td", { class: "end" }, status(m, "Model"))))))),
    el("p", { class: "foot", textContent: "Models without live text transcribe after you stop, and also download Silero VAD (0.6 MB) to find where speech starts and ends." }),
    el("h2", { class: "sec", textContent: "Smart cleanup model" }),
    el("p", { class: "hint", style: "margin:0 0 12px", textContent: "Fixes grammar and applies Styles, on your GPU. Bigger models edit better but respond more slowly." }),
    el("div", { class: "card tbl" }, el("table", {},
      el("thead", {}, el("tr", {}, th("Model"), th("Download", "num"), th("GPU memory", "num"), th("Speed"), th("Status", "end"))),
      el("tbody", {}, cms.map(m => el("tr", {}, nameCell(m), el("td", { class: "num hint", textContent: mb(m.size) }),
        el("td", { class: "num", style: m.overBudget ? "color:var(--rose);font-weight:500" : "", textContent: gib(m.vram) }),
        el("td", { class: "hint", textContent: m.speed[0].toUpperCase() + m.speed.slice(1) }),
        el("td", { class: "end" }, el("span", { class: "cell-acts" }, m.overBudget ? el("span", { class: "chip rose", textContent: "Over 3 GB budget" }) : "", status(m, "CleanupModel", v.cleanupLLM)))))))),
    el("p", { class: "foot", textContent: "GPU memory figures are estimates. Staying under 3 GB leaves room for your other GPU work. On battery, the model unloads after 10 idle minutes." }));
  if (ms.some(m => m.downloading) || cms.some(m => m.downloading)) {
    const shape = modelsShape(ms, cms);
    poll = setTimeout(() => pollDownloads(shape), 700);
  }
}

// ---- History & privacy ----

function history(body, v) {
  const opts = [["0", "Forever"], ["90", "90 days"], ["30", "30 days"], ["7", "7 days"], ["off", "Don't save"]];
  const k = keepOf(v);
  if (!opts.some(o => o[0] === k)) opts.splice(4, 0, [k, k + " days"]);
  body.replaceChildren(
    el("div", { class: "card" }, row("Keep history", "Past dictations appear on Home so you can copy or insert them again.",
      seg(opts, k, async c => { for (const [key, val] of keepSettings(c)) if (!await set(key, val)) break; }, "Keep history", true))),
    el("div", { class: "note plain", style: "margin-top:16px" }, el("span", { textContent: "Everything stays on this computer. Dictation makes no network calls except model downloads you start." })));
}

// ---- Advanced ----

function slider(key, value, min, max, step, unit, label) {
  const out = el("output", { textContent: value + " " + unit });
  const r = el("input", { type: "range", min, max, step, value, "aria-label": label,
    oninput: () => { out.textContent = r.value + " " + unit; }, onchange: () => set(key, r.value) });
  return el("div", { class: "slider" }, r, out);
}

function advanced(body, v) {
  body.replaceChildren(
    el("div", { class: "card" },
      row("Tap or hold", "Presses shorter than this start a hands-free dictation.", slider("tap_threshold_ms", v.tapThresholdMs, 150, 800, 50, "ms", "Tap threshold")),
      row("Keep the microphone ready", "After a dictation, so the next one starts instantly.", slider("warm_mic_seconds", v.warmMicSeconds, 0, 60, 5, "s", "Warm microphone time")),
      row("Hold Right Ctrl to talk", "Needs access to all keyboard input. Any program you run could then read your keystrokes, including passwords.",
        toggle(v.rightCtrl, async on => {
          if (on && !await ask("Turn on Right Ctrl mode?", RIGHT_CTRL_RISK, "Turn on", true)) return false;
          return set("right_ctrl", on);
        }, "Hold Right Ctrl to talk"), "rose")),
    el("h2", { class: "sec", textContent: "Diagnostics" }),
    el("div", { class: "card diag" },
      el("div", {}, el("span", { textContent: "Smart cleanup" }), el("span", { class: "mono", textContent: v.cleanupLLM ? (v.cleanupStatus || "unknown") : "off" })),
      el("div", {}, el("span", { textContent: "Shortcut" }), el("span", { class: "mono", textContent: v.hotkeyError || v.hotkey })),
      el("div", {}, el("span", { textContent: "First-run setup" }), el("button", { class: "btn sm", textContent: "Run again", onclick: () => show("setup") }))));
}
