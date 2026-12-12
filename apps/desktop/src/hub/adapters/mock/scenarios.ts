import { HUB_API_VERSION, type Capabilities, type ConnectionState } from "../../contract";

/** The GNOME Shell extension's state, as first-run Setup sees it
 *  (`hub.ExtStatus`): only a `disabled` one can be enabled from the Hub. */
export type ExtensionState = "enabled" | "disabled" | "needs-logout" | "missing" | "unknown";

/** What the mock engine looks like in one situation. */
export interface Scenario {
  label: string;
  /** Whether first-run setup has been completed. */
  setupDone: boolean;
  /** `setup.status` fails, so the Hub should open on Home. */
  setupStatusFails: boolean;
  connection: ConnectionState;
  capabilities: Capabilities;
  apiVersion: number;
  /** The Personal dictionary's state on the Dictionary screen: no entries,
   *  or a file the engine can't read. Omitted is the normal fixture. */
  dictionary?: "empty" | "error";
  /** History is turned off in Settings › History & privacy. */
  historyOff?: boolean;
  /** The model lists start with a download frozen part-way, or with
   *  nothing downloaded at all (a fresh install). */
  models?: "downloading" | "none";
  /** Downloads started on the Models screen stop with an error. */
  downloadsFail?: boolean;
  /** The GNOME Shell extension's state in Setup's Desktop integration
   *  step. Omitted is `enabled`, the state of a working GNOME desktop. */
  extension?: ExtensionState;
  /** No Providers are set up yet (Settings › Providers and Setup's
   *  "Add a Provider"). Omitted is the one Provider of the fixtures. */
  providers?: "none";
  /** The Speech stage already runs in the Cloud, with consent: Setup has
   *  nothing to download for it. */
  speechCloud?: boolean;
  /** The Cleanup stage already runs in the Cloud, with consent. */
  cleanupCloud?: boolean;
}

export const ALL_CAPABILITIES: Capabilities = {
  hotkeyConfig: true,
  focusedAppDetection: true,
  formattedInsertion: true,
  insertAgain: true,
  gnomeExtension: true,
  rightCtrl: true,
  installedApps: true,
  serviceStartHint: true,
  nativeWindowControls: false,
};

export const NO_CAPABILITIES: Capabilities = {
  hotkeyConfig: false,
  focusedAppDetection: false,
  formattedInsertion: false,
  insertAgain: false,
  gnomeExtension: false,
  rightCtrl: false,
  installedApps: false,
  serviceStartHint: false,
  nativeWindowControls: false,
};

/** Linux/GNOME: everything the engine can do, and our own window buttons. */
export const LINUX_CAPABILITIES: Capabilities = ALL_CAPABILITIES;

/** macOS: no GNOME extension, no systemd hint, no right-Ctrl choice, and
 *  native traffic lights instead of our buttons. */
export const MACOS_CAPABILITIES: Capabilities = {
  ...ALL_CAPABILITIES,
  gnomeExtension: false,
  rightCtrl: false,
  serviceStartHint: false,
  nativeWindowControls: true,
};

/** Windows: as macOS, but with our own window buttons. */
export const WINDOWS_CAPABILITIES: Capabilities = {
  ...ALL_CAPABILITIES,
  gnomeExtension: false,
  rightCtrl: false,
  serviceStartHint: false,
};

const ready: Scenario = {
  label: "Ready",
  setupDone: true,
  setupStatusFails: false,
  connection: "connected",
  capabilities: ALL_CAPABILITIES,
  apiVersion: HUB_API_VERSION,
};

export const SCENARIOS = {
  ready,
  // First run: Setup, with nothing downloaded and the extension installed
  // but still turned off, which is what a fresh install looks like.
  "first-run": { ...ready, label: "First run", setupDone: false, extension: "disabled", models: "none" },
  loading: { ...ready, label: "Loading the model", connection: "loading" },
  "service-down": { ...ready, label: "Service down", connection: "service-down" },
  "capabilities-off": { ...ready, label: "Capabilities off", capabilities: NO_CAPABILITIES },
  "setup-status-fails": { ...ready, label: "SetupStatus fails", setupStatusFails: true },
  "bridge-unavailable": { ...ready, label: "Helper crashed", connection: "bridge-unavailable" },
  incompatible: { ...ready, label: "Incompatible engine", apiVersion: HUB_API_VERSION + 1 },
  "dictionary-empty": { ...ready, label: "Dictionary empty", dictionary: "empty" },
  "dictionary-error": { ...ready, label: "Dictionary unreadable", dictionary: "error" },
  // The Styles screen's empty state: no Styles at all. The engine always
  // ships a Default, so only the mock can be in this state.
  "styles-empty": { ...ready, label: "No Styles" },
  "history-off": { ...ready, label: "History off", historyOff: true },
  "models-downloading": { ...ready, label: "Models downloading", models: "downloading" },
  "models-download-fails": { ...ready, label: "Model downloads fail", downloadsFail: true },
  // Settings › Providers: nothing set up, and Cleanup already in the Cloud.
  // First run in the states Setup's own steps can be in: a download part
  // way through, no Provider to pick yet, Speech already in the Cloud, an
  // extension that can't be enabled from here, and a desktop with no
  // GNOME extension at all (the step is dropped).
  "setup-model-ready": {
    ...ready,
    label: "Setup, model ready",
    setupDone: false,
    extension: "disabled",
  },
  "setup-downloading": {
    ...ready,
    label: "Setup, model downloading",
    setupDone: false,
    extension: "disabled",
    models: "downloading",
  },
  "setup-no-providers": {
    ...ready,
    label: "Setup, no Providers",
    setupDone: false,
    extension: "disabled",
    models: "none",
    providers: "none",
  },
  "setup-speech-cloud": {
    ...ready,
    label: "Setup, Speech in the Cloud",
    setupDone: false,
    extension: "disabled",
    models: "none",
    speechCloud: true,
  },
  "setup-extension-missing": {
    ...ready,
    label: "Setup, extension missing",
    setupDone: false,
    extension: "missing",
  },
  "setup-no-gnome": {
    ...ready,
    label: "Setup without GNOME",
    setupDone: false,
    capabilities: { ...ALL_CAPABILITIES, gnomeExtension: false },
  },
  "providers-none": { ...ready, label: "No Providers", providers: "none" },
  "stage-cloud": { ...ready, label: "Cleanup in the Cloud", cleanupCloud: true },
  // Platform presets: the capabilities a native engine on that platform
  // reports, so each Hub can be previewed on any machine. Linux is the
  // fully-featured engine today (ALL_CAPABILITIES).
  "platform-linux": { ...ready, label: "Platform: Linux/GNOME", capabilities: LINUX_CAPABILITIES },
  "platform-macos": { ...ready, label: "Platform: macOS", capabilities: MACOS_CAPABILITIES },
  "platform-windows": { ...ready, label: "Platform: Windows", capabilities: WINDOWS_CAPABILITIES },
  "service-down-caps-off": {
    ...ready,
    label: "Service down, capabilities off",
    connection: "service-down",
    capabilities: NO_CAPABILITIES,
  },
} as const satisfies Record<string, Scenario>;

export type ScenarioName = keyof typeof SCENARIOS;
export const SCENARIO_NAMES = Object.keys(SCENARIOS) as ScenarioName[];
