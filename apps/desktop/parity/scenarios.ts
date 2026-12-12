/**
 * The parity scenarios: one entry per visual diff — screen, theme and mock
 * scenario. Adding a scenario is one line here and nothing else.
 */
import type { Theme } from "./constants.ts";
import type { ScenarioName } from "../src/hub/adapters/mock/scenarios.ts";
import type { ScreenName } from "./screens.ts";

export interface ParityScenario {
  /** Which part of the shell to prepare and capture. */
  screen: ScreenName;
  theme: Theme;
  /** The mock engine situation both Hubs are put in. */
  mock: ScenarioName;
}

export function scenarioId({ screen, theme, mock }: ParityScenario): string {
  return `${screen}-${mock}-${theme}`;
}

export const scenarios: ParityScenario[] = [
  { screen: "sidebar", theme: "light", mock: "ready" },
  { screen: "sidebar", theme: "dark", mock: "ready" },

  // The status card in each state the current Hub can show (the plain-word
  // states in the parent spec: ready, still loading, not running).
  { screen: "status-card", theme: "light", mock: "ready" },
  { screen: "status-card", theme: "dark", mock: "ready" },
  { screen: "status-card", theme: "light", mock: "loading" },
  { screen: "status-card", theme: "dark", mock: "loading" },
  { screen: "status-card", theme: "light", mock: "service-down" },
  { screen: "status-card", theme: "dark", mock: "service-down" },

  { screen: "title-bar", theme: "light", mock: "ready" },
  { screen: "title-bar", theme: "dark", mock: "ready" },

  { screen: "toast", theme: "light", mock: "ready" },
  { screen: "toast", theme: "dark", mock: "ready" },

  { screen: "dialog", theme: "light", mock: "ready" },
  { screen: "dialog", theme: "dark", mock: "ready" },

  // Setup fills the window with no sidebar (parent spec story 16).
  { screen: "setup-layout", theme: "light", mock: "first-run" },
  { screen: "setup-layout", theme: "dark", mock: "first-run" },

  // Every step of first-run Setup, in both themes (issue #49), in the
  // states the steps can be walked in: a fresh install with nothing
  // downloaded, a download under way, Speech already in the Cloud, the
  // Cloud options with and without a Provider, and an extension that
  // can't be enabled from here.
  { screen: "setup-welcome", theme: "light", mock: "first-run" },
  { screen: "setup-welcome", theme: "dark", mock: "first-run" },
  { screen: "setup-mic", theme: "light", mock: "first-run" },
  { screen: "setup-mic", theme: "dark", mock: "first-run" },
  { screen: "setup-model", theme: "light", mock: "first-run" },
  { screen: "setup-model", theme: "dark", mock: "first-run" },
  { screen: "setup-model", theme: "light", mock: "setup-downloading" },
  { screen: "setup-model", theme: "dark", mock: "setup-downloading" },
  { screen: "setup-model", theme: "light", mock: "setup-speech-cloud" },
  { screen: "setup-model", theme: "dark", mock: "setup-speech-cloud" },
  { screen: "setup-model-cloud", theme: "light", mock: "setup-no-providers" },
  { screen: "setup-model-cloud", theme: "dark", mock: "setup-no-providers" },
  { screen: "setup-model-cloud", theme: "light", mock: "setup-model-ready" },
  { screen: "setup-model-cloud", theme: "dark", mock: "setup-model-ready" },
  { screen: "setup-integration", theme: "light", mock: "setup-model-ready" },
  { screen: "setup-integration", theme: "dark", mock: "setup-model-ready" },
  { screen: "setup-integration", theme: "light", mock: "setup-extension-missing" },
  { screen: "setup-integration", theme: "dark", mock: "setup-extension-missing" },
  { screen: "setup-practice", theme: "light", mock: "setup-model-ready" },
  { screen: "setup-practice", theme: "dark", mock: "setup-model-ready" },

  // The Personal dictionary: its list, the empty state and the error state.
  { screen: "dictionary", theme: "light", mock: "ready" },
  { screen: "dictionary", theme: "dark", mock: "ready" },
  { screen: "dictionary", theme: "light", mock: "dictionary-empty" },
  { screen: "dictionary", theme: "dark", mock: "dictionary-empty" },
  { screen: "dictionary", theme: "light", mock: "dictionary-error" },
  { screen: "dictionary", theme: "dark", mock: "dictionary-error" },
  // The Styles screen: the list, a Style being edited, Customize open and
  // the empty list (issue #45).
  { screen: "styles-list", theme: "light", mock: "ready" },
  { screen: "styles-list", theme: "dark", mock: "ready" },
  { screen: "styles-editing", theme: "light", mock: "ready" },
  { screen: "styles-editing", theme: "dark", mock: "ready" },
  { screen: "styles-custom-open", theme: "light", mock: "ready" },
  { screen: "styles-custom-open", theme: "dark", mock: "ready" },
  { screen: "styles-empty", theme: "light", mock: "styles-empty" },
  { screen: "styles-empty", theme: "dark", mock: "styles-empty" },
  // Home: the populated history, an empty search, and every state that
  // explains an empty list (parent spec: service-down, history-off,
  // loading — the wording of the current Hub).
  { screen: "home", theme: "light", mock: "ready" },
  { screen: "home", theme: "dark", mock: "ready" },
  { screen: "home-empty-search", theme: "light", mock: "ready" },
  { screen: "home-empty-search", theme: "dark", mock: "ready" },
  { screen: "home", theme: "light", mock: "service-down" },
  { screen: "home", theme: "dark", mock: "service-down" },
  { screen: "home", theme: "light", mock: "history-off" },
  { screen: "home", theme: "dark", mock: "history-off" },
  { screen: "home", theme: "light", mock: "loading" },
  { screen: "home", theme: "dark", mock: "loading" },
  // Settings: General, History & privacy and Advanced (issue #46).
  { screen: "settings-general", theme: "light", mock: "ready" },
  { screen: "settings-general", theme: "dark", mock: "ready" },
  { screen: "settings-history", theme: "light", mock: "ready" },
  { screen: "settings-history", theme: "dark", mock: "ready" },
  { screen: "settings-advanced", theme: "light", mock: "ready" },
  { screen: "settings-advanced", theme: "dark", mock: "ready" },
];
