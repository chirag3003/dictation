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
