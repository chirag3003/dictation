/**
 * Writing to the clipboard. In the Hub window this is the Tauri clipboard
 * plugin (it holds the clipboard after the Hub quits); in a plain browser
 * (the mock preview, visual parity) it is the webview's own clipboard.
 */
import { isTauriWindow } from "../../app/window";

export async function copyToClipboard(text: string): Promise<void> {
  if (isTauriWindow()) {
    const { writeText } = await import("@tauri-apps/plugin-clipboard-manager");
    await writeText(text);
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    return;
  } catch {
    // Fall through to the old synchronous copy, for webviews that refuse
    // the async clipboard API.
  }
  const area = document.createElement("textarea");
  area.value = text;
  document.body.append(area);
  area.select();
  const done = typeof document.execCommand === "function" && document.execCommand("copy");
  area.remove();
  if (!done) throw new Error("The clipboard is unavailable.");
}
