// The Hub's shell: navigation, theme, window controls and the status card.
import { Window } from "/wails/runtime.js";
import { svc, flushPending } from "./ui.js";
import { renderHome, refreshHome } from "./home.js";
import { renderDictionary } from "./dictionary.js";
import { renderStyles } from "./styles.js";
import { renderProviders } from "./providers.js";
import { renderSettings, stopTimers } from "./settings.js";
import { renderSetup, stopSetup } from "./setup.js";

const main = document.getElementById("main");
const side = document.getElementById("side");
const screens = { home: renderHome, dictionary: renderDictionary, styles: renderStyles, providers: renderProviders, settings: renderSettings, setup: renderSetup };
let current = "home";

// Theme: "system" follows the desktop; the choice is kept in localStorage.
const media = matchMedia("(prefers-color-scheme: dark)");
export function theme() { return localStorage.getItem("theme") || "system"; }
export function setTheme(t) { localStorage.setItem("theme", t); applyTheme(); }
function applyTheme() {
  const t = theme();
  document.documentElement.dataset.theme = t === "system" ? (media.matches ? "dark" : "light") : t;
}
media.addEventListener("change", applyTheme);
applyTheme();

export function show(name, opts = {}) {
  flushPending();
  if (current === "setup") stopSetup();
  if (current === "settings") stopTimers();
  current = name;
  side.hidden = name === "setup";
  document.getElementById("content").classList.toggle("full", name === "setup");
  for (const b of side.querySelectorAll(".nav")) {
    if (b.dataset.screen === name) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  main.parentElement.scrollTop = 0;
  screens[name](main, opts);
  refreshStatus();
}
export const screen = () => current;

for (const b of side.querySelectorAll(".nav")) b.onclick = () => show(b.dataset.screen);
document.getElementById("wc-min").onclick = () => Window.Minimise();
document.getElementById("wc-max").onclick = () => Window.ToggleMaximise();
document.getElementById("wc-close").onclick = () => { flushPending(); Window.Close(); };

// The status card says whether Dictation is ready, in plain words.
async function refreshStatus() {
  const card = document.getElementById("status");
  const [title, detail] = [card.querySelector("b"), card.querySelector("small")];
  try {
    const [v, page] = await Promise.all([svc("Summary"), svc("List", "")]);
    if (page.state === "service-down") {
      card.style.setProperty("--dot", "var(--rose)");
      title.textContent = "Dictation isn't running";
      detail.textContent = "Open Home for details.";
      return;
    }
    card.style.setProperty("--dot", page.state === "loading" ? "var(--apr)" : "var(--sage-dot)");
    title.textContent = page.state === "loading" ? "Loading the model…" : "Ready to dictate";
    detail.textContent = (v.cleanupLLM ? "Smart cleanup" : "Basic cleanup") + (v.hotkey ? " · " + v.hotkey.replace(/[<>]/g, " ").trim() : "");
  } catch {
    title.textContent = "Status unknown";
    detail.textContent = "";
  }
}

// Refresh history on focus without show(), which would commit a pending Undo.
window.addEventListener("focus", () => { if (current === "home" && !document.activeElement?.matches("input")) refreshHome(); });
svc("SetupStatus").then(st => show(st.done ? "home" : "setup")).catch(() => show("home"));
