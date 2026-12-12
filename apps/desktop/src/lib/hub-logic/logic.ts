// Pure mappings between the Hub's controls and the settings they change.
// Ported from packages/engine/cmd/dictation-hub/frontend/js/logic.js; the
// results must match it exactly.

export type Strength = "normal" | "strong" | "strongest";

const BOOST: Record<Strength, number> = { normal: 0, strong: 3, strongest: 5 };

// boostOf is the boost value stored for a Recognition strength (0 = the default).
export const boostOf = (s: Strength): number => BOOST[s] ?? 0;

// strengthOf is the nearest Recognition strength for a stored boost.
export function strengthOf(boost: number): Strength {
  if (!boost || boost < 2.25) return "normal";
  return boost < 4 ? "strong" : "strongest";
}

export interface StyleFlags {
  formatting: boolean;
  shortParagraphs: boolean;
}

export type Structure = "none" | "paras" | "short";

// structureOf turns a Style's Formatting flags into one choice.
export function structureOf(s: StyleFlags): Structure {
  if (!s.formatting) return "none";
  return s.shortParagraphs ? "short" : "paras";
}

export const structureFlags = (v: Structure): StyleFlags => ({
  formatting: v !== "none",
  shortParagraphs: v === "short",
});

// The subset of a keyboard event that accelerator reads.
export interface KeyLike {
  key: string;
  ctrlKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  metaKey?: boolean;
}

const KEY_NAMES: Record<string, string> = {
  " ": "space",
  Enter: "Return",
  Escape: "Escape",
  Tab: "Tab",
  Backspace: "BackSpace",
};
const MODIFIERS = new Set(["Control", "Alt", "Shift", "Meta", "Super", "OS", "AltGraph"]);

// accelerator turns a keydown into a GTK accelerator such as <Super>z, or
// null for a modifier alone or an unmodified printable key.
export function accelerator(e: KeyLike): string | null {
  if (MODIFIERS.has(e.key)) return null;
  const mods =
    (e.ctrlKey ? "<Control>" : "") +
    (e.altKey ? "<Alt>" : "") +
    (e.shiftKey ? "<Shift>" : "") +
    (e.metaKey ? "<Super>" : "");
  const fkey = /^F\d{1,2}$/.test(e.key);
  if (!mods && !fkey) return null;
  const name = KEY_NAMES[e.key] ?? (e.key.length === 1 ? e.key.toLowerCase() : e.key);
  return mods + name;
}

export interface HistorySettings {
  history: boolean;
  historyDays: number;
}

// keepOf is the Keep history choice: "off", "0" (forever) or a day count.
export const keepOf = (v: HistorySettings): string => (v.history ? String(v.historyDays) : "off");

export type SettingPair = [key: string, value: string];

export const keepSettings = (k: string): SettingPair[] =>
  k === "off"
    ? [["history", "false"]]
    : [
        ["history", "true"],
        ["history_days", k],
      ];

// dayLabel names the day a Dictation happened, for grouping History.
export function dayLabel(d: Date, now: Date = new Date()): string {
  const day = (x: Date): number => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((day(now) - day(d)) / 864e5);
  if (diff === 0) return "Today";
  if (diff === 1) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
}

export interface PresetRef {
  id: string;
  name: string;
}

export interface ProviderNameRef {
  name: string;
}

// A new Provider's suggested name: its preset's, numbered when another
// Provider has it; Custom gets none, so the user names it.
export function defaultProviderName(preset: PresetRef, providers: ProviderNameRef[]): string {
  if (preset.id === "custom") return "";
  const taken = new Set(providers.map(p => p.name));
  if (!taken.has(preset.name)) return preset.name;
  let n = 2;
  while (taken.has(`${preset.name} ${n}`)) n++;
  return `${preset.name} ${n}`;
}

export interface ProviderPresetForm {
  id: string;
  needsUrl: boolean;
}

export interface ProviderForm {
  name?: string;
  key?: string;
  url?: string;
}

// What is missing from the add-Provider form, or null when it is complete.
export function providerFormError(
  preset: ProviderPresetForm,
  { name = "", key = "", url = "" }: ProviderForm,
): string | null {
  if (!name.trim()) return "Give the Provider a name.";
  if (preset.needsUrl) {
    if (!url.trim()) return "Enter the base URL, such as http://localhost:11434/v1.";
    if (!/^https?:\/\/[^/\s]+/.test(url.trim())) return "The base URL must start with http:// or https://.";
  }
  if (!key.trim()) return "Paste the Provider's key.";
  return null;
}

export interface CloudStageForm {
  provider?: string;
  model?: string;
}

// What is missing before a stage can go to the Cloud, or null: a Provider
// and a model (picked from the list or typed).
export function cloudStageError({ provider = "", model = "" }: CloudStageForm): string | null {
  if (!provider) return "Choose a Provider first. Add one on Settings → Providers.";
  if (!model.trim()) return "Choose or type a model first.";
  return null;
}

export interface StageProviderRef {
  id: string;
  consented: boolean;
  recommended: string;
}

export interface StagePage {
  provider: string;
  model: string;
  providers: StageProviderRef[];
}

// Whether switching a stage to providerId needs the one-time consent.
export const needsConsent = (page: StagePage, providerId: string): boolean =>
  !page.providers.find(p => p.id === providerId)?.consented;

// The model to show for a Provider: the stage's saved one if it is the
// same Provider, else the preset's recommendation.
export const modelFor = (page: StagePage, providerId: string): string =>
  providerId === page.provider && page.model
    ? page.model
    : (page.providers.find(p => p.id === providerId)?.recommended ?? "");

export interface SetupPlan {
  speechCloud: boolean;
  cleanupCloud: boolean;
  speechDownload: boolean;
}

export interface SetupModelStep {
  showDownloads: boolean;
  canNext: boolean;
  cleanupDownload: boolean;
}

// First-run setup's model step: downloads are shown while the Speech
// stage is Local, and it may continue once Speech has a model, either
// installed or in the Cloud. With Speech in the Cloud and Cleanup Local,
// the Cleanup model's download is offered instead (optional).
export const setupModelStep = (plan: SetupPlan, speechInstalled: boolean): SetupModelStep => ({
  showDownloads: plan.speechDownload,
  canNext: !plan.speechDownload || speechInstalled,
  cleanupDownload: !plan.speechDownload && plan.cleanupCloud === false,
});

export interface StagesEntry {
  speechCloud?: string;
  cleanupCloud?: string;
}

// stagesLine says which Provider and model handled an entry's speech and
// Cleanup; a stage with no Cloud name ran Local, which also covers entries
// saved before this was recorded.
export const stagesLine = (e: StagesEntry): string =>
  `Speech: ${e.speechCloud || "Local"} · Cleanup: ${e.cleanupCloud || "Local"}`;
