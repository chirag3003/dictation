/**
 * Home at the Hub API seam (the mock adapter): the history the user sees
 * and every action on it — grouping, search, copy, Insert again, the
 * single pending deletion with Undo, refreshing on focus without
 * committing it, and each explanatory state.
 */
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../app/App";
import { flushBeforeClose } from "../../app/lifecycle";
import { HubError, createHubApi, type HubTransport } from "../../hub/api";
import { createMockAdapter } from "../../hub/adapters/mock";
import { renderHub } from "../../test/render";

const main = () => within(screen.getByRole("main"));
const TOP_TEXT = "Let's move the design review to Thursday afternoon.";
const SECOND_TEXT = "Remember to renew the domain before the end of the month.";
const OLDEST_TEXT = "Thanks for the quick turnaround, the build looks good.";

/** A clipboard that accepts whatever is copied. */
function stubClipboard() {
  const writeText = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
  return writeText;
}

beforeEach(() => stubClipboard());
afterEach(() => vi.useRealTimers());

describe("history", () => {
  it("lists the entries grouped by day, newest day first", async () => {
    // A fixed clock, so the fixture's day labels are known exactly.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 11, 11, 15, 0));
    renderHub();
    await screen.findByText(TOP_TEXT);
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual(["Today", "Yesterday"]);
    const [today, yesterday] = screen.getAllByRole("heading", { level: 2 }).map((h) => h.nextElementSibling as HTMLElement);
    expect(within(today).getByText(TOP_TEXT)).toBeInTheDocument();
    expect(within(today).getByText(SECOND_TEXT)).toBeInTheDocument();
    expect(within(yesterday).getByText(OLDEST_TEXT)).toBeInTheDocument();
  });

  it("shows each entry's app, time and stages line when opened", async () => {
    const user = userEvent.setup();
    renderHub();
    await screen.findByText(TOP_TEXT);
    expect(main().getByText("Slack")).toBeInTheDocument();
    await user.click(main().getAllByRole("button", { name: "Details" })[0]);
    expect(main().getByText("Speech: Local · Cleanup: Local")).toBeInTheDocument();
    expect(main().getByText(/Parakeet TDT 0\.6B · 640 ms · paste · Style: Casual/)).toBeInTheDocument();
    expect(main().getByText(/^um let's move the design review/)).toBeInTheDocument();
    await user.click(main().getByRole("button", { name: "Hide details" }));
    expect(main().queryByText("Speech: Local · Cleanup: Local")).not.toBeInTheDocument();
  });

  it("searches as you type, querying only after the 150 ms debounce", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const list = vi.spyOn(api.history, "list");
    await screen.findByText(TOP_TEXT);
    await user.type(screen.getByRole("textbox", { name: "Search history" }), "domain");
    expect(screen.getByText(TOP_TEXT)).toBeInTheDocument(); // still the old list
    await waitFor(() => expect(screen.queryByText(TOP_TEXT)).not.toBeInTheDocument());
    expect(screen.getByText(SECOND_TEXT)).toBeInTheDocument();
    // The debounce: never a query for a half-typed word.
    const queried = list.mock.calls.map(([params]) => params.query);
    expect(queried.filter((q) => q !== "" && q !== "domain")).toEqual([]);
  });

  it("says what an empty search and an empty history mean", async () => {
    const user = userEvent.setup();
    renderHub();
    await screen.findByText(TOP_TEXT);
    await user.type(screen.getByRole("textbox", { name: "Search history" }), "zzz");
    expect(await main().findByText("Nothing matches")).toBeInTheDocument();
    expect(main().getByText("Try a different word.")).toBeInTheDocument();

    await user.clear(screen.getByRole("textbox", { name: "Search history" }));
    await main().findByText(TOP_TEXT);
    for (let i = 0; i < 3; i++) await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    expect(await main().findByText("No dictations yet")).toBeInTheDocument();
    expect(main().getByText("Hold your shortcut anywhere you can type, and speak.")).toBeInTheDocument();
  });
});

describe("copy", () => {
  it("puts the entry's text on the clipboard and toasts Copied", async () => {
    const user = userEvent.setup();
    const writeText = stubClipboard(); // after userEvent, which stubs the clipboard itself
    renderHub();
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: /^Copy$/ })[0]);
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(TOP_TEXT));
    expect(await screen.findByText("Copied")).toBeInTheDocument();
  });

  it("puts the transcript on the clipboard and toasts Copied what you said", async () => {
    const user = userEvent.setup();
    const writeText = stubClipboard();
    renderHub();
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Copy what you said" })[0]);
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("um let's move the design review to thursday afternoon"));
    expect(await screen.findByText("Copied what you said")).toBeInTheDocument();
  });
});

describe("insert again", () => {
  it("re-inserts through the engine", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const reinsert = vi.spyOn(api.history, "reinsert");
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Insert again" })[0]);
    await waitFor(() => expect(reinsert).toHaveBeenCalledWith({ id: 3 }));
    // On success Rust has hidden the Hub and quits it; there is no toast.
    expect(document.querySelector("[role='status']")?.textContent ?? "").toBe("");
  });

  it("comes back with a toast when it fails", async () => {
    const user = userEvent.setup();
    const mock = createMockAdapter();
    const failing: HubTransport = {
      ...mock.transport,
      call: (method, params) =>
        method === "history.reinsert"
          ? Promise.reject(new HubError("engine", "The window to insert into is gone."))
          : mock.transport.call(method, params),
    };
    render(<App runtime={{ api: createHubApi(failing), mock: mock.controller }} />);
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Insert again" })[0]);
    expect(await screen.findByText("The window to insert into is gone.")).toBeInTheDocument();
  });
});

describe("delete with undo", () => {
  it("hides the entry at once and Undo brings it back without committing", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const remove = vi.spyOn(api.history, "delete");
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    expect(screen.queryByText(TOP_TEXT)).not.toBeInTheDocument();
    expect(await screen.findByText("Deleted dictation")).toBeInTheDocument();
    expect(remove).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText(TOP_TEXT)).toBeInTheDocument();
    expect(remove).not.toHaveBeenCalled();
  });

  it("commits the pending deletion when another one starts, on leaving and on closing", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const remove = vi.spyOn(api.history, "delete");
    await screen.findByText(TOP_TEXT);

    // A second deletion commits the first at once: only one is pending.
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    await screen.findByText("Deleted dictation");
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    await waitFor(() => expect(remove).toHaveBeenCalledWith({ id: 3 }));
    expect(remove).toHaveBeenCalledTimes(1);

    // Leaving the screen commits the pending one.
    await user.click(screen.getByRole("button", { name: "Dictionary" }));
    await waitFor(() => expect(remove).toHaveBeenCalledWith({ id: 2 }));
    expect(remove).toHaveBeenCalledTimes(2);
  });

  it("commits a pending deletion when the Hub closes", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const remove = vi.spyOn(api.history, "delete");
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    await act(async () => {
      await flushBeforeClose();
    });
    await waitFor(() => expect(remove).toHaveBeenCalledWith({ id: 3 }));
  });
});

describe("delete with undo: the other commit triggers", () => {
  afterEach(() => vi.useRealTimers());

  it("commits when the 5 s window ends, and Undo is too late after that", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { api } = renderHub();
    const remove = vi.spyOn(api.history, "delete");
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    await screen.findByText("Deleted dictation");

    await act(async () => {
      vi.advanceTimersByTime(4900);
    });
    expect(remove).not.toHaveBeenCalled();
    await act(async () => {
      vi.advanceTimersByTime(200);
    });
    await waitFor(() => expect(remove).toHaveBeenCalledWith({ id: 3 }));
    expect(remove).toHaveBeenCalledTimes(1);
    expect(screen.queryByText(TOP_TEXT)).not.toBeInTheDocument();
  });

  it("does not bring a committed deletion back from a lingering Undo", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const remove = vi.spyOn(api.history, "delete");
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    const undoButton = await screen.findByRole("button", { name: "Undo" });
    await act(async () => {
      await flushBeforeClose();
    });
    await waitFor(() => expect(remove).toHaveBeenCalledTimes(1));
    fireEvent.click(undoButton);
    expect(screen.queryByText(TOP_TEXT)).not.toBeInTheDocument();
  });
});

describe("refresh on focus", () => {
  it("refetches the history without committing the pending deletion", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const list = vi.spyOn(api.history, "list");
    const summary = vi.spyOn(api.settings, "summary");
    const remove = vi.spyOn(api.history, "delete");
    await screen.findByText(TOP_TEXT);
    await user.click(main().getAllByRole("button", { name: "Delete" })[0]);
    await screen.findByText("Deleted dictation");
    const fetched = list.mock.calls.length;
    const summarized = summary.mock.calls.length;

    fireEvent(window, new Event("focus"));
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(fetched));
    expect(summary.mock.calls.length).toBe(summarized); // history is the only query
    expect(remove).not.toHaveBeenCalled(); // a refresh never commits
    expect(screen.queryByText(TOP_TEXT)).not.toBeInTheDocument(); // still hidden

    // Undo still works after the refresh.
    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText(TOP_TEXT)).toBeInTheDocument();
    expect(remove).not.toHaveBeenCalled();
  });

  it("does not refresh while an input has focus", async () => {
    const user = userEvent.setup();
    const { api } = renderHub();
    const list = vi.spyOn(api.history, "list");
    await screen.findByText(TOP_TEXT);
    await user.click(screen.getByRole("textbox", { name: "Search history" }));
    const fetched = list.mock.calls.length;
    fireEvent(window, new Event("focus"));
    await act(async () => {
      await new Promise((r) => setTimeout(r, 20));
    });
    expect(list.mock.calls.length).toBe(fetched);
  });
});

describe("states", () => {
  it.each([
    ["service-down", "Dictation isn't running", "The background service has stopped, so nothing can be dictated or shown here."],
    ["history-off", "History is off", "Turn it on in Settings › History & privacy to keep past dictations here."],
    ["loading", "Getting ready", "The speech model is loading. Your history will appear in a moment."],
  ] as const)("shows the %s state with the current wording", async (scenario, title, detail) => {
    renderHub(scenario);
    const m = within(await screen.findByRole("main"));
    expect(await m.findByText(title)).toBeInTheDocument();
    expect(m.getByText(detail)).toBeInTheDocument();
    expect(m.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("says the Hub's helper isn't running, apart from Dictation not running", async () => {
    renderHub("bridge-unavailable");
    const m = within(await screen.findByRole("main"));
    expect(await m.findByText("The Hub's helper isn't running")).toBeInTheDocument();
    expect(m.getByText("Restart the Hub to try again.")).toBeInTheDocument();
    expect(m.queryByText("Dictation isn't running")).not.toBeInTheDocument();
    expect(m.queryByText("Couldn't load history")).not.toBeInTheDocument();
  });

  it("reveals the systemctl hint behind Show details", async () => {
    const user = userEvent.setup();
    renderHub("service-down");
    const m = within(await screen.findByRole("main"));
    await m.findByText("Dictation isn't running");
    await user.click(m.getByRole("button", { name: "Show details" }));
    expect(m.getByText("systemctl --user start dictationd")).toBeInTheDocument();
    expect(m.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("hides the systemctl hint when its capability is off", async () => {
    renderHub("service-down-caps-off");
    const m = within(await screen.findByRole("main"));
    await m.findByText("Dictation isn't running");
    expect(m.queryByRole("button", { name: "Show details" })).not.toBeInTheDocument();
    expect(m.queryByRole("button", { name: "Insert again" })).not.toBeInTheDocument();
  });

  it("hides Insert again and Change shortcut when their capabilities are off", async () => {
    renderHub("capabilities-off");
    await screen.findByText(TOP_TEXT);
    expect(main().queryByRole("button", { name: "Insert again" })).not.toBeInTheDocument();
    expect(main().queryByRole("button", { name: "Change shortcut" })).not.toBeInTheDocument();
    expect(main().getAllByRole("button", { name: /^Copy$/ })).not.toHaveLength(0);
  });
});
