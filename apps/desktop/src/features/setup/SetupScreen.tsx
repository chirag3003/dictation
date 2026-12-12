/**
 * First-run Setup: a welcome, then Microphone, Speech model, Desktop
 * integration and a practice Dictation. It fills the window with no
 * sidebar (the Shell leaves it out for this route) and ends on Home, so
 * every later launch opens Home.
 *
 * Ported from the current Hub's js/setup.js, with the same steps, copy and
 * order. Each step is its own component, mounted only while it is being
 * walked: leaving a step (or Setup) releases the microphone and stops the
 * download progress updates with it.
 */
import { useState } from "react";
import { useNavigation } from "../../app/navigation";
import { useCapabilities, useHub } from "../../hub/react";
import { useToast } from "../../components/ui/Toast";
import { IntegrationStep } from "./IntegrationStep";
import { MicStep } from "./MicStep";
import { ModelStep } from "./ModelStep";
import { PracticeStep } from "./PracticeStep";
import { stepsFor } from "./logic";
import { errText, Nav, Progress } from "./parts";
import styles from "./Setup.module.css";

/** The welcome's mark: the Dictation bars, in the big size. */
const MARK = [10, 20, 14, 22, 8];

export function SetupScreen() {
  const api = useHub();
  const toast = useToast();
  const { navigate } = useNavigation();
  const capabilities = useCapabilities();
  // -1 is the welcome; 0 and up are the steps this engine has.
  const [step, setStep] = useState(-1);
  const steps = stepsFor(capabilities);

  /** Record that Setup is done and open Home, as finishing and skipping both do. */
  const finish = async () => {
    try {
      await api.setup.finish();
    } catch (e) {
      toast.show(errText(e));
    }
    navigate({ name: "home" });
  };

  const back = () => setStep((s) => s - 1);
  const next = () => setStep((s) => s + 1);
  const skip = () => void finish();
  const nav = (canNext: boolean, nextLabel?: string) => (
    <Nav canNext={canNext} nextLabel={nextLabel} onBack={back} onNext={next} onSkip={skip} />
  );

  if (step < 0) {
    return (
      <div className={styles.welcome}>
        <div className={styles.mark} aria-hidden="true">
          {MARK.map((h, i) => (
            <i key={i} style={{ height: h }} />
          ))}
        </div>
        <h1>Speak. Your words appear wherever you type.</h1>
        <p>
          Dictation runs entirely on this computer. Nothing you say leaves it. Setup takes about two minutes.
        </p>
        <Progress steps={steps} step={step} />
        <div className={styles.start}>
          <button
            type="button"
            className={`${styles.btn} ${styles.primary} ${styles.bigBtn}`}
            onClick={() => setStep(0)}
          >
            Get started
          </button>
          <button type="button" className={styles.ghost} onClick={skip}>
            Skip setup
          </button>
        </div>
      </div>
    );
  }

  // A step past the last one (Next on the final step) finishes Setup.
  const current = steps[Math.min(step, steps.length - 1)]!;
  return (
    <div className={styles.setup}>
      <Progress steps={steps} step={step} />
      <div className={styles.body}>
        {current.id === "mic" && <MicStep nav={nav(true)} />}
        {current.id === "model" && <ModelStep nav={(canNext) => nav(canNext)} />}
        {current.id === "integration" && <IntegrationStep nav={nav} />}
        {current.id === "practice" && (
          <PracticeStep
            nav={
              <div className={styles.stepNav}>
                <button type="button" className={styles.btn} onClick={back}>
                  Back
                </button>
                <button
                  type="button"
                  className={`${styles.btn} ${styles.primary}`}
                  onClick={() => void finish()}
                >
                  Finish
                </button>
              </div>
            }
            errorNav={nav(true)}
          />
        )}
      </div>
    </div>
  );
}
