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
import { MODEL_NAME } from "../constants.ts";

const wanted = new URLSearchParams(location.search).get("scenario") ?? "ready";
const name: ScenarioName = (SCENARIO_NAMES as readonly string[]).includes(wanted)
  ? (wanted as ScenarioName)
  : "ready";
const { api } = createMockAdapter(name);

type Handler = (...args: unknown[]) => unknown;

// Hand-written stubs, not fixtures: the contract doesn't know these methods
// yet. Keep them boring and complete enough that every screen renders.
const SETTINGS_STUB = {
  hotkey: "<Super>z",
  hotkeyError: "",
  devices: [],
  device: "",
  devicesError: "",
  sounds: true,
  cleanupLLM: true,
  cleanupStatus: "ready",
  liveTextInApp: false,
  tapThresholdMs: 250,
  warmMicSeconds: 0,
  rightCtrl: false,
  history: true,
  historyDays: 90,
};

const MODEL_STUB = {
  id: "parakeet-tdt-0-6b",
  name: MODEL_NAME,
  size: 465_000_000,
  vram: 1 << 30,
  speed: "fast",
  streaming: true,
  installed: true,
  selected: false,
  downloading: false,
  error: "",
  done: 0,
  total: 0,
};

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
  Delete: (id) => api.history.delete({ id: Number(id) }),
  Reinsert: (id) => api.history.reinsert({ id: Number(id) }),

  // -- stubs -----------------------------------------------------------------
  Settings: () => SETTINGS_STUB,
  SetSetting: () => ({}),
  SetHotkey: () => null,
  Models: () => [MODEL_STUB],
  CleanupModels: () => [],
  DownloadModel: () => ({}),
  DeleteModel: () => ({}),
  UseModel: () => ({}),
  DownloadCleanupModel: () => ({}),
  DeleteCleanupModel: () => ({}),
  UseCleanupModel: () => ({}),
  SetupPlan: () => ({ speechCloud: false, cleanupCloud: false, speechDownload: true }),
  FinishSetup: () => ({}),
  EnableExtension: () => ({ state: "enabled", message: "" }),
  StartMicTest: () => ({}),
  StopMicTest: () => ({}),
  MicLevel: () => 0.12,
  Dictionary: () => ({ words: [] }),
  AddWord: () => ({}),
  EditWord: () => ({}),
  RemoveWord: () => ({}),
  Styles: () => ({
    active: true,
    styles: [
      {
        id: "default",
        name: "Default",
        builtin: true,
        modified: false,
        matches: [],
        instructions: "",
        examples: [],
        formatting: true,
        shortParagraphs: false,
        mayRewrite: false,
        warnings: [],
      },
      {
        id: "email",
        name: "Email",
        builtin: false,
        modified: false,
        matches: [{ app: "thunderbird", title: "" }],
        instructions: "",
        examples: [],
        formatting: true,
        shortParagraphs: true,
        mayRewrite: true,
        warnings: [],
      },
    ],
  }),
  SaveStyles: () => ({}),
  AddStyle: () => "new-style",
  DeleteStyle: () => ({}),
  ResetStyle: () => ({}),
  TryStyle: () => ({ text: "Ship it on Friday.", verdict: "accepted" }),
  InstalledApps: () => [{ id: "thunderbird", wmClass: "thunderbird", name: "Thunderbird" }],
  ProvidersPage: () => ({ providers: [] }),
  AddProvider: () => ({}),
  ReplaceProviderKey: () => ({}),
  TestProvider: () => ({ ok: true, note: "" }),
  RemoveProvider: () => ({}),
  ProviderModels: () => ({ models: [] }),
  StagePage: (stage) => ({
    label: stage === "cleanup" ? "Cleanup" : "Speech",
    mode: "local",
    provider: "",
    model: "",
    providers: [],
    whatIsSent: "Your transcript is sent",
  }),
  SetStage: () => ({ note: "" }),
  GiveStageConsent: () => ({}),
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
