# The Hub is a Tauri app that reaches the Go Hub logic through a JSON-RPC sidecar

The Hub is moving from Wails to Tauri v2 with React and TypeScript, so that one Hub codebase serves Linux, macOS and Windows while each platform gets its own native engine (with shared logic). Tauri does not run Go, and we don't want to rewrite the tested logic in `internal/hub`. That logic covers settings, the Personal dictionary, Styles, model downloads, the microphone test, and the D-Bus calls to the background service. So Rust starts a Go sidecar, `dictation-hub-bridge`, which wraps `internal/hub` and `dbusapi` and speaks JSON-RPC 2.0 as newline-delimited JSON over stdin/stdout. Rust stays thin: it manages the window and the sidecar, and exposes one allow-listed `hub_call` command and an event channel. React reaches the Hub logic only through a typed, Zod-validated `HubAPI`, which has a mock adapter for development without the engine.

## Considered options

- **Keep Wails and move the frontend to React.** Wails is cross-platform too and calls Go directly, so it is the cheapest route to one UI codebase. We chose Tauri for its desktop plugin ecosystem and its tooling for packaging on each platform, at the cost of adding Rust and an IPC hop.
- **Separate native apps per platform.** A native look, but three UI codebases for a window that is mostly settings. The parts that must feel native (hotkey, Overlay, Insertion) live in the engine and the platform layer, not in the Hub.
- **Rewrite the Hub logic in Rust.** One fewer process, but it duplicates tested Go code and splits the logic between two languages.
- **Talk only to the background service over D-Bus.** About half of the Hub's work happens locally, not in the service, and D-Bus doesn't exist on macOS or Windows.
- **A localhost HTTP server or socket instead of stdio.** It would need ports or socket discovery and authentication. With stdio, Rust owns the sidecar's whole lifetime.

## Consequences

- The project now uses four languages: TypeScript (Hub), Rust (Tauri shell), Go (engine and sidecar), and GJS (GNOME extension).
- The sidecar must release the microphone when its stdin closes, so a crashed Hub never leaves the mic open. If the sidecar dies, Rust restarts it with backoff, and the Hub shows that as its own connection state, distinct from the background service not running.
- The sidecar's responses are a contract between Go and TypeScript. Go tests write golden JSON for each method, and Vitest parses each file with the matching Zod schema.
- The sidecar is built for Linux only until there are native engines for other platforms. Until then the macOS and Windows builds run on the mock adapter, which a build-time flag keeps out of production builds.
- The Wails Hub (`dictation-hub`) stays installed and remains what GNOME's "Open Hub" opens. The Tauri Hub (`dictation-desktop`, identifier `codes.chirag.dictation`) runs alongside it until a separate cutover decision. Until then the Wails Hub frontend gets bug fixes only.
- On macOS the Hub uses the native traffic-light window controls, which amends ADR 0006.
