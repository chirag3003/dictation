/**
 * Home: the shortcut reminder and the Dictation history, ported from the
 * current Hub's js/home.js. History is grouped by day, searched as the
 * user types (150 ms), and deletions hide at once with a 5 s Undo.
 *
 * Refreshing on window focus refetches the history — and never commits a
 * pending deletion — unless an input has focus. It is the only query that
 * refetches on focus.
 */
import { Fragment, useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigation } from "../../app/navigation";
import { Icon } from "../../components/ui/Icon";
import { useToast } from "../../components/ui/Toast";
import { useUndo } from "../../components/ui/Undo";
import type { HistoryEntry } from "../../hub/contract";
import { useCapabilities, useConnection, useHistory, useHub, useSummary } from "../../hub/react";
import { HELPER_DOWN } from "../../shell/StatusCard";
import { stagesLine } from "../../lib/hub-logic/logic";
import { copyToClipboard } from "./clipboard";
import { greeting, groupByDay, hotkeyKeys, SEARCH_DEBOUNCE_MS } from "./logic";
import styles from "./HomeScreen.module.css";

/** The explanatory states, with the current wording. The systemctl hint
 *  is shown only behind the service-start-hint capability. */
const STATES = {
  "service-down": [
    "Dictation isn't running",
    "The background service has stopped, so nothing can be dictated or shown here.",
    "systemctl --user start dictationd",
  ],
  "history-off": ["History is off", "Turn it on in Settings › History & privacy to keep past dictations here."],
  loading: ["Getting ready", "The speech model is loading. Your history will appear in a moment."],
} as const;

const errText = (e: unknown) => String((e as Error)?.message || e);

/** Search-as-you-type: the query settles before the history refetches. */
function useDebounced<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setSettled(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return settled;
}

export function HomeScreen() {
  const api = useHub();
  const capabilities = useCapabilities();
  const summary = useSummary();
  const connection = useConnection();
  const toast = useToast();
  const { navigate } = useNavigation();
  const queryClient = useQueryClient();

  const [query, setQuery] = useState("");
  const debounced = useDebounced(query, SEARCH_DEBOUNCE_MS);
  const { data: page, error, refetch } = useHistory(debounced);

  const [openId, setOpenId] = useState<number | null>(null);
  const [showHint, setShowHint] = useState(false);
  const [hidden, setHidden] = useState<ReadonlySet<number>>(() => new Set());

  // The shared Undo provider keeps at most one deletion pending: a new
  // one, leaving the screen or closing the Hub commits it. Refreshing
  // never does (below).
  const undo = useUndo();

  // Refresh the history when the window regains focus, unless the user is
  // typing; the pending deletion stays pending and Undo keeps working.
  useEffect(() => {
    const refresh = () => {
      if (document.activeElement?.matches("input")) return;
      void queryClient.invalidateQueries({ queryKey: ["history", "list", debounced] });
    };
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [queryClient, debounced]);

  const copyEntry = async (e: HistoryEntry, kind: "text" | "transcript", message: string) => {
    try {
      const text =
        kind === "text" ? await api.history.copy({ id: e.id }) : await api.history.copyTranscript({ id: e.id });
      await copyToClipboard(text);
      toast.show(message);
    } catch (err) {
      toast.show(errText(err));
    }
  };

  const insertAgain = async (e: HistoryEntry) => {
    // On success Rust has already hidden the Hub and quits it (the spec);
    // on failure the Hub is back and the error is for the user.
    try {
      await api.history.reinsert({ id: e.id });
    } catch (err) {
      toast.show(errText(err));
    }
  };

  const remove = (e: HistoryEntry) => {
    undo.defer("Deleted dictation", {
      hide: () => setHidden((h) => new Set(h).add(e.id)),
      restore: () =>
        setHidden((h) => {
          const next = new Set(h);
          next.delete(e.id);
          return next;
        }),
      commit: async () => {
        try {
          await api.history.delete({ id: e.id });
          // The engine no longer has the entry: it stays hidden here too,
          // so the cached list can never flash it back between refetches.
        } catch (err) {
          toast.show(errText(err));
          setHidden((h) => {
            const next = new Set(h);
            next.delete(e.id);
            return next;
          });
        }
      },
    });
  };

  const entryView = (e: HistoryEntry) => {
    const app = e.targetApp || "Unknown app";
    const time = new Date(e.timeMs).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
    const open = openId === e.id;
    return (
      <article key={e.id} className={styles.entry}>
        <div className={styles.appIcon} aria-hidden="true">
          {app[0].toUpperCase()}
        </div>
        <div className={styles.body}>
          <div className={styles.meta}>
            <b>{app}</b>
            <span className={styles.faint}>{time}</span>
          </div>
          <div className={styles.text}>{e.text}</div>
          {open && (
            <div className={styles.details}>
              {e.transcript && e.transcript !== e.text && (
                <div>
                  <span className={styles.faint}>What you said · </span>
                  {e.transcript}
                </div>
              )}
              <div className={styles.mono}>
                {[
                  e.model || "unknown model",
                  `${e.latencyMs} ms`,
                  e.insertionMethod || "not inserted",
                  e.style ? `Style: ${e.style}` : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </div>
              <div className={styles.mono}>{stagesLine(e)}</div>
            </div>
          )}
          <div className={styles.acts}>
            <button type="button" className={styles.ghost} onClick={() => void copyEntry(e, "text", "Copied")}>
              <Icon name="copy" />
              Copy
            </button>
            {capabilities.insertAgain && (
              <button type="button" className={styles.ghost} onClick={() => void insertAgain(e)}>
                <Icon name="insert" />
                Insert again
              </button>
            )}
            {e.transcript && (
              <button
                type="button"
                className={styles.ghost}
                onClick={() => void copyEntry(e, "transcript", "Copied what you said")}
              >
                Copy what you said
              </button>
            )}
            <button
              type="button"
              className={styles.ghost}
              aria-expanded={open}
              onClick={() => setOpenId(open ? null : e.id)}
            >
              {open ? "Hide details" : "Details"}
            </button>
            <button type="button" className={`${styles.ghost} ${styles.del}`} aria-label="Delete" onClick={() => remove(e)}>
              <Icon name="trash" size={15} />
            </button>
          </div>
        </div>
      </article>
    );
  };

  let body: ReactNode = null;
  if (connection === "bridge-unavailable") {
    // The Hub's own helper crashed: not the same thing as Dictation being
    // stopped, and "Try again" can't help; restarting the Hub does.
    body = <EmptyState title={HELPER_DOWN.title} detail={HELPER_DOWN.detail} />;
  } else if (error) {
    body = <EmptyState title="Couldn't load history" detail={errText(error)} />;
  } else if (page && page.state !== "ok") {
    const [title, detail, cmd] = STATES[page.state];
    body = (
      <EmptyState title={title} detail={detail}>
        <div className={styles.stateActions}>
          <button type="button" className={styles.btn} onClick={() => void refetch()}>
            Try again
          </button>
          {cmd &&
            (capabilities.serviceStartHint &&
            (showHint ? (
              <code key="cmd" className={styles.mono}>
                {cmd}
              </code>
            ) : (
              <button type="button" className={styles.btn} onClick={() => setShowHint(true)}>
                Show details
              </button>
            )))}
        </div>
      </EmptyState>
    );
  } else if (page) {
    const entries = page.entries.filter((e) => !hidden.has(e.id));
    body = entries.length ? (
      <>
        {groupByDay(entries).map(([label, es]) => (
          <Fragment key={label}>
            <h2 className={styles.group}>{label}</h2>
            <div className={styles.card}>{es.map(entryView)}</div>
          </Fragment>
        ))}
      </>
    ) : query.trim() ? (
      <EmptyState title="Nothing matches" detail="Try a different word." />
    ) : (
      <EmptyState title="No dictations yet" detail="Hold your shortcut anywhere you can type, and speak." />
    );
  }

  return (
    <>
      <h1>{greeting()}</h1>
      <div className={styles.hotkey}>
        <div className={styles.keys}>
          {hotkeyKeys(summary.data?.hotkey ?? "").map((k, i) => (
            <kbd key={i}>{k}</kbd>
          ))}
        </div>
        <p>
          <b>Hold to talk</b>, release to insert. <b>Tap</b> to go hands-free, tap again to stop. Esc cancels.
        </p>
        {capabilities.hotkeyConfig && (
          <button type="button" className={styles.btn} onClick={() => navigate({ name: "settings", section: "general" })}>
            Change shortcut
          </button>
        )}
      </div>
      <label className={styles.field}>
        <Icon name="search" size={16} />
        <input
          value={query}
          placeholder="Search your dictations"
          aria-label="Search history"
          onChange={(e) => setQuery(e.target.value)}
        />
      </label>
      <div>{body}</div>
    </>
  );
}

/** The empty-state block of the history: `empty()` in the current Hub. */
function EmptyState({
  title,
  detail,
  children,
}: {
  title: string;
  detail: string;
  children?: ReactNode;
}) {
  return (
    <div className={styles.empty}>
      <strong>{title}</strong>
      {detail}
      {children}
    </div>
  );
}
