/**
 * The mock's Settings screen: live values the handlers change, and a mic
 * test that simulates a moving level meter by pushing `mic.level` events
 * every 80 ms, as the sidecar does.
 */
import { HubError } from "../../api";
import type { ChangeResult, ConnectionState, HubEvent, SettingsValues } from "../../contract";
import { APPLIED, SAVED_LATER } from "./fixtures";

/** How often the engine pushes the mic test's level. */
export const MIC_EVERY_MS = 80;

export function settingsFixture(): SettingsValues {
  return {
    device: "",
    devices: ["Built-in Audio", "USB Microphone"],
    devicesError: "",
    sounds: true,
    history: true,
    historyDays: 90,
    warmMicSeconds: 0,
    tapThresholdMs: 250,
    rightCtrl: false,
    liveTextInApp: false,
    hotkey: "<Super>z",
    hotkeyError: "",
    cleanupLLM: true,
    cleanupModel: "qwen3-4b",
    cleanupStatus: "ready",
  };
}

const bool = (v: string) => v === "true";
const int = (v: string) => {
  const n = Number.parseInt(v, 10);
  if (Number.isNaN(n)) throw new HubError("engine", `“${v}” is not a number`);
  return n;
};

/** The config keys the screen may change, and how each lands in the values. */
const SETTABLE: Record<string, (v: string) => Partial<SettingsValues>> = {
  device: (v) => ({ device: v }),
  sounds: (v) => ({ sounds: bool(v) }),
  history: (v) => ({ history: bool(v) }),
  history_days: (v) => ({ historyDays: int(v) }),
  warm_mic_seconds: (v) => ({ warmMicSeconds: int(v) }),
  tap_threshold_ms: (v) => ({ tapThresholdMs: int(v) }),
  right_ctrl: (v) => ({ rightCtrl: bool(v) }),
  live_text_in_app: (v) => ({ liveTextInApp: bool(v) }),
  cleanup_llm: (v) => ({ cleanupLLM: bool(v) }),
};

interface Deps {
  connection(): ConnectionState;
  emit(event: HubEvent): void;
}

export function createSettingsMock({ connection, emit }: Deps) {
  let values = settingsFixture();
  let level = 0;
  let timer: ReturnType<typeof setInterval> | undefined;
  let ticks = 0;

  const stop = () => {
    clearInterval(timer);
    timer = undefined;
    level = 0;
  };

  return {
    "settings.get": () => values,
    "settings.set": ({ key, value }: { key: string; value: string }): ChangeResult => {
      const change = SETTABLE[key];
      if (!change) throw new HubError("engine", `setting “${key}” cannot be changed here`);
      values = { ...values, ...change(value) };
      if (connection() === "service-down") return SAVED_LATER;
      if (key === "device") {
        return {
          applied: true,
          note: "Saved; the microphone changes after a restart: systemctl --user restart dictationd",
        };
      }
      return APPLIED;
    },
    "settings.setHotkey": ({ accel }: { accel: string }) => {
      if (!accel.trim()) throw new HubError("engine", "the hotkey can't be empty");
      values = { ...values, hotkey: accel.trim() };
      return null;
    },
    "settings.startMicTest": ({ device }: { device: string }) => {
      if (device && !values.devices.includes(device)) {
        throw new HubError("engine", `no microphone named “${device}”`);
      }
      stop();
      ticks = 0;
      timer = setInterval(() => {
        // A speech-like wobble between near silence and loud.
        level = Math.max(0, 0.04 + 0.035 * Math.sin(ticks / 3) + 0.03 * Math.sin(ticks / 1.3));
        ticks++;
        emit({ type: "mic.level", level });
      }, MIC_EVERY_MS);
      return null;
    },
    "settings.micLevel": () => level,
    "settings.stopMicTest": () => {
      stop();
      return null;
    },
    /** Whether a mic test is running, for tests. */
    micRunning: () => timer !== undefined,
  };
}
