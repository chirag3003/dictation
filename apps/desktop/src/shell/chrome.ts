import type { Capabilities } from "../hub/contract";

/** Who draws the window buttons: the OS ("native", macOS traffic lights on
 *  the left) or the Hub ("custom"). Decided by capability, never by OS name. */
export type WindowChrome = "native" | "custom";

export const windowChrome = (caps: Pick<Capabilities, "nativeWindowControls">): WindowChrome =>
  caps.nativeWindowControls ? "native" : "custom";
