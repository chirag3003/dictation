import type {
  ChangeResult,
  DictEntry,
  HistoryEntry,
  InstalledApp,
  SpeechModel,
  StyleShape,
  StyleView,
  Summary,
} from "../../contract";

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
// ---- styles ----------------------------------------------------------------

/** The desktop Apps a Style's match picker offers, by name like the engine. */
export const INSTALLED_APPS: InstalledApp[] = [
  { id: "org.gnome.Nautilus", name: "Files", wmClass: "org.gnome.Nautilus" },
  { id: "firefox", name: "Firefox", wmClass: "firefox" },
  { id: "slack", name: "Slack", wmClass: "Slack" },
  { id: "thunderbird", name: "Thunderbird", wmClass: "thunderbird" },
  { id: "code", name: "Visual Studio Code", wmClass: "Code" },
];

/** The built-ins as Dictation ships them; Reset restores these. */
const SHIPPED: Record<string, StyleShape> = {
  email: {
    id: "email",
    name: "Email",
    matches: [
      { app: "thunderbird", title: "" },
      { app: "firefox", title: "Gmail" },
    ],
    instructions:
      "Email. Use complete sentences. When dictated, end the greeting with a comma and put a signature name below the closing. Separate greeting, body and closing with blank lines. Keep brief replies brief. Never supply a subject, greeting, pleasantries or signature.",
    examples: [
      {
        spoken: "Hi Lee I got your message I'll call tonight best Mia.",
        expected: "Hi Lee,\n\nI got your message. I'll call tonight.\n\nBest,\nMia",
      },
    ],
    formatting: true,
    mayRewrite: false,
    shortParagraphs: false,
  },
  default: {
    id: "default",
    name: "Default",
    matches: [],
    instructions: "",
    examples: [],
    formatting: true,
    mayRewrite: false,
    shortParagraphs: false,
  },
};

/** A Style as the Styles screen sees it, the way hub.Styles.List computes it. */
export function styleView(s: StyleShape): StyleView {
  const shipped = SHIPPED[s.id];
  const builtin = shipped !== undefined;
  return {
    ...s,
    matches: s.matches.map((m) => ({ ...m })),
    examples: s.examples.map((e) => ({ ...e })),
    builtin,
    modified: builtin && JSON.stringify(s) !== JSON.stringify(shipped),
    warnings: warningsFor(s),
  };
}

/** The soft warnings the engine shows past its limits (style.Warnings). */
function warningsFor(s: StyleShape): string[] {
  const w: string[] = [];
  if (s.instructions.trim().split(/\s+/).filter(Boolean).length > 150) {
    w.push("Long instructions slow Cleanup and can confuse small models; aim for under 150 words.");
  }
  if (s.examples.length > 4) {
    w.push("More than 4 examples slow Cleanup; keep the ones that matter most.");
  }
  return w;
}

/** What the mock engine has in styles.toml when it starts. */
export function stylesFixture(): StyleView[] {
  return [
    // A built-in the user has edited: the list shows "Email ·".
    styleView({
      ...SHIPPED.email,
      instructions: "Email. Short and polite; paragraphs for long replies.",
      examples: [{ spoken: "Hi Lee I got your message I'll call tonight best Mia.", expected: "Hi Lee,\n\nI got your message. I'll call tonight.\n\nBest,\nMia" }],
    }),
    styleView({
      id: "standup",
      name: "Standup",
      matches: [{ app: "slack", title: "standup" }],
      instructions: "Short sentences, one thought per line.",
      examples: [{ spoken: "um we shipped it", expected: "We shipped it." }],
      formatting: true,
      mayRewrite: true,
      shortParagraphs: true,
    }),
    styleView(SHIPPED.default),
  ];
}

/** The built-in Style id as the engine ships it, for Reset. */
export function shippedStyle(id: string): StyleView | null {
  const s = SHIPPED[id];
  return s ? styleView(s) : null;
}
