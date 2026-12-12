/**
 * The parity harness's host page for the new Hub: the real `<App>` on the
 * mock adapter, without the dev panel, in a page the harness can drive.
 *
 * The scenario comes from `?scenario=`. A tiny driver installed on `window`
 * opens the toasts and dialogs the current Hub opens from its own UI, since
 * the new Hub's screens don't trigger them yet; when they do, the screen
 * drivers in `screens.ts` switch to the real interactions.
 */
import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";
import "../../src/styles/tokens.css";
import "../../src/styles/base.css";
import { App } from "../../src/app/App";
import { createMockAdapter, SCENARIO_NAMES, type ScenarioName } from "../../src/hub/adapters/mock";
import { useConfirm } from "../../src/components/ui/Dialog";
import { useToast } from "../../src/components/ui/Toast";
import { DIALOG, TOAST_TEXT, type ParityDriver } from "../constants.ts";

function Driver() {
  const toast = useToast();
  const confirm = useConfirm();
  useEffect(() => {
    const driver: ParityDriver = {
      toast: (text = TOAST_TEXT) => toast.show(text),
      confirm: (options = DIALOG) => {
        void confirm(options);
      },
    };
    window.__parity = driver;
    return () => {
      if (window.__parity === driver) delete window.__parity;
    };
  }, [toast, confirm]);
  return null;
}

const wanted = new URLSearchParams(location.search).get("scenario") ?? "ready";
const name: ScenarioName = (SCENARIO_NAMES as readonly string[]).includes(wanted)
  ? (wanted as ScenarioName)
  : "ready";
const { api, controller } = createMockAdapter(name);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App runtime={{ api, mock: controller }} devTools={<Driver />} />
  </StrictMode>,
);
