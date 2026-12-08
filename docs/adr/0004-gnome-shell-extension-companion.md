# On GNOME, a thin Shell extension is a required companion

On GNOME Wayland an ordinary app can't type into other apps reliably (no virtual-keyboard protocol, and portal typing drops characters missing from the active layout), can't keep a window on top (no layer-shell), can't learn which app is focused, and can't see a lone modifier key. A GNOME Shell extension can do all of these. So on GNOME we ship a thin GJS extension that handles the hotkey, draws the Overlay, reports the focused app, performs Insertion (input-method commit, falling back to clipboard plus a paste keystroke) and adds a top-bar indicator. It holds no logic of its own and talks to the background service over D-Bus. Without the extension, a limited fallback works through xdg-desktop-portal (GlobalShortcuts, RemoteDesktop): no Overlay and no per-app behaviour.

## Consequences

- The extension must keep up with each GNOME Shell release, since the Shell has no stable extension API.
- To be publishable on extensions.gnome.org it may not bundle binaries, so it stays a pure front end for the service.
- Voice Hold (GPL-2.0) is the closest existing design. We learn from it but copy no code, since this project is MIT.
- Other desktops (KDE, wlroots, X11) get their own implementations of the same hotkey, Insertion, focus and Overlay interfaces. They don't need an extension.
- Choosing the Insertion method stays in the extension, because only the Shell knows whether the focused client has an input-method focus. That includes the list of terminal app ids and window classes (a gsettings key) that decides between Ctrl+V and Ctrl+Shift+V for the paste fallback.
