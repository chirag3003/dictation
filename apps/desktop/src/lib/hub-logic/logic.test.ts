// Ported from packages/engine/cmd/dictation-hub/frontend/js/logic.test.js.
import { describe, expect, test } from "vitest";
import {
  accelerator,
  boostOf,
  cloudStageError,
  dayLabel,
  defaultProviderName,
  keepOf,
  keepSettings,
  modelFor,
  needsConsent,
  providerFormError,
  setupModelStep,
  stagesLine,
  strengthOf,
  structureFlags,
  structureOf,
} from "./logic";

describe("hub logic", () => {
  test("Recognition strength maps to boost and back", () => {
    expect(boostOf("normal")).toBe(0);
    expect(boostOf("strong")).toBe(3);
    expect(boostOf("strongest")).toBe(5);
    expect(strengthOf(0)).toBe("normal");
    expect(strengthOf(1.5)).toBe("normal");
    expect(strengthOf(2.6)).toBe("strong");
    expect(strengthOf(4.2)).toBe("strongest");
    expect(strengthOf(9)).toBe("strongest");
  });

  test("Structure is one choice over two flags", () => {
    expect(structureOf({ formatting: false, shortParagraphs: true })).toBe("none");
    expect(structureOf({ formatting: true, shortParagraphs: false })).toBe("paras");
    expect(structureOf({ formatting: true, shortParagraphs: true })).toBe("short");
    expect(structureFlags("none")).toEqual({ formatting: false, shortParagraphs: false });
    expect(structureFlags("short")).toEqual({ formatting: true, shortParagraphs: true });
  });

  test("accelerator builds a GTK accelerator from a key event", () => {
    expect(accelerator({ key: "z", metaKey: true })).toBe("<Super>z");
    expect(accelerator({ key: "D", ctrlKey: true, altKey: true })).toBe("<Control><Alt>d");
    expect(accelerator({ key: " ", ctrlKey: true })).toBe("<Control>space");
    expect(accelerator({ key: "F9" })).toBe("F9");
    expect(accelerator({ key: "Control", ctrlKey: true })).toBeNull(); // modifier alone
    expect(accelerator({ key: "a" })).toBeNull(); // a plain letter would eat typing
  });

  test("Keep history merges the on/off switch and the day count", () => {
    expect(keepOf({ history: false, historyDays: 30 })).toBe("off");
    expect(keepOf({ history: true, historyDays: 0 })).toBe("0");
    expect(keepOf({ history: true, historyDays: 30 })).toBe("30");
    expect(keepOf({ history: true, historyDays: 45 })).toBe("45");
    expect(keepSettings("off")).toEqual([["history", "false"]]);
    expect(keepSettings("7")).toEqual([
      ["history", "true"],
      ["history_days", "7"],
    ]);
  });

  test("dayLabel groups by calendar day", () => {
    const now = new Date(2026, 11, 11, 15, 0);
    expect(dayLabel(new Date(2026, 11, 11, 1, 0), now)).toBe("Today");
    expect(dayLabel(new Date(2026, 11, 10, 23, 0), now)).toBe("Yesterday");
    expect(dayLabel(new Date(2026, 11, 1, 9, 0), now)).toMatch(/1/);
  });

  test("a new Provider's name defaults to its preset, numbered when taken", () => {
    const groq = { id: "groq", name: "Groq" };
    expect(defaultProviderName(groq, [])).toBe("Groq");
    expect(defaultProviderName(groq, [{ name: "Groq" }])).toBe("Groq 2");
    expect(defaultProviderName(groq, [{ name: "Groq" }, { name: "Groq 2" }])).toBe("Groq 3");
    expect(defaultProviderName({ id: "custom", name: "Custom" }, [])).toBe("");
  });

  test("the add-Provider form needs a name, a key and, for Custom, an http(s) URL", () => {
    const openai = { id: "openai", needsUrl: false };
    const custom = { id: "custom", needsUrl: true };
    expect(providerFormError(openai, { name: "Work", key: "sk-1" })).toBeNull();
    expect(providerFormError(openai, { name: " ", key: "sk-1" })).toMatch(/name/);
    expect(providerFormError(openai, { name: "Work", key: "  " })).toMatch(/key/);
    expect(
      providerFormError(custom, { name: "Ollama", key: "x", url: "http://localhost:11434/v1" }),
    ).toBeNull();
    expect(providerFormError(custom, { name: "Ollama", key: "x", url: "localhost:11434" })).toMatch(/http/);
    expect(providerFormError(custom, { name: "Ollama", key: "x", url: "" })).toMatch(/URL/);
  });

  test("A Cloud stage needs a Provider and a model, typed or listed", () => {
    expect(cloudStageError({ provider: "", model: "m" })).toMatch(/Provider/);
    expect(cloudStageError({ provider: "p", model: "  " })).toMatch(/model/);
    expect(cloudStageError({ provider: "p", model: "typed-name" })).toBeNull();
  });

  test("Consent is asked once per Provider and stage", () => {
    const page = {
      provider: "a",
      model: "saved",
      providers: [
        { id: "a", consented: true, recommended: "rec-a" },
        { id: "b", consented: false, recommended: "" },
      ],
    };
    expect(needsConsent(page, "a")).toBe(false);
    expect(needsConsent(page, "b")).toBe(true);
    expect(modelFor(page, "a")).toBe("saved");
    expect(modelFor(page, "b")).toBe("");
  });

  test("setupModelStep: default path needs a downloaded speech model", () => {
    const plan = { speechCloud: false, cleanupCloud: false, speechDownload: true };
    expect(setupModelStep(plan, false)).toEqual({ showDownloads: true, canNext: false, cleanupDownload: false });
    expect(setupModelStep(plan, true)).toEqual({ showDownloads: true, canNext: true, cleanupDownload: false });
  });

  test("setupModelStep: Speech in the Cloud finishes without a download", () => {
    const plan = { speechCloud: true, cleanupCloud: true, speechDownload: false };
    expect(setupModelStep(plan, false)).toEqual({ showDownloads: false, canNext: true, cleanupDownload: false });
  });

  test("setupModelStep: only Cleanup in the Cloud still offers the speech download", () => {
    const plan = { speechCloud: false, cleanupCloud: true, speechDownload: true };
    expect(setupModelStep(plan, false)).toEqual({ showDownloads: true, canNext: false, cleanupDownload: false });
  });

  test("setupModelStep: Speech in the Cloud with Cleanup Local offers the Cleanup download", () => {
    const plan = { speechCloud: true, cleanupCloud: false, speechDownload: false };
    expect(setupModelStep(plan, false)).toEqual({ showDownloads: false, canNext: true, cleanupDownload: true });
  });

  test("stagesLine names each stage's Provider and model, Local when empty", () => {
    expect(stagesLine({ speechCloud: "P · m", cleanupCloud: "" })).toBe("Speech: P · m · Cleanup: Local");
    expect(stagesLine({})).toBe("Speech: Local · Cleanup: Local");
  });
});
