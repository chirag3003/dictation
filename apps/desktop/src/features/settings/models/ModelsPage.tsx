/**
 * Settings › Models: the Speech and Cleanup models with size, memory,
 * speed and download state; download with live progress, delete (after a
 * confirmation) and switch the model in use. Ported from the current Hub's
 * js/settings.js (`models`, `status`, `progressView`), with the same copy.
 *
 * Progress comes from `models.progress` events, which the page listens to
 * only while it is shown; leaving it does not cancel a download (the
 * engine owns it). The engine's own lists stay the truth for what is
 * downloading, installed or in use: events only move the progress bar and
 * ask for a refresh when a download ends.
 */
import { useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useCleanupModels, useHub, useModels, useSummary } from "../../../hub/react";
import type { CleanupModel, SpeechModel } from "../../../hub/contract";
import { useConfirm } from "../../../components/ui/Dialog";
import { useToast } from "../../../components/ui/Toast";
import { capitalize, gib, mb, splitName } from "./format";
import styles from "./Models.module.css";

const errText = (e: unknown) => String((e as Error)?.message || e);

type Kind = "speech" | "cleanup";
type Progress = Record<string, { done: number; total: number }>;

/** What a row needs from either kind of model. */
type Row = Pick<SpeechModel, "id" | "name" | "size" | "installed" | "selected" | "downloading" | "done" | "total" | "error">;

export function ModelsPage({ speechStage }: { speechStage?: ReactNode }) {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const confirm = useConfirm();
  const speech = useModels();
  const cleanup = useCleanupModels();
  const summary = useSummary();
  const [progress, setProgress] = useState<Progress>({});

  // Live progress, only while this page is open.
  useEffect(
    () =>
      api.events.on("models.progress", (e) => {
        setProgress((p) => ({ ...p, [e.id]: { done: e.done, total: e.total } }));
        // A download that ended (finished or failed) changes the row.
        if (e.error || (e.total > 0 && e.done >= e.total)) void qc.invalidateQueries({ queryKey: ["models"] });
      }),
    [api, qc],
  );

  const failed = speech.isError ? speech.error : cleanup.isError ? cleanup.error : null;
  if (failed) {
    return (
      <div className={styles.empty}>
        <strong>Couldn't load models</strong>
        {errText(failed)}
      </div>
    );
  }
  if (!speech.data || !cleanup.data) return null;

  const cleanupOn = summary.data?.cleanupLLM ?? false;
  const refresh = () => qc.invalidateQueries({ queryKey: ["models"] });

  const act = async (run: () => Promise<unknown>, ok?: string) => {
    try {
      await run();
      if (ok) toast.show(ok);
    } catch (e) {
      toast.show(errText(e));
    }
    await refresh();
  };

  const status = (kind: Kind, m: Row) => {
    const call = (action: "download" | "delete" | "use", ok?: string) => {
      // A fresh download starts from the engine's numbers, not an old run's.
      if (action === "download") setProgress(({ [m.id]: _old, ...rest }) => rest);
      return act(
        () =>
          kind === "speech"
            ? api.models[action]({ id: m.id })
            : api.models[`cleanup${capitalize(action)}` as "cleanupDownload"]({ id: m.id }),
        ok,
      );
    };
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
        <span className={styles.acts}>
          {m.error && (
            <span className={`${styles.chip} ${styles.rose}`} title={m.error}>
              Download failed
            </span>
          )}
          <button type="button" className={styles.btn} onClick={() => void call("download")}>
            {m.error ? "Retry" : "Download"}
          </button>
        </span>
      );
    }
    const del = (
      <button
        type="button"
        className={`${styles.btn} ${styles.danger}`}
        onClick={async () => {
          const ok = await confirm({
            title: `Delete ${m.name}?`,
            body: "It is removed from this computer. You can download it again later.",
            okLabel: "Delete",
            danger: true,
          });
          if (ok) void call("delete", "Deleted");
        }}
      >
        Delete
      </button>
    );
    if (m.selected) {
      const idle = kind === "cleanup" && !cleanupOn;
      return (
        <span className={styles.acts}>
          <span className={`${styles.chip} ${styles.acc}`}>{idle ? "Selected" : "In use"}</span>
          {idle && del}
        </span>
      );
    }
    return (
      <span className={styles.acts}>
        <button type="button" className={styles.btn} onClick={() => void call("use", `Now using ${m.name}`)}>
          Use
        </button>
        {del}
      </span>
    );
  };

  const nameCell = (m: Row) => {
    const [n, sub] = splitName(m.name);
    return (
      <th scope="row">
        <div>{n}</div>
        {sub && <div className={styles.sub}>{sub}</div>}
      </th>
    );
  };
  const yes = (b: boolean) => <td className={b ? styles.yes : styles.no}>{b ? "Yes" : "No"}</td>;

  return (
    <>
      <h2 className={styles.sec}>Speech model</h2>
      {speechStage && <div className={styles.stage}>{speechStage}</div>}
      <p className={styles.hint}>
        In the Cloud, Sarvam and OpenAI realtime models (gpt-live-transcribe, gpt-realtime-whisper, gpt-transcribe) show
        live text; other models show your words after you stop speaking. Your Dictionary words are sent as a hint.
      </p>
      <p className={styles.hint}>
        Turns your voice into text, on your CPU. <b>Live text</b>: shows words while you speak. <b>Dictionary</b>:
        recognizes your Dictionary words.
      </p>
      <div className={`${styles.card} ${styles.tbl}`}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th scope="col">Model</th>
              <th scope="col" className={styles.num}>Download</th>
              <th scope="col">Live text</th>
              <th scope="col">Dictionary</th>
              <th scope="col" className={styles.end}>Status</th>
            </tr>
          </thead>
          <tbody>
            {speech.data.map((m) => (
              <tr key={m.id}>
                {nameCell(m)}
                <td className={`${styles.num} ${styles.faint}`}>{mb(m.size)}</td>
                {yes(m.streaming)}
                {yes(m.streaming)}
                <td className={styles.end}>{status("speech", m)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className={styles.foot}>
        Models without live text transcribe after you stop, and also download Silero VAD (0.6 MB) to find where speech
        starts and ends.
      </p>

      <h2 className={styles.sec}>Smart cleanup model</h2>
      <p className={styles.hint}>
        Fixes grammar and applies Styles, on your GPU. Bigger models edit better but respond more slowly.
      </p>
      <div className={`${styles.card} ${styles.tbl}`}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th scope="col">Model</th>
              <th scope="col" className={styles.num}>Download</th>
              <th scope="col" className={styles.num}>GPU memory</th>
              <th scope="col">Speed</th>
              <th scope="col" className={styles.end}>Status</th>
            </tr>
          </thead>
          <tbody>
            {cleanup.data.map((m: CleanupModel) => (
              <tr key={m.id}>
                {nameCell(m)}
                <td className={`${styles.num} ${styles.faint}`}>{mb(m.size)}</td>
                <td className={`${styles.num} ${m.overBudget ? styles.over : ""}`}>{gib(m.vram)}</td>
                <td className={styles.faint}>{capitalize(m.speed)}</td>
                <td className={styles.end}>
                  <span className={styles.acts}>
                    {m.overBudget && <span className={`${styles.chip} ${styles.rose}`}>Over 3 GB budget</span>}
                    {status("cleanup", m)}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className={styles.foot}>
        GPU memory figures are estimates. Staying under 3 GB leaves room for your other GPU work. On battery, the model
        unloads after 10 idle minutes.
      </p>
    </>
  );
}
