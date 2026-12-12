/**
 * The single pending deletion (ported from the current Hub's `deferred`
 * and `flushPending` in js/ui.js): deleting hides the entry at once and
 * commits it when the Undo window closes, unless it is undone. At most one
 * deletion is ever pending: a new deletion, leaving the screen or closing
 * the Hub commits the previous one at once, while a refresh never does.
 */
import { UNDO_MS } from "../../components/ui/Toast";

export interface Deferred {
  /** Hide the item right away. */
  hide(): void;
  /** Bring the item back, as Undo. */
  restore(): void;
  /** Remove it for good; runs when the Undo window closes or on flush. */
  commit(): void | Promise<void>;
}

export interface PendingDelete {
  /**
   * Hide the item and commit it in UNDO_MS. Commits any pending deletion
   * first, so only one is ever pending. Returns the Undo action for the
   * toast; it restores only while this deletion is still the pending one.
   */
  defer(d: Deferred): () => void;
  /** Commit any pending deletion now. */
  flush(): Promise<void>;
}

/** Runs a commit the way the current Hub does: right away, never throwing. */
function run(d: Deferred): Promise<void> {
  try {
    return Promise.resolve(d.commit()).then(
      () => undefined,
      () => undefined,
    );
  } catch {
    return Promise.resolve();
  }
}

export function createPendingDelete(): PendingDelete {
  let pending: { d: Deferred; undo(): void; timer: ReturnType<typeof setTimeout> } | null = null;

  const flush = (): Promise<void> => {
    if (!pending) return Promise.resolve();
    const p = pending;
    pending = null;
    clearTimeout(p.timer);
    return run(p.d);
  };

  return {
    defer(d) {
      void flush();
      d.hide();
      const p = {
        d,
        timer: setTimeout(() => {
          if (pending === p) pending = null;
          run(d);
        }, UNDO_MS),
        undo: () => {
          clearTimeout(p.timer);
          if (pending === p) {
            pending = null;
            d.restore();
          }
        },
      };
      pending = p;
      return p.undo;
    },
    flush,
  };
}
