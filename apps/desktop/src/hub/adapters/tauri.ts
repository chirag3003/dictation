/**
 * The real transport (ADR 0008): one allow-listed `hub_call(method, params)`
 * command in front of the Go sidecar, and the `hub-event` channel the Rust
 * side pushes sidecar notifications on. Errors arrive as `{code, message}`,
 * where code is a `HubErrorCode`; anything else is an engine error.
 */
import { invoke } from "@tauri-apps/api/core";
import { listen, type UnlistenFn } from "@tauri-apps/api/event";
import { HubError, type HubErrorCode, type HubTransport } from "../api";

const CODES: readonly HubErrorCode[] = [
  "bridge-unavailable",
  "service-down",
  "incompatible",
  "invalid-response",
  "invalid-request",
  "engine",
];

/** The Hub's event channel in Rust (`EVENT_CHANNEL` in bridge.rs). */
const EVENT_CHANNEL = "hub-event";

/** Maps what Rust rejects with onto a HubError the UI knows. */
function toHubError(err: unknown): HubError {
  if (err instanceof HubError) return err;
  const { code, message } = (err ?? {}) as { code?: unknown; message?: unknown };
  if (typeof code === "string" && (CODES as readonly string[]).includes(code) && typeof message === "string") {
    return new HubError(code as HubErrorCode, message);
  }
  return new HubError("engine", typeof err === "string" ? err : JSON.stringify(err));
}

export function createTauriTransport(): HubTransport {
  return {
    async call(method, params) {
      try {
        return await invoke("hub_call", { method, params });
      } catch (err) {
        throw toHubError(err);
      }
    },
    subscribe(handler) {
      let unlisten: UnlistenFn | undefined;
      let cancelled = false;
      void listen(EVENT_CHANNEL, (event) => handler(event.payload)).then(
        (u) => {
          if (cancelled) u();
          else unlisten = u;
        },
        () => {},
      );
      return () => {
        cancelled = true;
        unlisten?.();
      };
    },
  };
}
