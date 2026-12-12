/**
 * A stand-in for the Wails v3 runtime, served as `/wails/runtime.js`, so the
 * current Hub's frontend runs unmodified in a plain browser: its `import
 * { Call } from "/wails/runtime.js"` and `import { Window } from ...` resolve
 * here.
 *
 * `Call.ByName("main.HubService.X", ...)` is answered from the same mock
 * fixtures and scenarios the new Hub's mock adapter uses, so both Hubs are
 * looking at one engine situation per scenario. Methods the new Hub's
 * contract doesn't cover yet get small hand-written stubs (marked below) so
 * every screen still renders; screen tickets replace them with fixtures as
 * the contract grows. `Window` calls are no-ops.
 *
 * The scenario comes from the page's `?scenario=` query parameter.
 */
import { createMockAdapter, SCENARIO_NAMES, type ScenarioName } from "../../src/hub/adapters/mock";
import type { StageName, StyleShape } from "../../src/hub/contract";

const wanted = new URLSearchParams(location.search).get("scenario") ?? "ready";
const name: ScenarioName = (SCENARIO_NAMES as readonly string[]).includes(wanted)
  ? (wanted as ScenarioName)
  : "ready";
const { api } = createMockAdapter(name);

type Handler = (...args: unknown[]) => unknown;

// Hand-written stubs, not fixtures: the contract doesn't know these methods
// yet. Keep them boring and complete enough that every screen renders.

const handlers: Record<string, Handler> = {
  // -- from the new Hub's mock fixtures -------------------------------------
  Summary: () => api.settings.summary(),
  List: (query) => api.history.list({ query: String(query ?? "") }),
  SetupStatus: () => api.setup.status(),
  Copy: async (id) => {
    const { entries } = await api.history.list({ query: "" });
    return entries.find((e) => e.id === id)?.text ?? "";
  },
  CopyTranscript: async (id) => {
    const { entries } = await api.history.list({ query: "" });
    return entries.find((e) => e.id === id)?.transcript ?? "";
  },
  Dictionary: () => api.dictionary.list(),
  AddWord: (phrase, boost) => api.dictionary.add({ phrase: String(phrase), boost: Number(boost) }),
  EditWord: (old, phrase, boost) =>
    api.dictionary.edit({ old: String(old), phrase: String(phrase), boost: Number(boost) }),
  RemoveWord: (phrase) => api.dictionary.remove({ phrase: String(phrase) }),
  Models: () => api.models.list(),
  Styles: () => api.styles.list(),
  SaveStyles: (styles) => api.styles.save({ styles: styles as StyleShape[] }),
  AddStyle: async (name) => (await api.styles.add({ name: String(name ?? "") })).id,
  DeleteStyle: (id) => api.styles.delete({ id: String(id ?? "") }),
  ResetStyle: (id) => api.styles.reset({ id: String(id ?? "") }),
  TryStyle: (style, text) => api.styles.try({ style: style as StyleShape, text: String(text ?? "") }),
  InstalledApps: () => api.styles.installedApps(),
  Settings: () => api.settings.get(),
  SetSetting: (key, value) => api.settings.set({ key: String(key), value: String(value) }),
  SetHotkey: (accel) => api.settings.setHotkey({ accel: String(accel) }),
  StartMicTest: (device) => api.settings.startMicTest({ device: String(device ?? "") }),
  StopMicTest: () => api.settings.stopMicTest(),
  MicLevel: () => api.settings.micLevel(),
  Delete: (id) => api.history.delete({ id: Number(id) }),
  Reinsert: (id) => api.history.reinsert({ id: Number(id) }),

  // -- stubs -----------------------------------------------------------------
  CleanupModels: () => api.models.cleanupList(),
  DownloadModel: (id) => api.models.download({ id: String(id) }),
  DeleteModel: (id) => api.models.delete({ id: String(id) }),
  UseModel: (id) => api.models.use({ id: String(id) }),
  DownloadCleanupModel: (id) => api.models.cleanupDownload({ id: String(id) }),
  DeleteCleanupModel: (id) => api.models.cleanupDelete({ id: String(id) }),
  UseCleanupModel: (id) => api.models.cleanupUse({ id: String(id) }),
  SetupPlan: () => ({ speechCloud: false, cleanupCloud: false, speechDownload: true }),
  FinishSetup: () => ({}),
  EnableExtension: () => ({ state: "enabled", message: "" }),
  ProvidersPage: () => api.providers.page(),
  AddProvider: (preset, name, baseUrl, key) =>
    api.providers.add({ preset: String(preset), name: String(name), baseUrl: String(baseUrl ?? ""), key: String(key) }),
  ReplaceProviderKey: (id, key) => api.providers.replaceKey({ id: String(id), key: String(key) }),
  TestProvider: (id) => api.providers.test({ id: String(id) }),
  RemoveProvider: (id) => api.providers.remove({ id: String(id) }),
  ProviderModels: (id, stage) => api.providers.models({ id: String(id), stage: stage as StageName }),
  StagePage: (stage) => api.providers.stagePage({ stage: stage as StageName }),
  SetStage: (stage, mode, provider, model) =>
    api.providers.setStage({
      stage: stage as StageName,
      mode: mode as "local" | "cloud",
      provider: String(provider ?? ""),
      model: String(model ?? ""),
    }),
  GiveStageConsent: (stage, provider) =>
    api.providers.giveConsent({ stage: stage as StageName, provider: String(provider) }),
};

const CALL_PREFIX = "main.HubService.";

/** What `Call` does in the real runtime: invoke a bound Go method. */
export const Call = {
  async ByName(name: string, ...args: unknown[]): Promise<unknown> {
    const method = name.startsWith(CALL_PREFIX) ? name.slice(CALL_PREFIX.length) : name;
    const handler = handlers[method];
    if (!handler) {
      console.warn(`parity shim: no handler for HubService.${method}, answering {}`);
      return {};
    }
    return handler(...args);
  },
};

/** Window controls: real in the Wails window, no-ops in a browser. */
export const Window = {
  Minimise() {},
  ToggleMaximise() {},
  Close() {},
};
