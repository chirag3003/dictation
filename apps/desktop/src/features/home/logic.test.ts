/**
 * The Home screen's pure helpers, ported from the current Hub's
 * js/home.js (greeting, hotkey keys, grouping by day). The results must
 * match it exactly.
 */
import { describe, expect, it } from "vitest";
import type { HistoryEntry } from "../../hub/contract";
import { dayLabel } from "../../lib/hub-logic/logic";
import { greeting, groupByDay, hotkeyKeys, SEARCH_DEBOUNCE_MS } from "./logic";

const entry = (id: number, timeMs: number): HistoryEntry => ({
  id,
  timeMs,
  text: `text ${id}`,
  model: "Parakeet TDT 0.6B",
  latencyMs: 640,
  insertionMethod: "paste",
  targetApp: "Notes",
  transcript: `transcript ${id}`,
  style: "Default",
  speechCloud: "",
  cleanupCloud: "",
});

describe("greeting", () => {
  it("greets by the hour, exactly as the current Hub does", () => {
    expect(greeting(new Date(2026, 11, 11, 0))).toBe("Good morning");
    expect(greeting(new Date(2026, 11, 11, 9))).toBe("Good morning");
    expect(greeting(new Date(2026, 11, 11, 12))).toBe("Good afternoon");
    expect(greeting(new Date(2026, 11, 11, 17))).toBe("Good afternoon");
    expect(greeting(new Date(2026, 11, 11, 18))).toBe("Good evening");
    expect(greeting(new Date(2026, 11, 11, 23))).toBe("Good evening");
  });
});

describe("hotkeyKeys", () => {
  it("splits a GSettings accelerator into key caps", () => {
    expect(hotkeyKeys("<Super>z")).toEqual(["Super", "Z"]);
    expect(hotkeyKeys("<Control><Alt>d")).toEqual(["Control", "Alt", "D"]);
    expect(hotkeyKeys("<Control>space")).toEqual(["Control", "space"]);
  });

  it("falls back to the default shortcut when none is set", () => {
    expect(hotkeyKeys("")).toEqual(["Super", "Z"]);
    expect(hotkeyKeys("<Super>space")).toEqual(["Super", "space"]);
  });
});

describe("groupByDay", () => {
  const now = new Date(2026, 11, 11, 15, 0);
  const today = entry(3, new Date(2026, 11, 11, 14, 56).getTime());
  const alsoToday = entry(2, new Date(2026, 11, 11, 13, 25).getTime());
  const yesterday = entry(1, new Date(2026, 11, 10, 23, 0).getTime());

  it("groups entries under their day label, newest group first", () => {
    const groups = groupByDay([today, alsoToday, yesterday], now);
    expect(groups.map(([label]) => label)).toEqual([dayLabel(new Date(today.timeMs), now), dayLabel(new Date(yesterday.timeMs), now)]);
    expect(groups[0][1].map((e) => e.id)).toEqual([3, 2]);
    expect(groups[1][1].map((e) => e.id)).toEqual([1]);
  });

  it("keeps separate days separate and same days together", () => {
    expect(groupByDay([today, yesterday], now)).toHaveLength(2);
    expect(groupByDay([today, alsoToday], now)).toHaveLength(1);
    expect(groupByDay([], now)).toEqual([]);
  });
});

describe("search", () => {
  it("debounces search-as-you-type for 150 ms, like the current Hub", () => {
    expect(SEARCH_DEBOUNCE_MS).toBe(150);
  });
});
