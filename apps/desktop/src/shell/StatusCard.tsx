import { useConnection, useSummary } from "../hub/react";
import type { Connection } from "../hub/connection";
import styles from "./StatusCard.module.css";

const CARD: Record<Connection, { tone: string; title: string; detail?: string }> = {
  checking: { tone: "ok", title: "Checking…" },
  connected: { tone: "ok", title: "Ready to dictate" },
  loading: { tone: "loading", title: "Loading the model…" },
  "service-down": { tone: "down", title: "Dictation isn't running", detail: "Open Home for details." },
  "bridge-unavailable": { tone: "down", title: "The Hub's helper isn't running", detail: "Restart the Hub to try again." },
  incompatible: { tone: "down", title: "Hub and engine don't match", detail: "Update Dictation to continue." },
  unknown: { tone: "ok", title: "Status unknown" },
};

/** "<Super>z" becomes "Super z". */
const readableHotkey = (h: string) => h.replace(/[<>]/g, " ").trim();

/** The sidebar card that says, in plain words, whether Dictation is ready. */
export function StatusCard() {
  const connection = useConnection();
  const summary = useSummary();
  const card = CARD[connection];

  let detail = card.detail ?? "";
  if ((connection === "connected" || connection === "loading") && summary.data) {
    detail =
      (summary.data.cleanupLLM ? "Smart cleanup" : "Basic cleanup") +
      (summary.data.hotkey ? " · " + readableHotkey(summary.data.hotkey) : "");
  }

  return (
    <div className={styles.status} data-tone={card.tone} data-connection={connection}>
      <b>{card.title}</b>
      <small>{detail}</small>
    </div>
  );
}
