// Pure mappings between the Hub's controls and the settings they change.

const BOOST = { normal: 0, strong: 3, strongest: 5 };

// boostOf is the boost value stored for a Recognition strength (0 = the default).
export const boostOf = s => BOOST[s] ?? 0;

// strengthOf is the nearest Recognition strength for a stored boost.
export function strengthOf(boost) {
  if (!boost || boost < 2.25) return "normal";
  return boost < 4 ? "strong" : "strongest";
}

// structureOf turns a Style's Formatting flags into one choice.
export function structureOf(s) {
  if (!s.formatting) return "none";
  return s.shortParagraphs ? "short" : "paras";
}

export const structureFlags = v => ({ formatting: v !== "none", shortParagraphs: v === "short" });

const KEY_NAMES = { " ": "space", Enter: "Return", Escape: "Escape", Tab: "Tab", Backspace: "BackSpace" };
const MODIFIERS = new Set(["Control", "Alt", "Shift", "Meta", "Super", "OS", "AltGraph"]);

// accelerator turns a keydown into a GTK accelerator such as <Super>z, or
// null for a modifier alone or an unmodified printable key.
export function accelerator(e) {
  if (MODIFIERS.has(e.key)) return null;
  const mods = (e.ctrlKey ? "<Control>" : "") + (e.altKey ? "<Alt>" : "") +
    (e.shiftKey ? "<Shift>" : "") + (e.metaKey ? "<Super>" : "");
  const fkey = /^F\d{1,2}$/.test(e.key);
  if (!mods && !fkey) return null;
  const name = KEY_NAMES[e.key] ?? (e.key.length === 1 ? e.key.toLowerCase() : e.key);
  return mods + name;
}

// keepOf is the Keep history choice: "off", "0" (forever) or a day count.
export const keepOf = v => (v.history ? String(v.historyDays) : "off");

export const keepSettings = k =>
  k === "off" ? [["history", "false"]] : [["history", "true"], ["history_days", k]];

// dayLabel names the day a Dictation happened, for grouping History.
export function dayLabel(d, now = new Date()) {
  const day = x => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((day(now) - day(d)) / 864e5);
  if (diff === 0) return "Today";
  if (diff === 1) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
}

// A new Provider's suggested name: its preset's, numbered when another
// Provider has it; Custom gets none, so the user names it.
export function defaultProviderName(preset, providers) {
  if (preset.id === "custom") return "";
  const taken = new Set(providers.map(p => p.name));
  if (!taken.has(preset.name)) return preset.name;
  let n = 2;
  while (taken.has(preset.name + " " + n)) n++;
  return preset.name + " " + n;
}

// What is missing from the add-Provider form, or null when it is complete.
export function providerFormError(preset, { name = "", key = "", url = "" }) {
  if (!name.trim()) return "Give the Provider a name.";
  if (preset.needsUrl) {
    if (!url.trim()) return "Enter the base URL, such as http://localhost:11434/v1.";
    if (!/^https?:\/\/[^/\s]+/.test(url.trim())) return "The base URL must start with http:// or https://.";
  }
  if (!key.trim()) return "Paste the Provider's key.";
  return null;
}

// What is missing before a stage can go to the Cloud, or null: a Provider
// and a model (picked from the list or typed).
export function cloudStageError({ provider = "", model = "" }) {
  if (!provider) return "Choose a Provider first. Add one on Settings → Providers.";
  if (!model.trim()) return "Choose or type a model first.";
  return null;
}

// Whether switching a stage to providerId needs the one-time consent.
export const needsConsent = (page, providerId) =>
  !(page.providers.find(p => p.id === providerId) || {}).consented;

// The model to show for a Provider: the stage's saved one if it is the
// same Provider, else the preset's recommendation.
export const modelFor = (page, providerId) =>
  providerId === page.provider && page.model ? page.model
    : ((page.providers.find(p => p.id === providerId) || {}).recommended || "");

// First-run setup's model step: downloads are shown while the Speech
// stage is Local, and it may continue once Speech has a model, either
// installed or in the Cloud. With Speech in the Cloud and Cleanup Local,
// the Cleanup model's download is offered instead (optional).
export const setupModelStep = (plan, speechInstalled) => ({
  showDownloads: plan.speechDownload,
  canNext: !plan.speechDownload || speechInstalled,
  cleanupDownload: !plan.speechDownload && plan.cleanupCloud === false,
});

// stagesLine says which Provider and model handled an entry's speech and
// Cleanup; a stage with no Cloud name ran Local, which also covers entries
// saved before this was recorded.
export const stagesLine = e =>
  `Speech: ${e.speechCloud || "Local"} · Cleanup: ${e.cleanupCloud || "Local"}`;
