/**
 * Setup › Microphone: pick a capture device and watch the live level
 * meter, the same mic test Settings › General runs. Ported from the
 * current Hub's js/setup.js (`mic`).
 *
 * The test starts when the step opens and is released when the step is
 * left, the window is closed, or the Hub crashes (the sidecar also stops
 * it when its stdin closes, ADR 0008).
 */
import { useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useHub, useSettings } from "../../hub/react";
import { useToast } from "../../components/ui/Toast";
import { errText, Row, StepError } from "./parts";
import styles from "./Setup.module.css";

/** The meter's bars; the current Hub's setup meter has sixteen. */
const BARS = 16;

export function MicStep({ nav }: { nav: ReactNode }) {
  const api = useHub();
  const toast = useToast();
  const qc = useQueryClient();
  const settings = useSettings();
  const [level, setLevel] = useState(0);

  const values = settings.data;
  const device = values?.device ?? "";
  const ready = values !== undefined;

  // One test per device: it starts with the step and stops when the step
  // is left or the device changes (which restarts it, as today).
  useEffect(() => {
    if (!ready) return;
    let live = true;
    api.settings.startMicTest({ device }).catch((e) => {
      if (live) toast.show(errText(e));
    });
    return () => {
      live = false;
      void api.settings.stopMicTest().catch(() => {});
    };
  }, [api, toast, ready, device]);

  // The meter follows the engine's `mic.level` pushes.
  useEffect(() => api.events.on("mic.level", (e) => setLevel(e.level)), [api]);

  // Closing the window releases the microphone too.
  useEffect(() => {
    const stop = () => void api.settings.stopMicTest().catch(() => {});
    window.addEventListener("pagehide", stop);
    return () => window.removeEventListener("pagehide", stop);
  }, [api]);

  if (settings.isError) return <StepError error={settings.error} nav={nav} />;
  if (!values) return null;

  const names = values.devices.slice();
  if (values.device && !names.includes(values.device)) names.push(values.device);
  const on = Math.round(Math.min(1, Math.sqrt(level) * 2.5) * BARS);

  return (
    <>
      <h1>Check your microphone</h1>
      <p className="lede">Pick your microphone and say something. The bars should move.</p>
      <div className={styles.card}>
        <Row
          title="Microphone"
          hint={values.devicesError ? "Couldn't list microphones: " + values.devicesError : undefined}
        >
          <select
            aria-label="Microphone"
            value={values.device}
            onChange={async (e) => {
              try {
                await api.settings.set({ key: "device", value: e.target.value });
              } catch (err) {
                toast.show(errText(err));
              }
              // The new device comes back through the settings query,
              // which restarts the test above.
              await qc.invalidateQueries({ queryKey: ["settings"] });
            }}
          >
            <option value="">System default</option>
            {names.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </Row>
        <Row title="Level">
          <div className={styles.meter} aria-hidden="true" data-testid="meter" data-level={on}>
            {Array.from({ length: BARS }, (_, i) => (
              <i key={i} className={i < on ? styles.on : ""} style={{ height: i < on ? 6 + (i % 4) * 4 : 4 }} />
            ))}
          </div>
        </Row>
      </div>
      {nav}
    </>
  );
}
