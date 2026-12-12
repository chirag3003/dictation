/**
 * Setup › Speech model: download the recommended Speech model with live
 * progress, or set up a Cloud Provider instead — the way out for a
 * computer that can't run the model. Ported from the current Hub's
 * js/setup.js (`model`, `cloudOption`), with the same copy.
 *
 * What is shown follows `setupModelStep` (lib/hub-logic): the downloads
 * while Speech runs here, the optional Cleanup download when Speech is in
 * the Cloud, and whether the step may be left. Progress comes from
 * `models.progress` events while the step is open; leaving Setup stops
 * listening and never cancels a download (the engine owns it).
 */
import { useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useCleanupModels, useHub, useModels } from "../../hub/react";
import type { CleanupModel, SetupPlan, SpeechModel } from "../../hub/contract";
import { useToast } from "../../components/ui/Toast";
import { setupModelStep } from "../../lib/hub-logic/logic";
import { AddProviderForm, StageSwitch } from "../settings/providers";
import { useProvidersPage } from "../settings/providers/hooks";
import { mb } from "../settings/models/format";
import { useSetupPlan } from "./hooks";
import { errText, Row, StepError } from "./parts";
import styles from "./Setup.module.css";

/** What the current Hub assumes when the plan can't be read: the offline
 *  path, which needs the Speech model. */
const OFFLINE: SetupPlan = { speechCloud: false, cleanupCloud: false, speechDownload: true };

type Progress = Record<string, { done: number; total: number }>;

/** What the step needs from either kind of model. */
type ModelRow = Pick<
  SpeechModel,
  "id" | "name" | "size" | "installed" | "selected" | "downloading" | "done" | "total" | "error"
>;

export function ModelStep({ nav }: { nav: (canNext: boolean) => ReactNode }) {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const speech = useModels();
  const cleanup = useCleanupModels();
  const plan = useSetupPlan();
  const [progress, setProgress] = useState<Progress>({});

  // Live progress, only while this step is open.
  useEffect(
    () =>
      api.events.on("models.progress", (e) => {
        setProgress((p) => ({ ...p, [e.id]: { done: e.done, total: e.total } }));
        if (e.error || (e.total > 0 && e.done >= e.total)) void qc.invalidateQueries({ queryKey: ["models"] });
      }),
    [api, qc],
  );

  if (speech.isError) return <StepError error={speech.error} nav={nav(true)} />;
  // The plan falls back to the offline path, as the current Hub does, but
  // only once it has answered either way.
  if (!speech.data || plan.isPending) return null;
  const planned = plan.data ?? OFFLINE;

  const { showDownloads, canNext, cleanupDownload } = setupModelStep(
    planned,
    speech.data.some((m) => m.installed && m.selected),
  );

  const act = async (run: () => Promise<unknown>) => {
    try {
      await run();
    } catch (e) {
      toast.show(errText(e));
    }
    await qc.invalidateQueries({ queryKey: ["models"] });
  };

  /** A model's right-hand side: its progress, or what can be done with it. */
  const state = (m: ModelRow, kind: "speech" | "cleanup") => {
    if (m.downloading) {
      const p = progress[m.id];
      const done = p?.done ?? m.done;
      const total = p?.total || m.total;
      return (
        <span className={`${styles.acts} ${styles.hint}`} data-download={m.id}>
          <progress className={styles.progress} max={total || 1} value={done} />
          {mb(done)} / {mb(total)}
        </span>
      );
    }
    if (!m.installed) {
      return (
        <button
          type="button"
          className={`${styles.btn} ${styles.sm}`}
          onClick={() =>
            void act(() => {
              // A fresh download starts from the engine's numbers.
              setProgress(({ [m.id]: _old, ...rest }) => rest);
              return kind === "speech" ? api.models.download({ id: m.id }) : api.models.cleanupDownload({ id: m.id });
            })
          }
        >
          Download
        </button>
      );
    }
    // An installed Cleanup model is all Setup asks for; a Speech model
    // that isn't the one in use can be switched to.
    if (m.selected || kind === "cleanup") return <span className={`${styles.chip} ${styles.sage}`}>Ready</span>;
    return (
      <button
        type="button"
        className={`${styles.btn} ${styles.sm}`}
        onClick={() => void act(() => api.models.use({ id: m.id }))}
      >
        Use
      </button>
    );
  };

  /** A Speech model's line under its name, word for word as today. */
  const detail = (m: SpeechModel) =>
    mb(m.size) +
    (m.streaming ? " · shows live text · uses your Dictionary" : " · transcribes after you stop") +
    (m.error ? " · download failed: " + m.error : "");

  // With Speech in the Cloud, Cleanup's own model is the only download
  // left, and it is optional.
  const cleanupModel: CleanupModel | undefined = cleanupDownload
    ? ((cleanup.data ?? []).find((m) => m.selected) ?? (cleanup.data ?? [])[0])
    : undefined;

  return (
    <>
      <h1>{showDownloads ? "Download a speech model" : "Your speech model runs in the Cloud"}</h1>
      <p className="lede">
        {showDownloads
          ? "Speech recognition runs on this computer. The first model is the recommended one."
          : "Speech goes to your Provider, so there is nothing to download for it."}
      </p>
      {showDownloads ? (
        <div className={styles.card}>
          {speech.data.map((m) => (
            <Row key={m.id} id={m.id} title={m.name} hint={detail(m)}>
              {state(m, "speech")}
            </Row>
          ))}
        </div>
      ) : (
        cleanupDownload && (
          <>
            <p className={styles.hint}>
              Cleanup stays on this computer. Download its model now for Smart Cleanup, or later in Settings.
            </p>
            {cleanupModel && (
              <div className={styles.card}>
                <Row
                  id={cleanupModel.id}
                  title={cleanupModel.name}
                  hint={
                    mb(cleanupModel.size) +
                    " · Cleanup model" +
                    (cleanupModel.error ? " · download failed: " + cleanupModel.error : "")
                  }
                >
                  {state(cleanupModel, "cleanup")}
                </Row>
              </div>
            )}
          </>
        )
      )}
      <CloudOption plan={planned} />
      {nav(canNext)}
    </>
  );
}

/**
 * "Use a cloud Provider instead", beside the downloads: add a Provider,
 * then say where each stage runs. It opens by itself once a stage is
 * already in the Cloud.
 */
function CloudOption({ plan }: { plan: SetupPlan }) {
  const qc = useQueryClient();
  const page = useProvidersPage();
  const [toggled, setToggled] = useState(false);
  const open = toggled || plan.speechCloud || plan.cleanupCloud;
  // A Provider or a stage change moves the plan, and with it this step.
  const changed = () => void qc.invalidateQueries();

  const head = (
    <div className={`${styles.card} ${styles.cloudHead}`}>
      <div className={styles.cloudRow}>
        <div>
          <b>Use a cloud Provider instead</b>
          <div className={styles.hint}>
            Skip the download on a slower computer. Uses your own key; your speech or text is sent to the Provider.
          </div>
        </div>
        <button type="button" className={styles.btn} onClick={() => setToggled(!open)}>
          {open ? "Hide cloud options" : "Use a cloud Provider"}
        </button>
      </div>
    </div>
  );

  if (!open) return head;
  if (!page.data) return head;
  return (
    <div>
      {head}
      {page.data.providers.length ? (
        <>
          <h2 className={styles.group}>Choose where each stage runs</h2>
          <StageSwitch stage="speech" onChange={changed} />
          <StageSwitch stage="cleanup" onChange={changed} />
          <p className={styles.hint}>Need another Provider? Add it later on Settings → Providers.</p>
        </>
      ) : (
        <>
          <h2 className={styles.group}>Add a Provider</h2>
          <AddProviderForm page={page.data} onAdded={changed} />
        </>
      )}
    </div>
  );
}
