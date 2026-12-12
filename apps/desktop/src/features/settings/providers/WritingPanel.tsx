/**
 * Settings › Writing, the Cleanup part: Basic or Smart, and the Cleanup
 * stage's Local/Cloud switch. Ported from the current Hub's settings.js.
 *
 * Whether Smart is on is a setting, which the Settings screen owns, so it
 * comes in through props. The Cloud switch turns Smart on itself.
 */
import type { ReactNode } from "react";
import { StageSwitch } from "./StageSwitch";
import styles from "./Providers.module.css";

export interface WritingPanelProps {
  /** Smart cleanup is on (`cleanup_llm`). */
  cleanupLLM: boolean;
  /** The Cleanup model's status, e.g. "ready"; shown on Smart. */
  cleanupStatus?: string;
  /** "<name> uses <n> GB of GPU memory." for the selected local model. */
  gpuNote?: string;
  /** Called with the mode the user picked; resolves once it is saved. */
  onPickCleanup(smart: boolean): void | Promise<void>;
  /** Called after the Cleanup stage switch was saved. */
  onStageChange?: () => void;
  /** The rest of Writing (Live text, Styles), rendered below. */
  children?: ReactNode;
}

export function WritingPanel({ cleanupLLM, cleanupStatus = "", gpuNote = "", onPickCleanup, onStageChange, children }: WritingPanelProps) {
  const ok = /ready|loaded|running/i.test(cleanupStatus);
  return (
    <>
      <h2 className={styles.sec}>Cleanup</h2>
      <p className={`${styles.hint} ${styles.secHint}`}>
        What happens to your words before they're inserted. Your phrasing is always kept.
      </p>
      <div className={styles.choices} role="radiogroup" aria-label="Cleanup">
        <button
          type="button"
          className={styles.choice}
          role="radio"
          aria-checked={!cleanupLLM}
          onClick={() => cleanupLLM && void onPickCleanup(false)}
        >
          <span className={styles.radio} />
          <span>
            <b>Basic</b>
            <span className={styles.hint}>Removes filler words and fixes punctuation with rules. Instant, and needs no GPU.</span>
          </span>
        </button>
        <button
          type="button"
          className={styles.choice}
          role="radio"
          aria-checked={cleanupLLM}
          onClick={() => !cleanupLLM && void onPickCleanup(true)}
        >
          <span className={styles.radio} />
          <span>
            <b>
              Smart
              {cleanupLLM && cleanupStatus && <span className={`${styles.chip} ${ok ? styles.sage : styles.apr}`}>{cleanupStatus}</span>}
            </b>
            <span className={styles.hint}>
              Also fixes grammar and applies your Styles, using an AI model on your GPU or, with your own key, in the Cloud.
              {gpuNote && ` ${gpuNote}`}
            </span>
          </span>
        </button>
      </div>
      <div style={{ marginTop: 12 }}>
        <StageSwitch stage="cleanup" onChange={onStageChange} />
      </div>
      {!cleanupLLM && (
        <p className={styles.hint} style={{ marginTop: 8 }}>
          Choosing the Cloud turns on Smart cleanup; no GPU is needed.
        </p>
      )}
      {cleanupLLM && cleanupStatus === "llama-server not installed" && (
        <p className={styles.hint} style={{ marginTop: 10 }}>
          llama-server is missing. From the source tree, run <code className={styles.mono}>make llama</code>.
        </p>
      )}
      {children}
    </>
  );
}
