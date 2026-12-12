import { useCallback } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useHub } from "../../hub/react";
import { useToast } from "../../components/ui/Toast";
import { errText } from "./controls";

/**
 * Saves one setting by its config key the moment it changes, and shows the
 * reload result (the engine's note, e.g. "Saved; it applies when the
 * service starts"). Resolves to whether it was saved.
 */
export function useSave() {
  const api = useHub();
  const toast = useToast();
  const qc = useQueryClient();
  return useCallback(
    async (key: string, value: string | number | boolean): Promise<boolean> => {
      try {
        const r = await api.settings.set({ key, value: String(value) });
        if (r.note) toast.show(r.note);
        void qc.invalidateQueries({ queryKey: ["settings", "values"] });
        return true;
      } catch (e) {
        toast.show(errText(e));
        void qc.invalidateQueries({ queryKey: ["settings", "values"] });
        return false;
      }
    },
    [api, toast, qc],
  );
}
