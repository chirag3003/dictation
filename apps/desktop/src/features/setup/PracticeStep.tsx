/**
 * Setup › Try it: a practice Dictation in a plain box, so the shortcut
 * has been used once before anything depends on it. Ported from the
 * current Hub's js/setup.js (`practice`).
 */
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useSettings } from "../../hub/react";
import { shortcutText } from "./logic";
import { StepError } from "./parts";
import styles from "./Setup.module.css";

/** `nav` is this step's Back and Finish; `errorNav` the ordinary step
 *  navigation, which is what the current Hub shows when a step fails. */
export function PracticeStep({ nav, errorNav }: { nav: ReactNode; errorNav: ReactNode }) {
  const settings = useSettings();
  const [worked, setWorked] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);

  // The box takes focus, so the shortcut can be tried straight away.
  useEffect(() => {
    box.current?.focus();
  }, [settings.data]);

  if (settings.isError) return <StepError error={settings.error} nav={errorNav} />;
  if (!settings.data) return null;

  return (
    <>
      <h1>Try it</h1>
      <p className="lede">
        Click in the box, hold {shortcutText(settings.data.hotkey)} and say a sentence, then let go. Or tap it once,
        speak, and tap again.
      </p>
      <textarea
        ref={box}
        className={styles.practice}
        aria-label="Practice dictation"
        placeholder="Your words appear here"
        onInput={(e) => {
          // Once something has been dictated the note stays, as today.
          if (e.currentTarget.value.trim()) setWorked(true);
        }}
      />
      <p className={styles.works}>{worked ? "It works. The shortcut and typing into apps are set up." : ""}</p>
      {nav}
    </>
  );
}
