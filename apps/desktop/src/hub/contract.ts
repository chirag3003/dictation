/**
 * The Hub API contract: every method the UI may call, with the Zod schemas
 * for its parameters and result, plus the events the engine can push.
 *
 * This file is the single source of truth. Types are inferred from the
 * schemas, `createHubApi` (api.ts) validates every call against them, and
 * both adapters (mock and Tauri) go through that same validation, so the
 * mock, the UI and the real engine cannot silently disagree.
 *
 * To add a method: see docs in `src/hub/README.md`.
 */
import { z } from "zod";

/** Bumped when the contract changes in a way an older engine can't serve. */
export const HUB_API_VERSION = 1;

// ---- Shared shapes ---------------------------------------------------------

/** Platform features the engine reports. The UI shows or hides by these,
 *  never by checking the OS name. */
export const Capabilities = z.object({
  hotkeyConfig: z.boolean(),
  focusedAppDetection: z.boolean(),
  formattedInsertion: z.boolean(),
  insertAgain: z.boolean(),
  gnomeExtension: z.boolean(),
  rightCtrl: z.boolean(),
  installedApps: z.boolean(),
  serviceStartHint: z.boolean(),
});
export type Capabilities = z.infer<typeof Capabilities>;

export const PlatformInfo = z.object({
  version: z.string(),
  apiVersion: z.number().int(),
  capabilities: Capabilities,
});
export type PlatformInfo = z.infer<typeof PlatformInfo>;

export const CONNECTION_STATES = [
  "connected",
  "service-down",
  "loading",
  "bridge-unavailable",
  "incompatible",
] as const;
export const ConnectionState = z.enum(CONNECTION_STATES);
export type ConnectionState = z.infer<typeof ConnectionState>;

// ---- setup -----------------------------------------------------------------

export const SetupStatus = z.object({
  done: z.boolean(),
  extension: z.object({ state: z.string(), message: z.string() }),
});
export type SetupStatus = z.infer<typeof SetupStatus>;

// ---- settings --------------------------------------------------------------

export const Summary = z.object({
  /** GSettings-style accelerator such as `<Super>space`; empty when unreadable. */
  hotkey: z.string(),
  cleanupLLM: z.boolean(),
});
export type Summary = z.infer<typeof Summary>;

// ---- history ---------------------------------------------------------------

export const HistoryEntry = z.object({
  id: z.number().int(),
  timeMs: z.number(),
  text: z.string(),
  model: z.string(),
  latencyMs: z.number(),
  insertionMethod: z.string(),
  targetApp: z.string(),
  transcript: z.string(),
  style: z.string(),
  speechCloud: z.string(),
  cleanupCloud: z.string(),
});
export type HistoryEntry = z.infer<typeof HistoryEntry>;

export const HistoryPage = z.object({
  state: z.enum(["ok", "loading", "service-down", "history-off"]),
  entries: z.array(HistoryEntry),
});
export type HistoryPage = z.infer<typeof HistoryPage>;

// ---- dictionary ------------------------------------------------------------

/** One Personal dictionary entry. Boost zero means the default. */
export const DictEntry = z.object({
  phrase: z.string(),
  boost: z.number(),
});
export type DictEntry = z.infer<typeof DictEntry>;

// ---- models ----------------------------------------------------------------

/** A speech model as the screens see it (`hub.Model` in the engine). */
export const SpeechModel = z.object({
  id: z.string(),
  name: z.string(),
  size: z.number(),
  installed: z.boolean(),
  streaming: z.boolean(),
  selected: z.boolean(),
  downloading: z.boolean(),
  done: z.number(),
  total: z.number(),
  error: z.string(),
});
export type SpeechModel = z.infer<typeof SpeechModel>;

// ---- changes ---------------------------------------------------------------

/** What became of a change (`hub.Result` in the engine): whether the
 *  running service applied it, and the note to show when it did not. */
export const ChangeResult = z.object({
  applied: z.boolean(),
  note: z.string(),
});
export type ChangeResult = z.infer<typeof ChangeResult>;
// ---- styles ----------------------------------------------------------------

/** An App (or window title) a Style applies to. */
export const StyleMatch = z.object({
  app: z.string(),
  /** Narrowed to windows whose title contains this; any window when empty. */
  title: z.string().default(""),
});
export type StyleMatch = z.infer<typeof StyleMatch>;

/** One spoken → expected pair shown to the Cleanup model. */
export const StyleExample = z.object({
  spoken: z.string(),
  expected: z.string(),
});
export type StyleExample = z.infer<typeof StyleExample>;

/**
 * A Style: named Cleanup instructions for the Apps it matches. Every field
 * travels on the wire (the engine encodes them all); fields are defaulted
 * so partial shapes, like the ones the parity shim sends, still parse.
 */
export const StyleShape = z.object({
  id: z.string(),
  name: z.string(),
  matches: z.array(StyleMatch).default([]),
  instructions: z.string().default(""),
  examples: z.array(StyleExample).default([]),
  formatting: z.boolean(),
  mayRewrite: z.boolean(),
  shortParagraphs: z.boolean().default(false),
});
export type StyleShape = z.infer<typeof StyleShape>;

/** A Style as the Styles screen sees it. */
export const StyleView = StyleShape.extend({
  builtin: z.boolean(),
  /** A built-in that differs from its shipped version. */
  modified: z.boolean(),
  warnings: z.array(z.string()).default([]),
});
export type StyleView = z.infer<typeof StyleView>;

export const StylesPage = z.object({
  styles: z.array(StyleView),
  /** False with rules-only Cleanup, when Styles are ignored. */
  active: z.boolean(),
});
export type StylesPage = z.infer<typeof StylesPage>;

/** What became of a saved Style list or a Style. */
export const StyleResult = z.object({
  applied: z.boolean(),
  /** Shown to the user, e.g. "Saved; it applies when the service starts". */
  note: z.string().default(""),
});
export type StyleResult = z.infer<typeof StyleResult>;

/** The outcome of "Run through this Style". */
export const TryResult = z.object({
  text: z.string(),
  /** The divergence guard's verdict: "accepted" or "rejected". */
  verdict: z.string(),
});
export type TryResult = z.infer<typeof TryResult>;

/** A desktop App for a Style's match picker. */
export const InstalledApp = z.object({
  /** Desktop app id, without .desktop. */
  id: z.string(),
  name: z.string(),
  wmClass: z.string().default(""),
});
export type InstalledApp = z.infer<typeof InstalledApp>;
/** Which Dictation: the params of Copy, CopyTranscript, Delete and Reinsert. */
export const HistoryId = z.object({ id: z.number().int() });
export type HistoryId = z.infer<typeof HistoryId>;

// ---- providers and stages --------------------------------------------------

/** A Provider preset in the add-a-Provider form. */
export const PresetInfo = z.object({
  id: z.string(),
  name: z.string(),
  baseUrl: z.string(),
  /** Custom: the user gives the base URL. */
  needsUrl: z.boolean(),
  /** Recommended Speech and Cleanup models; empty for none. */
  speech: z.string(),
  cleanup: z.string(),
});
export type PresetInfo = z.infer<typeof PresetInfo>;

/** A Provider the user set up. It never carries a key. */
export const ProviderInfo = z.object({
  id: z.string(),
  name: z.string(),
  preset: z.string(),
  presetName: z.string(),
  baseUrl: z.string(),
});
export type ProviderInfo = z.infer<typeof ProviderInfo>;

export const ProvidersPage = z.object({
  presets: z.array(PresetInfo),
  providers: z.array(ProviderInfo),
});
export type ProvidersPage = z.infer<typeof ProvidersPage>;

/** The outcome of saving or testing a key: a note, or a warning when the
 *  check failed (the key is saved anyway). Empty fields are omitted. */
export const KeyResult = z.object({
  id: z.string().default(""),
  note: z.string().default(""),
  warning: z.string().default(""),
});
export type KeyResult = z.infer<typeof KeyResult>;

export const STAGES = ["speech", "cleanup"] as const;
export const StageName = z.enum(STAGES);
export type StageName = z.infer<typeof StageName>;

/** A Provider as a stage's picker sees it. */
export const StageProvider = z.object({
  id: z.string(),
  name: z.string(),
  presetName: z.string(),
  /** The preset's model for the stage; empty for none. */
  recommended: z.string(),
  /** The user agreed to send the stage's data to it. */
  consented: z.boolean(),
});
export type StageProvider = z.infer<typeof StageProvider>;

/** One stage's Local/Cloud switch, the same for Speech and Cleanup. */
export const StagePage = z.object({
  stage: StageName,
  label: z.string(),
  mode: z.enum(["local", "cloud"]),
  provider: z.string(),
  model: z.string(),
  /** For the consent dialog. */
  whatIsSent: z.string(),
  /** "ready (…)" or "error: …" while Cloud. */
  status: z.string(),
  providers: z.array(StageProvider),
});
export type StagePage = z.infer<typeof StagePage>;

// ---- methods ---------------------------------------------------------------

/** Declares one method. Use `z.void()` for "no parameters". */
export function method<P extends z.ZodType, R extends z.ZodType>(params: P, result: R) {
  return { params, result };
}

/**
 * Every Hub API method, keyed `namespace.method`. The namespaces are
 * history, dictionary, styles, settings, models, providers, setup and
 * platform; `events` is separate (below).
 */
export const contract = {
  "platform.info": method(z.void(), PlatformInfo),
  "setup.status": method(z.void(), SetupStatus),
  "settings.summary": method(z.void(), Summary),
  "history.list": method(z.object({ query: z.string() }), HistoryPage),
  "dictionary.list": method(z.void(), z.array(DictEntry)),
  "dictionary.add": method(z.object({ phrase: z.string(), boost: z.number() }), ChangeResult),
  "dictionary.edit": method(
    z.object({ old: z.string(), phrase: z.string(), boost: z.number() }),
    ChangeResult,
  ),
  "dictionary.remove": method(z.object({ phrase: z.string() }), ChangeResult),
  "models.list": method(z.void(), z.array(SpeechModel)),
  "styles.list": method(z.void(), StylesPage),
  "styles.save": method(z.object({ styles: z.array(StyleShape) }), StyleResult),
  "styles.add": method(z.object({ name: z.string().default("") }), z.object({ id: z.string() })),
  "styles.delete": method(z.object({ id: z.string() }), StyleResult),
  "styles.reset": method(z.object({ id: z.string() }), StyleResult),
  "styles.try": method(
    z.object({ style: StyleShape, text: z.string().default("") }),
    TryResult,
  ),
  "styles.installedApps": method(z.void(), z.array(InstalledApp)),
  /** The entry's final text. The clipboard write is the caller's (the Tauri clipboard plugin). */
  "history.copy": method(HistoryId, z.string()),
  /** The entry's raw Transcript, likewise returned for the clipboard. */
  "history.copyTranscript": method(HistoryId, z.string()),
  /** Removes an entry. Answers null; there is nothing to say. */
  "history.delete": method(HistoryId, z.null()),
  /** Re-inserts the text into the app the user was in before. Answers the
   *  Insertion method; the Hub quits itself on success (see the spec). */
  "history.reinsert": method(HistoryId, z.string()),
  // Providers and the Local/Cloud stage switches (issue #48). Keys go in
  // once (add, replaceKey) and are never read back.
  "providers.page": method(z.void(), ProvidersPage),
  "providers.add": method(
    z.object({ preset: z.string(), name: z.string(), baseUrl: z.string(), key: z.string() }),
    KeyResult,
  ),
  "providers.replaceKey": method(z.object({ id: z.string(), key: z.string() }), KeyResult),
  "providers.test": method(z.object({ id: z.string() }), KeyResult),
  /** Refused while a stage uses the Provider. */
  "providers.remove": method(z.object({ id: z.string() }), z.null()),
  /** The Provider's model list for a stage; fails when it can't be fetched. */
  "providers.models": method(z.object({ id: z.string(), stage: StageName }), z.array(z.string())),
  "providers.stagePage": method(z.object({ stage: StageName }), StagePage),
  "providers.setStage": method(
    z.object({ stage: StageName, mode: z.enum(["local", "cloud"]), provider: z.string(), model: z.string() }),
    ChangeResult,
  ),
  /** The one-time consent to send a stage's data to a Provider. */
  "providers.giveConsent": method(z.object({ stage: StageName, provider: z.string() }), z.null()),
} as const;

export type Contract = typeof contract;
export type MethodName = keyof Contract & string;

// ---- events ----------------------------------------------------------------

/** Pushed by the engine. Components never learn whether one came from a
 *  real push or from polling. */
export const HubEvent = z.discriminatedUnion("type", [
  z.object({ type: z.literal("engine.status"), connection: ConnectionState }),
  z.object({ type: z.literal("history.changed") }),
  z.object({ type: z.literal("settings.changed") }),
  z.object({
    type: z.literal("models.progress"),
    id: z.string(),
    done: z.number(),
    total: z.number(),
    error: z.string().optional(),
  }),
  z.object({ type: z.literal("mic.level"), level: z.number() }),
]);
export type HubEvent = z.infer<typeof HubEvent>;
export type HubEventType = HubEvent["type"];
