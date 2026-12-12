import { screen, within, waitFor, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { createMockAdapter } from "../hub/adapters/mock";
import { renderHub, stubSystemTheme } from "../test/render";
import { App } from "./App";
import { useTheme } from "./theme";

const nav = () => screen.queryByRole("navigation", { name: "Main" });
const status = () => within(nav()!).getByText(/./, { selector: "b" });

describe("launch routing", () => {
  it("opens Home when setup is done, with the sidebar", async () => {
    renderHub("ready");
    expect(await screen.findByRole("heading", { level: 1, name: /Good (morning|afternoon|evening)/ })).toBeInTheDocument();
    expect(nav()).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Home" })).toHaveAttribute("aria-current", "page");
  });

  it("opens Setup full width, with no sidebar, on first run", async () => {
    renderHub("first-run");
    expect(await screen.findByRole("heading", { level: 1, name: /Speak/ })).toBeInTheDocument();
    expect(nav()).not.toBeInTheDocument();
  });

  it("opens Home when SetupStatus fails", async () => {
    renderHub("setup-status-fails");
    expect(await screen.findByRole("heading", { level: 1, name: /Good/ })).toBeInTheDocument();
    expect(nav()).toBeInTheDocument();
  });
});

describe("navigation", () => {
  it("moves between the five screens and marks the current one", async () => {
    const user = userEvent.setup();
    renderHub("ready");
    await screen.findByRole("heading", { level: 1, name: /Good/ });

    for (const [label, heading] of [
      ["Dictionary", "Dictionary"],
      ["Styles", "Styles"],
      ["Settings", "Settings"],
      ["Home", /Good/],
    ] as const) {
      await user.click(screen.getByRole("button", { name: label }));
      expect(await screen.findByRole("heading", { level: 1, name: heading })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: label })).toHaveAttribute("aria-current", "page");
      expect(screen.getAllByRole("button", { current: "page" })).toHaveLength(1);
    }
  });
});

describe("theme", () => {
  it("follows the system by default and reacts to changes", async () => {
    const flip = stubSystemTheme(true);
    renderHub();
    await screen.findByRole("navigation", { name: "Main" });
    expect(document.documentElement.dataset.theme).toBe("dark");
    act(() => flip(false));
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("can be overridden and the choice persists", async () => {
    stubSystemTheme(false);
    const user = userEvent.setup();
    function Picker() {
      const t = useTheme();
      return <button onClick={() => t.setChoice("dark")}>Use dark</button>;
    }
    render(<App runtime={{ api: createMockAdapter().api }} devTools={<Picker />} />);
    await user.click(await screen.findByRole("button", { name: "Use dark" }));
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem("theme")).toBe("dark");
  });

  it("starts from a stored choice", async () => {
    stubSystemTheme(true);
    localStorage.setItem("theme", "light");
    renderHub();
    await screen.findByRole("navigation", { name: "Main" });
    expect(document.documentElement.dataset.theme).toBe("light");
  });
});

describe("status card", () => {
  it.each([
    ["ready", "Ready to dictate", /Smart cleanup · Super z/],
    ["loading", "Loading the model…", /Smart cleanup · Super z/],
    ["service-down", "Dictation isn't running", /Open Home for details\./],
    ["bridge-unavailable", "The Hub's helper isn't running", /Restart the Hub/],
    ["incompatible", "Hub and engine don't match", /Update Dictation/],
  ] as const)("%s", async (scenario, title, detail) => {
    renderHub(scenario);
    await screen.findByRole("navigation", { name: "Main" });
    await waitFor(() => expect(status()).toHaveTextContent(title));
    await waitFor(() => expect(nav()).toHaveTextContent(detail));
  });

  it("follows the engine when the service goes down and comes back", async () => {
    const { controller } = renderHub("ready");
    await waitFor(() => expect(status()).toHaveTextContent("Ready to dictate"));
    act(() => controller.setScenario("service-down"));
    await waitFor(() => expect(status()).toHaveTextContent("Dictation isn't running"));
    act(() => controller.setScenario("loading"));
    await waitFor(() => expect(status()).toHaveTextContent("Loading the model…"));
    act(() => controller.setScenario("ready"));
    await waitFor(() => expect(status()).toHaveTextContent("Ready to dictate"));
  });
});
