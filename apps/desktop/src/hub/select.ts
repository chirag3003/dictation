/**
 * Picks the adapter at build time (`VITE_HUB_ADAPTER=mock|tauri`).
 *
 * The mock is reachable only when `import.meta.env.DEV` is true *and* the
 * variable says `mock`. Vite replaces both with literals, so in a production
 * build the branch, and with it the dynamic import of the mock and its
 * fixtures, is removed. A production build therefore always uses the Tauri
 * adapter and can never show mock data.
 */
import { createHubApi, type HubApi } from "./api";
import { createTauriTransport } from "./adapters/tauri";
import type { MockController } from "./adapters/mock";

export interface HubRuntime {
  api: HubApi;
  /** Present only on the mock adapter, in development. */
  mock?: MockController;
}

export async function createHubRuntime(): Promise<HubRuntime> {
  if (import.meta.env.DEV && import.meta.env.VITE_HUB_ADAPTER === "mock") {
    const { createMockAdapter } = await import("./adapters/mock");
    const { api, controller } = createMockAdapter();
    return { api, mock: controller };
  }
  return { api: createHubApi(createTauriTransport()) };
}
