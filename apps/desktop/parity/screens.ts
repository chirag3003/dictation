/**
 * The screen registry: for each part of the shell, how to bring each Hub into
 * the state to capture, and what to screenshot. Adding a screen means adding
 * one entry here; adding a scenario needs nothing but `scenarios.ts`.
 *
 * `legacy` is the current Wails Hub, unmodified; `next` is the new Hub. The
 * selectors are semantic hooks both markups already carry (ids, roles,
 * data attributes), so neither app needs test-only attributes.
 */
import type { Page } from "playwright";
import { DIALOG, TOAST_TEXT } from "./constants.ts";
export type HubName = "legacy" | "next";

const nothing = async () => {};

/** Copy the first Dictation in the history; the Hub toasts "Copied". */
const clickCopy = async (page: Page) => {
  await page.getByRole("button", { name: "Copy", exact: true }).first().click();
  await page.getByText(TOAST_TEXT, { exact: true }).waitFor();
};

/** Search for something that isn't there: the empty-search state. */
const searchNothing = async (page: Page) => {
  await page.getByRole("textbox", { name: "Search history" }).fill("zzz");
  await page.getByText("Nothing matches").waitFor();
};

/** Settings › Models › Delete opens the model-delete confirmation. */
const confirmModelDelete = async (page: Page) => {
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.getByRole("tab", { name: "Models" }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).first().click();
  await page.locator("dialog[open]").waitFor();
};

/**
 * Open the Dictionary screen. The mock scenario decides which state it is
 * in: the list (`ready`), the empty state (`dictionary-empty`) or the
 * error state (`dictionary-error`).
 */
const openDictionary = async (page: Page) => {
  await page.getByRole("button", { name: "Dictionary", exact: true }).click();
  await page.getByText(/Names, jargon and product terms|Couldn't load the dictionary/).first().waitFor();
};

/** Same dialog in the new Hub, through its driver (see `showToast`). */
const showDialog = async (page: Page) => {
  await page.evaluate((d) => window.__parity?.confirm(d), DIALOG);
  await page.locator("dialog[open]").waitFor();
};

/** Open the Styles screen in either Hub and wait for the Styles to load. */
const stylesReady = async (page: Page) => {
  await page.getByRole("button", { name: "Styles" }).click();
  await page.getByRole("button", { name: "Email ·" }).waitFor();
};

/** Mid-edit on a custom Style, with the autosave's "Saved" note showing. */
const stylesEdit = async (page: Page) => {
  await stylesReady(page);
  await page.getByRole("button", { name: "Standup" }).click();
  await page.getByLabel("Website or window title for Slack").fill("standup!");
  await page.getByText("Saved", { exact: true }).waitFor();
};

/** The same Style with its Customize section open. */
const stylesCustom = async (page: Page) => {
  await stylesReady(page);
  await page.getByRole("button", { name: "Standup" }).click();
  await page.getByRole("button", { name: /Customize/ }).click();
  await page.getByText("Examples").waitFor();
};

/** The empty Styles list: nothing to edit, just the add button. */
const stylesEmpty = async (page: Page) => {
  await page.getByRole("button", { name: "Styles" }).click();
  await page.getByRole("button", { name: "+ New Style" }).waitFor();
};

/**
 * First-run Setup, step by step. Both Hubs open on the welcome (the mock
 * scenario says Setup isn't done) and are walked with the same clicks:
 * the buttons carry the same wording in both.
 */
const setupWelcome = async (page: Page) => {
  await page.getByRole("heading", { name: /^Speak\./ }).waitFor();
};

/** The button that leaves a step: "Next", or "Continue anyway" when the
 *  step wasn't completed (the extension is still off). */
const onwards = (page: Page) => page.getByRole("button", { name: /^(Next|Continue anyway)$/ });

/** Walk to a step: 0 Microphone, 1 Speech model, 2 Desktop integration, 3 Try it. */
const setupStep = (stop: 0 | 1 | 2 | 3) => async (page: Page) => {
  await setupWelcome(page);
  await page.getByRole("button", { name: "Get started" }).click();
  await page.getByRole("heading", { name: "Check your microphone" }).waitFor();
  if (stop === 0) return;
  await onwards(page).click();
  await page.getByRole("heading", { name: /^(Download a speech model|Your speech model runs in the Cloud)$/ }).waitFor();
  if (stop === 1) return;
  await onwards(page).click();
  await page.getByRole("heading", { name: "Connect to your desktop" }).waitFor();
  if (stop === 2) return;
  await onwards(page).click();
  await page.getByRole("heading", { name: "Try it" }).waitFor();
};

/** The model step with the Cloud options open: a Provider to add, or the
 *  stage switches once there is one. */
const setupCloud = async (page: Page) => {
  await setupStep(1)(page);
  await page.getByRole("button", { name: "Use a cloud Provider" }).click();
  await page.getByRole("heading", { name: /^(Add a Provider|Choose where each stage runs)$/ }).waitFor();
};

/** Open Settings › `tab` (General, History & privacy or Advanced) in either Hub. */
const settingsTab = (tab: string) => async (page: Page) => {
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.getByRole("tab", { name: tab, exact: true }).click();
  // Each page's first row title is there once the settings have loaded.
  const first = ({ General: "Shortcut", "History & privacy": "Keep history", Advanced: "Tap or hold" } as Record<string, string>)[tab]!;
  await page.getByText(first, { exact: true }).first().waitFor();
};

interface Capture {
  /** CSS selector of the element to screenshot; absent means the window. */
  target?: string;
  /** Painted over with the theme's surface colour, so only layout is compared. */
  mask?: string;
  /**
   * Hide the screen content first, so an overlay widget sits on the plain
   * surface in both Hubs: the page behind it is not the thing being compared,
   * but it would bleed through the widget's rounded edges.
   */
  isolate?: boolean;
}

export interface Screen {
  prepare: Record<HubName, (page: Page) => Promise<void>>;
  capture: Record<HubName, Capture>;
}

export const screens = {
  sidebar: {
    prepare: { legacy: nothing, next: nothing },
    capture: { legacy: { target: "#side" }, next: { target: "nav" } },
  },
  "status-card": {
    prepare: { legacy: nothing, next: nothing },
    capture: { legacy: { target: "#status" }, next: { target: "[data-connection]" } },
  },
  "title-bar": {
    prepare: { legacy: nothing, next: nothing },
    capture: { legacy: { target: ".titlebar" }, next: { target: "div[data-tauri-drag-region]" } },
  },
  toast: {
    // Home's Copy button shows the toast in both Hubs, by itself now.
    prepare: { legacy: clickCopy, next: clickCopy },
    capture: {
      legacy: { target: "#toast", isolate: true },
      next: { target: "[role='status']", isolate: true },
    },
  },
  dialog: {
    prepare: { legacy: confirmModelDelete, next: showDialog },
    capture: {
      legacy: { target: "dialog", isolate: true },
      next: { target: "dialog", isolate: true },
    },
  },
  "setup-layout": {
    prepare: { legacy: nothing, next: nothing },
    capture: { legacy: { mask: "main" }, next: { mask: "main" } },
  },
  // First-run Setup, step by step (issue #49). The level meter is painted
  // over: it follows the microphone, which no two runs agree on.
  "setup-welcome": {
    prepare: { legacy: setupWelcome, next: setupWelcome },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "setup-mic": {
    prepare: { legacy: setupStep(0), next: setupStep(0) },
    capture: { legacy: { target: "main", mask: ".meter" }, next: { target: "main", mask: "[data-testid='meter']" } },
  },
  "setup-model": {
    prepare: { legacy: setupStep(1), next: setupStep(1) },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "setup-model-cloud": {
    prepare: { legacy: setupCloud, next: setupCloud },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "setup-integration": {
    prepare: { legacy: setupStep(2), next: setupStep(2) },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "setup-practice": {
    prepare: { legacy: setupStep(3), next: setupStep(3) },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  // The Personal dictionary: the list, the empty state and the error state
  // (the states parent spec #38 asks for), each captured in full.
  dictionary: {
    prepare: { legacy: openDictionary, next: openDictionary },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },

  // The Styles screen's four key states (parent spec): the list, a Style
  // being edited, Customize open, and the empty list. The window is
  // captured whole: the screen fills the content column.
  "styles-list": {
    prepare: { legacy: stylesReady, next: stylesReady },
    capture: { legacy: {}, next: {} },
  },
  "styles-editing": {
    prepare: { legacy: stylesEdit, next: stylesEdit },
    capture: { legacy: {}, next: {} },
  },
  "styles-custom-open": {
    prepare: { legacy: stylesCustom, next: stylesCustom },
    capture: { legacy: {}, next: {} },
  },
  "styles-empty": {
    prepare: { legacy: stylesEmpty, next: stylesEmpty },
    capture: { legacy: {}, next: {} },
  },
  // Home: the Dictation history, and the states that explain an empty one.
  home: {
    prepare: { legacy: nothing, next: nothing },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "home-empty-search": {
    prepare: { legacy: searchNothing, next: searchNothing },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  // Settings' three sub-pages of issue #46 (Writing, Models and Providers
  // come with their own tickets).
  "settings-general": {
    prepare: { legacy: settingsTab("General"), next: settingsTab("General") },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "settings-history": {
    prepare: { legacy: settingsTab("History & privacy"), next: settingsTab("History & privacy") },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "settings-advanced": {
    prepare: { legacy: settingsTab("Advanced"), next: settingsTab("Advanced") },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
} satisfies Record<string, Screen>;

export type ScreenName = keyof typeof screens;

export function screen(name: ScreenName): Screen {
  return screens[name];
}
