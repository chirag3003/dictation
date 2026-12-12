/**
 * React bindings for the Hub API: a provider, query hooks, and the bridge
 * that turns pushed events into query invalidations. Components use these
 * hooks; they never touch an adapter.
 */
import { createContext, useContext, useEffect, type ReactNode } from "react";
import { useQuery, useQueryClient, keepPreviousData } from "@tanstack/react-query";
import type { HubApi } from "./api";
import type { Capabilities } from "./contract";
import type { MockController } from "./adapters/mock";
import { deriveConnection, type Connection } from "./connection";

interface HubValue {
  api: HubApi;
  mock?: MockController;
}
const HubContext = createContext<HubValue | null>(null);

export function HubProvider({ api, mock, children }: HubValue & { children: ReactNode }) {
  return (
    <HubContext.Provider value={{ api, mock }}>
      <EventBridge api={api} />
      {children}
    </HubContext.Provider>
  );
}

export function useHub(): HubApi {
  const v = useContext(HubContext);
  if (!v) throw new Error("useHub outside HubProvider");
  return v.api;
}

/** The mock's controller; undefined with the real adapter. */
export function useMockController(): MockController | undefined {
  return useContext(HubContext)?.mock;
}

/** Engine pushes become cache invalidations, so screens just re-render. */
function EventBridge({ api }: { api: HubApi }) {
  const qc = useQueryClient();
  useEffect(() => {
    const offs = [
      api.events.on("engine.status", () => void qc.invalidateQueries()),
      api.events.on("history.changed", () => void qc.invalidateQueries({ queryKey: ["history"] })),
      api.events.on("settings.changed", () => void qc.invalidateQueries({ queryKey: ["settings"] })),
    ];
    return () => offs.forEach((off) => off());
  }, [api, qc]);
  return null;
}

// ---- Queries ---------------------------------------------------------------

export function usePlatformInfo() {
  const api = useHub();
  return useQuery({ queryKey: ["platform", "info"], queryFn: () => api.platform.info() });
}

export function useSummary() {
  const api = useHub();
  return useQuery({ queryKey: ["settings", "summary"], queryFn: () => api.settings.summary() });
}

export function useHistory(query = "") {
  const api = useHub();
  // The previous results stay on screen while a search refetches, so
  // History never flickers (the current Hub behaves the same).
  return useQuery({
    queryKey: ["history", "list", query],
    queryFn: () => api.history.list({ query }),
    placeholderData: keepPreviousData,
  });
}

/** The Personal dictionary, in file order. */
export function useDictionary() {
  const api = useHub();
  return useQuery({ queryKey: ["dictionary", "list"], queryFn: () => api.dictionary.list() });
}

/** Every setting the Settings screen shows. */
export function useSettings() {
  const api = useHub();
  return useQuery({ queryKey: ["settings", "values"], queryFn: () => api.settings.get() });
}

/** The speech models (the Dictionary screen's hint reads the selected one). */
export function useModels() {
  const api = useHub();
  return useQuery({ queryKey: ["models", "list"], queryFn: () => api.models.list() });
}

const NONE: Capabilities = {
  hotkeyConfig: false,
  focusedAppDetection: false,
  formattedInsertion: false,
  insertAgain: false,
  gnomeExtension: false,
  rightCtrl: false,
  installedApps: false,
  serviceStartHint: false,
  nativeWindowControls: false,
};

/** What the engine supports. Everything is off until `platform.info` answers. */
export function useCapabilities(): Capabilities {
  return usePlatformInfo().data?.capabilities ?? NONE;
}

export function useConnection(): Connection {
  const info = usePlatformInfo();
  const page = useHistory("");
  return deriveConnection({
    info: info.data,
    infoError: info.error,
    page: page.data,
    pageError: page.error,
  });
}

/** The Cleanup models, smallest first. */
export function useCleanupModels() {
  const api = useHub();
  return useQuery({ queryKey: ["models", "cleanupList"], queryFn: () => api.models.cleanupList() });
}
