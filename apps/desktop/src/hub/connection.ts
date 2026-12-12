import { HUB_API_VERSION, type ConnectionState, type HistoryPage, type PlatformInfo } from "./contract";
import { HubError } from "./api";

/** `checking` while the first answers are pending; `unknown` if they failed for another reason. */
export type Connection = ConnectionState | "checking" | "unknown";

interface Inputs {
  info?: PlatformInfo;
  infoError?: unknown;
  page?: HistoryPage;
  pageError?: unknown;
}

const isBridgeDown = (e: unknown) => e instanceof HubError && e.code === "bridge-unavailable";

/**
 * The one place that decides the connection state the UI shows. The Hub's
 * own helper being gone and an API version mismatch come from `platform.info`;
 * the background service's state comes from the History page.
 */
export function deriveConnection({ info, infoError, page, pageError }: Inputs): Connection {
  if (isBridgeDown(infoError) || isBridgeDown(pageError)) return "bridge-unavailable";
  if (info && info.apiVersion !== HUB_API_VERSION) return "incompatible";
  if (page) {
    if (page.state === "loading") return "loading";
    if (page.state === "service-down") return "service-down";
    return "connected";
  }
  if (infoError || pageError) return "unknown";
  return "checking";
}
