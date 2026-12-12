/**
 * The mock's first-run Setup: the "setup done" flag, the GNOME Shell
 * extension's state and what the model step still has to download.
 *
 * The flag is live state, like the engine's file: finishing Setup makes
 * `setup.status` report `done`, so the next launch opens Home. Enabling
 * the extension follows hub.Setup.EnableExtension: only a `disabled`
 * extension (installed, known to the Shell, turned off) can be enabled
 * here; anything else comes back unchanged, with its message.
 */
import { HubError } from "../../api";
import type { ExtStatus, SetupPlan } from "../../contract";
import type { ExtensionState, Scenario } from "./scenarios";

/** The message the current Hub shows for each extension state. */
const EXT_MESSAGE: Record<ExtensionState, string> = {
  enabled: "",
  disabled: "The Dictation extension is installed but turned off.",
  "needs-logout":
    "The extension was installed after you logged in. Log out and back in, then reopen setup to enable it.",
  missing: "The Dictation GNOME Shell extension is not installed; reinstall the dictation package.",
  unknown:
    "GNOME Shell can't be reached; enable the extension with: gnome-extensions enable dictation@chirag3003.github.io",
};

const status = (state: ExtensionState): ExtStatus => ({ state, message: EXT_MESSAGE[state] });

interface Deps {
  scenario(): Scenario;
  /** Where each stage runs, from the Providers mock. */
  plan(): SetupPlan;
}

export function createSetupMock({ scenario, plan }: Deps) {
  // Finishing Setup and enabling the extension override the scenario, so
  // switching scenario in the dev panel still starts each one over.
  let finished = false;
  let enabled = false;
  const extension = (): ExtensionState =>
    enabled ? "enabled" : (scenario().extension ?? "enabled");

  return {
    "setup.status": () => {
      if (scenario().setupStatusFails) throw new HubError("engine", "Couldn't read setup status.");
      return { done: scenario().setupDone || finished, extension: status(extension()) };
    },
    "setup.plan": () => {
      if (scenario().connection === "service-down") {
        // Without the service the engine falls back to the offline path.
        return { speechCloud: false, cleanupCloud: false, speechDownload: true };
      }
      return plan();
    },
    "setup.finish": () => {
      finished = true;
      return null;
    },
    "setup.enableExtension": () => {
      if (extension() === "disabled") enabled = true;
      return status(extension());
    },
  };
}
