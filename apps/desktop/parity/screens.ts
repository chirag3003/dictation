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

/** Same dialog in the new Hub, through its driver (see `showToast`). */
const showDialog = async (page: Page) => {
  await page.evaluate((d) => window.__parity?.confirm(d), DIALOG);
  await page.locator("dialog[open]").waitFor();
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
  // Home: the Dictation history, and the states that explain an empty one.
  home: {
    prepare: { legacy: nothing, next: nothing },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
  "home-empty-search": {
    prepare: { legacy: searchNothing, next: searchNothing },
    capture: { legacy: { target: "main" }, next: { target: "main" } },
  },
} satisfies Record<string, Screen>;

export type ScreenName = keyof typeof screens;

export function screen(name: ScreenName): Screen {
  return screens[name];
}
