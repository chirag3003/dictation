/**
 * Window controls. In the Tauri window these call the window API; in a plain
 * browser they do nothing, so the shell renders the same either way.
 */
import { flushBeforeClose } from "./lifecycle";

export const isTauriWindow = () => typeof window !== "undefined" && "__TAURI_INTERNALS__" in window;

async function current() {
  const { getCurrentWindow } = await import("@tauri-apps/api/window");
  return getCurrentWindow();
}

function isWindows(): boolean {
  return typeof navigator !== "undefined" && /Windows/i.test(navigator.userAgent);
}

export const windowControls = {
  async minimize() {
    if (isTauriWindow()) await (await current()).minimize();
  },
  async toggleMaximize() {
    if (isTauriWindow()) await (await current()).toggleMaximize();
  },
  async close() {
    await flushBeforeClose();
    if (!isTauriWindow()) return;
    const win = await current();
    if (isWindows()) {
      await win.hide();
    } else {
      await win.destroy();
    }
  },
};

/** Run the close hooks when the OS asks the window to close (Alt+F4 etc.). */
export async function installCloseRequestedHook(): Promise<void> {
  if (!isTauriWindow()) return;
  const win = await current();
  await win.onCloseRequested(async (event) => {
    event.preventDefault();
    await flushBeforeClose();
    if (isWindows()) {
      await win.hide();
    } else {
      await win.destroy();
    }
  });
}
