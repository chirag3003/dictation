/**
 * The real adapter. Rust exposes one allow-listed `hub_call(method, params)`
 * command and an event channel in front of the Go sidecar (ADR 0008). Until
 * that lands (issue #41) this stub reports `bridge-unavailable` for every
 * call, which the UI shows as "the Hub's helper isn't running".
 */
import { HubError, type HubTransport } from "../api";

export function createTauriTransport(): HubTransport {
  return {
    call() {
      return Promise.reject(
        new HubError("bridge-unavailable", "The Hub's helper isn't connected yet."),
      );
    },
    subscribe() {
      return () => {};
    },
  };
}
