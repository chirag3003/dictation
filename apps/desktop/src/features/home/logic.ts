/**
 * Home's pure helpers, ported from the current Hub's js/home.js (the
 * greeting, the hotkey key caps and the day grouping of History). The
 * results must match it exactly.
 */
import type { HistoryEntry } from "../../hub/contract";
import { dayLabel } from "../../lib/hub-logic/logic";

/** How long search-as-you-type waits before querying, like the current Hub. */
export const SEARCH_DEBOUNCE_MS = 150;

// greeting is the heading of Home, by the hour of the day.
export function greeting(now: Date = new Date()): string {
  const h = now.getHours();
  return h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

// hotkeyKeys splits a GSettings accelerator such as `<Super>z` into the
// labels of its key caps ("Super", "Z"), defaulting to the fallback the
// current Hub shows when no shortcut is set.
export function hotkeyKeys(hotkey: string): string[] {
  return (hotkey || "<Super>z")
    .match(/<[^>]+>|[^<>]+$/g)
    ?.map((k) => k.replace(/[<>]/g, ""))
    .map((k) => (k.length === 1 ? k.toUpperCase() : k)) ?? [];
}

// groupByDay groups History entries under the label of the day they were
// dictated, newest group first, keeping the engine's order within a day.
export function groupByDay(entries: HistoryEntry[], now: Date = new Date()): [string, HistoryEntry[]][] {
  const groups = new Map<string, HistoryEntry[]>();
  for (const e of entries) {
    const label = dayLabel(new Date(e.timeMs), now);
    if (!groups.has(label)) groups.set(label, []);
    groups.get(label)!.push(e);
  }
  return [...groups];
}
