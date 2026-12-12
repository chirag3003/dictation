/**
 * The Tauri transport against a fake IPC layer: `invoke` and `listen` are
 * faked, so this covers the whole path the Rust `hub_call` command and the
 * `hub-event` channel speak, without a window.
 */
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createHubApi } from "../api";
import { createTauriTransport } from "./tauri";

const fakes = vi.hoisted(() => ({
  invoke: vi.fn<(cmd: string, args: unknown) => Promise<unknown>>(),
  listen: vi.fn<(name: string, handler: (event: { payload: unknown }) => void) => Promise<() => void>>(),
}));

vi.mock("@tauri-apps/api/core", () => ({ invoke: fakes.invoke }));
vi.mock("@tauri-apps/api/event", () => ({ listen: fakes.listen }));

const api = () => createHubApi(createTauriTransport());

beforeEach(() => {
  fakes.invoke.mockReset();
  fakes.listen.mockReset();
});

describe("hub_call", () => {
  it("sends the method and params and validates the result", async () => {
    fakes.invoke.mockResolvedValue({ hotkey: "<Super>z", cleanupLLM: true });
    await expect(api().settings.summary()).resolves.toEqual({ hotkey: "<Super>z", cleanupLLM: true });
    expect(fakes.invoke).toHaveBeenCalledWith("hub_call", {
      method: "settings.summary",
      params: undefined,
    });
  });

  it("sends the params object along", async () => {
    fakes.invoke.mockResolvedValue({ state: "ok", entries: [] });
    await api().history.list({ query: "domain" });
    expect(fakes.invoke).toHaveBeenCalledWith("hub_call", {
      method: "history.list",
      params: { query: "domain" },
    });
  });

  it("maps bridge-unavailable onto that HubError code", async () => {
    fakes.invoke.mockRejectedValue({
      code: "bridge-unavailable",
      message: "The Hub's helper isn't running.",
    });
    await expect(api().platform.info()).rejects.toMatchObject({ code: "bridge-unavailable" });
  });

  it("maps an engine error onto its user-presentable message", async () => {
    fakes.invoke.mockRejectedValue({ code: "engine", message: "config.toml is broken" });
    await expect(api().setup.status()).rejects.toMatchObject({
      code: "engine",
      message: "config.toml is broken",
    });
  });

  it("maps anything else onto an engine error", async () => {
    fakes.invoke.mockRejectedValue("boom");
    await expect(api().setup.status()).rejects.toMatchObject({ code: "engine" });
  });

  it("reports a result that fails its schema as invalid-response", async () => {
    fakes.invoke.mockResolvedValue({ done: "yes" });
    await expect(api().setup.status()).rejects.toMatchObject({ code: "invalid-response" });
  });

  it("rejects parameters that don't match their schema before the IPC hop", async () => {
    // @ts-expect-error query must be a string
    await expect(api().history.list({ query: 3 })).rejects.toMatchObject({ code: "invalid-request" });
    expect(fakes.invoke).not.toHaveBeenCalled();
  });
});

describe("hub-event", () => {
  it("forwards events to the matching subscriber", async () => {
    let push: ((event: { payload: unknown }) => void) | undefined;
    fakes.listen.mockImplementation((_name, handler) => {
      push = handler;
      return Promise.resolve(() => {});
    });
    const seen = vi.fn();
    api().events.on("engine.status", seen);
    await vi.waitFor(() => expect(push).toBeDefined());
    push!({ payload: { type: "engine.status", connection: "service-down" } });
    push!({ payload: { type: "history.changed" } }); // other type: dropped
    push!({ payload: { type: "nonsense" } }); // invalid: dropped
    expect(seen).toHaveBeenCalledOnce();
    expect(seen).toHaveBeenCalledWith({ type: "engine.status", connection: "service-down" });
  });

  it("unsubscribes through the unlisten function", async () => {
    const unlisten = vi.fn();
    fakes.listen.mockResolvedValue(unlisten);
    const off = api().events.on("history.changed", () => {});
    await vi.waitFor(() => expect(fakes.listen).toHaveBeenCalled());
    off();
    expect(unlisten).toHaveBeenCalledOnce();
  });

  it("unsubscribes even when cancelled before listen resolves", async () => {
    let resolve!: (u: () => void) => void;
    fakes.listen.mockReturnValue(new Promise<() => void>((r) => (resolve = r)));
    const off = api().events.on("history.changed", () => {});
    off();
    const unlisten = vi.fn();
    resolve(unlisten);
    await vi.waitFor(() => expect(unlisten).toHaveBeenCalledOnce());
  });
});
