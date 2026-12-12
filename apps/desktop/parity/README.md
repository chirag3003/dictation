# Visual parity harness

Temporary tooling that checks the new Hub **looks like** the current Wails
Hub. It is deleted at cutover, when the Wails Hub goes away.

```
pnpm parity          # from apps/desktop; or: moon run desktop:parity
```

One command builds the harness, serves both Hubs, screenshots every scenario
in Playwright's **WebKit** (the closest match to the WebKitGTK the current Hub
runs in), and pixel-diffs each pair with a small tolerance. It prints a line
per scenario and exits non-zero when any differs; `.artifacts/report.html`
shows the current Hub, the new Hub and the diff side by side for each.

## How it works

- The **current Hub's frontend runs unmodified**: `serve.ts` serves
  `packages/engine/cmd/dictation-hub/frontend` at `/` exactly as Wails does,
  with `shim/wails-runtime.ts` standing in for Wails at `/wails/runtime.js`.
  The shim answers `main.HubService.*` calls from the **same mock fixtures**
  the new Hub's mock adapter uses (`src/hub/adapters/mock`), driven by the
  same `?scenario=` names.
- The **new Hub** is served as `parity/hub/entry.tsx`: the real `<App>` on the
  mock adapter, without the dev panel. A tiny driver on `window.__parity`
  opens the toast and dialog the current Hub opens from its own UI, until the
  new Hub's screens trigger them themselves.

## Adding a scenario

One entry in `scenarios.ts` — screen, theme, mock scenario:

```ts
{ screen: "status-card", theme: "dark", mock: "loading" },
```

Screens (what is prepared and captured in each Hub) live in `screens.ts`.
Later screen tickets add their screen there once, then declare scenarios.

## Requirements

- Playwright's WebKit browser and its libraries:
  `npx playwright install webkit` and `sudo npx playwright install-deps webkit`.
- Everything else is local. The app and the harness make no network calls.
