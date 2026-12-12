import type { ChangeResult, DictEntry, HistoryEntry, SpeechModel, Summary } from "../../contract";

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

/** The Personal dictionary: one entry at each Recognition strength. */
export function dictionaryFixture(): DictEntry[] {
  return [
    { phrase: "Kubernetes", boost: 0 },
    { phrase: "Wails", boost: 3 },
    { phrase: "GNOME", boost: 5 },
  ];
}

/**
 * The speech models. "Parakeet TDT 0.6B" is downloaded but not the one in
 * use (see `MODEL_NAME` in parity/constants.ts, which deletes it in the
 * dialog scenario); Nemotron is the selected one the Dictionary screen's
 * hint names.
 */
export function modelsFixture(): SpeechModel[] {
  return [
    {
      id: "parakeet-tdt-0-6b",
      name: "Parakeet TDT 0.6B",
      size: 465_000_000,
      installed: true,
      streaming: true,
      selected: false,
      downloading: false,
      done: 0,
      total: 0,
      error: "",
    },
    {
      id: "nemotron-en-0.6b-560ms-int8",
      name: "Nemotron Speech Streaming EN 0.6B (int8, 560 ms)",
      size: 463_945_051,
      installed: true,
      streaming: true,
      selected: true,
      downloading: false,
      done: 0,
      total: 0,
      error: "",
    },
  ];
}

/** A change the running service applied at once. */
export const APPLIED: ChangeResult = { applied: true, note: "" };

/** A change saved while the service is down, as the engine words it. */
export const SAVED_LATER: ChangeResult = {
  applied: false,
  note: "Saved; it applies when the service starts",
};
