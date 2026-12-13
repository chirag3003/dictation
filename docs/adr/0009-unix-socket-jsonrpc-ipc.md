# Non-Linux platforms use JSON-RPC 2.0 over Unix domain sockets for background service IPC

On Linux, the background service (`dictationd`), the Tauri Hub sidecar (`dictation-hub-bridge`), the CLI and the GNOME Shell extension talk over D-Bus, which does not exist on Windows or macOS. Rather than introducing a Windows-only Named Pipe layer and a separate macOS layer, non-Linux platforms communicate with `dictationd` using newline-delimited JSON-RPC 2.0 over an `AF_UNIX` domain socket (supported natively on Windows 10 1803+ and macOS) in the user's private local data directory, behind a platform-agnostic service IPC interface. Linux keeps D-Bus so the GNOME Shell extension stays unchanged.

## Considered options

- **Windows Named Pipes (`\\.\pipe\...`).** Idiomatic on Windows with explicit DACLs, but requires a Windows-only library and a second transport later for macOS.
- **Localhost HTTP / WebSocket.** Cross-platform and easy to inspect, but requires dynamic port discovery and a shared auth token file.
- **Replace D-Bus on Linux too.** Would simplify to one transport, but would force rewriting the GNOME Shell extension's D-Bus proxy layer for no user-visible benefit.
