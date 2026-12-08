# Linux desktop integration for a Go dictation app (GNOME 50 Wayland first)

Retrieved: 2026-12-08. Claims link to primary sources: specs, upstream source at the `gnome-50` branches, official repos and docs. **[secondary]** marks anything else. Labels used:

- **Verified locally**: checked on the test machine (Ubuntu 26.04.1, GNOME Shell 50.1, Mutter 50.1, Wayland session, `XDG_CURRENT_DESKTOP=ubuntu:GNOME`).
- **Inferred**: read from source code but not tested with running code.
- **Not verified**: could not be confirmed. Section 11 lists them all.

---

## 0. Summary

- **Hotkey:** the GlobalShortcuts portal works on GNOME 50 and sends **both press (`Activated`) and release (`Deactivated`)**. GNOME implements portal version 1, so there is no `ConfigureShortcuts` until GNOME 51. A host (non-Flatpak) app must register an app ID first. The user confirms shortcuts in a GNOME Settings dialog. Modifier-only shortcuts (for example Right Ctrl alone) cannot be entered there, and probably would not report release anyway. Only evdev gives you "any key, including lone modifiers, any release order", and it needs keylogger-level permission.
- **Text insertion:** GNOME 50 has no `virtual-keyboard`, `input-method-v2`, `data-control` or `layer-shell` protocols (verified locally), so `wtype` and wlroots-style tools fail.
  - The RemoteDesktop portal (and libei) can only type characters on the **active keyboard layout**. Mutter silently drops any other keysym.
  - Two paths handle any Unicode text: (a) a GNOME Shell extension calling `Main.inputMethod.commit()`, which reaches text-input-v3 clients, or (b) clipboard + paste chord, which reaches everything.
  - Electron/Chromium apps and XWayland apps need path (b).
- **Focused app:** on GNOME Wayland there is **no unprivileged API**. `org.gnome.Shell.Introspect` only allows the portal backends unless the Shell runs in unsafe mode. Your options are a Shell extension (exact and cheap) or AT-SPI, which is off by default and needs app cooperation.
- **Overlay:** with no layer-shell on Mutter, a GTK4/webview window cannot be positioned or kept on top under native Wayland, and may steal focus. Every serious GNOME dictation tool that has a proper overlay draws it in a Shell extension.
- **Audio:** PipeWire 1.6 with pipewire-pulse. There is no mature pure-Go PipeWire capture library. Practical choices are `malgo` (miniaudio; PulseAudio backend on Linux) or a small cgo `pw_stream` shim.
- **UI:** Wails v3 (GTK4 + WebKitGTK 6) or gotk4 + libadwaita. Tray icons use StatusNotifierItem. Ubuntu enables its AppIndicator extension by default, but stock GNOME does not.
- **Recommendation:** a Go daemon + a thin GJS Shell extension (D-Bus) + portal fallbacks, shipped as a `.deb` first. Flatpak forces "portal-only" mode: no extension bundled, no evdev or uinput without broad device permissions.

### Ubuntu 26.04 component versions

Sources: Launchpad API for `resolute`, and `dpkg` on the test machine. Ubuntu 26.10 "stonking" moves to GNOME 51.

| Component | Version | Notes |
|---|---|---|
| gnome-shell / mutter | 50.1 | Mutter dropped its X11 backend in 50.alpha ([Mutter NEWS](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/NEWS)). There is no `/usr/share/xsessions` on the test machine (verified locally) |
| xdg-desktop-portal | 1.21.1 | GlobalShortcuts needs a valid app ID since 1.21.0 |
| xdg-desktop-portal-gnome | 50.0 | Portal versions via `gdbus introspect` (verified locally): GlobalShortcuts **v1**, RemoteDesktop v2, Clipboard v1, InputCapture v1, ScreenCast v5 |
| ibus | 1.5.34~rc2 | Shell spawns `ibus-daemon --panel disable`; `ibus-x11` (XIM) also runs (verified locally) |
| libei | 1.5.0 | |
| pipewire / wireplumber | 1.6.2 / 0.5.13 | pipewire-pulse runs (verified locally) |
| gtk4 / libadwaita / webkitgtk-6.0 | 4.22.4 / 1.9.1 / 2.52.6 | |
| at-spi2-core | 2.60.4 | `org.a11y.Status.IsEnabled` = false by default (verified locally) |
| wl-clipboard / ydotool / wtype | 2.2.1 / 1.0.4 / 0.4 | |
| libgtk4-layer-shell0 | 1.3.0 | Available, but useless on Mutter (no layer-shell global) |

**Wayland globals on GNOME 50** (verified locally with a raw registry dump):

- Present: `zwp_text_input_manager_v3`, `zwp_primary_selection_device_manager_v1`, `xdg_activation_v1`, `zwp_keyboard_shortcuts_inhibit_manager_v1`, `gtk_shell1`, `xdg_wm_dialog_v1`, `xdg_toplevel_tag`, and the usual core globals.
- **Absent:** `zwlr_layer_shell_v1`, `zwp_virtual_keyboard_manager_v1`, `zwp_input_method_manager_v2`, `zwlr_data_control_manager_v1` / `ext_data_control_manager_v1`, and foreign-toplevel.

---

## 1. Global hotkey: hold-to-talk (press + release) and toggle

### 1.1 GNOME 50 Wayland

#### A. GlobalShortcuts portal (`org.freedesktop.portal.GlobalShortcuts`)

**Spec** ([portal docs](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.GlobalShortcuts.html)):

- Methods: `CreateSession`, `BindShortcuts` (each shortcut has a `description` and an optional `preferred_trigger` in the XDG shortcuts format), `ListShortcuts`, and `ConfigureShortcuts` (spec v2).
- Signals: `Activated`, `Deactivated` and `ShortcutsChanged`. Each carries a timestamp in ms and options, which can include an `activation_token`.

**Is it in GNOME 50? Yes.**

- [xdg-desktop-portal-gnome NEWS](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/main/NEWS) history: "Add global shortcuts portal backend" (48.rc), "Improvements to the Global Shortcuts portal" (49.beta), "Properly send the Global Shortcut activation token" (50.alpha).
- 51.rc adds "Various fixes to the Global Shortcuts portal".

**Press and release: yes.** From [xdg-desktop-portal-gnome `src/globalshortcuts.c` @gnome-50](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/gnome-50/src/globalshortcuts.c):

- The backend grabs accelerators through `org.gnome.Shell.GrabAccelerators`, with `META_KEY_BINDING_TRIGGER_RELEASE` (`1 << 7`) and `SHELL_ACTION_MODE_NORMAL`.
- It turns the Shell's `accelerator-activated` / `accelerator-deactivated` signals into portal `Activated` / `Deactivated`.
- In Mutter, the external-grab handler calls `meta_display_accelerator_deactivate` on key release ([`src/core/keybindings.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/core/keybindings.c)). `TRIGGER_RELEASE` is documented as "notifies on release in addition to press" ([`src/meta/prefs.h`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/meta/prefs.h)).
- Third-party apps **cannot** call `GrabAccelerator(s)` directly. `shellDBus.js` limits callers to `org.gnome.Settings`, `org.gnome.SettingsDaemon.MediaKeys` and `org.freedesktop.impl.portal.desktop.gnome` ([`js/ui/shellDBus.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/shellDBus.js)).

**Version 1 only: there is no `ConfigureShortcuts` on GNOME 50.**

- The backend calls `xdp_impl_global_shortcuts_set_version (global_shortcuts, 1)` (source above, verified locally via introspection).
- Support for `ConfigureShortcuts` landed on main in 2026-07 as "globalshortcuts: Support ConfigureShortcuts if GNOME Settings does" (commit `b104d4db`), so it is GNOME 51 only.
- On GNOME 50 the app cannot open a rebinding dialog. It must send the user to Settings → Keyboard → View and Customize Shortcuts, where portal shortcuts appear per app ([`cc-keyboard-manager.c`](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/panels/keyboard/cc-keyboard-manager.c) reads `org.gnome.settings-daemon.global-shortcuts`; schema verified locally).

**Confirmation flow:**

- The backend calls `org.gnome.Settings.GlobalShortcutsProvider.BindShortcuts(app_id, parent_window, shortcuts)`, and GNOME Settings shows a dialog.
- [`cc-global-shortcut-dialog.c`](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/global-shortcuts-provider/cc-global-shortcut-dialog.c) copies the app's `preferred_trigger` into new shortcuts and reuses saved ones. So the dialog only appears when an app asks for **new** shortcuts.
- `preferred_trigger` tokens are mapped as CTRL→`<ctrl>`, SHIFT→`<shift>`, ALT→`<alt>`, NUM→`<mod2>`, LOGO→`<super>`. Anything else passes through unchanged (`portal_trigger_to_settings`).
- Speed of Sound's docs show the user flow, including a possible extra "allow inhibit shortcuts" prompt ([keyboard-shortcut.md](https://github.com/zugaldia/speedofsound/blob/main/docs/keyboard-shortcut.md)).

**Host (non-Flatpak) app ID requirement:**

- xdg-desktop-portal 1.21.0 (2026-01-21) added "Require a valid AppID from apps to use the Global Shortcuts Portal (#1817)" ([NEWS.md](https://github.com/flatpak/xdg-desktop-portal/blob/main/NEWS.md)). [`desktop-portal/global-shortcuts.c`](https://github.com/flatpak/xdg-desktop-portal/blob/main/desktop-portal/global-shortcuts.c) returns `NOT_ALLOWED` "An app id is required" when the app ID is empty.
- A host app should call `org.freedesktop.host.portal.Registry.Register(app_id, {})` on its D-Bus connection **before any other portal call**, and only once. The `app_id` must match the basename of its `.desktop` file ([Registry.xml](https://github.com/flatpak/xdg-desktop-portal/blob/main/data/org.freedesktop.host.portal.Registry.xml)).
- OpenWhispr does exactly this with app ID `open-whispr` ([`src/helpers/gnomeGlobalShortcutsPortal.js`](https://github.com/OpenWhispr/openwhispr/blob/main/src/helpers/gnomeGlobalShortcutsPortal.js)).
- Wails v3.1's built-in portal shortcut backend does **not** call `Register`, and only handles `Activated` ([`global_shortcut_linux_portal.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/global_shortcut_linux_portal.go)). So write your own small portal client with godbus. `rymdport/portal`, the Go portal library, has neither GlobalShortcuts nor RemoteDesktop ([README](https://github.com/rymdport/portal)).

**Lone modifiers (for example Right Ctrl alone): not supported in practice.**

- The GNOME Settings shortcut editor rejects modifier-only input: `accel_valid = is_valid_binding(...) && is_valid_accel(...) && !self->custom_is_modifier` ([`cc-keyboard-shortcut-editor.c`](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/panels/keyboard/cc-keyboard-shortcut-editor.c)). `is_valid_binding` also rejects plain letters, digits and space without a modifier, as well as Tab, Return and navigation keys ([`keyboard-shortcuts.c`](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/panels/keyboard/keyboard-shortcuts.c)).
- The new-shortcut dialog copies `preferred_trigger` without validation, and `meta_parse_accelerator` accepts a bare keysym such as `Control_R` ([`meta-accel-parse.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/core/meta-accel-parse.c)). So the grab could in theory be installed.
- **Inferred: release would not fire.** Mutter builds the key event *before* updating XKB state ([`meta-seat-impl.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/native/meta-seat-impl.c)). Bindings are then matched on (keycode, modifier mask of the event). So the press of `Control_R` matches with mask 0, but its release carries the Control modifier and does not match.
- The same mechanism explains a known caveat for normal combos. If the user releases the modifier **before** the main key, `Deactivated` can be lost. OpenWhispr's UI string says: "If recording doesn't stop when you let go, release {{key}} before the other keys" ([translation.json](https://github.com/OpenWhispr/openwhispr/blob/main/src/locales/en/translation.json), key `gnomeHoldReleaseHint`).

**Autorepeat (inferred):** the portal does not set `META_KEY_BINDING_IGNORE_AUTOREPEAT`, so a held combo probably sends repeated `Activated` signals. Debounce them. OpenWhispr uses a 600 ms repeat gate ([`src/helpers/hotkeyRepeatGate.js`](https://github.com/OpenWhispr/openwhispr/blob/main/src/helpers/hotkeyRepeatGate.js)).

#### B. Shell extension keybinding

- An extension can register keybindings via `Main.wm.addKeybinding(name, settings, flags, actionMode, handler)`. Speech2Text uses `Meta.KeyBindingFlags.NONE` as a toggle ([speech2text-extension](https://github.com/kavehtehrani/speech2text-extension), `keybindingManager.js`).
- Mutter exposes `TRIGGER_RELEASE` in the public `MetaKeyBindingFlags` ([`prefs.h`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/meta/prefs.h)). Whether a handler added via `addKeybinding` with that flag gets release events is **not verified**.
- Voice Hold works around this. It binds a press-only shortcut, then polls `global.get_pointer()` modifier state every 50 ms (`WATCH_MS`) to detect release. A tap shorter than 350 ms switches to hands-free toggle, and a longer press means hold ([`extension/dictation.js`, `extension/holdMachine.js`](https://github.com/d101c/voice-hold/tree/HEAD/extension)).
- No prompt is needed, but the extension must be installed and enabled.

#### C. gsettings custom keybinding that runs a CLI

- You can write `/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/<id>/` with `name`, `command` and `binding`. OpenWhispr does this ([`src/helpers/gnomeShortcut.js`](https://github.com/OpenWhispr/openwhispr/blob/main/src/helpers/gnomeShortcut.js)). Handy, voxtype and hyprwhspr document it for GNOME: `handy --toggle-transcription` ([Handy README](https://github.com/cjpais/Handy)), and `hyprwhspr record toggle` ([HOTKEYS.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/usage/HOTKEYS.md)).
- **Press only.** gsd-media-keys runs custom commands from `on_accelerator_activated` and has no deactivated handler ([`gsd-media-keys-manager.c`](https://gitlab.gnome.org/GNOME/gnome-settings-daemon/-/blob/gnome-50/plugins/media-keys/gsd-media-keys-manager.c)). So this route supports toggle mode only.
- Each press also spawns a process, which adds latency. A tiny CLI that pokes the daemon over D-Bus keeps it small.

#### D. evdev (`/dev/input/event*`)

- **Permissions:** `/dev/input/event*` is `root:input 0660` on the test machine (verified locally). Reading it needs `input` group membership (applies after re-login) or a root helper.
- **Security cost:** that grants **every process of the user** the ability to read every keystroke. voxtype warns it "lets any program you run read every keystroke" ([voxtype](https://github.com/peteonrails/voxtype)).
- **What it gains:** true press and release on any key, including a lone Right Ctrl or Fn-row keys, in any release order. OpenWhispr offers it as an opt-in upgrade: "With access to keyboard input devices, recording stops whichever key you release first" ([translation.json](https://github.com/OpenWhispr/openwhispr/blob/main/src/locales/en/translation.json); [`resources/linux-key-listener.c`](https://github.com/OpenWhispr/openwhispr/blob/main/resources/linux-key-listener.c)).
- **The key still reaches the focused app**, unless you `EVIOCGRAB`, which grabs the whole keyboard. whisper-overlay notes: "the hotkey is only observed and will still be passed to the application that is focused" ([whisper-overlay README](https://github.com/oddlama/whisper-overlay)).
- **Go library:** `holoplot/go-evdev` (MIT, active 2026-09). `gvalkov/golang-evdev` is archived.
- **Flatpak:** `--device=input` exists since Flatpak 1.15.6 ([Flatpak sandbox permissions](https://docs.flatpak.org/en/latest/sandbox-permissions.html)). Whether Flathub would accept it for a dictation app is **not verified**.

#### Comparison (GNOME 50 Wayland)

| Option | Press+release | Lone modifier | Prompt / setup | Flatpak OK | Notes |
|---|---|---|---|---|---|
| GlobalShortcuts portal | **Yes** | No (UI blocks it; release likely broken) | GNOME Settings dialog once per new shortcut set | Yes | Needs app ID. No `ConfigureShortcuts` until GNOME 51. Release order caveat. Debounce autorepeat |
| Extension keybinding | Press; release via polling (Voice Hold) | Not verified | Install + enable extension | No (extension separate) | Full control, no portal dialog |
| gsettings custom keybinding + CLI | **Press only** | Combos only via UI | None (writes dconf) | Needs host dconf access | Toggle only. Spawns a process per press |
| evdev | **Yes, any order** | **Yes** | `input` group or root helper | `--device=input` | Keylogger-level permission. Key not consumed |

#### Practical hold + toggle design on GNOME

- Bind **two** portal shortcuts ("Hold to talk", "Toggle dictation"), or one shortcut with a tap-vs-hold timer: release under about 300–350 ms means toggle, otherwise hold (the Voice Hold pattern).
- Ignore repeated `Activated` signals while active.
- Add a safety timeout or watchdog in case `Deactivated` is lost.
- Offer evdev as an advanced opt-in for "hold Right Ctrl" users.

### 1.2 Other desktops (brief)

- **KDE Plasma 6:** xdg-desktop-portal-kde reports GlobalShortcuts **version 2** and emits `Deactivated` from KGlobalAccel `globalShortcutReleased` ([`src/globalshortcuts.cpp`](https://invent.kde.org/plasma/xdg-desktop-portal-kde/-/blob/master/src/globalshortcuts.cpp); latest tag v6.8.4, 2026-12-01). The same portal client works there. voxtype's note that "KDE does not support key-release events" refers to custom command shortcuts, not the portal ([voxtype](https://github.com/peteonrails/voxtype)).
- **Hyprland:** xdg-desktop-portal-hyprland implements GlobalShortcuts with release via `hyprland-global-shortcuts-v1` ([`GlobalShortcuts.cpp`](https://github.com/hyprwm/xdg-desktop-portal-hyprland/blob/main/src/portals/GlobalShortcuts.cpp)). Users can also `bind`/`bindr` a CLI (voxtype docs).
- **Sway and other wlroots compositors:** xdg-desktop-portal-wlr implements only screencast and screenshot, with no GlobalShortcuts. Use `bindsym --no-repeat` for press and `bindsym --release` for release, calling the CLI (voxtype), or use evdev.
- **X11:**
  - `XGrabKey` gives KeyPress and KeyRelease. Call `XkbSetDetectableAutoRepeat` to suppress fake releases.
  - XInput2 raw events or XRecord let you watch lone modifiers without grabbing.
  - GNOME 50 no longer has an X11 session, so X11 matters for XFCE, MATE, Cinnamon and older distros.

---

## 2. Inserting text into the focused app

### 2.1 How GNOME 50 routes text (background)

**Native Wayland clients:**

- Clients that use `text-input-v3` get IME text from the compositor. GNOME Shell's `InputMethod` is a `Clutter.InputMethod` that wraps an IBus input context named `gnome-shell`. It forwards commit, preedit and surrounding text, and the content purpose, including `TERMINAL` ([`js/misc/inputMethod.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/inputMethod.js)).
- `Main.inputMethod.currentFocus` is non-null only while a text-input client has focus (same file, `vfunc_focus_in`).

**X11/XWayland clients:**

- These clients never get IM focus from the Shell. Shell's own on-screen keyboard falls back to raw key events: "If there is no IM focus (e.g. with X11 clients) … send raw key events" ([`js/ui/keyboard.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/keyboard.js)).
- X11 clients reach IBus via XIM (`ibus-x11` runs; verified locally) or a toolkit IBus module.

**Electron/Chromium:**

- Electron 38+ runs native Wayland by default ([Electron 38 blog](https://www.electronjs.org/blog/electron-38-0)).
- Chromium's Wayland IME needs `--enable-wayland-ime --wayland-text-input-version=3` (fcitx wiki **[secondary]**; Chromium issue 40113488). Whether it is on by default in current Chromium or Electron is **not verified**.
- So assume VS Code, Slack, Discord and Obsidian do **not** receive text-input commits unless the user has set those flags.

**Clipboard rule:**

- Mutter only lets the **keyboard-focused client** set the clipboard. `data_device_set_selection` cancels the source when `wl_resource_get_client (resource) != data_device->focus_client` ([`meta-wayland-data-device.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/wayland/meta-wayland-data-device.c)).
- A background daemon therefore cannot just "wl-copy". wl-clipboard works around the missing data-control protocol by briefly mapping a popup surface to get focus ([`src/types/popup-surface.c`](https://github.com/bugaevc/wl-clipboard/blob/master/src/types/popup-surface.c)). How reliable that is on Mutter 50 (focus flicker, races) is **not verified**.

### 2.2 Options on GNOME 50

**A. Shell extension → `Main.inputMethod.commit(text)` (and `set_preedit_text` for live text)**

- **Voice Hold** does this:
  - `Main.inputMethod.set_preedit_text` shows a grey live preview, then `Main.inputMethod.commit` inserts the final text.
  - It refuses to commit if `currentFocus` has changed.
  - It falls back to paste when there is no IM focus.
  - Its metadata: "applications that use the GNOME input method (GTK, Qt, Electron with Wayland) get the text as you talk, the others get it pasted at the end" ([`extension/textSink.js`](https://github.com/d101c/voice-hold/tree/HEAD/extension); EGO extension 11610, shell-version 45–51).
- Strengths:
  - Full Unicode. One call per commit, so long text is instant.
  - No layout dependency and no clipboard pollution.
  - Live preview is possible.
- Works in VTE terminals: VTE sets `GTK_INPUT_PURPOSE_TERMINAL` ([`src/vtegtk.cc`](https://gitlab.gnome.org/GNOME/vte/-/blob/master/src/vtegtk.cc)), and an IM commit goes to the pty like typed text (**inferred**).
- Limits: X11/XWayland clients and Electron/Chromium without IME flags. Detect this case with `currentFocus == null` and fall back to B.

**B. Extension → `St.Clipboard` + Clutter virtual keyboard paste chord**

- **Voice Hold** (`extension/paste.js`, `pasteKeys.js`):
  - Sets the clipboard with `St.Clipboard`, then sends Ctrl+V. In terminals it sends Ctrl+Shift+V, chosen by WM_CLASS against a list: gnome-terminal, org.gnome.Console/kgx, ptyxis, konsole, tilix, and others.
  - It first **waits until the user has released held modifiers**.
- **kevinchappell/gnome-voice-type**: virtual keyboard first, then ydotool, then clipboard + paste with restore, using Ctrl+Shift+V in terminals ([README](https://github.com/kevinchappell/gnome-voice-type)).
- Strengths:
  - Works for **every** client, including XWayland and Electron.
  - Any Unicode.
  - The Shell owns the selection, so no focus problem.
- Costs:
  - Clipboard clobbering. Restore it afterwards, and note that clipboard-history tools will still record the text.
  - Picking the paste chord needs app detection (section 3).
  - The chord's keysym must exist on the current layout (see D). hyprwhspr briefly switches to a Latin input source for non-Latin layouts ([DESKTOPS.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/integrations/DESKTOPS.md)).

**C. Extension virtual keyboard typing per character (`seat.create_virtual_device(KEYBOARD_DEVICE).notify_keyval`)**

Same Mutter code path and same layout limits as D. Use it only for single keys and chords.

**D. RemoteDesktop portal (`NotifyKeyboardKeysym` / `NotifyKeyboardKeycode`, or `ConnectToEIS` + libei)**

*Spec* ([RemoteDesktop XML](https://github.com/flatpak/xdg-desktop-portal/blob/main/data/org.freedesktop.portal.RemoteDesktop.xml)):

- Flow: `SelectDevices(types=KEYBOARD(1), persist_mode=0|1|2, restore_token)`, then `Start`, which returns `devices`, `clipboard_enabled` and a new `restore_token`.
- **Restore tokens are single-use.** Store the new one from every `Start`.
- `ConnectToEIS` (v2) must be called after `Start`. After that, the `Notify*` methods return errors.

*GNOME dialog* ([`remotedesktopdialog.ui`](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/gnome-50/src/remotedesktopdialog.ui)):

- Shows "Remote Desktop", with "Allow Remote Interaction", "Allow Clipboard Access" and "Remember This Selection".
- Restore support exists since 45.beta.
- With `persist_mode=2` and a stored token, later sessions start with no dialog (Speed of Sound uses `PersistMode.UNTIL_REVOKED`; [PortalsClient.kt](https://github.com/zugaldia/speedofsound/blob/main/core/src/main/kotlin/com/zugaldia/speedofsound/core/desktop/portals/PortalsClient.kt)).

**Layout limitation (verified in source):**

- `NotifyKeyboardKeysym` → `clutter_virtual_input_device_notify_keyval` ([`meta-remote-desktop-session.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/meta-remote-desktop-session.c)) → `pick_keycode_for_keyval_in_current_group_in_impl`. That function only searches the **current layout group, levels 0–2**. Otherwise it logs "No keycode found for keyval %x in current group" and nothing is typed ([`meta-virtual-input-device-native.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/native/meta-virtual-input-device-native.c)).
- So Unicode keysyms (`0x01000000 | codepoint`) and characters not on the active layout are **silently dropped**.
- Speed of Sound documents this: "If no matching layout is active, non-Latin key symbols are silently dropped". It also needed per-character delays because characters were dropped or reordered ([troubleshooting.md](https://github.com/zugaldia/speedofsound/blob/main/docs/troubleshooting.md); [TextUtils.kt](https://github.com/zugaldia/speedofsound/blob/main/app/src/main/kotlin/com/zugaldia/speedofsound/app/portals/TextUtils.kt)).
- Vocalinux's and robotgo's claims that compositors map Unicode keysyms back, or that the portal is "layout independent", contradict Mutter's source.

**libei:** "To generate a specific key symbol, a client must look at the keymap returned by `ei_device_keyboard_get_keymap()` and generate the appropriate keycodes" ([libei docs](https://libinput.pages.freedesktop.org/libei/)). It has the same layout limit, but no per-key D-Bus round trip. Go options:

- robotgo's pure-Go `libei` package actually uses portal `NotifyKeyboardKeysym` and caches a restore token in `$XDG_STATE_HOME/robotgo` ([robotgo](https://github.com/go-vgo/robotgo)).
- `bnema/libei-go-bindings` (cgo).

**Top-bar indicator (verified in source, not tested):**

- Every started RemoteDesktop session registers a remote-access handle (`init_remote_access_handle` in `meta_remote_desktop_session_start`, [`meta-remote-desktop-session.c`](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/meta-remote-desktop-session.c)).
- GNOME Shell's `ScreenSharingIndicator` ("Stop Screen Sharing") shows for any non-recording handle, and stays visible at least 5 s ([`js/ui/status/remoteAccess.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/status/remoteAccess.js)).
- So a keyboard-only RD session open all the time shows a permanent screen-sharing-style indicator. Opening one per paste flashes it for 5 s or more.

**Best use:** as the **no-extension fallback for sending the paste chord**, with the clipboard set by another route:

- The RemoteDesktop session's Clipboard portal (`RequestClipboard` before `Start`, then `SetSelection` + `SelectionWrite`). xdg-desktop-portal-gnome 50.0: "Make the Clipboard portal return errors instead of succeeding". End-to-end behaviour on GNOME 50 is **not verified**.
- Or the wl-copy popup trick.
- OpenWhispr's native helper uses RD `NotifyKeyboardKeysym` with `persist_mode`/`restore_token` for the paste chord, with uinput and XTest alternatives ([`resources/linux-fast-paste.c`](https://github.com/OpenWhispr/openwhispr/blob/main/resources/linux-fast-paste.c)).

**E. IBus engine `commit_text` (Vocalinux approach)**

*How Vocalinux does it* ([`src/vocalinux/text_injection/ibus_engine.py`](https://github.com/VocaHQ/vocalinux/blob/main/src/vocalinux/text_injection/ibus_engine.py)):

- A pass-through engine (`do_process_key_event` returns False) calls `commit_text(IBus.Text.new_from_string(text))`.
- "Scoped activation": temporarily `ibus engine vocalinux` (global engine), commit, then restore the previous engine.
- The component XML is installed into an IBus component dir. IBus reads `IBUS_COMPONENT_PATH`, else `<datadir>/ibus/component` and `$XDG_DATA_HOME/ibus/component` ([`src/ibusregistry.c`](https://github.com/ibus/ibus/blob/main/src/ibusregistry.c)).

*Problems seen in Vocalinux's code comments and issues:*

- The XKB map is reset to `us` on XWayland (#474/#292/#664).
- It must wait for FocusIn (#523).
- XWayland clients without an IBus IM module: the commit "goes nowhere" but reports success (#972).
- On GNOME it also switches engines behind the Shell's back. The Shell manages engines via input sources and tracks `global-engine-changed` ([`js/misc/ibusManager.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/ibusManager.js)). This collides with CJK IME users (**inferred**).

*In Go:* there is no mature library. `sarim/goibus` (pure Go D-Bus, last push 2024-07), or implement `org.freedesktop.IBus.Engine`/`Factory` yourself with godbus on the IBus private bus.

*Upside:* the engine sees the client's content purpose, including `TERMINAL`, which the Shell maps from Clutter ([`inputMethod.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/inputMethod.js)). It can also do preedit.

*Verdict:* viable as an option, too fragile as the primary path on GNOME. Fedora 44's `ibus-speech-to-text` is a proper engine that the user selects as an input source **[secondary]**.

**F. uinput: ydotool, dotool, embedded uinput**

- `/dev/uinput` is `root:root 0600` with no ACL on the test machine (verified locally). You need a udev rule plus a group, or a root daemon. "`ydotoold` (daemon) program requires access to `/dev/uinput`. **This usually requires root permissions.**" ([ydotool README](https://github.com/ReimuNotMoe/ydotool)).
- uinput is keycode-based, so it is layout-dependent:
  - hyprwhspr types ASCII with `ydotool type` only when the compiled XKB keymap keeps ASCII where US does. Otherwise it falls back to paste ([DESKTOPS.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/integrations/DESKTOPS.md)).
  - Speech Note embeds a ydotool-style uinput device with an xkbcommon keymap lookup and **compose-table sequences** for characters not on the layout ([`src/fake_keyboard.cpp`](https://github.com/mkiol/dsnote/blob/main/src/fake_keyboard.cpp)).
  - Handy's README warns that direct typing breaks on non-US layouts.
- Security: anything with uinput access can type into any window, including sudo prompts.
- It works everywhere: X11, every Wayland compositor, TTYs.

**G. wtype: does not work on GNOME**

- wtype needs `zwp_virtual_keyboard_manager_v1` and otherwise fails with "Compositor does not support the virtual keyboard protocol" ([`main.c`](https://github.com/atx/wtype/blob/master/main.c)). That global is absent on Mutter (verified locally).
- Handy skips wtype on GNOME and KDE ("Mutter deliberately does not implement…") and falls back to dotool and then ydotool ([`src-tauri/src/clipboard.rs`](https://github.com/cjpais/Handy/blob/main/src-tauri/src/clipboard.rs)). Its README says: "Ubuntu 26.04: … wtype does not work, you need to install ydotool".

**H. Clipboard + paste without an extension**

- To set the clipboard, use the RD Clipboard portal, `wl-copy` (popup focus trick), or an X11 selection via XWayland. Whether Mutter bridges an unfocused X11 owner to Wayland clients is **not verified**.
- To paste, use the RD portal chord, uinput, or XTest (XWayland windows only).

**Handy's clipboard practice** ([`clipboard.rs`](https://github.com/cjpais/Handy/blob/main/src-tauri/src/clipboard.rs); README):

- It saves the clipboard, writes the text, waits `paste_delay_ms`, sends the chord, waits `paste_delay_after_ms`, then restores, even if injection failed.
- Pastes are serialized "so overlapping ones would [not] restore each other's transcript".
- New installs default to **Shift+Insert**, with the text put on **both CLIPBOARD and PRIMARY**, and both restored afterwards. This one chord works in GUI apps and terminals.

**OpenWhispr's practice** ([`resources/linux-fast-paste.c`](https://github.com/OpenWhispr/openwhispr/blob/main/resources/linux-fast-paste.c)): Ctrl+V, Ctrl+Shift+V or Shift+Insert. It uses Shift+Insert when the window class is unknown on Wayland, and for Konsole, which drops simulated Ctrl+Shift+V.

### 2.3 Comparison (GNOME 50 Wayland)

| Method | Reaches | Unicode / non-US layouts | Long text speed | Prompts / permissions | Reliability notes |
|---|---|---|---|---|---|
| A. Extension `inputMethod.commit` | text-input-v3 clients (GTK, Qt-wayland IM, VTE terminals; Chromium only with flags) | **Full** | Instant | Extension install/enable | Check `currentFocus`. Live preedit possible |
| B. Extension clipboard + virtual-keyboard chord | **Everything** | **Full** (chord needs Latin `v` or keycode trick) | Instant | Extension | Clipboard clobber/restore timing. Terminal chord choice |
| D. RD portal keysym typing | Everything | **Active layout only; others silently dropped** | Slow; needs delays | Dialog once; restore token | Screen-sharing indicator while session open |
| D'. RD portal chord + clipboard | Everything | Full | Instant | Dialog once (+ clipboard toggle) | Clipboard portal path not verified on GNOME 50 |
| E. IBus engine | IBus-aware clients via Shell and XIM | Full | Instant | Component install; engine switch | Layout reset, CJK conflicts, XWayland "goes nowhere" |
| F. uinput (ydotool/dotool) | Everything | Layout-dependent (compose tricks) | Medium | Root/udev rule | Works on all DEs. Strong security cost |
| G. wtype | Nothing on GNOME | n/a | n/a | n/a | Protocol missing |

---

## 3. Detecting the focused app (and terminal vs editor)

**Without an extension (GNOME 50 Wayland):**

- **`org.gnome.Shell.Introspect` is closed to apps.** `GetWindows` returns `app-id`, `wm-class`, `has-focus` and `sandboxed-app-id`, but `APP_ALLOWLIST` is only the GTK and GNOME portal backends ([`js/misc/introspect.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/introspect.js)). `checkInvocation` only bypasses the list in `unsafe_mode` ([`js/misc/util.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/util.js)).
- **`org.gnome.Shell.Eval`** also requires `unsafe_mode` ([`shellDBus.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/shellDBus.js)).
- **AT-SPI** is the only general route:
  - Walk the desktop for the application whose window has `STATE_ACTIVE`. OpenWhispr does this with 500 ms call timeouts and terminal heuristics ([`resources/linux-fast-paste.c`](https://github.com/OpenWhispr/openwhispr/blob/main/resources/linux-fast-paste.c)).
  - The a11y bus is **off by default** (`IsEnabled=false`, verified locally). hyprwhspr asks users to run `gsettings set org.gnome.desktop.interface toolkit-accessibility true`, and notes that apps started earlier need a restart ([DESKTOPS.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/integrations/DESKTOPS.md)).
  - Coverage varies: GTK registers, Qt only when the bus is enabled, Chromium/Electron depending on accessibility flags. Exact behaviour per app is **not verified**.
  - Performance impact of leaving a11y on is **not verified**.
- **xdotool/xprop** only see XWayland windows. Vocalinux's `focused_window.py` has no native GNOME Wayland path, only hyprctl, niri, swaymsg and X11 ([`src/vocalinux/text_injection/focused_window.py`](https://github.com/VocaHQ/vocalinux/blob/main/src/vocalinux/text_injection/focused_window.py)).

**With an extension:**

- `global.display.focus_window` gives `get_wm_class()`, `get_gtk_application_id()`, `get_sandboxed_app_id()`, `get_pid()` and `get_title()`. `Shell.WindowTracker` gives the `.desktop` app ID. This is the same data Introspect returns.
- Expose it over a session D-Bus method. Existing extensions do this: `ickyicky/window-calls` (shell-version 45–51, pushed 2026-11-18) and `flexagoon/focused-window-dbus` (49–51) ([window-calls](https://github.com/ickyicky/window-calls); [focused-window-dbus](https://github.com/flexagoon/focused-window-dbus)). Your own extension should expose only what you need.
- **Terminal detection, two signals:**
  1. WM_CLASS / app-ID list (Voice Hold `extension/pasteKeys.js`; Vocalinux's terminal token list).
  2. The text-input content purpose: VTE sets `TERMINAL`, and the Shell stores it in `Main.inputMethod._purpose`. That is a private field and may change.
- Editors (VS Code, JetBrains, Zed) are best detected by app ID.

---

## 4. Always-on-top overlay (waveform, live text)

- **No layer-shell on Mutter** (verified locally), so gtk4-layer-shell does nothing on GNOME.
  - Handy uses `gtk_layer_shell::is_supported()` and otherwise falls back to an always-on-top window with `set_focus_on_map(false)` ([`src-tauri/src/overlay.rs`](https://github.com/cjpais/Handy/blob/main/src-tauri/src/overlay.rs)). It **disables the overlay by default on Linux** because it can steal focus (README).
  - hyprwhspr: "GNOME on Wayland lacks layer-shell, so feedback uses notifications". It ships an opt-in Shell extension that "draws inside gnome-shell, always-on-top, without stealing focus" ([DESKTOPS.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/integrations/DESKTOPS.md)).
- **A plain GTK4 or WebKit window on native Wayland** cannot set its position (xdg-shell has no global coordinates) or keep-above. Wails v3's `AlwaysOnTop` only sends `_NET_WM_STATE_ABOVE` under X11 (`window_send_always_on_top_x11` in [`linux_cgo.c`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/linux_cgo.c)), so it is a no-op on GNOME Wayland (**inferred**).
- Vocalinux's GTK overlay on GNOME keeps a full-width strip, `set_accept_focus(False)`, NOTIFICATION type hint and a click-through input region ([`src/vocalinux/ui/dictation_overlay.py`](https://github.com/VocaHQ/vocalinux/blob/main/src/vocalinux/ui/dictation_overlay.py)). Whether it actually stays on top under native Wayland is **not verified**. Keep-above is an X11 concept.
- **Forcing the overlay window onto XWayland** (`GDK_BACKEND=x11`): override-redirect or `_NET_WM_STATE_ABOVE` plus an input shape should give a positioned, non-focusing, on-top window. This is **not verified** on Mutter 50. It also has XWayland scaling blur and depends on XWayland being present.
- **Shell extension (recommended on GNOME):**
  - An `St` widget in Shell chrome never takes focus and can be placed anywhere.
  - It can follow the text caret via `Main.inputMethod._cursorRect` (Voice Hold `extension/hud.js`; private field).
  - It can draw a waveform from audio levels sent by the Go daemon over D-Bus, at about 20–30 Hz. hyprwhspr's extension reads state and level files instead.
- **KDE / wlroots:** layer-shell works, so gtk4-layer-shell on the Wails/GTK window or a separate small GTK overlay is fine. Vocalinux skips its fallback on KDE until gtk-layer-shell is installed. whisper-overlay requires layer-shell.
- **X11:** an override-redirect or keep-above window works.

---

## 5. Lowest-latency audio capture in Go

**Stack:** PipeWire 1.6.2 with pipewire-pulse (verified running).

- Clock: `default.clock.rate 48000`, quantum 1024 (≈21 ms), `min-quantum 32`.
- pipewire-pulse: `pulse.min.req 256/48000` (5.3 ms), `default.req 960/48000` (20 ms).

**What latency matters for dictation:**

- Steady-state capture latency (10–20 ms buffers) is irrelevant next to ASR time.
- What matters is **time-to-first-sample after the hotkey**, so you do not clip the first word. Ways to handle it:
  - Open the stream on press. If the device was suspended, the first samples come later; the exact wake time is **not verified**.
  - Or keep a warm stream with a pre-roll ring buffer.

**Privacy indicator trade-off:** GNOME shows the mic indicator whenever any source is RUNNING and any source-output exists ([`js/ui/status/volume.js`](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/status/volume.js)). An always-open mic shows a permanent indicator. A compromise is to keep the stream warm for N seconds after use.

| Option | Backend on Ubuntu 26.04 | cgo | Status | Notes |
|---|---|---|---|---|
| `gen2brain/malgo` | miniaudio 0.11.26: PulseAudio/ALSA/JACK on Linux (PipeWire backend only in miniaudio `dev-0.12`) | yes | Active (Unlicense, push 2026-11-14) | **Recommended start.** Pulse backend → pipewire-pulse. Small, callback API ([miniaudio README](https://github.com/mackron/miniaudio)) |
| `gordonklaus/portaudio` | System libportaudio 19.7.0+git20260206 (ALSA via pipewire-alsa; Pulse host API exists on PortAudio master, not checked in the Ubuntu build) | yes | Active (MIT, 2026-11-21) | Vocalinux's note: PortAudio "enumerates ALSA and PulseAudio devices, not PipeWire nodes" ([`src/vocalinux/audio/pipewire.py`](https://github.com/VocaHQ/vocalinux/blob/main/src/vocalinux/audio/pipewire.py)) |
| `jfreymuth/pulse` | Pure-Go Pulse protocol | no | **Archived** | Avoid |
| `bnema/purego-pipewire` | Native PipeWire via purego | no | Early, playback-focused, no capture | Watch |
| `pw-record` / `parec` subprocess | Native PipeWire | no | Stable tools | Zero cgo. Raw PCM on stdout. Vocalinux uses `pw-record` for monitor capture |
| Own cgo `pw_stream` shim | Native PipeWire | yes | You maintain it (~few hundred lines) | Full control: `node.latency`, `media.role`, app name/icon. Best long-term |

- Capture at 16 kHz mono (or resample 48k → 16k).
- Set the Pulse/PipeWire application name and icon so GNOME Settings' privacy page and the indicator show the right app.

---

## 6. UI toolkit for the settings/history hub

- **Wails v3** (v3.0.0 2026-10-26; v3.1.0 2026-11-01, which adds an experimental CGO-free Linux backend; v3.2 nightlies):
  - GTK4 + WebKitGTK 6.0 by default. `-tags gtk3` is legacy and slated for removal ([linux.md](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/guides/build/linux.md)). It also documents a blank window on NVIDIA DMA-BUF.
  - Tray uses StatusNotifierItem, and GNOME needs an extension ([systray.md](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/features/menus/systray.md)).
  - Its built-in global shortcuts are press-only and do not register an app ID (section 1). `AlwaysOnTop` does nothing on GNOME Wayland (section 4).
  - Good for a rich history/settings UI built with web skills.
- **gotk4 + gotk4-adwaita** (`diamondburned/gotk4`; package code MPL-2.0, generator AGPL):
  - Native GTK4/libadwaita and the best GNOME HIG fit.
  - Bindings branches go up to GTK 4.16 / adw-1.9 and work against the system GTK 4.22 for that API subset.
  - The README warns the first build is very slow.
  - No tray: add `fyne.io/systray` (GTK-free SNI over D-Bus) or a godbus SNI.
- **Fyne v2.8.4** (2026-12-06): GLFW. It defaults to X11/XWayland, and needs `-tags wayland` for native Wayland, one backend per binary ([Fyne README](https://github.com/fyne-io/fyne)). Its non-native look is a poor fit for GNOME.
- **Tray on GNOME:**
  - SNI/AppIndicator needs an extension. Ubuntu's session mode enables `ubuntu-appindicators@ubuntu.com` by default (`/usr/share/gnome-shell/modes/ubuntu.json`, verified locally). Fedora and stock GNOME do not.
  - Treat the tray as optional. If you ship an extension anyway, show status in the extension's panel indicator.

---

## 7. Security, permissions and packaging

| Capability | .deb (host) | Flatpak |
|---|---|---|
| GlobalShortcuts portal | Needs `Registry.Register` + `.desktop` file | Works (app ID automatic) |
| RemoteDesktop / Clipboard portal | Dialog once, then restore token | Same. Speed of Sound on Flathub does this with no device access ([manifest](https://github.com/flathub/io.speedofsound.SpeedOfSound/blob/master/io.speedofsound.SpeedOfSound.yml)) |
| Shell extension | Can be shipped system-wide in `/usr/share/gnome-shell/extensions/<uuid>`. User must still enable it, and a new extension usually needs a re-login on Wayland | Cannot be installed by the Flatpak. Publish separately on extensions.gnome.org |
| evdev hotkey | `input` group or a root helper | `--device=input` (Flatpak ≥ 1.15.6) |
| uinput typing | udev rule (`/dev/uinput` is root-only by default) + group, or a root daemon | Needs `--device=all`. Not realistic |
| IBus engine | Component XML in `/usr/share/ibus/component` or `~/.local/share/ibus/component` | Engine must run on the host. Not realistic |
| Microphone | Direct | `--socket=pulseaudio` |
| AT-SPI | Direct (must enable a11y) | Flatpak's a11y bus access **not verified** |

**extensions.gnome.org review rules** ([review guidelines](https://gjs.guide/extensions/review-guidelines/review-guidelines.html)):

- Extensions "MUST NOT include binary executables or libraries".
- Processes "MUST be spawned carefully and exit cleanly".
- Clipboard access "MUST" be declared in the description.
- An extension "MUST NOT ship with default keyboard shortcuts for interacting with clipboard data".
- Privileged subprocesses must use `pkexec` and must not be user-writable.

So keep the extension a thin GJS D-Bus front end with no bundled binaries. Talk to the Go daemon over D-Bus rather than spawning it. Declare clipboard use.

**Threat surface:**

- The extension runs inside the compositor, with full access to input, the clipboard and windows.
- evdev and uinput permissions apply to every user process, not just the app.
- RemoteDesktop restore tokens let you inject input with no prompt until the user revokes them. Store them with 0600 permissions; Vocalinux does this ([`remote_desktop_portal.py`](https://github.com/VocaHQ/vocalinux/blob/main/src/vocalinux/text_injection/remote_desktop_portal.py)).
- The daemon's D-Bus API must not let arbitrary local apps make the extension type text. Check the sender's unique name or use a private bus.

---

## 8. Survey of existing open-source tools (Linux integration only)

| Tool | Hotkey | Text insertion | Focus / terminal | Overlay | Notes |
|---|---|---|---|---|---|
| **Voice Hold** (GPL-2.0, GNOME ext., shell 45–51) | Extension keybinding + 50 ms modifier polling. Tap <350 ms = toggle | `inputMethod.set_preedit_text`/`commit`. Fallback `St.Clipboard` + virtual Ctrl+V / Ctrl+Shift+V | WM_CLASS terminal list | St HUD at caret | Closest to the recommended GNOME design ([repo](https://github.com/d101c/voice-hold)) |
| **OpenWhispr** (MIT, 12.7k stars) | GlobalShortcuts portal with Registry.Register. Optional evdev. gsettings custom key | RD portal keysym chord / uinput / XTest; Ctrl+V, Ctrl+Shift+V, Shift+Insert | AT-SPI walk | Electron window | [repo](https://github.com/OpenWhispr/openwhispr) |
| **Handy** (MIT, 41.7k stars) | gsettings custom key → `--toggle-transcription` on GNOME | Clipboard + Shift+Insert (CLIPBOARD + PRIMARY) via dotool/ydotool; wtype skipped on GNOME/KDE | — | layer-shell or plain window; off by default on Linux | [repo](https://github.com/cjpais/Handy) |
| **Vocalinux** (AGPL-3.0) | evdev backend + others | IBus engine scoped activation; RD portal keysyms | hyprctl/niri/swaymsg/xdotool only | GTK overlay (layer-shell or passive window) | [repo](https://github.com/VocaHQ/vocalinux) |
| **Speed of Sound** (MIT, Flathub) | GlobalShortcuts portal (toggle) | RD portal keysyms (`UNTIL_REVOKED`) or GDK clipboard + portal Ctrl+V | — | App window | Shows a portal-only Flatpak is feasible ([repo](https://github.com/zugaldia/speedofsound)) |
| **Speech Note / dsnote** | GlobalShortcuts portal + X11; toggle option | Embedded uinput "ydo" with xkbcommon + compose sequences; xdo on X11 | — | — | [`fake_keyboard.cpp`](https://github.com/mkiol/dsnote/blob/main/src/fake_keyboard.cpp), [`global_hotkeys_manager.cpp`](https://github.com/mkiol/dsnote/blob/main/src/global_hotkeys_manager.cpp) |
| **voxtype** (MIT) | Compositor binds (Hyprland `bindr`, Sway `--release`), GNOME/KDE custom shortcut (toggle), evdev fallback | wtype (wlroots), dotool, ydotool | — | OSD | [repo](https://github.com/peteonrails/voxtype) |
| **hyprwhspr** (MIT, 1.3k stars, active) | evdev or desktop shortcut → `hyprwhspr record toggle` | wl-copy + wtype/ydotool chord; GNOME: `ydotool type` for ASCII-safe layouts, Latin-source switch for non-Latin | AT-SPI on GNOME/KDE | Opt-in GNOME Shell extension waveform; notifications otherwise | [DESKTOPS.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/integrations/DESKTOPS.md), [PASTE.md](https://github.com/goodroot/hyprwhspr/blob/main/docs/usage/PASTE.md) |
| **Speech2Text** (GPL-3.0, GNOME ext.) | `Main.wm.addKeybinding` (toggle) | `St.Clipboard`; xdotool on X11 only | — | Modal dialog | [repo](https://github.com/kavehtehrani/speech2text-extension) |
| **whisper-overlay** (MIT, last push 2024-07) | evdev (default Right Ctrl), observed not consumed | `virtual-keyboard-v1` | — | layer-shell | **Requires layer-shell + virtual-keyboard: does not work on GNOME** ([README](https://github.com/oddlama/whisper-overlay)) |
| **nerd-dictation** (GPL-3.0) | None; `begin`/`end` CLI bound by the user | xdotool (default), ydotool, dotool, wtype | — | — | Per README; source not inspected ([repo](https://github.com/ideasman42/nerd-dictation)) |
| **Vibe** | — | — | — | — | File/mic transcription app with realtime preview. No system-wide dictation integration found in its README ([repo](https://github.com/thewh1teagle/vibe)) |

Others seen but not inspected in depth: `gitjuhb/voice-typing-linux` (IBus engine + uinput), `deepgram/voice-keyboard-linux` (root uinput, then drops privileges), `jvrsantacruz/dictate`, `mad-sol-dev/clearstt` (middle-click paste in terminals), and getwspr.com, which claims GlobalShortcuts + libei **[secondary]**.

---

## 9. Recommended stack for GNOME 50 Wayland (ANALYSIS)

**Architecture:** a Go daemon (`dictationd`, session D-Bus service) + a thin GJS GNOME Shell extension (D-Bus client/server, no binaries) + a hub UI app. Every GNOME-specific capability gets an "extension present" tier and a "portal only" tier.

| Concern | With extension (recommended default) | Without extension (fallback) |
|---|---|---|
| **Hotkey** | GlobalShortcuts portal from the daemon either way, since it gives release events. Two shortcuts (hold, toggle) or tap-vs-hold timing. Debounce repeats. Watchdog for a lost release | Same portal. **Opt-in** evdev for lone-modifier hold, with a clear warning |
| **Text insertion** | Extension: if `Main.inputMethod.currentFocus`, use `commit()` (optional live `set_preedit_text`). Otherwise `St.Clipboard` (CLIPBOARD + PRIMARY) + virtual-keyboard chord after modifiers are released: Ctrl+V for GUI, Ctrl+Shift+V or Shift+Insert for terminals. Restore the clipboard after a delay; serialize pastes | RD portal (keyboard only, `persist_mode=2`, store each new token) to send the chord. Clipboard via the RD Clipboard portal (verify) or wl-copy. Keysym typing only for text that is all on the layout. Optional ydotool for power users. **Never wtype** |
| **Focused app** | Extension D-Bus method: wm_class, gtk app ID, sandboxed app ID, pid, `.desktop` ID, input purpose | AT-SPI (opt-in to enable a11y) or "unknown", which means Shift+Insert as the universal chord |
| **Overlay** | Extension St HUD (waveform + live text near the caret). Daemon streams levels and partial text over D-Bus | Desktop notification / tray state. No floating window by default |
| **Audio** | malgo (Pulse backend → pipewire-pulse), 16 kHz mono, ~10–20 ms periods. Open on press, keep warm ~N s after use. Later a native `pw_stream` cgo shim | Same |
| **UI hub** | Wails v3 (GTK4/WebKitGTK 6) for history/settings, or gotk4+libadwaita for a native feel. SNI tray optional (works out of the box on Ubuntu) | Same |
| **Packaging** | `.deb`: daemon, hub, CLI, `.desktop` (app ID = Registry ID), extension in `/usr/share/gnome-shell/extensions`, optional udev-rule subpackage for evdev/uinput. Also publish the extension on EGO | Later: Flatpak "portal mode" (GlobalShortcuts + RemoteDesktop + `--socket=pulseaudio`), extension installed separately |

Why not the IBus engine as primary: on GNOME the Shell already *is* the IBus client for Wayland apps, so the extension reaches the same text-input clients without switching global engines. The IBus route adds layout-reset and CJK conflicts and still misses XWayland apps without IBus.

---

## 10. Extending beyond GNOME (ANALYSIS)

- **KDE Plasma 6:**
  - Hotkey: the same GlobalShortcuts portal client works (v2, with `Deactivated` and `ConfigureShortcuts`).
  - Text: try the RD portal / libei for the chord plus clipboard via `wl-copy`. KDE has data-control (**not verified** on Plasma 6.8), and Handy/voxtype confirm wtype does not work there. Alternatively, an IBus/fcitx engine when that is the KWin input method.
  - Focus: AT-SPI (hyprwhspr) or a KWin script over D-Bus (**not verified**).
  - Overlay: gtk4-layer-shell. Tray is native SNI.
- **Hyprland:**
  - Hotkey: xdg-desktop-portal-hyprland GlobalShortcuts (with release), or `bind`/`bindr` → CLI.
  - Text: `wtype`, or implement `zwp_virtual_keyboard_v1` directly. It uploads its own keymap, so any Unicode works. `wl-copy` works without focus through data-control.
  - Focus: `hyprctl activewindow -j`.
  - Overlay: gtk4-layer-shell.
- **Sway / other wlroots compositors:**
  - Hotkey: `bindsym --no-repeat` and `bindsym --release` → CLI, or evdev. There is no GlobalShortcuts or RemoteDesktop portal in xdg-desktop-portal-wlr.
  - Text: virtual-keyboard / wtype; `input-method-v2` is available for a native IME.
  - Focus: `swaymsg -t get_tree`.
  - Overlay: layer-shell.
- **X11 (XFCE, MATE, Cinnamon):**
  - Hotkey: `XGrabKey` with detectable autorepeat, or XInput2 raw events for lone modifiers.
  - Text: XTest (xdotool-style, remapping a spare keycode for Unicode) or X selections + paste.
  - Focus: `_NET_ACTIVE_WINDOW` + `WM_CLASS`.
  - Overlay: override-redirect window. Tray: SNI or XEmbed.
- **Code structure:** keep three Go interfaces (`HotkeySource`, `TextSink`, `FocusProvider`) plus an `OverlaySink`, and pick implementations at runtime from `XDG_CURRENT_DESKTOP`, Wayland globals and portal versions (introspect `version` properties).

---

## 11. Not verified / open questions

1. Whether a lone-modifier `preferred_trigger` (for example `Control_R`) can be bound through the GNOME portal, and whether `Deactivated` fires for it. Inferred from Mutter source: no release.
2. Whether a held portal shortcut repeats `Activated` on GNOME 50. Inferred yes, because `IGNORE_AUTOREPEAT` is not set.
3. Whether `Main.wm.addKeybinding` with `Meta.KeyBindingFlags.TRIGGER_RELEASE` delivers release events to an extension handler.
4. Whether xdg-desktop-portal derives a host app ID from the systemd scope when a non-Flatpak app skips `Registry.Register`, which affects Wails' built-in portal shortcuts.
5. End-to-end RD Clipboard portal (`RequestClipboard`/`SetSelection`/`SelectionWrite`) on xdg-desktop-portal-gnome 50.0.
6. The exact behaviour of the screen-sharing indicator for keyboard-only RD sessions. It follows from source and has not been seen live.
7. How reliable `wl-copy`'s popup-surface focus trick is on Mutter 50. Also whether Mutter bridges an unfocused XWayland clipboard owner to Wayland clients.
8. Whether Chromium/Electron enable text-input-v3 by default as of late 2026.
9. Whether a forced-XWayland override-redirect or keep-above overlay stays on top without taking focus on Mutter 50. Also whether native-Wayland GTK windows steal focus when mapped.
10. Whether keycode-based paste chords (`notify_key` with `KEY_V`) work on non-Latin layouts in GTK/Qt/Chromium, as opposed to keysym-based ones.
11. AT-SPI coverage per app, and the performance cost of leaving the a11y bus on.
12. Whether Ubuntu's PortAudio snapshot includes the PulseAudio host API.
13. Device wake latency for a suspended PipeWire source.
14. Whether Flathub accepts `--device=input` for dictation apps. Also whether Flatpak apps can reach the a11y bus by default.
15. The source of nerd-dictation, whisper-overlay and Vibe was not inspected; findings come from their READMEs. Fedora's `ibus-speech-to-text` is only known from secondary sources.

---

## Sources

**Specs and portals:**
- [GlobalShortcuts portal](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.GlobalShortcuts.html)
- [RemoteDesktop XML](https://github.com/flatpak/xdg-desktop-portal/blob/main/data/org.freedesktop.portal.RemoteDesktop.xml)
- [host Registry XML](https://github.com/flatpak/xdg-desktop-portal/blob/main/data/org.freedesktop.host.portal.Registry.xml)
- [xdg-desktop-portal NEWS](https://github.com/flatpak/xdg-desktop-portal/blob/main/NEWS.md)
- [desktop-portal/global-shortcuts.c](https://github.com/flatpak/xdg-desktop-portal/blob/main/desktop-portal/global-shortcuts.c)
- [libei docs](https://libinput.pages.freedesktop.org/libei/)
- [Flatpak sandbox permissions](https://docs.flatpak.org/en/latest/sandbox-permissions.html)

**GNOME (gnome-50 branches):**
- xdg-desktop-portal-gnome: [NEWS](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/main/NEWS), [globalshortcuts.c](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/gnome-50/src/globalshortcuts.c), [remotedesktop.c](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/gnome-50/src/remotedesktop.c), [remotedesktopdialog.ui](https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome/-/blob/gnome-50/src/remotedesktopdialog.ui)
- Mutter: [keybindings.c](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/core/keybindings.c), [prefs.h](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/meta/prefs.h), [meta-accel-parse.c](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/core/meta-accel-parse.c), [meta-seat-impl.c](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/native/meta-seat-impl.c), [meta-virtual-input-device-native.c](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/native/meta-virtual-input-device-native.c), [meta-remote-desktop-session.c](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/backends/meta-remote-desktop-session.c), [meta-wayland-data-device.c](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/src/wayland/meta-wayland-data-device.c), [NEWS](https://gitlab.gnome.org/GNOME/mutter/-/blob/gnome-50/NEWS)
- GNOME Shell: [shellDBus.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/shellDBus.js), [keyboard.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/keyboard.js), [inputMethod.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/inputMethod.js), [ibusManager.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/ibusManager.js), [introspect.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/introspect.js), [util.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/misc/util.js), [volume.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/status/volume.js), [remoteAccess.js](https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/gnome-50/js/ui/status/remoteAccess.js)
- GNOME Settings: [cc-global-shortcut-dialog.c](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/global-shortcuts-provider/cc-global-shortcut-dialog.c), [cc-keyboard-shortcut-editor.c](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/panels/keyboard/cc-keyboard-shortcut-editor.c), [keyboard-shortcuts.c](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/panels/keyboard/keyboard-shortcuts.c), [cc-keyboard-manager.c](https://gitlab.gnome.org/GNOME/gnome-control-center/-/blob/gnome-50/panels/keyboard/cc-keyboard-manager.c)
- gnome-settings-daemon: [gsd-media-keys-manager.c](https://gitlab.gnome.org/GNOME/gnome-settings-daemon/-/blob/gnome-50/plugins/media-keys/gsd-media-keys-manager.c)
- Other: [VTE vtegtk.cc](https://gitlab.gnome.org/GNOME/vte/-/blob/master/src/vtegtk.cc), [gjs.guide review guidelines](https://gjs.guide/extensions/review-guidelines/review-guidelines.html)

**Other DEs:**
- [xdg-desktop-portal-kde globalshortcuts.cpp](https://invent.kde.org/plasma/xdg-desktop-portal-kde/-/blob/master/src/globalshortcuts.cpp)
- [xdg-desktop-portal-hyprland GlobalShortcuts.cpp](https://github.com/hyprwm/xdg-desktop-portal-hyprland/blob/main/src/portals/GlobalShortcuts.cpp)

**Input/IBus tools:**
- [IBus ibusregistry.c](https://github.com/ibus/ibus/blob/main/src/ibusregistry.c)
- [wtype main.c](https://github.com/atx/wtype/blob/master/main.c)
- [ydotool README](https://github.com/ReimuNotMoe/ydotool)
- [wl-clipboard popup-surface.c](https://github.com/bugaevc/wl-clipboard/blob/master/src/types/popup-surface.c)

**Go libraries:**
- [Wails v3.1.0](https://github.com/wailsapp/wails/tree/v3.1.0)
- [gotk4](https://github.com/diamondburned/gotk4)
- [Fyne](https://github.com/fyne-io/fyne)
- [malgo](https://github.com/gen2brain/malgo)
- [miniaudio](https://github.com/mackron/miniaudio)
- [gordonklaus/portaudio](https://github.com/gordonklaus/portaudio)
- [jfreymuth/pulse](https://github.com/jfreymuth/pulse)
- [bnema/purego-pipewire](https://github.com/bnema/purego-pipewire)
- [holoplot/go-evdev](https://github.com/holoplot/go-evdev)
- [godbus/dbus](https://github.com/godbus/dbus)
- [rymdport/portal](https://github.com/rymdport/portal)
- [robotgo](https://github.com/go-vgo/robotgo)
- [sarim/goibus](https://github.com/sarim/goibus)

**Dictation tools:** see the links in section 8.

**Electron:** [Electron 38 release](https://www.electronjs.org/blog/electron-38-0).
