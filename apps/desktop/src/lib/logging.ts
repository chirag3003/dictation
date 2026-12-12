/**
 * Frontend logging into the Hub's one rotating log file: the Rust log
 * plugin collects these with its own logs and the Go sidecar's stderr
 * (ADR 0008). Only the Tauri window sends anything; a plain browser is
 * left alone.
 */
import { error, warn } from "@tauri-apps/plugin-log";
import { isTauriWindow } from "../app/window";

/** Mirror console warnings and errors into the log file. */
export function installLogForwarding(): void {
  if (!isTauriWindow()) return;
  for (const [level, send] of [
    ["warn", warn],
    ["error", error],
  ] as const) {
    const original = console[level].bind(console);
    console[level] = (...args: unknown[]) => {
      original(...args);
      void send(args.map(String).join(" ")).catch(() => {});
    };
  }
}
