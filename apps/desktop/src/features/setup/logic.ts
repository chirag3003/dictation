/**
 * First-run Setup's pure logic, ported from the current Hub's js/setup.js.
 * `setupModelStep` (what the model step shows) already lives in
 * lib/hub-logic, next to the rest of the ported Hub logic.
 */
import type { Capabilities } from "../../hub/contract";

/** One step of Setup: its id and the label in the progress list. */
export interface SetupStep {
  id: "mic" | "model" | "integration" | "practice";
  label: string;
}

/** Every step, in the order the current Hub walks them. */
export const ALL_STEPS: SetupStep[] = [
  { id: "mic", label: "Microphone" },
  { id: "model", label: "Speech model" },
  { id: "integration", label: "Desktop integration" },
  { id: "practice", label: "Try it" },
];

/**
 * The steps this engine has. Desktop integration enables the GNOME Shell
 * extension, so it is dropped where the engine has no such extension: the
 * Hub never offers a step that cannot work (parent spec story 58).
 */
export function stepsFor(capabilities: Capabilities): SetupStep[] {
  return ALL_STEPS.filter((s) => s.id !== "integration" || capabilities.gnomeExtension);
}

/**
 * How the practice step names the shortcut. This is the current Hub's own
 * formatting of a GTK accelerator, kept to the letter so the wording does
 * not change with the framework (parent spec story 2).
 */
export function shortcutText(hotkey: string): string {
  return hotkey ? hotkey.replace(/></g, "+").replace(/[<>]/g, "") : "your shortcut";
}
