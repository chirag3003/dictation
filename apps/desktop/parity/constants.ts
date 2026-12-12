/**
 * Shared wording and tuning for the visual parity harness.
 *
 * Toasts and dialogs are opened by real interactions in the current Hub, so
 * the harness must open the same ones in the new Hub with exactly the same
 * wording. Both spellings live here, once, next to the data the mock
 * fixtures hold (the model's name).
 */

/** The Hub window opens at 1100×740 (parent spec), so the shots do too. */
export const VIEWPORT = { width: 1100, height: 740 } as const;

export type Theme = "light" | "dark";

/**
 * The content column is masked over with the theme's surface colour in
 * layout shots: the screens themselves land in later tickets, so only the
 * shell is compared. The colours are `--surf` in tokens.css.
 */
export const SURFACE: Record<Theme, string> = {
  light: "#FBFBFC",
  dark: "#18181B",
};

/** The toast the current Hub shows when a Dictation's text is copied. */
export const TOAST_TEXT = "Copied";

/**
 * The clock both Hubs are frozen at. The history fixture holds times
 * relative to "now", and Home greets by the hour, so the two pages must
 * see one clock or their screenshots drift apart minute by minute.
 */
export const FIXED_NOW = new Date(2026, 11, 11, 15, 0).getTime();

/** The Speech model the mock fixtures describe (see the history fixture). */
export const MODEL_NAME = "Parakeet TDT 0.6B";

/** The wording `ask()` gets in the current Hub when deleting that model. */
export interface DialogFixture {
  title: string;
  body: string;
  okLabel: string;
  danger: boolean;
}

export const DIALOG: DialogFixture = {
  title: `Delete ${MODEL_NAME}?`,
  body: "It is removed from this computer. You can download it again later.",
  okLabel: "Delete",
  danger: true,
};

/** How far apart two screenshots may be and still count as the same look. */
export const DIFF = {
  /** pixelmatch's per-pixel colour tolerance (0 = exact, 1 = anything). */
  threshold: 0.1,
  /** Fraction of differing pixels tolerated across a whole screenshot. */
  maxDiffPixelRatio: 0.002,
};

/** What the harness exposes on `window` to drive the new Hub. */
export interface ParityDriver {
  toast(text: string): void;
  confirm(options: DialogFixture): void;
}

declare global {
  interface Window {
    __parity?: ParityDriver;
  }
}
