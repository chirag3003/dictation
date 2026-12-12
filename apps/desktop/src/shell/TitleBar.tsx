import { windowControls } from "../app/window";
import styles from "./TitleBar.module.css";

const svg = { width: 12, height: 12, viewBox: "0 0 12 12", fill: "none", stroke: "currentColor", strokeWidth: 1.5, "aria-hidden": true } as const;

/** Our own window controls (ADR 0006); the bar itself is the drag region. */
export function TitleBar() {
  return (
    <div className={styles.titlebar} data-tauri-drag-region>
      <button type="button" className={styles.wc} aria-label="Minimize" onClick={() => void windowControls.minimize()}>
        <svg {...svg}><path d="M2.5 6h7" /></svg>
      </button>
      <button type="button" className={styles.wc} aria-label="Maximize" onClick={() => void windowControls.toggleMaximize()}>
        <svg {...svg}><rect x="2.75" y="2.75" width="6.5" height="6.5" rx="1" /></svg>
      </button>
      <button type="button" className={`${styles.wc} ${styles.close}`} aria-label="Close" onClick={() => void windowControls.close()}>
        <svg {...svg}><path d="M3 3l6 6M9 3l-6 6" /></svg>
      </button>
    </div>
  );
}
