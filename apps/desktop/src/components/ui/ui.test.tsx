import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DialogProvider, useConfirm } from "./Dialog";
import { TOAST_MS, ToastHost, ToastProvider, UNDO_MS, useToast } from "./Toast";

function ToastDemo({ onUndo }: { onUndo?: () => void }) {
  const toast = useToast();
  return (
    <>
      <button onClick={() => toast.show("Saved")}>plain</button>
      <button onClick={() => toast.show("Deleted", { undo: onUndo })}>undoable</button>
      <ToastHost />
    </>
  );
}

describe("Toast", () => {
  beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));
  afterEach(() => vi.useRealTimers());

  it("shows a note and hides it after a short time", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(<ToastProvider><ToastDemo /></ToastProvider>);
    await user.click(screen.getByText("plain"));
    expect(screen.getByRole("status")).toHaveTextContent("Saved");
    expect(screen.getByRole("status").className).toContain("show");
    act(() => void vi.advanceTimersByTime(TOAST_MS + 10));
    expect(screen.getByRole("status").className).not.toContain("show");
  });

  it("offers Undo for 5 seconds and runs it once", async () => {
    const undo = vi.fn();
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(<ToastProvider><ToastDemo onUndo={undo} /></ToastProvider>);
    await user.click(screen.getByText("undoable"));
    act(() => void vi.advanceTimersByTime(TOAST_MS + 10));
    expect(screen.getByRole("status").className).toContain("show");
    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(undo).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("status").className).not.toContain("show");
    expect(UNDO_MS).toBe(5000);
  });
});

function DialogDemo({ onResult }: { onResult: (ok: boolean) => void }) {
  const confirm = useConfirm();
  return (
    <button onClick={async () => onResult(await confirm({ title: "Delete it?", body: "This can't be undone.", okLabel: "Delete", danger: true }))}>
      ask
    </button>
  );
}

describe("Dialog", () => {
  it("resolves true on confirm", async () => {
    const result = vi.fn();
    const user = userEvent.setup();
    render(<DialogProvider><DialogDemo onResult={result} /></DialogProvider>);
    await user.click(screen.getByText("ask"));
    expect(screen.getByRole("heading", { name: "Delete it?", hidden: true })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Delete", hidden: true }));
    expect(result).toHaveBeenCalledWith(true);
  });

  it("resolves false on cancel", async () => {
    const result = vi.fn();
    const user = userEvent.setup();
    render(<DialogProvider><DialogDemo onResult={result} /></DialogProvider>);
    await user.click(screen.getByText("ask"));
    await user.click(screen.getByRole("button", { name: "Cancel", hidden: true }));
    expect(result).toHaveBeenCalledWith(false);
  });
});
