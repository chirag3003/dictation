import type { HistoryEntry, Summary } from "../../contract";

export const SUMMARY: Summary = { hotkey: "<Super>z", cleanupLLM: true };

const MIN = 60_000;

/** Dictation history, newest first, relative to `now` so day labels stay meaningful. */
export function historyFixture(now: number): HistoryEntry[] {
  const base = {
    model: "Parakeet TDT 0.6B",
    insertionMethod: "paste",
    speechCloud: "",
    cleanupCloud: "",
  };
  return [
    {
      ...base,
      id: 3,
      timeMs: now - 4 * MIN,
      text: "Let's move the design review to Thursday afternoon.",
      latencyMs: 640,
      targetApp: "Slack",
      transcript: "um let's move the design review to thursday afternoon",
      style: "Casual",
    },
    {
      ...base,
      id: 2,
      timeMs: now - 95 * MIN,
      text: "Remember to renew the domain before the end of the month.",
      latencyMs: 710,
      targetApp: "Notes",
      transcript: "remember to renew the domain before the end of the month",
      style: "Default",
    },
    {
      ...base,
      id: 1,
      timeMs: now - 26 * 60 * MIN,
      text: "Thanks for the quick turnaround, the build looks good.",
      latencyMs: 590,
      targetApp: "Gmail",
      transcript: "thanks for the quick turn around the build looks good",
      style: "Email",
    },
  ];
}
