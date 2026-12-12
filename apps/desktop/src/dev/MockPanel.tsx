/**
 * Development-only panel for the mock adapter: switch scenarios and theme.
 * Imported only behind the build-time guard in `main.tsx`, so it is not in
 * production bundles.
 */
import { useState } from "react";
import { SCENARIO_NAMES, SCENARIOS, type MockController } from "../hub/adapters/mock";
import { useTheme, type ThemeChoice } from "../app/theme";
import styles from "./MockPanel.module.css";

export function MockPanel({ controller }: { controller: MockController }) {
  const [open, setOpen] = useState(false);
  const theme = useTheme();
  const current = controller.scenarioName();
  return (
    <div className={styles.panel}>
      {open && (
        <div className={styles.body}>
          <label>
            Scenario
            <select value={current} onChange={(e) => controller.setScenario(e.target.value as (typeof SCENARIO_NAMES)[number])}>
              {SCENARIO_NAMES.map((n) => (
                <option key={n} value={n}>{SCENARIOS[n].label}</option>
              ))}
            </select>
          </label>
          <label>
            Theme
            <select value={theme.choice} onChange={(e) => theme.setChoice(e.target.value as ThemeChoice)}>
              <option value="system">System</option>
              <option value="light">Light</option>
              <option value="dark">Dark</option>
            </select>
          </label>
        </div>
      )}
      <button type="button" className={styles.toggle} onClick={() => setOpen(!open)} aria-expanded={open}>
        Mock · {SCENARIOS[current].label}
      </button>
    </div>
  );
}
