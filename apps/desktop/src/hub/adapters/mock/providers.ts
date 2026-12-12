/**
 * The mock's Providers and stage switches: live in-memory state, with the
 * rules of the Go engine (hub.Providers, hub.Stages, provider.Registry)
 * and a few magic inputs so every state is reachable by hand:
 *
 * - a key starting with "bad" fails its check ("401 Unauthorized"),
 * - a Custom Provider's model list can't be fetched (type the name),
 * - Cleanup can only go Cloud on a Provider with consent first.
 */
import { HubError } from "../../api";
import type { ProviderInfo, SetupPlan, StageName, StagePage, StageProvider } from "../../contract";
import type { Scenario } from "./scenarios";

const PRESETS = [
  { id: "openai", name: "OpenAI", baseUrl: "https://api.openai.com/v1", needsUrl: false, speech: "gpt-live-transcribe", cleanup: "gpt-4.1-nano" },
  { id: "openrouter", name: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", needsUrl: false, speech: "", cleanup: "" },
  { id: "groq", name: "Groq", baseUrl: "https://api.groq.com/openai/v1", needsUrl: false, speech: "whisper-large-v3-turbo", cleanup: "llama-3.1-8b-instant" },
  { id: "sarvam", name: "Sarvam", baseUrl: "https://api.sarvam.ai/v2", needsUrl: false, speech: "saaras:v4", cleanup: "sarvam-105b" },
  { id: "custom", name: "Custom", baseUrl: "", needsUrl: true, speech: "", cleanup: "" },
];

const MODELS: Record<string, Record<StageName, string[]>> = {
  openai: { speech: ["gpt-live-transcribe", "whisper-1"], cleanup: ["gpt-4.1-nano", "gpt-4.1-mini", "gpt-4.1"] },
  groq: { speech: ["whisper-large-v3-turbo", "whisper-large-v3"], cleanup: ["llama-3.1-8b-instant", "llama-3.3-70b-versatile"] },
};

const WHAT_IS_SENT: Record<StageName, string> = {
  speech: "The audio of every Dictation is sent to the Provider after you stop speaking.",
  cleanup: "The Transcript text of every Dictation, and the Style's instructions, are sent to the Provider to clean up.",
};
const STAGE_USE: Record<StageName, string> = { speech: "the Speech model", cleanup: "the Cleanup model" };

interface StageState {
  mode: "local" | "cloud";
  provider: string;
  model: string;
  consented: Set<string>;
}

const openai = (): ProviderInfo => ({
  id: "openai-1", name: "OpenAI", preset: "openai", presetName: "OpenAI", baseUrl: "https://api.openai.com/v1",
});

export function createProvidersMock(scenario: () => Scenario) {
  const down = () => {
    if (scenario().connection === "service-down") {
      throw new HubError("engine", "the background service isn't running; start it to manage Providers");
    }
  };
  // The scenario the mock started in decides what is set up; the handlers
  // below take it from there, so switching scenario starts over.
  const start = scenario();
  let providers: ProviderInfo[] = start.providers === "none" ? [] : [openai()];
  const keys = new Map<string, string>(providers.map((p) => [p.id, "sk-mock"]));
  /** A stage already in the Cloud on the fixtures' Provider, with consent. */
  const inCloud = (model: string): StageState => ({
    mode: "cloud",
    provider: "openai-1",
    model,
    consented: new Set(["openai-1"]),
  });
  const local = (): StageState => ({ mode: "local", provider: "", model: "", consented: new Set() });
  const stages: Record<StageName, StageState> = {
    speech: start.speechCloud ? inCloud("gpt-live-transcribe") : local(),
    cleanup: start.cleanupCloud ? inCloud("gpt-4.1-nano") : local(),
  };
  let counter = providers.length;

  const check = (key: string) => (key.trim().startsWith("bad") ? "401 Unauthorized" : "");
  const keyResult = (id: string, key: string) => {
    const c = check(key);
    return c ? { id, warning: `Key saved, but the check failed: ${c}` } : { id, note: "Key saved; it works" };
  };
  const find = (id: string) => {
    const p = providers.find((x) => x.id === id);
    if (!p) throw new HubError("engine", `no such Provider "${id}"`);
    return p;
  };

  /** hub.Stages.SetupPlan: a stage runs in the Cloud only when it can —
   *  a Provider, a model and the user's consent — and Setup must download
   *  the Speech model unless Speech is in the Cloud. */
  const setupPlan = (): SetupPlan => {
    const cloud = (s: StageState) =>
      s.mode === "cloud" && s.provider !== "" && s.model.trim() !== "" && s.consented.has(s.provider);
    const speechCloud = cloud(stages.speech);
    return { speechCloud, cleanupCloud: cloud(stages.cleanup), speechDownload: !speechCloud };
  };

  return {
    /** Where each stage runs, for the mock's `setup.plan` (setup.ts). */
    setupPlan,
    "providers.page": () => {
      down();
      return { presets: PRESETS, providers };
    },
    "providers.add": ({ preset, name, baseUrl, key }: { preset: string; name: string; baseUrl: string; key: string }) => {
      down();
      const pr = PRESETS.find((p) => p.id === preset);
      if (!pr) throw new HubError("engine", `unknown Provider preset "${preset}"`);
      if (!name.trim()) throw new HubError("engine", "give the Provider a name");
      if (pr.needsUrl && !/^https?:\/\/[^/\s]+/.test(baseUrl.trim())) {
        throw new HubError("engine", "the base URL must start with http:// or https://, such as http://localhost:11434/v1");
      }
      const id = `${preset}-${++counter}`;
      providers = [
        ...providers,
        { id, name: name.trim(), preset, presetName: pr.name, baseUrl: pr.needsUrl ? baseUrl.trim().replace(/\/+$/, "") : pr.baseUrl },
      ];
      keys.set(id, key);
      return keyResult(id, key);
    },
    "providers.replaceKey": ({ id, key }: { id: string; key: string }) => {
      down();
      find(id);
      keys.set(id, key);
      return keyResult(id, key);
    },
    "providers.test": ({ id }: { id: string }) => {
      down();
      find(id);
      const c = check(keys.get(id) ?? "");
      return c ? { id, warning: c } : { id, note: "The key works" };
    },
    "providers.remove": ({ id }: { id: string }) => {
      down();
      find(id);
      for (const st of ["speech", "cleanup"] as const) {
        const s = stages[st];
        if (s.mode === "cloud" && s.provider === id) {
          throw new HubError("engine", `the Provider is in use: ${STAGE_USE[st]} uses it; switch that first`);
        }
      }
      providers = providers.filter((p) => p.id !== id);
      keys.delete(id);
      for (const s of Object.values(stages)) s.consented.delete(id);
      return null;
    },
    "providers.models": ({ id, stage }: { id: string; stage: StageName }) => {
      down();
      const p = find(id);
      const list = MODELS[p.preset]?.[stage];
      if (!list) throw new HubError("engine", "couldn't list models: the Provider doesn't offer a model list");
      return list;
    },
    "providers.stagePage": ({ stage }: { stage: StageName }): StagePage => {
      down();
      const s = stages[stage];
      const rec = (p: ProviderInfo) => PRESETS.find((x) => x.id === p.preset)?.[stage] ?? "";
      const list: StageProvider[] = providers.map((p) => ({
        id: p.id, name: p.name, presetName: p.presetName, recommended: rec(p), consented: s.consented.has(p.id),
      }));
      return {
        stage,
        label: stage === "speech" ? "Speech" : "Cleanup",
        mode: s.mode,
        provider: s.provider,
        model: s.model,
        whatIsSent: WHAT_IS_SENT[stage],
        status: s.mode === "cloud" ? `ready (${s.model})` : "",
        providers: list,
      };
    },
    "providers.setStage": ({ stage, mode, provider, model }: { stage: StageName; mode: "local" | "cloud"; provider: string; model: string }) => {
      down();
      const s = stages[stage];
      if (mode === "cloud") {
        if (!provider) throw new HubError("engine", "choose a Provider first");
        if (!model.trim()) throw new HubError("engine", "choose or type a model first");
        find(provider);
        if (!s.consented.has(provider)) throw new HubError("engine", "needs consent");
      }
      s.mode = mode;
      s.provider = provider;
      s.model = model.trim();
      return { applied: true, note: "Applies from your next dictation" };
    },
    "providers.giveConsent": ({ stage, provider }: { stage: StageName; provider: string }) => {
      down();
      find(provider);
      stages[stage].consented.add(provider);
      return null;
    },
  };
}
