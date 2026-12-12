import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderHub } from "../test/render";
import { SCENARIOS } from "../hub/adapters/mock/scenarios";
import { windowChrome } from "./chrome";

describe("window chrome", () => {
  it("is decided by the nativeWindowControls capability", () => {
    expect(windowChrome({ nativeWindowControls: true })).toBe("native");
    expect(windowChrome({ nativeWindowControls: false })).toBe("custom");
  });

  it.each(["platform-linux", "platform-windows"] as const)("%s shows the Hub's own buttons", async (name) => {
    renderHub(name);
    expect(await screen.findByRole("button", { name: "Minimize" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Maximize" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Close" })).toBeInTheDocument();
  });

  it("platform-macos hides the Hub's buttons but keeps a drag region", async () => {
    const { container } = renderHub("platform-macos");
    await screen.findByRole("navigation", { name: "Main" });
    await waitFor(() => expect(screen.queryByRole("button", { name: "Minimize" })).toBeNull());
    expect(screen.queryByRole("button", { name: "Maximize" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Close" })).toBeNull();
    expect(container.querySelector("[data-window-chrome='native'][data-tauri-drag-region]")).not.toBeNull();
  });

  it("the macOS and Windows presets turn the Linux-only features off", () => {
    for (const name of ["platform-macos", "platform-windows"] as const) {
      const c = SCENARIOS[name].capabilities;
      expect(c.gnomeExtension).toBe(false);
      expect(c.rightCtrl).toBe(false);
      expect(c.serviceStartHint).toBe(false);
    }
    expect(SCENARIOS["platform-linux"].capabilities.gnomeExtension).toBe(true);
  });
});
