import { describe, expect, it } from "vitest";
import {
  WAVEFORM_BARS,
  initialOverlayState,
  liveTextTail,
  overlayStatusLabel,
  reduceOverlayEvent,
  scaleWaveformBar,
} from "./overlayLogic";

describe("overlayLogic", () => {
  it("scales RMS levels to 2..24 px bars and only shifts while listening", () => {
    expect(scaleWaveformBar(0)).toBe(2);
    expect(scaleWaveformBar(1)).toBe(24);

    let s = initialOverlayState();
    s = reduceOverlayEvent(s, { type: "overlay.level", rms: 0.5 });
    expect(s.bars).toHaveLength(WAVEFORM_BARS);
    expect(s.bars[WAVEFORM_BARS - 1]).toBe(2);

    s = reduceOverlayEvent(s, { type: "overlay.state", state: "listening" });
    s = reduceOverlayEvent(s, { type: "overlay.level", rms: 0.25 });
    expect(s.bars[WAVEFORM_BARS - 1]).toBeGreaterThan(2);
  });

  it("trims Live text to the last 160 chars on a word boundary", () => {
    const long = Array.from({ length: 40 }, (_, i) => `word${i}`).join(" ");
    const tail = liveTextTail(long);
    expect(tail.startsWith("… ")).toBe(true);
    expect(tail.length).toBeLessThanOrEqual(162);
    expect(tail.endsWith("word39")).toBe(true);
  });

  it("tracks Style, Cloud badge, finishing label, and error/info flash", () => {
    let s = initialOverlayState();
    s = reduceOverlayEvent(s, { type: "overlay.state", state: "listening" });
    s = reduceOverlayEvent(s, { type: "overlay.style", name: "Email" });
    s = reduceOverlayEvent(s, { type: "overlay.cloud", speech: "OpenAI", cleanup: "" });
    expect(overlayStatusLabel(s)).toBe("Listening");
    expect(s.styleName).toBe("Email");
    expect(s.cloudActive).toBe(true);

    s = reduceOverlayEvent(s, { type: "overlay.state", state: "finishing" });
    expect(overlayStatusLabel(s)).toBe("Finishing…");

    s = reduceOverlayEvent(s, {
      type: "overlay.error",
      code: "info",
      message: "Copied to clipboard — paste in elevated app",
    });
    expect(s.flash).toEqual({
      kind: "info",
      message: "Copied to clipboard — paste in elevated app",
    });
    expect(overlayStatusLabel(s)).toBe("Copied to clipboard — paste in elevated app");

    s = reduceOverlayEvent(s, { type: "overlay.state", state: "idle" });
    expect(s.styleName).toBe("");
    expect(s.cloudActive).toBe(false);
    expect(s.liveText).toBe("");
  });
});

