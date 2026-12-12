import { useQuery } from "@tanstack/react-query";
import { useHub } from "../../hub/react";

/** What Setup's model step still has to download. */
export function useSetupPlan() {
  const api = useHub();
  return useQuery({ queryKey: ["setup", "plan"], queryFn: () => api.setup.plan() });
}

/** Whether Setup is done, and the GNOME Shell extension's state. */
export function useSetupStatus() {
  const api = useHub();
  return useQuery({ queryKey: ["setup", "status"], queryFn: () => api.setup.status() });
}
