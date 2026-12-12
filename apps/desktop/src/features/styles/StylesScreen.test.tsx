/**
 * The Styles screen at the Hub API seam (Vitest + the interactive mock):
 * what a user sees and does — editing with its autosave, the flushes, add,
 * delete, reset, and "Try it".
 */
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushBeforeClose } from "../../app/lifecycle";
import { createHubApi, type HubTransport } from "../../hub/api";
import type { StyleShape } from "../../hub/contract";
import { App } from "../../app/App";
import type { MockAdapter } from "../../hub/adapters/mock";
import { renderHub } from "../../test/render";

/** Go to the Styles screen and wait for its data. */
async function openStyles(scenario: Parameters<typeof renderHub>[0] = "ready") {
  const mock = renderHub(scenario);
  const user = userEvent.setup();
  await screen.findByRole("navigation", { name: "Main" });
  await user.click(screen.getByRole("button", { name: "Styles" }));
  await screen.findByRole("heading", { level: 1, name: "Styles" });
  return { user, ...mock };
}

/** The names of the Style cards, top to bottom (plus the add button). */
const cardNames = () => {
  const add = screen.getByRole("button", { name: "+ New Style" });
  return within(add.parentElement!).getAllByRole("button").map((b) => b.textContent ?? "");
};

/** Record every styles.save the screen makes. */
function trackSaves(mock: Pick<MockAdapter, "transport">): StyleShape[][] {
  const saves: StyleShape[][] = [];
  const call = mock.transport.call.bind(mock.transport);
  vi.spyOn(mock.transport, "call").mockImplementation(async (method, params) => {
    if (method === "styles.save") saves.push((params as { styles: StyleShape[] }).styles);
    return call(method, params);
  });
  return saves;
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("the Styles list and editor", () => {
  it("shows the Styles, the Apps each applies to, and their controls", async () => {
    await openStyles();
    expect(cardNames()).toEqual(["Email ·", "Standup", "Default", "+ New Style"]);
    expect(screen.getByLabelText("Style name")).toHaveValue("Email");
    expect(screen.getByText("Used in")).toBeInTheDocument();
    expect(screen.getByLabelText("Website or window title for Thunderbird")).toBeInTheDocument();
    expect(screen.getByLabelText("Website or window title for Firefox")).toHaveValue("Gmail");
    expect(screen.getByRole("button", { name: "Run through this Style" })).toBeInTheDocument();
    // Email is a modified built-in: resettable, not deletable.
    expect(screen.getByRole("button", { name: "Reset to original" })).toBeEnabled();
    expect(screen.queryByRole("button", { name: "Delete Style" })).not.toBeInTheDocument();
  });

  it("switches between Styles and shows a custom Style's Delete button", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));
    expect(screen.getByLabelText("Style name")).toHaveValue("Standup");
    expect(screen.getByLabelText("Website or window title for Slack")).toHaveValue("standup");
    expect(screen.getByRole("button", { name: "Delete Style" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Reset to original" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Default" }));
    expect(screen.getByText("Everywhere no other Style matches")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reset to original" })).toBeDisabled();
  });

  it("shows the structure and wording choices with their hints", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));
    expect(screen.getByText("A sentence or two per paragraph, as in a social post.")).toBeInTheDocument();
    expect(screen.getByText("May reword for clarity. Never adds anything you didn't say.")).toBeInTheDocument();

    await user.click(within(screen.getByRole("group", { name: "Structure" })).getByRole("button", { name: "None" }));
    expect(screen.getByText("Text stays as one block, the way you said it.")).toBeInTheDocument();
    await user.click(within(screen.getByRole("group", { name: "Wording" })).getByRole("button", { name: "Keep my words" }));
    expect(screen.getByText("Fixes grammar and punctuation, but keeps your phrasing.")).toBeInTheDocument();
  });

  it("opens Customize with the custom instructions and examples", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));
    expect(screen.queryByText("Instructions")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Customize/ }));
    expect(screen.getByText("Instructions")).toBeInTheDocument();
    expect(screen.getByText("Examples")).toBeInTheDocument();
    expect(screen.getByLabelText("You say")).toHaveValue("um we shipped it");
    expect(screen.getByLabelText("You get")).toHaveValue("We shipped it.");

    await user.click(screen.getByRole("button", { name: "Add example" }));
    expect(screen.getAllByLabelText("You say")).toHaveLength(2);
    await user.click(screen.getAllByRole("button", { name: "Remove example" })[0]);
    expect(screen.getAllByLabelText("You say")).toHaveLength(1);
  });

  it("assigns Apps from the installed apps and removes matches", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));

    await user.selectOptions(screen.getByLabelText("Add an app"), "code");
    expect(screen.getByLabelText("Website or window title for Visual Studio Code")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Remove Slack · standup" }));
    expect(screen.queryByLabelText("Website or window title for Slack")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Website or window title for Visual Studio Code")).toBeInTheDocument();
  });

  it("hides installed-app discovery when its capability is off", async () => {
    const { user } = await openStyles("capabilities-off");
    await user.click(screen.getByRole("button", { name: "Standup" }));
    expect(screen.queryByLabelText("Add an app")).not.toBeInTheDocument();
  });
});

describe("autosave", () => {
  // These drive the edits with fireEvent: user-event waits on timers the
  // fake clock would never fire.

  it("saves 600 ms after the last change and shows the saved note", async () => {
    const mock = await openStyles();
    const saves = trackSaves(mock);
    fireEvent.click(screen.getByRole("button", { name: "Standup" }));
    const name = screen.getByLabelText("Style name");

    vi.useFakeTimers();
    fireEvent.change(name, { target: { value: "a" } });
    expect(screen.getByText("Saving…")).toBeInTheDocument();

    // A second edit restarts the wait: nothing saves until 600 ms after it.
    act(() => vi.advanceTimersByTime(300));
    fireEvent.change(name, { target: { value: "ab" } });
    act(() => vi.advanceTimersByTime(599));
    expect(saves).toHaveLength(0);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(saves).toHaveLength(1);
    expect(saves[0].find((s) => s.id === "standup")?.name).toBe("ab");
    expect(screen.getByText("Saved")).toBeInTheDocument();
  });

  it("flushes a waiting save when the screen is left", async () => {
    const mock = await openStyles();
    const saves = trackSaves(mock);
    fireEvent.click(screen.getByRole("button", { name: "Standup" }));
    const name = screen.getByLabelText("Style name");

    vi.useFakeTimers();
    fireEvent.change(name, { target: { value: "Left" } });
    fireEvent.click(screen.getByRole("button", { name: "Home" }));
    await act(async () => {});

    expect(screen.getByRole("heading", { level: 1, name: /Good (morning|afternoon|evening)/ })).toBeInTheDocument();
    expect(saves).toHaveLength(1);
    expect(saves[0].find((s) => s.id === "standup")?.name).toBe("Left");
  });

  it("flushes a waiting save when the window closes", async () => {
    const mock = await openStyles();
    const saves = trackSaves(mock);
    fireEvent.click(screen.getByRole("button", { name: "Standup" }));
    const name = screen.getByLabelText("Style name");

    vi.useFakeTimers();
    fireEvent.change(name, { target: { value: "Closed" } });
    expect(saves).toHaveLength(0);

    await act(async () => {
      await flushBeforeClose();
    });
    expect(saves).toHaveLength(1);
    expect(saves[0].find((s) => s.id === "standup")?.name).toBe("Closed");
  });
});

describe("add, delete and reset", () => {
  it("adds a new, empty Style and opens its editor", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "+ New Style" }));

    expect(await screen.findByRole("button", { name: "New Style" })).toBeInTheDocument();
    expect(screen.getByLabelText("Style name")).toHaveValue("New Style");
    // The new Style is empty and its Customize section is open.
    expect(screen.getByRole("button", { name: /Customize/ })).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByLabelText("Add an app")).toBeInTheDocument();
    expect(screen.getByPlaceholderText("How text should read here, e.g. “Casual, no trailing period.”")).toHaveValue("");
    // Added before Default, the bottom of the list.
    const names = cardNames();
    expect(names.indexOf("New Style")).toBeLessThan(names.indexOf("Default"));
  });

  it("deletes a Style after its confirmation and says so", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));
    await user.click(screen.getByRole("button", { name: "Delete Style" }));

    expect(screen.getByText("Delete Standup?")).toBeInTheDocument();
    expect(screen.getByText("Apps it applied to will use the next matching Style.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Delete", hidden: true }));

    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Deleted"));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Standup" })).not.toBeInTheDocument());
  });

  it("keeps the Style when its deletion is cancelled", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));
    await user.click(screen.getByRole("button", { name: "Delete Style" }));
    await user.click(screen.getByRole("button", { name: "Cancel", hidden: true }));

    expect(screen.getByRole("button", { name: "Standup" })).toBeInTheDocument();
  });

  it("resets a built-in Style to its original after its confirmation", async () => {
    const { user } = await openStyles();
    expect(screen.getByRole("button", { name: "Email ·" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reset to original" }));

    expect(screen.getByText("Reset Email?")).toBeInTheDocument();
    expect(
      screen.getByText("Your changes to this Style will be replaced by the version Dictation ships with."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reset", hidden: true }));

    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Reset"));
    await waitFor(() => expect(screen.getByRole("button", { name: "Email" })).toBeInTheDocument());
  });
});

describe("Try it", () => {
  it("runs the Style on sample text and shows the result", async () => {
    const { user } = await openStyles();
    await user.click(screen.getByRole("button", { name: "Standup" }));
    await user.type(
      screen.getByPlaceholderText("Type something as if spoken: um so i think we should ship it on friday"),
      "um so i think we should ship it on friday",
    );
    await user.click(screen.getByRole("button", { name: "Run through this Style" }));

    expect(await screen.findByText("Um so i think we should ship it on friday.")).toBeInTheDocument();
  });

  it("says when the divergence guard kept the Basic cleanup text", async () => {
    // A transport whose Try is rejected: the guard's wording, end to end.
    const style = {
      id: "custom-1",
      name: "Standup",
      matches: [],
      instructions: "",
      examples: [],
      formatting: true,
      mayRewrite: true,
      shortParagraphs: false,
      builtin: false,
      modified: false,
      warnings: [],
    };
    const call: HubTransport["call"] = async (method) => {
      switch (method) {
        case "styles.try":
          return { text: "Kept text.", verdict: "rejected" };
        case "styles.list":
          return { styles: [style], active: true };
        case "setup.status":
          return { done: true, extension: { state: "unknown", message: "" } };
        case "settings.summary":
          return { hotkey: "<Super>z", cleanupLLM: true };
        case "history.list":
          return { state: "ok", entries: [] };
        default:
          return {
            version: "0.0.0-test",
            apiVersion: 1,
            capabilities: {
              hotkeyConfig: false,
              focusedAppDetection: false,
              formattedInsertion: false,
              insertAgain: false,
              gnomeExtension: false,
              rightCtrl: false,
              installedApps: false,
              serviceStartHint: false,
            },
          };
      }
    };
    const transport: HubTransport = { call, subscribe: () => () => {} };
    const user = userEvent.setup();
    render(<App runtime={{ api: createHubApi(transport) }} />);
    await user.click(await screen.findByRole("button", { name: "Styles" }));
    await user.click(await screen.findByRole("button", { name: "Standup" }));
    await user.click(screen.getByRole("button", { name: "Run through this Style" }));

    expect(await screen.findByText(/Kept the Basic cleanup text: the AI changed too much\./)).toBeInTheDocument();
  });
});

describe("empty and error states", () => {
  it("shows an empty Styles list with nothing to edit", async () => {
    await openStyles("styles-empty");
    expect(cardNames()).toEqual(["+ New Style"]);
    expect(screen.queryByLabelText("Style name")).not.toBeInTheDocument();
  });

  it("says what went wrong when Styles can't load", async () => {
    renderHub("bridge-unavailable");
    const user = userEvent.setup();
    await screen.findByRole("navigation", { name: "Main" });
    await user.click(screen.getByRole("button", { name: "Styles" }));

    expect(await screen.findByText("Couldn't load Styles")).toBeInTheDocument();
    expect(screen.getByText("The Hub's helper isn't running.")).toBeInTheDocument();
  });
});
