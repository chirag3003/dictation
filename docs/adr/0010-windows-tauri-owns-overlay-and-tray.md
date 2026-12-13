# On Windows, a resident Tauri shell owns the Overlay and system tray while `dictationd` stays separate

Windows has no desktop-shell extension like GNOME Shell, so the app must draw its own Overlay and system tray. Rather than building and maintaining a separate native Win32/Direct2D UI in Go, `dictation-desktop.exe` (Tauri) stays resident in the system tray (hiding the Hub window on close instead of quitting) and renders the Overlay as a second frameless, always-on-top, non-activating (`WS_EX_NOACTIVATE`) Tauri window sharing the Hub's React design system. `dictationd.exe` remains a separate, detached Go background service (preserving ADR 0003 so restarting or crashing Tauri never unloads models), launched on demand by `dictation-desktop.exe` at login via a single `HKCU\...\Run` entry, with `dictation-hub-bridge` remaining Tauri's single RPC and event bridge to `dictationd` (preserving ADR 0008).

## Considered options

- **Native Win32/Direct2D Overlay and tray inside `dictationd`, Tauri Hub opened on demand.** Uses less idle RAM because WebView2 is not kept resident, but duplicates the Overlay UI and design system in a separate Win32 codebase.
- **Single-process Tauri app owning models directly.** Eliminates a process, but violates ADR 0003: a WebView2 crash or restart would unload the Speech model and Cleanup model.
- **Two independent login autostart entries (`dictationd.exe` and `dictation-desktop.exe`).** More decoupled, but still requires Tauri to start `dictationd.exe` on first manual launch after install anyway.
