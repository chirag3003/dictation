import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import "./styles/tokens.css";
import "./styles/base.css";
import { App } from "./app/App";
import { installCloseRequestedHook } from "./app/window";
import { createHubRuntime } from "./hub/select";
import { installLogForwarding } from "./lib/logging";

async function start() {
  const params = new URLSearchParams(window.location.search);
  if (params.get("window") === "overlay") {
    const { OverlayApp } = await import("./overlay/OverlayApp");
    createRoot(document.getElementById("root")!).render(
      <StrictMode>
        <OverlayApp />
      </StrictMode>,
    );
    return;
  }

  installLogForwarding();
  const runtime = await createHubRuntime();
  let root: ReactNode = <App runtime={runtime} />;

  // Development only: DEV is a build-time literal, so this block and the
  // panel it imports are removed from production bundles.
  if (import.meta.env.DEV && runtime.mock) {
    const { MockRoot } = await import("./dev/MockRoot");
    root = <MockRoot runtime={runtime} />;
  }

  void installCloseRequestedHook();
  createRoot(document.getElementById("root")!).render(<StrictMode>{root}</StrictMode>);
}

void start();
