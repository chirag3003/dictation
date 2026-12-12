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

/** Which Dictation: the params of Copy, CopyTranscript, Delete and Reinsert. */
export const HistoryId = z.object({ id: z.number().int() });
export type HistoryId = z.infer<typeof HistoryId>;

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
  /** The entry's final text. The clipboard write is the caller's (the Tauri clipboard plugin). */
  "history.copy": method(HistoryId, z.string()),
  /** The entry's raw Transcript, likewise returned for the clipboard. */
  "history.copyTranscript": method(HistoryId, z.string()),
  /** Removes an entry. Answers null; there is nothing to say. */
  "history.delete": method(HistoryId, z.null()),
  /** Re-inserts the text into the app the user was in before. Answers the
   *  Insertion method; the Hub quits itself on success (see the spec). */
  "history.reinsert": method(HistoryId, z.string()),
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
