import { useQuery } from "@tanstack/react-query";
import { useHub } from "../../../hub/react";
import type { StageName } from "../../../hub/contract";

/** Settings › Providers: the presets and the Providers set up. */
export function useProvidersPage() {
  const api = useHub();
  return useQuery({ queryKey: ["providers", "page"], queryFn: () => api.providers.page() });
}

/** One stage's Local/Cloud switch. */
export function useStagePage(stage: StageName) {
  const api = useHub();
  return useQuery({
    queryKey: ["providers", "stage", stage],
    queryFn: () => api.providers.stagePage({ stage }),
  });
}

export const errText = (e: unknown) => String((e as Error)?.message || e);
