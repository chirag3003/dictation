/**
 * Pure state and formatting logic for the floating Overlay window on Windows
 * (ADR 0010), mirroring the GNOME Shell extension's overlay.js 1:1.
 */

export const WAVEFORM_BARS = 24;
export const LIVE_TEXT_MAX_CHARS = 160;
export const FLASH_DURATION_MS = 2500;

export type OverlayPhase = "idle" | "listening" | "finishing" | "inserting" | "paused";

export interface OverlayFlash {
  kind: "error" | "info";
  message: string;
}

export interface OverlayState {
  phase: OverlayPhase;
  bars: number[];
  liveText: string;
  styleName: string;
  cloudActive: boolean;
  flash: OverlayFlash | null;
}

export type OverlayEvent =
  | { type: "overlay.state"; state: string }
  | { type: "overlay.level"; rms: number }
  | { type: "overlay.liveText"; text: string }
  | { type: "overlay.style"; name: string }
  | { type: "overlay.cloud"; speech: string; cleanup: string }
  | { type: "overlay.error"; code: string; message: string }
  | { type: "overlay.finished"; id: number; text: string; insertionMethod: string };

export function initialOverlayState(): OverlayState {
  return {
    phase: "idle",
    bars: new Array<number>(WAVEFORM_BARS).fill(2),
    liveText: "",
    styleName: "",
    cloudActive: false,
    flash: null,
  };
}

/** Scales an RMS amplitude (0..1) into a 2..24 px bar height, matching overlay.js. */
export function scaleWaveformBar(rms: number): number {
  const clamped = Math.max(0, rms);
  const l = Math.min(1, Math.sqrt(clamped) * 2.2);
  return Math.max(2, Math.round(2 + l * 22));
}

/** Keeps the newest ~160 chars of Live text, breaking on a word boundary with leading ellipsis. */
export function liveTextTail(text: string, maxChars = LIVE_TEXT_MAX_CHARS): string {
  const trimmed = text.trim();
  if (trimmed.length <= maxChars) return trimmed;
  const slice = trimmed.slice(trimmed.length - maxChars);
  const sp = slice.indexOf(" ");
  const body = sp > 0 && sp < maxChars / 2 ? slice.slice(sp + 1) : slice;
  return `… ${body.trimStart()}`;
}

export function overlayStatusLabel(state: OverlayState): string {
  if (state.flash) return state.flash.message;
  switch (state.phase) {
    case "listening":
      return "Listening";
    case "finishing":
    case "inserting":
      return "Finishing…";
    default:
      return "";
  }
}

export function reduceOverlayEvent(state: OverlayState, event: OverlayEvent): OverlayState {
  switch (event.type) {
    case "overlay.state": {
      const next = (event.state || "idle") as OverlayPhase;
      if (next === "idle" || next === "paused") {
        return {
          ...state,
          phase: next,
          bars: new Array<number>(WAVEFORM_BARS).fill(2),
          liveText: "",
          styleName: "",
          cloudActive: false,
        };
      }
      if (next === "listening") {
        return {
          ...state,
          phase: "listening",
          liveText: "",
          flash: null,
        };
      }
      return { ...state, phase: next };
    }
    case "overlay.level": {
      if (state.phase !== "listening") return state;
      const nextBars = [...state.bars.slice(1), scaleWaveformBar(event.rms)];
      return { ...state, bars: nextBars };
    }
    case "overlay.liveText":
      return { ...state, liveText: liveTextTail(event.text) };
    case "overlay.style":
      return { ...state, styleName: event.name };
    case "overlay.cloud":
      return { ...state, cloudActive: Boolean(event.speech || event.cleanup) };
    case "overlay.error":
      return {
        ...state,
        flash: {
          kind: event.code === "info" ? "info" : "error",
          message: event.message,
        },
      };
    case "overlay.finished":
      return state;
  }
}

