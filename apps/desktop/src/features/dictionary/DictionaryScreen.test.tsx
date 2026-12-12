/**
 * Dictionary screen tests through the Hub API seam (the whole app on the
 * mock adapter): add, edit, strength, remove, Undo and every commit
 * trigger of the shared Undo provider.
 */
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { HubTransport } from "../../hub/api";
import { renderHub } from "../../test/render";

/** Record the calls that reach the engine through the transport. */
function record(transport: HubTransport) {
  const calls: Array<[string, unknown]> = [];
  const call = transport.call.bind(transport);
  vi.spyOn(transport, "call").mockImplementation(async (method, params) => {
    calls.push([method, params]);
    return call(method, params);
  });
  return calls;
}

const mutations = (calls: Array<[string, unknown]>, method: string) =>
  calls.filter(([m]) => m === method).map(([, params]) => params);

/** Open the Dictionary screen from Home. */
async function openDictionary() {
  await userEvent.click(await screen.findByRole("button", { name: "Dictionary" }));
  await screen.findByRole("heading", { level: 1, name: "Dictionary" });
}

afterEach(() => vi.useRealTimers());

describe("Dictionary screen", () => {
  it("lists the words, the count and their Recognition strength", async () => {
    renderHub("ready");
    await openDictionary();
    expect(screen.getByRole("heading", { name: "3 words" })).toBeInTheDocument();
    expect(screen.getByText("Kubernetes")).toBeInTheDocument();
    const strengths = (phrase: string) =>
      within(screen.getByRole("group", { name: `Recognition strength for ${phrase}` }));
    expect(strengths("Kubernetes").getByRole("button", { name: "Normal" })).toHaveAttribute("aria-pressed", "true");
    expect(strengths("Wails").getByRole("button", { name: "Strong" })).toHaveAttribute("aria-pressed", "true");
    expect(strengths("GNOME").getByRole("button", { name: "Strongest" })).toHaveAttribute("aria-pressed", "true");
  });

  it("names the speech model in the hint", async () => {
    renderHub("ready");
    await openDictionary();
    expect(
      screen.getByText("Your speech model, Nemotron Speech Streaming EN 0.6B (int8, 560 ms), uses these words."),
    ).toBeInTheDocument();
  });

  it("adds a word and toasts as the current Hub does", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.type(screen.getByRole("textbox", { name: "New word or phrase" }), "Podman{Enter}");
    expect(await screen.findByText("Podman")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Added “Podman”");
    expect(mutations(calls, "dictionary.add")).toEqual([{ phrase: "Podman", boost: 0 }]);
    expect(screen.getByRole("textbox", { name: "New word or phrase" })).toHaveValue("");
  });

  it("does nothing for an empty add", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();
    await user.click(screen.getByRole("button", { name: "Add" }));
    expect(mutations(calls, "dictionary.add")).toHaveLength(0);
  });

  it("changes a word's strength", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    const group = screen.getByRole("group", { name: "Recognition strength for Wails" });
    await user.click(within(group).getByRole("button", { name: "Strongest" }));
    expect(mutations(calls, "dictionary.edit")).toEqual([{ old: "Wails", phrase: "Wails", boost: 5 }]);
    await waitFor(() =>
      expect(within(group).getByRole("button", { name: "Strongest" })).toHaveAttribute("aria-pressed", "true"),
    );
  });

  it("edits a word to fix a typo", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Edit Wails" }));
    const input = screen.getByRole("textbox", { name: "Edit Wails" });
    await user.clear(input);
    await user.type(input, "Wails v3{Enter}");
    expect(await screen.findByText("Wails v3")).toBeInTheDocument();
    expect(mutations(calls, "dictionary.edit")).toEqual([{ old: "Wails", phrase: "Wails v3", boost: 3 }]);
  });

  it("hides a removed word at once and commits when the Undo window ends", async () => {
    vi.useFakeTimers();
    // userEvent's own waits fight fake timers here: tick and poll instead.
    const until = async (found: () => unknown) => {
      for (let i = 0; i < 50 && !found(); i++) {
        await act(async () => {
          await vi.advanceTimersByTimeAsync(1);
        });
      }
    };
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await until(() => screen.queryByRole("button", { name: "Dictionary" }));
    fireEvent.click(screen.getByRole("button", { name: "Dictionary" }));
    await until(() => screen.queryByRole("button", { name: "Remove Wails" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove Wails" }));

    expect(screen.queryByText("Wails")).not.toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Removed “Wails”");
    expect(mutations(calls, "dictionary.remove")).toHaveLength(0);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(mutations(calls, "dictionary.remove")).toEqual([{ phrase: "Wails" }]);
  });

  it("Undo restores the word and cancels the removal", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Remove Wails" }));
    expect(screen.queryByText("Wails")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Undo" }));

    expect(await screen.findByText("Wails")).toBeInTheDocument();
    await new Promise((r) => setTimeout(r, 10));
    expect(mutations(calls, "dictionary.remove")).toHaveLength(0);
  });

  it("a second removal commits the pending one", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Remove Wails" }));
    await user.click(screen.getByRole("button", { name: "Remove GNOME" }));
    await waitFor(() => expect(mutations(calls, "dictionary.remove")).toEqual([{ phrase: "Wails" }]));
    expect(screen.queryByText("GNOME")).not.toBeInTheDocument();
  });

  it("navigating away commits a pending removal", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Remove Wails" }));
    await user.click(screen.getByRole("button", { name: "Styles" }));
    await waitFor(() => expect(mutations(calls, "dictionary.remove")).toEqual([{ phrase: "Wails" }]));
  });

  it("closing the window commits a pending removal", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Remove Wails" }));
    await user.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(mutations(calls, "dictionary.remove")).toEqual([{ phrase: "Wails" }]));
  });

  it("refreshing never commits a pending removal", async () => {
    const user = userEvent.setup();
    const { transport, controller } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Remove Wails" }));
    // The engine pushing a status refreshes every query, as a focus would.
    act(() => controller.emit({ type: "engine.status", connection: "connected" }));
    await act(async () => {});

    expect(mutations(calls, "dictionary.remove")).toHaveLength(0);
    expect(screen.queryByText("Wails")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText("Wails")).toBeInTheDocument();
  });

  it("adding flushes a pending removal first", async () => {
    const user = userEvent.setup();
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openDictionary();

    await user.click(screen.getByRole("button", { name: "Remove Wails" }));
    await user.type(screen.getByRole("textbox", { name: "New word or phrase" }), "Wails{Enter}");
    await waitFor(() => expect(mutations(calls, "dictionary.remove")).toEqual([{ phrase: "Wails" }]));
    expect(mutations(calls, "dictionary.add")).toEqual([{ phrase: "Wails", boost: 0 }]);
  });

  it("shows the applied/reload result the engine reports", async () => {
    const user = userEvent.setup();
    const { transport, controller } = renderHub("ready");
    record(transport);
    await openDictionary();

    act(() => controller.setScenario("service-down"));
    await user.type(screen.getByRole("textbox", { name: "New word or phrase" }), "Podman{Enter}");
    expect(await screen.findByText("Saved; it applies when the service starts")).toBeInTheDocument();
    expect(screen.getByRole("status")).not.toHaveTextContent("Added “Podman”");
  });

  it("shows the empty state with the current wording", async () => {
    renderHub("dictionary-empty");
    await openDictionary();
    expect(screen.getByText("Your dictionary is empty")).toBeInTheDocument();
    expect(screen.getByText("Add names and terms the speech model gets wrong.")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /words?/ })).not.toBeInTheDocument();
  });

  it("shows the error state with the current wording", async () => {
    renderHub("dictionary-error");
    await userEvent.click(await screen.findByRole("button", { name: "Dictionary" }));
    expect(await screen.findByText("Couldn't load the dictionary")).toBeInTheDocument();
    expect(screen.getByText("The dictionary file couldn't be read.")).toBeInTheDocument();
  });
});
