/**
 * The interactive mock adapter. It lets the Hub be built and previewed on
 * any platform without the engine. It is only ever imported behind the
 * build-time guard in `../select.ts`, so production bundles never contain it.
 *
 * Handlers return raw, unvalidated data on purpose: `createHubApi` checks it
 * against the same Zod schemas the Tauri adapter uses.
 */
import { HubError, createHubApi, type HubApi, type HubTransport } from "../../api";
import type { HubEvent, MethodName } from "../../contract";
import { APPLIED, SAVED_LATER, dictionaryFixture, historyFixture, modelsFixture, SUMMARY } from "./fixtures";
import { SCENARIOS, type Scenario, type ScenarioName } from "./scenarios";

export { SCENARIOS, SCENARIO_NAMES, type ScenarioName } from "./scenarios";

/** Drives the mock from the dev panel or from tests. */
export interface MockController {
  scenarioName(): ScenarioName;
  scenario(): Scenario;
  /** Switch scenario, push `engine.status`, and notify `subscribe` listeners. */
  setScenario(name: ScenarioName): void;
  /** Push an event as the engine would. */
  emit(event: HubEvent): void;
  /** Called after the scenario changes. Returns an unsubscribe function. */
  subscribe(listener: () => void): () => void;
}

export interface MockAdapter {
  api: HubApi;
  controller: MockController;
  /** Raw transport, exposed so tests can feed it bad data. */
  transport: HubTransport;
}

type Handlers = { [K in MethodName]: (params: any) => unknown };

export function createMockAdapter(initial: ScenarioName = "ready"): MockAdapter {
  let name = initial;
  const eventHandlers = new Set<(raw: unknown) => void>();
  const listeners = new Set<() => void>();
  const now = Date.now();

  const sc = () => SCENARIOS[name];
  const history = historyFixture(now);
  // The Personal dictionary is live state: the handlers below change it.
  let words = initial === "dictionary-empty" ? [] : dictionaryFixture();
  const changeResult = () => (sc().connection === "service-down" ? SAVED_LATER : APPLIED);

  const handlers: Handlers = {
    "platform.info": () => ({
      version: "0.0.0-mock",
      apiVersion: sc().apiVersion,
      capabilities: sc().capabilities,
    }),
    "setup.status": () => {
      if (sc().setupStatusFails) throw new HubError("engine", "Couldn't read setup status.");
      return { done: sc().setupDone, extension: { state: "unknown", message: "" } };
    },
    "settings.summary": () => SUMMARY,
    "history.list": ({ query }: { query: string }) => {
      const { connection } = sc();
      if (connection === "service-down") return { state: "service-down", entries: [] };
      if (connection === "loading") return { state: "loading", entries: [] };
      const q = query.trim().toLowerCase();
      const entries = q
        ? history.filter((e) => e.text.toLowerCase().includes(q) || e.transcript.toLowerCase().includes(q))
        : history;
      return { state: "ok", entries };
    },
    "dictionary.list": () => {
      if (sc().dictionary === "error") throw new HubError("engine", "The dictionary file couldn't be read.");
      return words;
    },
    "dictionary.add": ({ phrase, boost }: { phrase: string; boost: number }) => {
      const at = words.findIndex((w) => w.phrase === phrase);
      words = at < 0 ? [...words, { phrase, boost }] : words.map((w, i) => (i === at ? { phrase, boost } : w));
      return changeResult();
    },
    "dictionary.edit": ({ old, phrase, boost }: { old: string; phrase: string; boost: number }) => {
      // Like the engine: the new entry is saved first, then the old is dropped.
      const entry = { phrase, boost };
      const at = words.findIndex((w) => w.phrase === phrase);
      let next = at < 0 ? [...words, entry] : words.map((w, i) => (i === at ? entry : w));
      if (old !== phrase) next = next.filter((w) => w.phrase !== old);
      words = next;
      return changeResult();
    },
    "dictionary.remove": ({ phrase }: { phrase: string }) => {
      const at = words.findIndex((w) => w.phrase === phrase);
      if (at < 0) throw new HubError("engine", `“${phrase}” isn't in the dictionary`);
      words = words.filter((w) => w.phrase !== phrase);
      return changeResult();
    },
    "models.list": () => modelsFixture(),
  };

  const transport: HubTransport = {
    async call(method, params) {
      if (sc().connection === "bridge-unavailable") {
        throw new HubError("bridge-unavailable", "The Hub's helper isn't running.");
      }
      return handlers[method](params);
    },
    subscribe(handler) {
      eventHandlers.add(handler);
      return () => eventHandlers.delete(handler);
    },
  };

  const controller: MockController = {
    scenarioName: () => name,
    scenario: sc,
    emit(event) {
      for (const h of [...eventHandlers]) h(event);
    },
    setScenario(next) {
      name = next;
      controller.emit({ type: "engine.status", connection: sc().connection });
      for (const l of [...listeners]) l();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };

  return { api: createHubApi(transport), controller, transport };
}
