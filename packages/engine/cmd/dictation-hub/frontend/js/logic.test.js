// Run with: node --test cmd/dictation-hub/frontend/js/
import { test } from "node:test";
import assert from "node:assert/strict";
import { strengthOf, boostOf, structureOf, structureFlags, accelerator, keepOf, keepSettings, dayLabel, defaultProviderName, providerFormError, cloudStageError, needsConsent, modelFor, stagesLine } from "./logic.js";

test("Recognition strength maps to boost and back", () => {
  assert.equal(boostOf("normal"), 0);
  assert.equal(boostOf("strong"), 3);
  assert.equal(boostOf("strongest"), 5);
  assert.equal(strengthOf(0), "normal");
  assert.equal(strengthOf(1.5), "normal");
  assert.equal(strengthOf(2.6), "strong");
  assert.equal(strengthOf(4.2), "strongest");
  assert.equal(strengthOf(9), "strongest");
});

test("Structure is one choice over two flags", () => {
  assert.equal(structureOf({ formatting: false, shortParagraphs: true }), "none");
  assert.equal(structureOf({ formatting: true, shortParagraphs: false }), "paras");
  assert.equal(structureOf({ formatting: true, shortParagraphs: true }), "short");
  assert.deepEqual(structureFlags("none"), { formatting: false, shortParagraphs: false });
  assert.deepEqual(structureFlags("short"), { formatting: true, shortParagraphs: true });
});

test("accelerator builds a GTK accelerator from a key event", () => {
  assert.equal(accelerator({ key: "z", metaKey: true }), "<Super>z");
  assert.equal(accelerator({ key: "D", ctrlKey: true, altKey: true }), "<Control><Alt>d");
  assert.equal(accelerator({ key: " ", ctrlKey: true }), "<Control>space");
  assert.equal(accelerator({ key: "F9" }), "F9");
  assert.equal(accelerator({ key: "Control", ctrlKey: true }), null); // modifier alone
  assert.equal(accelerator({ key: "a" }), null); // a plain letter would eat typing
});

test("Keep history merges the on/off switch and the day count", () => {
  assert.equal(keepOf({ history: false, historyDays: 30 }), "off");
  assert.equal(keepOf({ history: true, historyDays: 0 }), "0");
  assert.equal(keepOf({ history: true, historyDays: 30 }), "30");
  assert.equal(keepOf({ history: true, historyDays: 45 }), "45");
  assert.deepEqual(keepSettings("off"), [["history", "false"]]);
  assert.deepEqual(keepSettings("7"), [["history", "true"], ["history_days", "7"]]);
});

test("dayLabel groups by calendar day", () => {
  const now = new Date(2026, 11, 11, 15, 0);
  assert.equal(dayLabel(new Date(2026, 11, 11, 1, 0), now), "Today");
  assert.equal(dayLabel(new Date(2026, 11, 10, 23, 0), now), "Yesterday");
  assert.match(dayLabel(new Date(2026, 11, 1, 9, 0), now), /1/);
});

test("a new Provider's name defaults to its preset, numbered when taken", () => {
  const groq = { id: "groq", name: "Groq" };
  assert.equal(defaultProviderName(groq, []), "Groq");
  assert.equal(defaultProviderName(groq, [{ name: "Groq" }]), "Groq 2");
  assert.equal(defaultProviderName(groq, [{ name: "Groq" }, { name: "Groq 2" }]), "Groq 3");
  assert.equal(defaultProviderName({ id: "custom", name: "Custom" }, []), "");
});

test("the add-Provider form needs a name, a key and, for Custom, an http(s) URL", () => {
  const openai = { id: "openai", needsUrl: false }, custom = { id: "custom", needsUrl: true };
  assert.equal(providerFormError(openai, { name: "Work", key: "sk-1" }), null);
  assert.match(providerFormError(openai, { name: " ", key: "sk-1" }), /name/);
  assert.match(providerFormError(openai, { name: "Work", key: "  " }), /key/);
  assert.equal(providerFormError(custom, { name: "Ollama", key: "x", url: "http://localhost:11434/v1" }), null);
  assert.match(providerFormError(custom, { name: "Ollama", key: "x", url: "localhost:11434" }), /http/);
  assert.match(providerFormError(custom, { name: "Ollama", key: "x", url: "" }), /URL/);
});

test("A Cloud stage needs a Provider and a model, typed or listed", () => {
  assert.match(cloudStageError({ provider: "", model: "m" }), /Provider/);
  assert.match(cloudStageError({ provider: "p", model: "  " }), /model/);
  assert.equal(cloudStageError({ provider: "p", model: "typed-name" }), null);
});

test("Consent is asked once per Provider and stage", () => {
  const page = { provider: "a", model: "saved", providers: [{ id: "a", consented: true, recommended: "rec-a" }, { id: "b", consented: false, recommended: "" }] };
  assert.equal(needsConsent(page, "a"), false);
  assert.equal(needsConsent(page, "b"), true);
  assert.equal(modelFor(page, "a"), "saved");
  assert.equal(modelFor(page, "b"), "");
});

test("setupModelStep: default path needs a downloaded speech model", async () => {
  const { setupModelStep } = await import("./logic.js");
  const plan = { speechCloud: false, cleanupCloud: false, speechDownload: true };
  assert.deepEqual(setupModelStep(plan, false), { showDownloads: true, canNext: false, cleanupDownload: false });
  assert.deepEqual(setupModelStep(plan, true), { showDownloads: true, canNext: true, cleanupDownload: false });
});

test("setupModelStep: Speech in the Cloud finishes without a download", async () => {
  const { setupModelStep } = await import("./logic.js");
  const plan = { speechCloud: true, cleanupCloud: true, speechDownload: false };
  assert.deepEqual(setupModelStep(plan, false), { showDownloads: false, canNext: true, cleanupDownload: false });
});

test("setupModelStep: only Cleanup in the Cloud still offers the speech download", async () => {
  const { setupModelStep } = await import("./logic.js");
  const plan = { speechCloud: false, cleanupCloud: true, speechDownload: true };
  assert.deepEqual(setupModelStep(plan, false), { showDownloads: true, canNext: false, cleanupDownload: false });
});

test("setupModelStep: Speech in the Cloud with Cleanup Local offers the Cleanup download", async () => {
  const { setupModelStep } = await import("./logic.js");
  const plan = { speechCloud: true, cleanupCloud: false, speechDownload: false };
  assert.deepEqual(setupModelStep(plan, false), { showDownloads: false, canNext: true, cleanupDownload: true });
});

test("stagesLine names each stage's Provider and model, Local when empty", () => {
  assert.equal(stagesLine({ speechCloud: "P · m", cleanupCloud: "" }), "Speech: P · m · Cleanup: Local");
  assert.equal(stagesLine({}), "Speech: Local · Cleanup: Local");
});
