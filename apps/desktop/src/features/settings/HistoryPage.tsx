/** Settings › History & privacy. Ported from the current Hub's settings.js. */
import type { SettingsValues } from "../../hub/contract";
import { keepOf, keepSettings } from "../../lib/hub-logic/logic";
import { Row, Seg } from "./controls";
import { useSave } from "./useSave";
import styles from "./Settings.module.css";

export function HistoryPage({ values }: { values: SettingsValues }) {
  const save = useSave();
  const keep = keepOf(values);
  const options: [string, string][] = [
    ["0", "Forever"],
    ["90", "90 days"],
    ["30", "30 days"],
    ["7", "7 days"],
    ["off", "Don't save"],
  ];
  // A retention set in the config file by hand still shows as chosen.
  if (!options.some(([v]) => v === keep)) options.splice(4, 0, [keep, keep + " days"]);
  return (
    <>
      <div className={styles.card}>
        <Row title="Keep history" hint="Past dictations appear on Home so you can copy or insert them again.">
          <Seg
            options={options}
            value={keep}
            label="Keep history"
            small
            onPick={async (k) => {
              for (const [key, value] of keepSettings(k)) if (!(await save(key, value))) break;
            }}
          />
        </Row>
      </div>
      <div className={`${styles.note} ${styles.plain}`} style={{ marginTop: 16 }}>
        <span>
          Everything stays on this computer. Dictation makes no network calls except model downloads you start.
        </span>
      </div>
    </>
  );
}
