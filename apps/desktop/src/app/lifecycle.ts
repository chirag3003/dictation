/**
 * Window lifecycle. Later tickets register work that must finish before the
 * window closes (commit a pending Undo deletion, flush a Style autosave) with
 * `onCloseRequested`. The Tauri window's close-requested hook (see
 * `window.ts`) and the title bar's close button both run it first.
 */
type CloseHook = () => void | Promise<void>;
const hooks = new Set<CloseHook>();

export function onCloseRequested(hook: CloseHook): () => void {
  hooks.add(hook);
  return () => void hooks.delete(hook);
}

/** Run every registered hook; failures don't block closing. */
export async function flushBeforeClose(): Promise<void> {
  await Promise.allSettled([...hooks].map((h) => h()));
}
