/** Settings › Advanced: tap/hold, warm microphone, Right Ctrl and diagnostics. Ported from the current Hub's settings.js. */
import { useNavigation } from "../../app/navigation";
import { useConfirm } from "../../components/ui/Dialog";
import { useCapabilities } from "../../hub/react";
import type { SettingsValues } from "../../hub/contract";
import { Row, Slider, Switch } from "./controls";
import { useSave } from "./useSave";
import styles from "./Settings.module.css";

export const RIGHT_CTRL_RISK =
  'Right Ctrl mode reads your keyboards directly. That needs your account in the "input" group (see the udev rule shipped with Dictation), and then any program you run can read every keystroke, including passwords.';

export function AdvancedPage({ values }: { values: SettingsValues }) {
  const caps = useCapabilities();
  const save = useSave();
  const confirm = useConfirm();
  const { navigate } = useNavigation();
  return (
    <>
      <div className={styles.card}>
        <Row title="Tap or hold" hint="Presses shorter than this start a hands-free dictation.">
          <Slider
            value={values.tapThresholdMs}
            min={150}
            max={800}
            step={50}
            unit="ms"
            label="Tap threshold"
            onCommit={(v) => void save("tap_threshold_ms", v)}
          />
        </Row>
        <Row title="Keep the microphone ready" hint="After a dictation, so the next one starts instantly.">
          <Slider
            value={values.warmMicSeconds}
            min={0}
            max={60}
            step={5}
            unit="s"
            label="Warm microphone time"
            onCommit={(v) => void save("warm_mic_seconds", v)}
          />
        </Row>
        {caps.rightCtrl && (
          <Row
            title="Hold Right Ctrl to talk"
            hint="Needs access to all keyboard input. Any program you run could then read your keystrokes, including passwords."
            hintClass="rose"
          >
            <Switch
              checked={values.rightCtrl}
              label="Hold Right Ctrl to talk"
              onChange={async (on) => {
                if (on && !(await confirm({ title: "Turn on Right Ctrl mode?", body: RIGHT_CTRL_RISK, okLabel: "Turn on", danger: true }))) {
                  return false;
                }
                return save("right_ctrl", on);
              }}
            />
          </Row>
        )}
      </div>
      <h2 className={styles.sec}>Diagnostics</h2>
      <div className={`${styles.card} ${styles.diag}`}>
        <div>
          <span>Smart cleanup</span>
          <span className={styles.mono}>{values.cleanupLLM ? values.cleanupStatus || "unknown" : "off"}</span>
        </div>
        <div>
          <span>Shortcut</span>
          <span className={styles.mono}>{values.hotkeyError || values.hotkey}</span>
        </div>
        <div>
          <span>First-run setup</span>
          <button type="button" className={`${styles.btn} ${styles.sm}`} onClick={() => navigate({ name: "setup" })}>
            Run again
          </button>
        </div>
      </div>
    </>
  );
}
