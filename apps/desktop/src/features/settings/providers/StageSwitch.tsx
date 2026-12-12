/**
 * A stage's Local/Cloud switch with Provider and model pickers, and the
 * one-time consent dialog. The same component serves the Speech and
 * Cleanup stages; the engine says what each stage sends. Ported from the
 * current Hub's stage.js.
 */
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useHub } from "../../../hub/react";
import type { StageName, StagePage } from "../../../hub/contract";
import { cloudStageError, modelFor, needsConsent } from "../../../lib/hub-logic/logic";
import { Icon } from "../../../components/ui/Icon";
import { useConfirm } from "../../../components/ui/Dialog";
import { useToast } from "../../../components/ui/Toast";
import { errText, useStagePage } from "./hooks";
import styles from "./Providers.module.css";

export function StageSwitch({ stage, onChange }: { stage: StageName; onChange?: () => void }) {
  const page = useStagePage(stage);
  if (page.isError) {
    return (
      <div className={`${styles.card} ${styles.stage}`}>
        <div className={`${styles.note} ${styles.apr}`} style={{ marginBottom: 0 }}>
          <Icon name="info" size={16} />
          <span>Cloud models unavailable: {errText(page.error)}</span>
        </div>
      </div>
    );
  }
  if (!page.data) return null;
  // Keyed by the saved state, so a saved switch starts from what was saved.
  const { mode, provider, model } = page.data;
  return <Switch key={`${mode}|${provider}|${model}`} page={page.data} onChange={onChange} />;
}

function Switch({ page, onChange }: { page: StagePage; onChange?: () => void }) {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const confirm = useConfirm();
  const stage = page.stage;
  const [showCloud, setShowCloud] = useState(page.mode === "cloud");
  const [providerId, setProviderId] = useState(
    page.provider && page.providers.some((p) => p.id === page.provider) ? page.provider : (page.providers[0]?.id ?? ""),
  );
  const [model, setModel] = useState(() => modelFor(page, providerId));
  const [models, setModels] = useState<{ state: "idle" | "loading" | "ok" | "failed"; list: string[]; error: string }>({
    state: "idle",
    list: [],
    error: "",
  });

  // The Provider's model list, once the Cloud choices are showing; typing a
  // name is the fallback when it can't be fetched.
  useEffect(() => {
    if (!showCloud || !providerId) return;
    let live = true;
    setModels({ state: "loading", list: [], error: "" });
    api.providers.models({ id: providerId, stage }).then(
      (list) => live && setModels({ state: "ok", list, error: "" }),
      (e) => live && setModels({ state: "failed", list: [], error: errText(e) }),
    );
    return () => {
      live = false;
    };
  }, [api, showCloud, providerId, stage]);

  const save = async (mode: "local" | "cloud", pid: string, m: string) => {
    if (mode === "cloud") {
      const bad = cloudStageError({ provider: pid, model: m });
      if (bad) {
        toast.show(bad);
        return;
      }
      const p = page.providers.find((x) => x.id === pid);
      if (p && needsConsent(page, pid)) {
        const ok = await confirm({
          title: `Send to ${p.name}?`,
          body: `${page.whatIsSent} Dictation stops being fully offline for the ${page.label.toLowerCase()} model. You can switch back to Local at any time.`,
          okLabel: `Send to ${p.name}`,
        });
        if (!ok) return;
        try {
          await api.providers.giveConsent({ stage, provider: pid });
        } catch (e) {
          toast.show(errText(e));
          return;
        }
      }
    }
    try {
      const r = await api.providers.setStage({ stage, mode, provider: pid, model: m.trim() });
      toast.show(
        mode === "cloud"
          ? `${page.label} now runs in the Cloud. ${r.note}`
          : `${page.label} runs on this computer. ${r.note}`,
      );
      await qc.invalidateQueries({ queryKey: ["providers"] });
      onChange?.();
    } catch (e) {
      toast.show(errText(e));
    }
  };

  const pickMode = (m: "local" | "cloud") => {
    if (m === "local") {
      if (page.mode !== "local") void save("local", page.provider, page.model);
      setShowCloud(false);
    } else setShowCloud(true);
  };
  const inCloud = showCloud ? "cloud" : page.mode === "cloud" ? "cloud" : "local";
  const ready = /^ready/.test(page.status);
  const listId = `models-${stage}`;

  return (
    <div className={`${styles.card} ${styles.stage}`}>
      <div className={styles.stageHead}>
        <b>{page.label} model</b>
        <div className={styles.seg} role="group" aria-label={`${page.label} model location`}>
          {(
            [
              ["local", "On this computer"],
              ["cloud", "In the Cloud"],
            ] as const
          ).map(([v, label]) => (
            <button key={v} type="button" aria-pressed={v === inCloud} onClick={() => pickMode(v)}>
              {label}
            </button>
          ))}
        </div>
        {page.mode === "cloud" && page.status && (
          <span className={`${styles.chip} ${ready ? styles.sage : styles.rose}`} title={page.status}>
            {ready ? "Cloud ready" : page.status.replace(/^error: /, "Last error: ")}
          </span>
        )}
      </div>
      <div className={styles.cloud} hidden={!showCloud}>
        {!page.providers.length ? (
          <p className={styles.hint}>Add a Provider with your key on Settings → Providers first.</p>
        ) : (
          <>
            <div className={styles.pickRow}>
              <select
                className={styles.select}
                aria-label={`${page.label} Provider`}
                value={providerId}
                onChange={(e) => {
                  setProviderId(e.target.value);
                  setModel(modelFor(page, e.target.value));
                }}
              >
                {page.providers.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name + (p.name === p.presetName ? "" : ` (${p.presetName})`)}
                  </option>
                ))}
              </select>
              <label className={styles.field}>
                <input
                  aria-label={`${page.label} model`}
                  placeholder="Model"
                  list={listId}
                  autoComplete="off"
                  value={model}
                  onChange={(e) => setModel(e.target.value)}
                />
                <datalist id={listId}>
                  {models.list.map((m) => (
                    <option key={m} value={m} />
                  ))}
                </datalist>
              </label>
              <button type="button" className={`${styles.btn} ${styles.primary}`} onClick={() => void save("cloud", providerId, model)}>
                {page.mode === "cloud" ? "Save" : "Use the Cloud"}
              </button>
            </div>
            <p className={`${styles.hint} ${styles.tight}`}>{modelHint(models)}</p>
          </>
        )}
      </div>
    </div>
  );
}

function modelHint(m: { state: string; list: string[]; error: string }): string {
  switch (m.state) {
    case "loading":
      return "Loading the Provider's models…";
    case "ok":
      return m.list.length ? `Pick from ${m.list.length} models, or type a name.` : "The Provider listed no models; type the model name.";
    case "failed":
      return `Couldn't list models (${m.error}). Type the model name.`;
    default:
      return "";
  }
}
