import { useEffect, useState, type ReactNode } from "react";
import { useHub } from "../hub/react";
import { NavigationProvider, type Route } from "./navigation";

/**
 * Launch routing: ask SetupStatus once. Setup if it isn't done, Home if it
 * is, and Home if the call fails, so the user is never stuck on an error.
 * Nothing renders until it answers.
 */
export function Launch({ children }: { children: ReactNode }) {
  const api = useHub();
  const [initial, setInitial] = useState<Route | null>(null);

  useEffect(() => {
    let live = true;
    api.setup
      .status()
      .then((s) => (s.done ? { name: "home" } : { name: "setup" }) as Route)
      .catch(() => ({ name: "home" }) as Route)
      .then((r) => live && setInitial(r));
    return () => {
      live = false;
    };
  }, [api]);

  if (!initial) return null;
  return <NavigationProvider initial={initial}>{children}</NavigationProvider>;
}
