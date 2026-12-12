import { act, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { createMockAdapter } from "../hub/adapters/mock";
import { MockRoot } from "./MockRoot";

describe("MockRoot", () => {
  it("re-runs launch routing when the scenario changes", async () => {
    const mock = createMockAdapter("ready");
    render(<MockRoot runtime={{ api: mock.api, mock: mock.controller }} />);
    expect(await screen.findByRole("heading", { level: 1, name: /Good/ })).toBeInTheDocument();
    act(() => mock.controller.setScenario("first-run"));
    expect(await screen.findByRole("heading", { level: 1, name: /Speak/ })).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Main" })).not.toBeInTheDocument();
  });
});
