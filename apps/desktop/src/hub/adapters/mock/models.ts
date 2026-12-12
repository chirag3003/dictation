/**
 * The mock's Speech and Cleanup models, and the downloads it simulates:
 * progress pushed as `models.progress` events about every 700 ms (as the
 * sidecar does), a finished download that installs the model, and, in the
 * "models-download-fails" scenario, a download that stops with an error.
 */
import { HubError } from "../../api";
import type { CleanupModel, HubEvent, SpeechModel } from "../../contract";
import { SUMMARY } from "./fixtures";

/**
 * How the model lists start: nothing under way, a download frozen part-way
 * (the parity shots need a still picture of it), or a fresh install with
 * nothing downloaded yet, which is what first-run Setup walks into. The
 * model the config points at is still the selected one there, as the
 * engine reports it (hub.Settings.Models).
 */
export type ModelsMode = "idle" | "downloading" | "none";

/** The simulated downloads tick like the sidecar's progress poll. */
export const DOWNLOAD_TICK_MS = 700;
const STEPS = 4;

const speech = (m: Partial<SpeechModel> & Pick<SpeechModel, "id" | "name" | "size">): SpeechModel => ({
  installed: false,
  streaming: false,
  selected: false,
  downloading: false,
  done: 0,
  total: 0,
  error: "",
  ...m,
});

const cleanup = (m: Partial<CleanupModel> & Pick<CleanupModel, "id" | "name" | "size" | "vram" | "speed">): CleanupModel => ({
  overBudget: false,
  installed: false,
  selected: false,
  downloading: false,
  done: 0,
  total: 0,
  error: "",
  ...m,
});

const MiB = 1 << 20;

/**
 * The Speech models. "Parakeet TDT 0.6B" is downloaded but not the one in
 * use (see `MODEL_NAME` in parity/constants.ts, which deletes it in the
 * dialog scenario); Nemotron is the selected one the Dictionary screen's
 * hint names.
 */
export function speechModels(mode: ModelsMode = "idle"): SpeechModel[] {
  if (mode === "none") return speechModels("idle").map((m) => ({ ...m, installed: false, done: 0, total: 0 }));
  return [
    speech({ id: "parakeet-tdt-0-6b", name: "Parakeet TDT 0.6B", size: 465_000_000, installed: true, streaming: true }),
    speech({
      id: "nemotron-en-0.6b-560ms-int8",
      name: "Nemotron Speech Streaming EN 0.6B (int8, 560 ms)",
      size: 463_945_051,
      installed: true,
      streaming: true,
      selected: true,
    }),
    speech({ id: "parakeet-tdt-0.6b-ultra-int8", name: "Parakeet TDT 0.6B ultra (int8)", size: 487_134_290 }),
    speech(
      mode === "downloading"
        ? {
            id: "moonshine-v2-base-en",
            name: "Moonshine v2 Base EN (quantized)",
            size: 134_000_000,
            downloading: true,
            done: 53_600_000,
            total: 134_000_000,
          }
        : { id: "moonshine-v2-base-en", name: "Moonshine v2 Base EN (quantized)", size: 134_000_000 },
    ),
  ];
}

/** The Cleanup models, smallest first; the 9B is the opt-in, over-budget one. */
export function cleanupModels(mode: ModelsMode = "idle"): CleanupModel[] {
  if (mode === "none") return cleanupModels("idle").map((m) => ({ ...m, installed: false, done: 0, total: 0 }));
  return [
    cleanup({ id: "qwen3.5-0.8b-q8_0", name: "Qwen3.5 0.8B (Q8_0)", size: 811_843_840, vram: 1150 * MiB, speed: "fastest" }),
    cleanup({
      id: "qwen3.5-2b-q4_k_m",
      name: "Qwen3.5 2B (Q4_K_M)",
      size: 1_280_835_840,
      vram: 1600 * MiB,
      speed: "fast",
      installed: true,
      selected: true,
    }),
    cleanup(
      mode === "downloading"
        ? {
            id: "qwen3.5-4b-q4_k_m",
            name: "Qwen3.5 4B (Q4_K_M)",
            size: 2_740_937_888,
            vram: 2950 * MiB,
            speed: "moderate",
            downloading: true,
            done: 1_096_375_155,
            total: 2_740_937_888,
          }
        : { id: "qwen3.5-4b-q4_k_m", name: "Qwen3.5 4B (Q4_K_M)", size: 2_740_937_888, vram: 2950 * MiB, speed: "moderate" },
    ),
    cleanup({
      id: "qwen3.5-9b-q4_k_m",
      name: "Qwen3.5 9B (Q4_K_M, opt-in, over budget)",
      size: 5_680_522_464,
      vram: 5800 * MiB,
      speed: "slow",
      overBudget: true,
    }),
  ];
}

type Kind = "speech" | "cleanup";

interface Deps {
  mode: () => ModelsMode;
  /** Downloads stop with an error part-way. */
  failing: () => boolean;
  emit(event: HubEvent): void;
}

/** The handlers of the `models.*` methods over live, simulated state. */
export function createModelsMock(deps: Deps) {
  let speechList = speechModels(deps.mode());
  let cleanupList = cleanupModels(deps.mode());
  const timers = new Map<string, ReturnType<typeof setTimeout>>();

  const find = (kind: Kind, id: string) => {
    const m = (kind === "speech" ? speechList : cleanupList).find((x) => x.id === id);
    if (!m) throw new HubError("engine", `unknown ${kind === "speech" ? "speech" : "Cleanup"} model "${id}"`);
    return m;
  };
  const update = (kind: Kind, id: string, change: Partial<SpeechModel & CleanupModel>) => {
    if (kind === "speech") speechList = speechList.map((m) => (m.id === id ? { ...m, ...change } : m));
    else cleanupList = cleanupList.map((m) => (m.id === id ? { ...m, ...change } : m));
  };

  const download = (kind: Kind, id: string) => {
    const m = find(kind, id);
    if (m.downloading) throw new HubError("engine", `${id} is already downloading`);
    update(kind, id, { downloading: true, done: 0, total: m.size, error: "" });
    let step = 0;
    const tick = () => {
      step++;
      const fails = deps.failing() && step === 2;
      const done = fails ? Math.round((m.size * (step - 1)) / STEPS) : Math.round((m.size * step) / STEPS);
      if (fails) {
        const error = "download failed: connection reset by peer";
        update(kind, id, { downloading: false, done, error });
        deps.emit({ type: "models.progress", id, done, total: m.size, error });
      } else if (step >= STEPS) {
        update(kind, id, { downloading: false, installed: true, done: m.size, error: "" });
        deps.emit({ type: "models.progress", id, done: m.size, total: m.size });
      } else {
        update(kind, id, { done });
        deps.emit({ type: "models.progress", id, done, total: m.size });
        timers.set(id, setTimeout(tick, DOWNLOAD_TICK_MS));
        return;
      }
      timers.delete(id);
    };
    timers.set(id, setTimeout(tick, DOWNLOAD_TICK_MS));
    return null;
  };

  const remove = (kind: Kind, id: string) => {
    const m = find(kind, id);
    if (kind === "speech" && m.selected) {
      throw new HubError("engine", "this is the model in use; select another one first");
    }
    if (kind === "cleanup" && m.selected && SUMMARY.cleanupLLM) {
      throw new HubError(
        "engine",
        "this Cleanup model is in use; turn Cleanup off or select another one first",
      );
    }
    if (m.downloading) throw new HubError("engine", `${id} is downloading`);
    update(kind, id, { installed: false, done: 0, total: 0, error: "" });
    return null;
  };

  const use = (kind: Kind, id: string) => {
    const m = find(kind, id);
    if (!m.installed) throw new HubError("engine", `${id} is not downloaded`);
    const list = kind === "speech" ? speechList : cleanupList;
    for (const x of list) update(kind, x.id, { selected: x.id === id });
    return null;
  };

  const id = ({ id }: { id: string }) => id;
  return {
    reset() {
      for (const t of timers.values()) clearTimeout(t);
      timers.clear();
      speechList = speechModels(deps.mode());
      cleanupList = cleanupModels(deps.mode());
    },
    handlers: {
      "models.list": () => speechList,
      "models.cleanupList": () => cleanupList,
      "models.download": (p: { id: string }) => download("speech", id(p)),
      "models.delete": (p: { id: string }) => remove("speech", id(p)),
      "models.use": (p: { id: string }) => use("speech", id(p)),
      "models.cleanupDownload": (p: { id: string }) => download("cleanup", id(p)),
      "models.cleanupDelete": (p: { id: string }) => remove("cleanup", id(p)),
      "models.cleanupUse": (p: { id: string }) => use("cleanup", id(p)),
    },
  };
}
