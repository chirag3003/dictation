/**
 * The single pending deletion (ported from the current Hub's `deferred` and
 * `flushPending` in js/ui.js): a deletion is hidden at once and committed
 * after the Undo window, unless undone. At most one is ever pending; a new
 * deletion, leaving the screen or closing the Hub commits it, while
 * refreshing the history never does.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { UNDO_MS } from "../../components/ui/Toast";
import { createPendingDelete, type Deferred } from "./pendingDelete";

function makeDeferred(): Deferred & { hidden: number; restored: number; committed: number } {
  return {
    hidden: 0,
    restored: 0,
    committed: 0,
    hide() {
      this.hidden++;
    },
    restore() {
      this.restored++;
    },
    commit() {
      this.committed++;
    },
  };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("pending delete", () => {
  it("hides at once and commits when the Undo window closes", () => {
    const pending = createPendingDelete();
    const d = makeDeferred();
    pending.defer(d);
    expect(d.hidden).toBe(1);
    expect(d.committed).toBe(0);
    vi.advanceTimersByTime(UNDO_MS - 1);
    expect(d.committed).toBe(0);
    vi.advanceTimersByTime(1);
    expect(d.committed).toBe(1);
  });

  it("Undo restores and never commits", () => {
    const pending = createPendingDelete();
    const d = makeDeferred();
    const undo = pending.defer(d);
    undo();
    expect(d.restored).toBe(1);
    vi.advanceTimersByTime(UNDO_MS * 2);
    expect(d.committed).toBe(0);
  });

  it("a new deletion commits the previous one at once", () => {
    const pending = createPendingDelete();
    const a = makeDeferred();
    const b = makeDeferred();
    pending.defer(a);
    pending.defer(b);
    expect(a.committed).toBe(1);
    expect(b.hidden).toBe(1);
    expect(b.committed).toBe(0);
  });

  it("Undo after a newer deletion restores only the newer one", () => {
    const pending = createPendingDelete();
    const a = makeDeferred();
    const b = makeDeferred();
    pending.defer(a);
    const undoB = pending.defer(b);
    undoB();
    expect(a.restored).toBe(0);
    expect(b.restored).toBe(1);
    vi.advanceTimersByTime(UNDO_MS * 2);
    expect(b.committed).toBe(0);
  });

  it("flush commits at once, once", async () => {
    const pending = createPendingDelete();
    const d = makeDeferred();
    pending.defer(d);
    await pending.flush();
    expect(d.committed).toBe(1);
    await pending.flush();
    expect(d.committed).toBe(1);
    vi.advanceTimersByTime(UNDO_MS * 2);
    expect(d.committed).toBe(1);
  });

  it("flush is a no-op without a pending deletion", async () => {
    await expect(createPendingDelete().flush()).resolves.toBeUndefined();
  });

  it("flush settles even when the commit fails", async () => {
    const pending = createPendingDelete();
    pending.defer({ hide() {}, restore() {}, commit: () => Promise.reject(new Error("nope")) });
    await expect(pending.flush()).resolves.toBeUndefined();
  });

  it("Undo after flush does not resurrect the deletion", async () => {
    const pending = createPendingDelete();
    const d = makeDeferred();
    const undo = pending.defer(d);
    await pending.flush();
    undo();
    expect(d.restored).toBe(0);
  });
});
