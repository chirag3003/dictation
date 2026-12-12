// First-run setup: a welcome, then microphone, speech model, desktop integration and a practice Dictation.
import { svc, el, toast, row, errText, mb } from "./ui.js";
import { show } from "./app.js";
import { addProviderCard } from "./providers.js";
import { stageSwitch } from "./stage.js";
import { setupModelStep } from "./logic.js";

const STEPS = ["Microphone", "Speech model", "Desktop integration", "Try it"];
let step = -1, main, meterTimer, poll, cloudOpen = false;

export function renderSetup(m) { main = m; step = -1; draw(); }
export function stopSetup() { clearTimeout(meterTimer); clearTimeout(poll); svc("StopMicTest").catch(() => {}); }

async function finish() {
  try { await svc("FinishSetup"); } catch (e) { toast(errText(e)); }
  show("home");
}

const mark = () => el("div", { class: "mark big", "aria-hidden": "true" }, [10, 20, 14, 22, 8].map(h => el("i", { style: "height:" + h + "px" })));

function progress() {
  return el("ol", { class: "steps" }, STEPS.map((s, i) => el("li", { class: i < step ? "done" : "", "aria-current": i === step ? "step" : "false" },
    el("span", { textContent: String(i + 1) }), s)));
}

function nav(canNext, nextLabel = "Next") {
  return el("div", { class: "step-nav" },
    el("button", { class: "btn", textContent: "Back", onclick: () => { step--; draw(); } }),
    el("span", { style: "display:flex;gap:8px" },
      el("button", { class: "btn", textContent: "Skip setup", onclick: finish }),
      el("button", { class: "btn primary", textContent: nextLabel, disabled: !canNext, onclick: () => { step++; draw(); } })));
}

async function draw() {
  stopSetup();
  if (step < 0) {
    main.replaceChildren(el("div", { class: "welcome" }, mark(),
      el("h1", { textContent: "Speak. Your words appear wherever you type." }),
      el("p", { textContent: "Dictation runs entirely on this computer. Nothing you say leaves it. Setup takes about two minutes." }),
      progress(),
      el("div", { style: "display:flex;flex-direction:column;align-items:center;gap:10px" },
        el("button", { class: "btn primary big-btn", textContent: "Get started", onclick: () => { step = 0; draw(); } }),
        el("button", { class: "ghost", textContent: "Skip setup", onclick: finish }))));
    return;
  }
  let parts;
  try { parts = await [mic, model, integration, practice][step](); }
  catch (e) { parts = [el("p", { class: "hint", textContent: "Couldn't load this step: " + errText(e) }), nav(true)]; }
  main.replaceChildren(el("div", { class: "setup" }, progress(), el("div", { style: "margin-top:28px" }, parts)));
}

async function mic() {
  const v = await svc("Settings");
  const sel = el("select", { "aria-label": "Microphone" }, el("option", { value: "", textContent: "System default" }), v.devices.map(n => el("option", { value: n, textContent: n })));
  sel.value = v.device;
  const bars = Array.from({ length: 16 }, () => el("i"));
  const start = () => svc("StartMicTest", sel.value).catch(e => toast(errText(e)));
  sel.onchange = async () => { await svc("SetSetting", "device", sel.value).catch(e => toast(errText(e))); start(); };
  await start();
  const tick = async () => {
    if (step !== 0 || !main.isConnected) return;
    const l = await svc("MicLevel").catch(() => 0);
    const n = Math.round(Math.min(1, Math.sqrt(l) * 2.5) * bars.length);
    bars.forEach((b, i) => { b.className = i < n ? "on" : ""; b.style.height = (i < n ? 6 + (i % 4) * 4 : 4) + "px"; });
    meterTimer = setTimeout(tick, 80);
  };
  tick();
  return [el("h1", { textContent: "Check your microphone" }),
    el("p", { class: "lede", textContent: "Pick your microphone and say something. The bars should move." }),
    el("div", { class: "card" }, row("Microphone", v.devicesError ? "Couldn't list microphones: " + v.devicesError : "", sel),
      row("Level", "", el("div", { class: "meter", "aria-hidden": "true" }, bars))),
    nav(true)];
}

async function model() {
  const ms = await svc("Models");
  const plan = await svc("SetupPlan").catch(() => ({ speechCloud: false, cleanupCloud: false, speechDownload: true }));
  const { showDownloads, canNext, cleanupDownload } = setupModelStep(plan, ms.some(m => m.installed && m.selected));
  const cms = cleanupDownload ? await svc("CleanupModels").catch(() => []) : [];
  if ([...ms, ...cms].some(m => m.downloading)) poll = setTimeout(() => step === 1 && draw(), 600);
  const act = (label, method, m) => el("button", { class: "btn sm", textContent: label, onclick: async () => { try { await svc(method, m.id); } catch (e) { toast(errText(e)); } draw(); } });
  const rows = ms.map(m => {
    let right;
    if (m.downloading) right = el("span", { class: "cell-acts hint" }, el("progress", { max: m.total || 1, value: m.done }), mb(m.done) + " / " + mb(m.total));
    else if (!m.installed) right = act("Download", "DownloadModel", m);
    else if (m.selected) right = el("span", { class: "chip sage", textContent: "Ready" });
    else right = act("Use", "UseModel", m);
    return row(m.name, mb(m.size) + (m.streaming ? " · shows live text · uses your Dictionary" : " · transcribes after you stop") +
      (m.error ? " · download failed: " + m.error : ""), right);
  });
  const parts = [el("h1", { textContent: showDownloads ? "Download a speech model" : "Your speech model runs in the Cloud" }),
    el("p", { class: "lede", textContent: showDownloads
      ? "Speech recognition runs on this computer. The first model is the recommended one."
      : "Speech goes to your Provider, so there is nothing to download for it." })];
  if (showDownloads) parts.push(el("div", { class: "card" }, rows));
  else if (cleanupDownload) {
    parts.push(el("p", { class: "hint", textContent: "Cleanup stays on this computer. Download its model now for Smart Cleanup, or later in Settings." }));
    const cm = cms.find(m => m.selected) || cms[0];
    if (cm) {
      let right;
      if (cm.downloading) right = el("span", { class: "cell-acts hint" }, el("progress", { max: cm.total || 1, value: cm.done }), mb(cm.done) + " / " + mb(cm.total));
      else if (!cm.installed) right = act("Download", "DownloadCleanupModel", cm);
      else right = el("span", { class: "chip sage", textContent: "Ready" });
      parts.push(el("div", { class: "card" }, row(cm.name, mb(cm.size) + " · Cleanup model" + (cm.error ? " · download failed: " + cm.error : ""), right)));
    }
  }
  parts.push(await cloudOption(plan));
  parts.push(nav(canNext));
  return parts;
}

// cloudOption is "Use a cloud Provider", beside the downloads: add a
// Provider, pick where each stage runs, and agree to what is sent.
async function cloudOption(plan) {
  const open = cloudOpen || plan.speechCloud || plan.cleanupCloud;
  const toggle = el("button", { class: "btn", textContent: open ? "Hide cloud options" : "Use a cloud Provider",
    onclick: () => { cloudOpen = !open; draw(); } });
  const head = el("div", { class: "card", style: "padding:16px 20px;margin-top:16px" },
    el("div", { style: "display:flex;justify-content:space-between;align-items:center;gap:12px" },
      el("div", {}, el("b", { textContent: "Use a cloud Provider instead" }),
        el("div", { class: "hint", textContent: "Skip the download on a slower computer. Uses your own key; your speech or text is sent to the Provider." })), toggle));
  if (!open) return head;
  const providers = (await svc("ProvidersPage")).providers;
  const parts = [head];
  if (!providers.length) parts.push(el("h2", { class: "group", textContent: "Add a Provider" }), await addProviderCard(() => draw()));
  else parts.push(el("h2", { class: "group", textContent: "Choose where each stage runs" }),
    await stageSwitch("speech", () => draw()), await stageSwitch("cleanup", () => draw()),
    el("p", { class: "hint", textContent: "Need another Provider? Add it later on Settings → Providers." }));
  return el("div", {}, parts);
}

async function integration() {
  const st = (await svc("SetupStatus")).extension;
  const ok = st.state === "enabled";
  return [el("h1", { textContent: "Connect to your desktop" }),
    el("p", { class: "lede", textContent: "A small desktop extension provides the shortcut, the overlay and typing into apps." }),
    el("div", { class: "card" }, row("Desktop extension", ok ? "Enabled" : st.message,
      ok ? el("span", { class: "chip sage", textContent: "Enabled" }) : st.state === "disabled"
        ? el("button", { class: "btn primary", textContent: "Enable", onclick: async () => {
            try { const r = await svc("EnableExtension"); if (r.state !== "enabled") toast(r.message); } catch (e) { toast(errText(e)); }
            draw(); } })
        : el("button", { class: "btn", textContent: "Check again", onclick: draw }))),
    nav(true, ok ? "Next" : "Continue anyway")];
}

async function practice() {
  const v = await svc("Settings");
  const box = el("textarea", { class: "practice", placeholder: "Your words appear here" });
  const done = el("p", { class: "hint", style: "color:var(--sage);min-height:20px" });
  box.oninput = () => { if (box.value.trim()) done.textContent = "It works. The shortcut and typing into apps are set up."; };
  setTimeout(() => box.focus());
  const key = v.hotkey ? v.hotkey.replace(/></g, "+").replace(/[<>]/g, "") : "your shortcut";
  return [el("h1", { textContent: "Try it" }),
    el("p", { class: "lede", textContent: "Click in the box, hold " + key + " and say a sentence, then let go. Or tap it once, speak, and tap again." }),
    box, done,
    el("div", { class: "step-nav" },
      el("button", { class: "btn", textContent: "Back", onclick: () => { step--; draw(); } }),
      el("button", { class: "btn primary", textContent: "Finish", onclick: finish }))];
}
