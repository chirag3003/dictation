import { describe, expect, it, vi } from "vitest";
import { HubError, createHubApi } from "./api";
import { HUB_API_VERSION } from "./contract";
import { createMockAdapter } from "./adapters/mock";
import { createTauriTransport } from "./adapters/tauri";

describe("platform.info", () => {
  it("reports version, apiVersion and capabilities", async () => {
    const { api } = createMockAdapter();
    const info = await api.platform.info();
    expect(info.apiVersion).toBe(HUB_API_VERSION);
    expect(info.capabilities.insertAgain).toBe(true);
  });

  it("reports every capability off in the capabilities-off scenario", async () => {
    const { api } = createMockAdapter("capabilities-off");
    const { capabilities } = await api.platform.info();
    expect(Object.values(capabilities).every((v) => v === false)).toBe(true);
  });
});

describe("scenarios", () => {
  it("first-run reports setup not done", async () => {
    const { api } = createMockAdapter("first-run");
    expect((await api.setup.status()).done).toBe(false);
  });

  it("setup-status-fails rejects setup.status only", async () => {
    const { api } = createMockAdapter("setup-status-fails");
    await expect(api.setup.status()).rejects.toBeInstanceOf(HubError);
    await expect(api.settings.summary()).resolves.toBeDefined();
  });

  it.each([
    ["service-down", "service-down"],
    ["loading", "loading"],
    ["ready", "ok"],
  ] as const)("history.list in %s is %s", async (scenario, state) => {
    const { api } = createMockAdapter(scenario);
    expect((await api.history.list({ query: "" })).state).toBe(state);
  });

  it("bridge-unavailable fails every call with that code", async () => {
    const { api } = createMockAdapter("bridge-unavailable");
    await expect(api.platform.info()).rejects.toMatchObject({ code: "bridge-unavailable" });
  });

  it("history.list filters by query", async () => {
    const { api } = createMockAdapter();
    const page = await api.history.list({ query: "domain" });
    expect(page.entries.map((e) => e.id)).toEqual([2]);
  });

  it("switching scenario pushes engine.status", () => {
    const { api, controller } = createMockAdapter();
    const seen = vi.fn();
    api.events.on("engine.status", seen);
    controller.setScenario("service-down");
    expect(seen).toHaveBeenCalledWith({ type: "engine.status", connection: "service-down" });
  });
});

describe("validation at the adapter boundary", () => {
  it("rejects a response that doesn't match its schema", async () => {
    const { transport } = createMockAdapter();
    const api = createHubApi({ ...transport, call: async () => ({ done: "yes" }) });
    await expect(api.setup.status()).rejects.toMatchObject({ code: "invalid-response" });
  });

  it("rejects parameters that don't match their schema", async () => {
    const { api } = createMockAdapter();
    // @ts-expect-error query must be a string
    await expect(api.history.list({ query: 3 })).rejects.toMatchObject({ code: "invalid-request" });
  });

  it("drops invalid events", () => {
    const { api, controller } = createMockAdapter();
    const seen = vi.fn();
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    api.events.on("engine.status", seen);
    controller.emit({ type: "engine.status", connection: "nonsense" } as never);
    expect(seen).not.toHaveBeenCalled();
    expect(warn).toHaveBeenCalled();
  });

  it("delivers only the subscribed event type and stops after unsubscribe", () => {
    const { api, controller } = createMockAdapter();
    const seen = vi.fn();
    const off = api.events.on("mic.level", seen);
    controller.emit({ type: "history.changed" });
    controller.emit({ type: "mic.level", level: 0.5 });
    off();
    controller.emit({ type: "mic.level", level: 0.9 });
    expect(seen).toHaveBeenCalledTimes(1);
  });
});

describe("tauri adapter stub", () => {
  it("reports bridge-unavailable", async () => {
    const api = createHubApi(createTauriTransport());
    await expect(api.platform.info()).rejects.toMatchObject({ code: "bridge-unavailable" });
  });
});
