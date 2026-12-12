import { describe, expect, it } from "vitest";
import { ALL_CAPABILITIES, NO_CAPABILITIES } from "../../hub/adapters/mock/scenarios";
import { ALL_STEPS, shortcutText, stepsFor } from "./logic";

describe("stepsFor", () => {
  it("walks all four steps on a GNOME desktop", () => {
    expect(stepsFor(ALL_CAPABILITIES).map((s) => s.label)).toEqual([
      "Microphone",
      "Speech model",
      "Desktop integration",
      "Try it",
    ]);
  });

  it("drops Desktop integration without the GNOME extension", () => {
    expect(stepsFor(NO_CAPABILITIES).map((s) => s.id)).toEqual(["mic", "model", "practice"]);
    // Nothing else depends on a capability.
    expect(stepsFor({ ...NO_CAPABILITIES, gnomeExtension: true })).toEqual(ALL_STEPS);
  });
});

describe("shortcutText", () => {
  it("names the shortcut the way the current Hub does", () => {
    expect(shortcutText("<Super>z")).toBe("Superz");
    expect(shortcutText("<Ctrl><Alt>d")).toBe("Ctrl+Altd");
  });

  it("falls back when no shortcut is set", () => {
    expect(shortcutText("")).toBe("your shortcut");
  });
});
