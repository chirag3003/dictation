/**
 * Undo: the shared provider behind every "delete with 5 seconds to undo"
 * (Dictionary words, Dictations). Deleting hides the item at once and shows
 * a toast with Undo; the deletion is committed when the Undo window ends.
 *
 *   const undo = useUndo();
 *   undo.defer(`Removed “${item}”`, { hide, restore, commit });
 *
 * At most one deletion is ever pending: `defer` commits the previous one
 * first. A pending deletion also commits when the user navigates away
 * (`useBeforeLeave`) and when the window closes (`onCloseRequested`).
 * Refreshing the screen never commits it. Ported from the current Hub's
 * `deferred`/`flushPending` in cmd/dictation-hub/frontend/js/ui.js.
 */
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  type ReactNode,
} from "react";
import { useBeforeLeave } from "../../app/navigation";
import { onCloseRequested } from "../../app/lifecycle";
import { UNDO_MS, useToast } from "./Toast";

export interface DeferredRemoval {
  /** Hide the item at once, before any call goes out. */
  hide(): void;
  /** Put the item back; runs when the user takes the toast's Undo. */
  restore(): void;
  /** Delete it for good; runs when the Undo window ends or is flushed. */
  commit(): void | Promise<void>;
}

export interface UndoApi {
  /** Hide now and offer Undo for 5 s, then commit. */
  defer(message: string, removal: DeferredRemoval): void;
  /** Commit the pending removal now; a no-op when nothing is pending. */
  flush(): Promise<void>;
}

const UndoContext = createContext<UndoApi | null>(null);

interface Pending {
  commit: () => void | Promise<void>;
  timer: ReturnType<typeof setTimeout>;
}

export function UndoProvider({ children }: { children: ReactNode }) {
  const toast = useToast();
  const pending = useRef<Pending | null>(null);

  const flush = useCallback(async () => {
    const p = pending.current;
    if (!p) return;
    pending.current = null;
    clearTimeout(p.timer);
    // A commit failure is the commit's own to report (it toasts); it must
    // not reject here, where navigation and close would see it.
    await Promise.resolve()
      .then(p.commit)
      .catch(() => {});
  }, []);

  const defer = useCallback<UndoApi["defer"]>(
    (message, { hide, restore, commit }) => {
      void flush();
      hide();
      const p: Pending = {
        commit,
        timer: setTimeout(() => {
          if (pending.current === p) pending.current = null;
          void Promise.resolve()
            .then(commit)
            .catch(() => {});
        }, UNDO_MS),
      };
      pending.current = p;
      toast.show(message, {
        undo: () => {
          // Only while this removal is still the pending one: once it has
          // been committed (flushed), a lingering toast must not resurrect it.
          if (pending.current !== p) return;
          clearTimeout(p.timer);
          pending.current = null;
          restore();
        },
      });
    },
    [flush, toast],
  );

  // Commit triggers: navigating away and closing the window. A refresh
  // (a query refetching) is not one and must leave the item recoverable.
  useBeforeLeave(flush);
  useEffect(() => onCloseRequested(flush), [flush]);

  const api = useMemo(() => ({ defer, flush }), [defer, flush]);
  return <UndoContext.Provider value={api}>{children}</UndoContext.Provider>;
}

export function useUndo(): UndoApi {
  const v = useContext(UndoContext);
  if (!v) throw new Error("useUndo outside UndoProvider");
  return v;
}
