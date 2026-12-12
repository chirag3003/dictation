/**
 * The interactive mock adapter. It lets the Hub be built and previewed on
 * any platform without the engine. It is only ever imported behind the
 * build-time guard in `../select.ts`, so production bundles never contain it.
 *
 * Handlers return raw, unvalidated data on purpose: `createHubApi` checks it
 * against the same Zod schemas the Tauri adapter uses.
 */
import { HubError, createHubApi, type HubApi, type HubTransport } from "../../api";
import type { HubEvent, MethodName, StyleShape, StyleView } from "../../contract";
import {
  APPLIED,
  SAVED_LATER,
  dictionaryFixture,
  historyFixture,
  INSTALLED_APPS,
  shippedStyle,
  styleView,
  stylesFixture,
  SUMMARY,
} from "./fixtures";
import { createSettingsMock } from "./settings";
import { createModelsMock } from "./models";
import { createProvidersMock } from "./providers";
import { createSetupMock } from "./setup";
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
  /** Whether the mock's mic test is running (the microphone is "open"). */
  micRunning(): boolean;
}

type Handlers = { [K in MethodName]: (params: any) => unknown };

/** The mock's Cleanup pass: one sentence, tidied up. */
function cleanupText(text: string): string {
  const t = text.trim().replace(/^\w/, (c) => c.toUpperCase());
  return t && !/[.!?]$/.test(t) ? `${t}.` : t;
}

export function createMockAdapter(initial: ScenarioName = "ready"): MockAdapter {
  let name = initial;
  const eventHandlers = new Set<(raw: unknown) => void>();
  const listeners = new Set<() => void>();
  const now = Date.now();

  const sc = () => SCENARIOS[name];
  const history = historyFixture(now);
  // The Personal dictionary is live state: the handlers below change it.
  let words = name === "dictionary-empty" ? [] : dictionaryFixture();
  const changeResult = () => (sc().connection === "service-down" ? SAVED_LATER : APPLIED);

  // The "styles-empty" scenario is the Styles screen's empty state: no
  // Styles at all. The engine always ships a Default, so only the mock
  // can be there; every other scenario shares one editable Styles list.
  let styles: StyleView[] = name === "styles-empty" ? [] : stylesFixture();

  // What becomes of a save: applied at once, or pending until the
  // service is back (hub.Styles.apply).
  const saved = (): { applied: boolean; note: string } =>
    sc().connection === "service-down"
      ? { applied: false, note: "Saved; it applies when the service starts" }
      : { applied: true, note: "" };

  /** The entry an action works on: the service must be up, the entry there. */
  const actionEntry = (id: number) => {
    if (sc().connection === "service-down") throw new HubError("engine", "Dictation isn't running.");
    const e = history.find((x) => x.id === id);
    if (!e) throw new HubError("engine", "That dictation no longer exists.");
    return e;
  };

  // The Settings screen's live values and mic test (settings.ts).
  const { micRunning, ...settingsHandlers } = createSettingsMock({
    connection: () => sc().connection,
    emit: (event) => controller.emit(event),
  });

  // The Models screen's lists and simulated downloads.
  const modelsMock = createModelsMock({
    mode: () => sc().models ?? "idle",
    failing: () => sc().downloadsFail === true,
    emit: (event) => controller.emit(event),
  });

  // Providers and the stage switches, and first-run Setup on top of them:
  // what is left to download follows from where each stage runs.
  const { setupPlan, ...providerHandlers } = createProvidersMock(sc);
  const setupHandlers = createSetupMock({ scenario: sc, plan: setupPlan });

  const handlers: Handlers = {
    "platform.info": () => ({
      version: "0.0.0-mock",
      apiVersion: sc().apiVersion,
      capabilities: sc().capabilities,
    }),
    ...setupHandlers,
    "settings.summary": () => SUMMARY,
    "history.list": ({ query }: { query: string }) => {
      const { connection } = sc();
      if (sc().historyOff) return { state: "history-off", entries: [] };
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
    ...modelsMock.handlers,
    "styles.list": () => ({ styles, active: SUMMARY.cleanupLLM }),
    "styles.save": ({ styles: next }: { styles: StyleShape[] }) => {
      // The engine refuses a list without the Default Style.
      if (!next.some((s) => s.id === "default")) {
        throw new HubError("engine", "the Default Style can't be removed");
      }
      styles = next.map(styleView);
      return saved();
    },
    "styles.add": ({ name }: { name: string }) => {
      let id = "";
      for (let n = 1; !id || styles.some((s) => s.id === id); n++) id = `custom-${n}`;
      const fresh: StyleShape = {
        id,
        name: name.trim() || "New Style",
        matches: [],
        instructions: "",
        examples: [],
        formatting: false,
        mayRewrite: false,
        shortParagraphs: false,
      };
      // Add puts the new Style before Default, like the engine.
      const at = styles.findIndex((s) => s.id === "default");
      const pos = at < 0 ? styles.length : at;
      styles = [...styles.slice(0, pos), styleView(fresh), ...styles.slice(pos)];
      return { id };
    },
    "styles.delete": ({ id }: { id: string }) => {
      const doomed = styles.find((s) => s.id === id);
      if (doomed?.builtin) {
        throw new HubError("engine", "built-in Styles can be reset but not deleted");
      }
      styles = styles.filter((s) => s.id !== id);
      return saved();
    },
    "styles.reset": ({ id }: { id: string }) => {
      const fresh = shippedStyle(id);
      if (!fresh) throw new HubError("engine", `"${id}" is not a built-in Style`);
      styles = styles.map((s) => (s.id === id ? fresh : s));
      return saved();
    },
    "styles.try": ({ text }: { text: string }) => ({
      // The mock's Cleanup pass: one sentence, tidied. It never rewords,
      // so the divergence guard always accepts.
      text: cleanupText(text),
      verdict: "accepted",
    }),
    "styles.installedApps": () => INSTALLED_APPS,
    "history.copy": ({ id }: { id: number }) => actionEntry(id).text,
    "history.copyTranscript": ({ id }: { id: number }) => actionEntry(id).transcript,
    "history.delete": ({ id }: { id: number }) => {
      const e = actionEntry(id);
      history.splice(history.indexOf(e), 1);
      return null;
    },
    "history.reinsert": ({ id }: { id: number }) => actionEntry(id).insertionMethod,
    ...settingsHandlers,
    ...modelsMock,
    ...providerHandlers,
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

  return { api: createHubApi(transport), controller, transport, micRunning };
}
