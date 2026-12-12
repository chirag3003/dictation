import { useEffect, useState, type ReactNode } from "react";
import { useHub } from "../hub/react";
import { NavigationProvider, type Route } from "./navigation";

/** How long to wait for SetupStatus before opening Home anyway: a hung
 *  sidecar must not leave a blank window. */
const SETUP_STATUS_TIMEOUT_MS = 2000;

/**
 * Launch routing: ask SetupStatus once. Setup if it isn't done, Home if it
 * is, and Home if the call fails or never answers, so the user is never
 * stuck on an error screen or a blank one.
 */
export function Launch({ children }: { children: ReactNode }) {
  const api = useHub();
  const [initial, setInitial] = useState<Route | null>(null);

  useEffect(() => {
    let live = true;
    const timeout = new Promise<Route>((resolve) =>
      setTimeout(() => resolve({ name: "home" }), SETUP_STATUS_TIMEOUT_MS),
    );
    Promise.race([
      api.setup
        .status()
        .then((s) => (s.done ? { name: "home" } : { name: "setup" }) as Route)
        .catch(() => ({ name: "home" }) as Route),
      timeout,
    ]).then((r) => live && setInitial(r));
    return () => {
      live = false;
    };
  }, [api]);

  if (!initial) return null;
  return <NavigationProvider initial={initial}>{children}</NavigationProvider>;
}
