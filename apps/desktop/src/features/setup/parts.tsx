/**
 * The pieces every Setup step shares: the progress list, the step
 * navigation and the "couldn't load this step" fallback. Ported from the
 * current Hub's js/setup.js (`progress`, `nav`, `draw`).
 */
import type { ReactNode } from "react";
import type { SetupStep } from "./logic";
import styles from "./Setup.module.css";

export const errText = (e: unknown) => String((e as Error)?.message || e);

/**
 * One labelled row of a step's card, the current Hub's `row()`. `id`
 * names the thing the row is about (a model), so a step's rows can be
 * told apart.
 */
export function Row({
  title,
  hint,
  id,
  children,
}: {
  title: string;
  hint?: string;
  id?: string;
  children: ReactNode;
}) {
  return (
    <div className={styles.row} data-row={id}>
      <div className={styles.label}>
        <div>{title}</div>
        {hint && <div className={styles.hint}>{hint}</div>}
      </div>
      {children}
    </div>
  );
}

/** The numbered steps, with the one being walked marked. */
export function Progress({ steps, step }: { steps: SetupStep[]; step: number }) {
  return (
    <ol className={styles.steps}>
      {steps.map((s, i) => (
        <li
          key={s.id}
          className={i < step ? styles.done : ""}
          aria-current={i === step ? "step" : "false"}
        >
          <span>{i + 1}</span>
          {s.label}
        </li>
      ))}
    </ol>
  );
}

export interface NavProps {
  /** Whether the step may be left for the next one. */
  canNext: boolean;
  /** "Next", or "Continue anyway" when a step wasn't completed. */
  nextLabel?: string;
  onBack(): void;
  onNext(): void;
  onSkip(): void;
}

/** Back on the left; Skip setup and Next on the right. */
export function Nav({ canNext, nextLabel = "Next", onBack, onNext, onSkip }: NavProps) {
  return (
    <div className={styles.stepNav}>
      <button type="button" className={styles.btn} onClick={onBack}>
        Back
      </button>
      <span>
        <button type="button" className={styles.btn} onClick={onSkip}>
          Skip setup
        </button>
        <button
          type="button"
          className={`${styles.btn} ${styles.primary}`}
          disabled={!canNext}
          onClick={onNext}
        >
          {nextLabel}
        </button>
      </span>
    </div>
  );
}

/** A step that couldn't load: the message, and the way out (as today). */
export function StepError({ error, nav }: { error: unknown; nav: ReactNode }) {
  return (
    <>
      <p className={styles.hint}>Couldn't load this step: {errText(error)}</p>
      {nav}
    </>
  );
}
