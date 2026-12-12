/**
 * Setup › Desktop integration: enable the GNOME Shell extension, which
 * provides the shortcut, the Overlay and Insertion. Ported from the
 * current Hub's js/setup.js (`integration`).
 *
 * The step is shown only where the engine has the extension; the Hub
 * never checks the OS name. An extension that can't be enabled from here
 * (missing, or installed after login) keeps the engine's own message, and
 * Setup can still be continued.
 */
import { useQueryClient } from "@tanstack/react-query";
import { useHub } from "../../hub/react";
import { useToast } from "../../components/ui/Toast";
import { useSetupStatus } from "./hooks";
import { errText, Row, StepError } from "./parts";
import styles from "./Setup.module.css";

export function IntegrationStep({ nav }: { nav: (canNext: boolean, nextLabel?: string) => React.ReactNode }) {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const status = useSetupStatus();

  if (status.isError) return <StepError error={status.error} nav={nav(true)} />;
  if (!status.data) return null;

  const ext = status.data.extension;
  const ok = ext.state === "enabled";
  const refresh = () => qc.invalidateQueries({ queryKey: ["setup"] });

  const enable = async () => {
    try {
      const r = await api.setup.enableExtension();
      // A state other than "enabled" says why it couldn't be turned on.
      if (r.state !== "enabled") toast.show(r.message);
    } catch (e) {
      toast.show(errText(e));
    }
    await refresh();
  };

  return (
    <>
      <h1>Connect to your desktop</h1>
      <p className="lede">
        A small desktop extension provides the shortcut, the overlay and typing into apps.
      </p>
      <div className={styles.card}>
        <Row title="Desktop extension" hint={ok ? "Enabled" : ext.message}>
          {ok ? (
            <span className={`${styles.chip} ${styles.sage}`}>Enabled</span>
          ) : ext.state === "disabled" ? (
            <button type="button" className={`${styles.btn} ${styles.primary}`} onClick={() => void enable()}>
              Enable
            </button>
          ) : (
            <button type="button" className={styles.btn} onClick={() => void refresh()}>
              Check again
            </button>
          )}
        </Row>
      </div>
      {nav(true, ok ? "Next" : "Continue anyway")}
    </>
  );
}
