/** The Settings screen's building blocks, ported from the current Hub's ui.js (row, toggle, seg) and settings.js (slider). */
import { useEffect, useRef, useState, type ReactNode } from "react";
import styles from "./Settings.module.css";

export const errText = (e: unknown) => String((e as Error)?.message || e);

export function Row({
  title,
  hint,
  hintClass,
  children,
}: {
  title: string;
  hint?: string;
  hintClass?: "rose";
  children: ReactNode;
}) {
  return (
    <div className={styles.row}>
      <div className={styles.label}>
        <div>{title}</div>
        {hint && <div className={`${styles.hint} ${hintClass ? styles[hintClass] : ""}`}>{hint}</div>}
      </div>
      {children}
    </div>
  );
}

/**
 * An on/off switch. `onChange` saves the new value and resolves to false
 * when it didn't take (or the user declined), which leaves the switch as it was.
 */
export function Switch({
  checked,
  label,
  onChange,
}: {
  checked: boolean;
  label: string;
  onChange(on: boolean): Promise<boolean | void> | boolean | void;
}) {
  const [on, setOn] = useState(checked);
  useEffect(() => setOn(checked), [checked]);
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      aria-label={label}
      className={styles.switch}
      onClick={async () => {
        const next = !on;
        if ((await onChange(next)) === false) return;
        setOn(next);
      }}
    />
  );
}

/** A segmented control; options are [value, label] pairs. */
export function Seg({
  options,
  value,
  label,
  small,
  onPick,
}: {
  options: [string, string][];
  value: string;
  label: string;
  small?: boolean;
  onPick(value: string): void;
}) {
  const [now, setNow] = useState(value);
  useEffect(() => setNow(value), [value]);
  return (
    <div className={`${styles.seg} ${small ? styles.small : ""}`} role="group" aria-label={label}>
      {options.map(([v, l]) => (
        <button
          key={v}
          type="button"
          aria-pressed={v === now}
          onClick={() => {
            setNow(v);
            onPick(v);
          }}
        >
          {l}
        </button>
      ))}
    </div>
  );
}

/** A range input that shows its value and saves when released. */
export function Slider({
  value,
  min,
  max,
  step,
  unit,
  label,
  onCommit,
}: {
  value: number;
  min: number;
  max: number;
  step: number;
  unit: string;
  label: string;
  onCommit(value: number): void;
}) {
  const [now, setNow] = useState(value);
  useEffect(() => setNow(value), [value]);
  // The native `change` event fires on release (React's onChange is `input`),
  // so a drag saves once, as the current Hub's slider does.
  const input = useRef<HTMLInputElement>(null);
  const commit = useRef(onCommit);
  commit.current = onCommit;
  useEffect(() => {
    const el = input.current;
    if (!el) return;
    const onRelease = () => commit.current(Number(el.value));
    el.addEventListener("change", onRelease);
    return () => el.removeEventListener("change", onRelease);
  }, []);
  return (
    <div className={styles.slider}>
      <input
        ref={input}
        type="range"
        min={min}
        max={max}
        step={step}
        value={now}
        aria-label={label}
        onChange={(e) => setNow(Number(e.target.value))}
      />
      <output>
        {now} {unit}
      </output>
    </div>
  );
}

export function Empty({ title, detail }: { title: string; detail?: string }) {
  return (
    <div className={styles.empty}>
      <strong>{title}</strong>
      {detail}
    </div>
  );
}
