import { useEffect, useState } from "react";
import {
  FLASH_DURATION_MS,
  initialOverlayState,
  overlayStatusLabel,
  reduceOverlayEvent,
  type OverlayEvent,
  type OverlayState,
} from "./overlayLogic";
import "./overlay.css";

export function OverlayApp() {
  const [state, setState] = useState<OverlayState>(initialOverlayState);

  useEffect(() => {
    document.documentElement.classList.add("overlay-window");
    let unlisten: (() => void) | undefined;
    let cancelled = false;

    void (async () => {
      try {
        const { listen } = await import("@tauri-apps/api/event");
        const fn = await listen<OverlayEvent>("overlay-event", (ev) => {
          setState((prev) => reduceOverlayEvent(prev, ev.payload));
        });
        if (cancelled) {
          fn();
        } else {
          unlisten = fn;
        }
      } catch {
        // Non-Tauri browser preview.
      }
    })();

    return () => {
      cancelled = true;
      unlisten?.();
    };
  }, []);

  useEffect(() => {
    if (!state.flash) return;
    const timer = window.setTimeout(() => {
      setState((prev) => ({ ...prev, flash: null }));
    }, FLASH_DURATION_MS);
    return () => window.clearTimeout(timer);
  }, [state.flash]);

  const visible =
    state.phase === "listening" ||
    state.phase === "finishing" ||
    state.phase === "inserting" ||
    state.flash !== null;

  if (!visible) {
    return null;
  }

  const toneClass = state.flash
    ? `overlay-pill--${state.flash.kind}`
    : `overlay-pill--${state.phase}`;

  return (
    <div className="overlay-root">
      <div className={`overlay-pill ${toneClass}`}>
        <div className="overlay-row">
          <span className="overlay-dot" aria-hidden="true" />
          <span className="overlay-label">{overlayStatusLabel(state)}</span>
          {state.cloudActive && <span className="overlay-badge">☁ Cloud</span>}
          {state.styleName && <span className="overlay-badge">{state.styleName}</span>}
          {state.phase === "listening" && (
            <div className="overlay-wave" aria-hidden="true">
              {state.bars.map((h, i) => (
                <span key={i} className="overlay-bar" style={{ height: `${h}px` }} />
              ))}
            </div>
          )}
        </div>
        {state.liveText && <div className="overlay-live">{state.liveText}</div>}
      </div>
    </div>
  );
}
