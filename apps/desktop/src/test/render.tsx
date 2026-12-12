import { render } from "@testing-library/react";
import { App } from "../app/App";
import { createHubApi } from "../hub/api";
import { createMockAdapter, type ScenarioName } from "../hub/adapters/mock";

/**
 * Render the whole Hub on the mock adapter in a scenario. `overrides`
 * replaces individual methods — a test-only escape hatch for states the
 * mock has no scenario for, such as a call that never answers.
 */
export function renderHub(
  scenario: ScenarioName = "ready",
  overrides: Partial<Record<string, (...args: never[]) => unknown>> = {},
) {
  const mock = createMockAdapter(scenario);
  const api = Object.keys(overrides).length
    ? createHubApi({
        call: (method, params) =>
          method in overrides
            ? Promise.resolve((overrides[method] as (p: unknown) => unknown)(params))
            : mock.transport.call(method, params),
        subscribe: mock.transport.subscribe,
      })
    : mock.api;
  const runtime = { api, mock: mock.controller };
  const view = render(<App runtime={runtime} />);
  return { ...view, ...mock };
}

/** Stub `prefers-color-scheme`; returns a function that flips it and notifies. */
export function stubSystemTheme(dark: boolean) {
  let matches = dark;
  const listeners = new Set<() => void>();
  window.matchMedia = ((query: string) => ({
    get matches() {
      return matches;
    },
    media: query,
    addEventListener: (_: string, l: () => void) => listeners.add(l),
    removeEventListener: (_: string, l: () => void) => listeners.delete(l),
  })) as unknown as typeof window.matchMedia;
  return (next: boolean) => {
    matches = next;
    listeners.forEach((l) => l());
  };
}
