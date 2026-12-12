import { useSyncExternalStore } from "react";
import { App } from "../app/App";
import type { HubRuntime } from "../hub/select";
import { MockPanel } from "./MockPanel";

/**
 * The Hub with the mock's scenario panel. Remounts the app when the scenario
 * changes, so launch routing runs again (first run opens Setup, and so on).
 * Development only: imported behind the build-time guard in `main.tsx`.
 */
export function MockRoot({ runtime }: { runtime: HubRuntime }) {
  const controller = runtime.mock!;
  const scenario = useSyncExternalStore(
    (cb) => controller.subscribe(cb),
    () => controller.scenarioName(),
  );
  return <App key={scenario} runtime={runtime} devTools={<MockPanel controller={controller} />} />;
}
