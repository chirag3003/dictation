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
];
