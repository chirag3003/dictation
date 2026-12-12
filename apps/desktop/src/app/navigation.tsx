/**
 * Typed in-memory navigation (no router). The current route is a discriminated
 * union, so screens and `navigate()` calls are checked by the compiler.
 *
 * Screens that hold unsaved or pending work (Undo deletions, Style autosave)
 * register a `useBeforeLeave` hook; `navigate()` awaits them first, which is
 * how "commit on navigation" works in later tickets.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

export const SETTINGS_SECTIONS = [
  ["general", "General"],
  ["writing", "Writing"],
  ["models", "Models"],
  ["providers", "Providers"],
  ["history", "History & privacy"],
  ["advanced", "Advanced"],
] as const;
export type SettingsSection = (typeof SETTINGS_SECTIONS)[number][0];

export type Route =
  | { name: "home" }
  | { name: "dictionary" }
  | { name: "styles" }
  | { name: "settings"; section: SettingsSection }
  | { name: "setup" };

export type RouteName = Route["name"];

interface NavigationValue {
  route: Route;
  navigate(to: Route): void;
  /** Register work to finish before leaving the current screen. */
  addBeforeLeave(hook: () => void | Promise<void>): () => void;
}

const NavigationContext = createContext<NavigationValue | null>(null);

export function NavigationProvider({ initial, children }: { initial: Route; children: ReactNode }) {
  const [route, setRoute] = useState<Route>(initial);
  const hooks = useRef(new Set<() => void | Promise<void>>());

  const navigate = useCallback((to: Route) => {
    // Run hooks first; they may be async, so the route changes once they settle.
    void Promise.allSettled([...hooks.current].map((h) => h())).then(() => setRoute(to));
  }, []);

  const addBeforeLeave = useCallback((hook: () => void | Promise<void>) => {
    hooks.current.add(hook);
    return () => void hooks.current.delete(hook);
  }, []);

  const value = useMemo(() => ({ route, navigate, addBeforeLeave }), [route, navigate, addBeforeLeave]);
  return <NavigationContext.Provider value={value}>{children}</NavigationContext.Provider>;
}

export function useNavigation(): NavigationValue {
  const v = useContext(NavigationContext);
  if (!v) throw new Error("useNavigation outside NavigationProvider");
  return v;
}

/** Run `hook` before the user leaves the current screen. Keep it stable or not; the latest is used. */
export function useBeforeLeave(hook: () => void | Promise<void>) {
  const { addBeforeLeave } = useNavigation();
  const latest = useRef(hook);
  latest.current = hook;
  useEffect(() => addBeforeLeave(() => latest.current()), [addBeforeLeave]);
}
