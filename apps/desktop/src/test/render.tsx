import { render } from "@testing-library/react";
import { App } from "../app/App";
import { createMockAdapter, type ScenarioName } from "../hub/adapters/mock";

/** Render the whole Hub on the mock adapter in a scenario. */
export function renderHub(scenario: ScenarioName = "ready") {
  const mock = createMockAdapter(scenario);
  const runtime = { api: mock.api, mock: mock.controller };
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
