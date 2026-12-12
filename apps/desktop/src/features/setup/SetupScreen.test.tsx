/**
 * First-run Setup, through the Hub API seam (the whole Hub on the mock
 * adapter, which opens on Setup in the first-run scenarios): the step
 * flow, the mic meter, the model download, the Cloud option, the
 * extension step and its gating, and finishing.
 */
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "../../app/App";
import { renderHub } from "../../test/render";
import { DOWNLOAD_TICK_MS } from "../../hub/adapters/mock/models";
import { MIC_EVERY_MS } from "../../hub/adapters/mock/settings";
import type { ScenarioName } from "../../hub/adapters/mock";

const welcome = () => screen.findByRole("heading", { level: 1, name: /Speak\./ });
const heading = (name: RegExp | string) => screen.findByRole("heading", { level: 1, name });
const next = () => screen.getByRole("button", { name: "Next" });
/** The model step's row for a model id. */
const modelRow = (id: string) => document.querySelector<HTMLElement>(`[data-row="${id}"]`)!;

/** Open Setup and walk to the first step. */
async function start(user: ReturnType<typeof userEvent.setup>, scenario: ScenarioName = "first-run") {
  const view = renderHub(scenario);
  await welcome();
  await user.click(screen.getByRole("button", { name: "Get started" }));
  await heading("Check your microphone");
  return view;
}

/** Walk from the microphone step to the step after `label`. */
async function walkTo(user: ReturnType<typeof userEvent.setup>, label: RegExp | string) {
  for (let i = 0; i < 4; i++) {
    const done = screen.queryByRole("heading", { level: 1, name: label });
    if (done) return;
    const button = screen.queryByRole("button", { name: /Next|Continue anyway/ });
    if (!button) break;
    await user.click(button);
  }
  await heading(label);
}

afterEach(() => vi.useRealTimers());

describe("Setup", () => {
  it("opens on a welcome that lists the steps", async () => {
    renderHub("first-run");
    await welcome();
    expect(screen.getByText(/Dictation runs entirely on this computer/)).toBeInTheDocument();
    // The steps appear once the engine has said what it supports.
    await waitFor(() =>
      expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual([
        "1Microphone",
        "2Speech model",
        "3Desktop integration",
        "4Try it",
      ]),
    );
    // Setup fills the window: no sidebar (parent spec story 16).
    expect(screen.queryByRole("navigation", { name: "Main" })).not.toBeInTheDocument();
  });

  it("walks the four steps and comes back", async () => {
    const user = userEvent.setup();
    await start(user, "setup-model-ready");
    await user.click(next());
    await heading(/Download a speech model|speech model runs in the Cloud/);
    await user.click(next());
    await heading("Connect to your desktop");
    // The extension is still off, so the step offers to continue anyway.
    await user.click(screen.getByRole("button", { name: "Continue anyway" }));
    await heading("Try it");
    await user.click(screen.getByRole("button", { name: "Back" }));
    await heading("Connect to your desktop");
  });
});

describe("the microphone step", () => {
  it("opens the microphone and moves the meter", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const { micRunning } = await start(user);
    await waitFor(() => expect(micRunning()).toBe(true));

    const meter = () => screen.getByTestId("meter");
    expect(meter()).toHaveAttribute("data-level", "0");
    await act(async () => {
      vi.advanceTimersByTime(MIC_EVERY_MS * 3);
    });
    await waitFor(() => expect(Number(meter().dataset.level)).toBeGreaterThan(0));
  });

  it("switches microphone and restarts the test on the new one", async () => {
    const user = userEvent.setup();
    const { micRunning, transport } = await start(user);
    await waitFor(() => expect(micRunning()).toBe(true));
    const calls: unknown[] = [];
    const call = transport.call.bind(transport);
    vi.spyOn(transport, "call").mockImplementation(async (method, params) => {
      calls.push([method, params]);
      return call(method, params);
    });

    await user.selectOptions(screen.getByRole("combobox", { name: "Microphone" }), "USB Microphone");
    await waitFor(() =>
      expect(calls).toContainEqual(["settings.startMicTest", { device: "USB Microphone" }]),
    );
    expect(calls).toContainEqual(["settings.set", { key: "device", value: "USB Microphone" }]);
    expect(micRunning()).toBe(true);
  });

  it("releases the microphone when Setup is left", async () => {
    const user = userEvent.setup();
    const { micRunning } = await start(user);
    await waitFor(() => expect(micRunning()).toBe(true));
    await user.click(screen.getByRole("button", { name: "Skip setup" }));
    await screen.findByRole("heading", { level: 1, name: /Good/ });
    await waitFor(() => expect(micRunning()).toBe(false));
  });

  it("releases the microphone when the step is left", async () => {
    const user = userEvent.setup();
    const { micRunning } = await start(user);
    await waitFor(() => expect(micRunning()).toBe(true));
    await user.click(next());
    await heading(/Download a speech model/);
    await waitFor(() => expect(micRunning()).toBe(false));
  });
});

describe("the speech model step", () => {
  it("downloads the recommended model with live progress, then moves on", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    await start(user);
    await user.click(next());
    await heading("Download a speech model");
    // Nothing is downloaded on a fresh install, so Setup can't go on yet.
    expect(next()).toBeDisabled();

    await user.click(within(modelRow("nemotron-en-0.6b-560ms-int8")).getByRole("button", { name: "Download" }));
    await act(async () => {
      vi.advanceTimersByTime(DOWNLOAD_TICK_MS);
    });
    await waitFor(() =>
      expect(modelRow("nemotron-en-0.6b-560ms-int8")).toHaveTextContent(/\d+ MB \/ 464 MB/),
    );

    await act(async () => {
      vi.advanceTimersByTime(DOWNLOAD_TICK_MS * 4);
    });
    await waitFor(() => expect(screen.getByText("Ready")).toBeInTheDocument());
    await waitFor(() => expect(next()).toBeEnabled());
  });

  it("offers the Cloud instead, with the add-a-Provider form when there is none", async () => {
    const user = userEvent.setup();
    await start(user, "setup-no-providers");
    await user.click(next());
    await heading("Download a speech model");

    await user.click(screen.getByRole("button", { name: "Use a cloud Provider" }));
    expect(await screen.findByRole("heading", { name: "Add a Provider" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Provider preset" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Hide cloud options" }));
    expect(screen.queryByRole("heading", { name: "Add a Provider" })).not.toBeInTheDocument();
  });

  it("lets each stage be switched to the Cloud once a Provider is set up", async () => {
    const user = userEvent.setup();
    await start(user, "setup-model-ready");
    await user.click(next());
    await heading("Download a speech model");

    await user.click(screen.getByRole("button", { name: "Use a cloud Provider" }));
    expect(await screen.findByRole("heading", { name: "Choose where each stage runs" })).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Speech model location" })).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Cleanup model location" })).toBeInTheDocument();
  });

  it("has nothing to download, and opens the Cloud options, with Speech in the Cloud", async () => {
    const user = userEvent.setup();
    await start(user, "setup-speech-cloud");
    await user.click(next());
    await heading("Your speech model runs in the Cloud");
    expect(screen.getByText(/Speech goes to your Provider/)).toBeInTheDocument();
    // Cleanup still runs here, so its model may be downloaded now or later.
    expect(screen.getByText(/Cleanup stays on this computer/)).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Choose where each stage runs" })).toBeInTheDocument();
    // The step may be left: Speech needs no download.
    expect(next()).toBeEnabled();
  });
});

describe("the desktop integration step", () => {
  it("enables the extension and reports the result", async () => {
    const user = userEvent.setup();
    await start(user, "setup-model-ready");
    await walkTo(user, "Connect to your desktop");
    expect(screen.getByText("The Dictation extension is installed but turned off.")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Enable" }));
    expect(await screen.findByText("Enabled", { selector: "span" })).toBeInTheDocument();
    expect(next()).toBeInTheDocument();
  });

  it("explains an extension it can't enable and continues anyway", async () => {
    const user = userEvent.setup();
    await start(user, "setup-extension-missing");
    await walkTo(user, "Connect to your desktop");
    expect(
      screen.getByText("The Dictation GNOME Shell extension is not installed; reinstall the dictation package."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Check again" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Enable" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Continue anyway" }));
    await heading("Try it");
  });

  it("is left out where the engine has no GNOME extension", async () => {
    const user = userEvent.setup();
    await start(user, "setup-no-gnome");
    expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "1Microphone",
      "2Speech model",
      "3Try it",
    ]);
    await user.click(next());
    await heading(/Download a speech model|speech model runs in the Cloud/);
    await user.click(next());
    await heading("Try it");
    expect(screen.queryByText("Connect to your desktop")).not.toBeInTheDocument();
  });
});

describe("finishing", () => {
  it("names the shortcut, notes the practice Dictation and opens Home", async () => {
    const user = userEvent.setup();
    const { api } = await start(user, "setup-model-ready");
    await walkTo(user, "Try it");
    expect(screen.getByText(/hold Superz and say a sentence/)).toBeInTheDocument();

    const box = screen.getByRole("textbox", { name: "Practice dictation" });
    await user.type(box, "hello there");
    expect(await screen.findByText("It works. The shortcut and typing into apps are set up.")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Finish" }));
    await screen.findByRole("heading", { level: 1, name: /Good/ });
    // The next launch opens Home: the engine now says Setup is done.
    await expect(api.setup.status()).resolves.toMatchObject({ done: true });
  });

  it("opens Home again on the next launch", async () => {
    const user = userEvent.setup();
    const { unmount, api, controller } = await start(user);
    await user.click(screen.getByRole("button", { name: "Skip setup" }));
    await screen.findByRole("heading", { level: 1, name: /Good/ });
    await expect(api.setup.status()).resolves.toMatchObject({ done: true });

    // The same engine, a new Hub: it must not open Setup again.
    unmount();
    render(<App runtime={{ api, mock: controller }} />);
    expect(await screen.findByRole("navigation", { name: "Main" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 1, name: /Speak\./ })).not.toBeInTheDocument();
  });
});
