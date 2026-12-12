/**
 * Settings screen tests (General, History & privacy, Advanced) through the
 * Hub API seam: the whole app on the mock adapter. Every change saves on
 * the spot and shows the engine's reload note.
 */
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { HubTransport } from "../../hub/api";
import { renderHub } from "../../test/render";

function record(transport: HubTransport) {
  const calls: Array<[string, unknown]> = [];
  const call = transport.call.bind(transport);
  vi.spyOn(transport, "call").mockImplementation(async (method, params) => {
    calls.push([method, params]);
    return call(method, params);
  });
  return calls;
}
const of = (calls: Array<[string, unknown]>, method: string) =>
  calls.filter(([m]) => m === method).map(([, p]) => p);

async function openSettings(tab?: string) {
  await userEvent.click(await screen.findByRole("button", { name: "Settings" }));
  await screen.findByRole("heading", { level: 1, name: "Settings" });
  if (tab) await userEvent.click(screen.getByRole("tab", { name: tab }));
}

afterEach(() => vi.useRealTimers());

describe("Settings navigation", () => {
  it("has the six sub-pages of the current Hub, General first", async () => {
    renderHub("ready");
    await openSettings();
    const tabs = screen.getAllByRole("tab").map((t) => t.textContent);
    expect(tabs).toEqual(["General", "Writing", "Models", "Providers", "History & privacy", "Advanced"]);
    expect(screen.getByRole("tab", { name: "General" })).toHaveAttribute("aria-selected", "true");
    expect(await screen.findByText("Hold to talk. Tap once to go hands-free, tap again to stop.")).toBeInTheDocument();
  });
});

describe("General", () => {
  it("shows the current values", async () => {
    renderHub("ready");
    await openSettings();
    expect(await screen.findByRole("switch", { name: "Sounds" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("combobox", { name: "Microphone" })).toHaveValue("");
    expect(screen.getByText("Z")).toBeInTheDocument();
    expect(screen.getByText("Super")).toBeInTheDocument();
  });

  it("saves Sounds as soon as it changes", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings();
    await userEvent.click(await screen.findByRole("switch", { name: "Sounds" }));
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "sounds", value: "false" }]));
    expect(screen.getByRole("switch", { name: "Sounds" })).toHaveAttribute("aria-checked", "false");
  });

  it("shows the reload result: saved for later when the service is down", async () => {
    renderHub("service-down");
    await openSettings();
    await userEvent.click(await screen.findByRole("switch", { name: "Sounds" }));
    expect(await screen.findByText("Saved; it applies when the service starts")).toBeInTheDocument();
  });

  it("saves a microphone change and says it needs a restart", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings();
    await userEvent.selectOptions(await screen.findByRole("combobox", { name: "Microphone" }), "USB Microphone");
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "device", value: "USB Microphone" }]));
    expect(await screen.findByText(/the microphone changes after a restart/)).toBeInTheDocument();
  });

  it("switches the theme from the Appearance control", async () => {
    renderHub("ready");
    await openSettings();
    await userEvent.click(await screen.findByRole("button", { name: "Dark" }));
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(screen.getByRole("button", { name: "Dark" })).toHaveAttribute("aria-pressed", "true");
  });
});

describe("hotkey recorder", () => {
  const record_ = async () => userEvent.click(await screen.findByRole("button", { name: "Record new shortcut" }));

  it("records a key combination and saves it as a GTK accelerator", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings();
    await record_();
    expect(screen.getByRole("button", { name: "Press the new shortcut…" })).toHaveAttribute("aria-pressed", "true");
    fireEvent.keyDown(document, { key: "F", ctrlKey: true, altKey: true });
    await waitFor(() => expect(of(calls, "settings.setHotkey")).toEqual([{ accel: "<Control><Alt>f" }]));
    expect(await screen.findByText("Shortcut saved")).toBeInTheDocument();
    expect(await screen.findByText("Control")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Record new shortcut" })).toHaveAttribute("aria-pressed", "false");
  });

  it("asks for a modifier when there is none", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings();
    await record_();
    fireEvent.keyDown(document, { key: "k" });
    expect(await screen.findByRole("button", { name: "Add a modifier, e.g. Super…" })).toBeInTheDocument();
    expect(of(calls, "settings.setHotkey")).toHaveLength(0);
  });

  it("is cancelled by Escape", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings();
    await record_();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(await screen.findByRole("button", { name: "Record new shortcut" })).toHaveAttribute("aria-pressed", "false");
    expect(of(calls, "settings.setHotkey")).toHaveLength(0);
  });

  it("is hidden when the hotkey capability is off", async () => {
    renderHub("capabilities-off");
    await openSettings();
    await screen.findByRole("switch", { name: "Sounds" });
    expect(screen.queryByRole("button", { name: "Record new shortcut" })).not.toBeInTheDocument();
    expect(screen.queryByText("Shortcut")).not.toBeInTheDocument();
  });
});

describe("microphone test", () => {
  it("moves the meter from mic.level events and stops on Stop", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const { micRunning, controller } = renderHub("ready");
    await openSettings();
    const test = await screen.findByRole("button", { name: "Test" });
    expect(screen.getByTestId("meter")).toHaveAttribute("data-level", "0");
    await act(async () => {
      fireEvent.click(test);
    });
    expect(micRunning()).toBe(true);
    expect(screen.getByRole("button", { name: "Stop" })).toBeInTheDocument();
    await act(async () => {
      controller.emit({ type: "mic.level", level: 0.1 });
    });
    expect(screen.getByTestId("meter")).toHaveAttribute("data-level", "9"); // round(sqrt(0.1) * 2.5 * 12 bars)
    await act(async () => {
      vi.advanceTimersByTime(400);
    });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Stop" }));
    });
    expect(micRunning()).toBe(false);
    expect(screen.getByTestId("meter")).toHaveAttribute("data-level", "0");
    expect(screen.getByRole("button", { name: "Test" })).toBeInTheDocument();
  });

  it("stops when the user leaves the page", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const { micRunning } = renderHub("ready");
    await openSettings();
    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: "Test" }));
    });
    expect(micRunning()).toBe(true);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Dictionary" }));
    });
    await waitFor(() => expect(micRunning()).toBe(false));
  });

  it("stops when the window closes", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const { micRunning } = renderHub("ready");
    await openSettings();
    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: "Test" }));
    });
    expect(micRunning()).toBe(true);
    await act(async () => {
      window.dispatchEvent(new Event("pagehide"));
    });
    await waitFor(() => expect(micRunning()).toBe(false));
  });

  it("restarts on the new microphone when it changes mid-test", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings();
    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: "Test" }));
    });
    await act(async () => {
      fireEvent.change(screen.getByRole("combobox", { name: "Microphone" }), { target: { value: "USB Microphone" } });
    });
    await waitFor(() => expect(of(calls, "settings.startMicTest")).toEqual([{ device: "" }, { device: "USB Microphone" }]));
  });

  it("toasts when the microphone can't be opened and stays stopped", async () => {
    const { transport } = renderHub("ready");
    await openSettings();
    const call = transport.call.bind(transport);
    vi.spyOn(transport, "call").mockImplementation(async (m, p) => {
      if (m === "settings.startMicTest") throw new Error("no such device");
      return call(m, p);
    });
    await userEvent.click(await screen.findByRole("button", { name: "Test" }));
    expect(await screen.findByText("no such device")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Test" })).toBeInTheDocument();
  });
});

describe("History & privacy", () => {
  it("shows the current retention and saves a new one", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings("History & privacy");
    expect(await screen.findByRole("button", { name: "90 days" })).toHaveAttribute("aria-pressed", "true");
    expect(
      screen.getByText("Everything stays on this computer. Dictation makes no network calls except model downloads you start."),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "30 days" }));
    await waitFor(() =>
      expect(of(calls, "settings.set")).toEqual([
        { key: "history", value: "true" },
        { key: "history_days", value: "30" },
      ]),
    );
    expect(screen.getByRole("button", { name: "30 days" })).toHaveAttribute("aria-pressed", "true");
  });

  it("turns history off with Don't save", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings("History & privacy");
    await userEvent.click(await screen.findByRole("button", { name: "Don't save" }));
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "history", value: "false" }]));
  });
});

describe("Advanced", () => {
  it("saves the tap threshold when the slider is released", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings("Advanced");
    const slider = await screen.findByRole("slider", { name: "Tap threshold" });
    expect(slider).toHaveValue("250");
    fireEvent.change(slider, { target: { value: "400" } });
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "tap_threshold_ms", value: "400" }]));
    expect(screen.getByText("400 ms")).toBeInTheDocument();
  });

  it("saves the warm microphone time", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings("Advanced");
    fireEvent.change(await screen.findByRole("slider", { name: "Warm microphone time" }), { target: { value: "30" } });
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "warm_mic_seconds", value: "30" }]));
  });

  it("shows the diagnostics", async () => {
    renderHub("ready");
    await openSettings("Advanced");
    expect(await screen.findByText("Diagnostics")).toBeInTheDocument();
    expect(screen.getByText("ready")).toBeInTheDocument();
    expect(screen.getByText("<Super>z")).toBeInTheDocument();
  });

  it("reruns first-run setup from Diagnostics", async () => {
    renderHub("ready");
    await openSettings("Advanced");
    await userEvent.click(await screen.findByRole("button", { name: "Run again" }));
    expect(await screen.findByRole("heading", { level: 1 })).not.toHaveTextContent("Settings");
    expect(screen.queryByRole("tab", { name: "General" })).not.toBeInTheDocument();
  });
});

describe("Right Ctrl", () => {
  const toggle = () => screen.findByRole("switch", { name: "Hold Right Ctrl to talk" });

  it("shows its security warning before it can be turned on", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings("Advanced");
    await userEvent.click(await toggle());
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Turn on Right Ctrl mode?");
    expect(dialog).toHaveTextContent("any program you run can read every keystroke, including passwords");
    expect(of(calls, "settings.set")).toHaveLength(0);
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(of(calls, "settings.set")).toHaveLength(0);
    expect(await toggle()).toHaveAttribute("aria-checked", "false");
  });

  it("turns on once the warning is accepted", async () => {
    const { transport } = renderHub("ready");
    const calls = record(transport);
    await openSettings("Advanced");
    await userEvent.click(await toggle());
    await userEvent.click(await screen.findByRole("button", { name: "Turn on" }));
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "right_ctrl", value: "true" }]));
    expect(await toggle()).toHaveAttribute("aria-checked", "true");
  });

  it("turns off without a warning", async () => {
    const { transport, api } = renderHub("ready");
    await api.settings.set({ key: "right_ctrl", value: "true" });
    const calls = record(transport);
    await openSettings("Advanced");
    await userEvent.click(await toggle());
    await waitFor(() => expect(of(calls, "settings.set")).toEqual([{ key: "right_ctrl", value: "false" }]));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("is hidden when its capability is off", async () => {
    renderHub("capabilities-off");
    await openSettings("Advanced");
    await screen.findByRole("slider", { name: "Tap threshold" });
    expect(screen.queryByRole("switch", { name: "Hold Right Ctrl to talk" })).not.toBeInTheDocument();
  });
});

describe("failures", () => {
  it("shows an engine error as a toast and leaves the switch as it was", async () => {
    const { transport } = renderHub("ready");
    await openSettings();
    const call = transport.call.bind(transport);
    vi.spyOn(transport, "call").mockImplementation(async (m, p) => {
      if (m === "settings.set") throw new Error("config file is read-only");
      return call(m, p);
    });
    await userEvent.click(await screen.findByRole("switch", { name: "Sounds" }));
    expect(await screen.findByText("config file is read-only")).toBeInTheDocument();
    expect(screen.getByRole("switch", { name: "Sounds" })).toHaveAttribute("aria-checked", "true");
  });

  it("says when the settings can't be loaded", async () => {
    const { transport } = renderHub("ready");
    const call = transport.call.bind(transport);
    vi.spyOn(transport, "call").mockImplementation(async (m, p) => {
      if (m === "settings.get") throw new Error("config unreadable");
      return call(m, p);
    });
    await openSettings();
    expect(await screen.findByText("Couldn't load settings")).toBeInTheDocument();
  });
});
