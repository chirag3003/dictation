import { HUB_API_VERSION, type Capabilities, type ConnectionState } from "../../contract";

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
  /** The Models screen starts with a download frozen part-way. */
  models?: "downloading";
  /** Downloads started on the Models screen stop with an error. */
  downloadsFail?: boolean;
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
  "first-run": { ...ready, label: "First run", setupDone: false },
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
  "providers-none": { ...ready, label: "No Providers" },
  "stage-cloud": { ...ready, label: "Cleanup in the Cloud" },
  "service-down-caps-off": {
    ...ready,
    label: "Service down, capabilities off",
    connection: "service-down",
    capabilities: NO_CAPABILITIES,
  },
} as const satisfies Record<string, Scenario>;

export type ScenarioName = keyof typeof SCENARIOS;
export const SCENARIO_NAMES = Object.keys(SCENARIOS) as ScenarioName[];
