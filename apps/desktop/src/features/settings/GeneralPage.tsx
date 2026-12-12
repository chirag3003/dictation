/**
 * Settings › General: Shortcut, Microphone (with its level test), Sounds
 * and Appearance. Ported from the current Hub's settings.js.
 */
import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useCapabilities, useHub } from "../../hub/react";
import type { SettingsValues } from "../../hub/contract";
import { accelerator } from "../../lib/hub-logic/logic";
import { useToast } from "../../components/ui/Toast";
import { useTheme, type ThemeChoice } from "../../app/theme";
import { Row, Seg, Switch, errText } from "./controls";
import { useSave } from "./useSave";
import styles from "./Settings.module.css";

const THEMES: [ThemeChoice, string][] = [
  ["system", "System"],
  ["light", "Light"],
  ["dark", "Dark"],
];

/** The keys of a GTK accelerator such as `<Super>z`, one <kbd> each. */
function keysOf(accel: string): string[] {
  return (accel.match(/<[^>]+>|[^<>]+$/g) ?? []).map((k) => k.replace(/[<>]/g, ""));
}

function Keys({ accel }: { accel: string }) {
  return (
    <div className={styles.keys}>
      {keysOf(accel).map((k, i) => (
        <kbd key={i}>{k.length === 1 ? k.toUpperCase() : k}</kbd>
      ))}
    </div>
  );
}

const REC = "Record new shortcut";

function Shortcut({ values }: { values: SettingsValues }) {
  const api = useHub();
  const toast = useToast();
  const qc = useQueryClient();
  const [recording, setRecording] = useState(false);
  const [label, setLabel] = useState(REC);

  useEffect(() => {
    if (!recording) return;
    const onKey = async (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopPropagation();
      if (e.key === "Escape" && !e.ctrlKey && !e.altKey && !e.metaKey) {
        setRecording(false);
        return;
      }
      const accel = accelerator(e);
      if (!accel) {
        setLabel("Add a modifier, e.g. Super…");
        return;
      }
      setRecording(false);
      try {
        await api.settings.setHotkey({ accel });
        toast.show("Shortcut saved");
        void qc.invalidateQueries({ queryKey: ["settings"] });
      } catch (err) {
        toast.show(errText(err));
      }
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  }, [recording, api, toast, qc]);

  if (values.hotkeyError) {
    return <span className={styles.hint}>Unavailable: {values.hotkeyError}</span>;
  }
  return (
    <div className={styles.inline}>
      <Keys accel={values.hotkey} />
      <button
        type="button"
        className={`${styles.btn} ${styles.rec}`}
        aria-pressed={recording}
        onClick={() => {
          setRecording((r) => !r);
          setLabel(REC);
        }}
      >
        {recording ? (label === REC ? "Press the new shortcut…" : label) : REC}
      </button>
    </div>
  );
}

const BARS = 12;

/** The mic test: the microphone picker, a Test button and the live meter. */
function Microphone({ values }: { values: SettingsValues }) {
  const api = useHub();
  const toast = useToast();
  const save = useSave();
  const [testing, setTesting] = useState(false);
  const [level, setLevel] = useState(0);
  const device = useRef(values.device);
  device.current = values.device;

  const start = async (name: string) => {
    try {
      await api.settings.startMicTest({ device: name });
      return true;
    } catch (e) {
      toast.show(errText(e));
      return false;
    }
  };

  // The meter follows the engine's `mic.level` pushes while testing.
  useEffect(() => {
    if (!testing) return;
    return api.events.on("mic.level", (e) => setLevel(e.level));
  }, [api, testing]);

  // Leaving the page (or closing the window) ends the test; the engine
  // also stops it when its stdin closes.
  useEffect(() => {
    const stop = () => void api.settings.stopMicTest().catch(() => {});
    window.addEventListener("pagehide", stop);
    return () => {
      window.removeEventListener("pagehide", stop);
      stop();
    };
  }, [api]);

  const names = values.devices.slice();
  if (values.device && !names.includes(values.device)) names.push(values.device);
  const on = Math.round(Math.min(1, Math.sqrt(testing ? level : 0) * 2.5) * BARS);

  return (
    <div className={styles.inlineWrap}>
      <div className={styles.meter} aria-hidden="true" data-testid="meter" data-level={on}>
        {Array.from({ length: BARS }, (_, i) => (
          <i key={i} className={i < on ? styles.on : ""} style={{ height: i < on ? 6 + (i % 4) * 4 : 4 }} />
        ))}
      </div>
      <select
        aria-label="Microphone"
        value={values.device}
        onChange={async (e) => {
          const name = e.target.value;
          if ((await save("device", name)) && testing) await start(name);
        }}
      >
        <option value="">System default</option>
        {names.map((n) => (
          <option key={n} value={n}>
            {n}
          </option>
        ))}
      </select>
      <button
        type="button"
        className={styles.btn}
        onClick={async () => {
          if (testing) {
            setTesting(false);
            setLevel(0);
            await api.settings.stopMicTest().catch(() => {});
          } else if (await start(device.current)) {
            setTesting(true);
          }
        }}
      >
        {testing ? "Stop" : "Test"}
      </button>
    </div>
  );
}

export function GeneralPage({ values }: { values: SettingsValues }) {
  const caps = useCapabilities();
  const save = useSave();
  const theme = useTheme();
  return (
    <div className={styles.card}>
      {caps.hotkeyConfig && (
        <Row title="Shortcut" hint="Hold to talk. Tap once to go hands-free, tap again to stop.">
          <Shortcut values={values} />
        </Row>
      )}
      <Row
        title="Microphone"
        hint={
          values.devicesError
            ? "Couldn't list microphones: " + values.devicesError
            : "A change applies after the service restarts."
        }
      >
        <Microphone values={values} />
      </Row>
      <Row title="Sounds" hint="A soft chime when a dictation starts and stops.">
        <Switch checked={values.sounds} label="Sounds" onChange={(on) => save("sounds", on)} />
      </Row>
      <Row title="Appearance" hint="System follows your computer's light or dark setting.">
        <Seg
          options={THEMES}
          value={theme.choice}
          label="Appearance"
          onPick={(v) => theme.setChoice(v as ThemeChoice)}
        />
      </Row>
    </div>
  );
}
