# Dictation: implementation plan

An open-source (MIT), fully offline alternative to Wispr Flow for Linux. You speak, and clean text appears in whatever app has focus. v1 targets GNOME on Wayland, English only.

Vocabulary follows [`GLOSSARY.md`](../GLOSSARY.md). Decisions are recorded in [`docs/adr/`](adr/). Background research: [Wispr Flow](research/wispr-flow.md), [offline STT engines](research/offline-stt.md), [Linux desktop integration](research/linux-desktop-integration.md).

## Goals

1. **Fast.** From releasing the hotkey to text in the app takes **< 300 ms** without Cleanup and **< 800 ms** with it, for a 6 s Dictation; longer ones get about 40 ms more per extra word, up to 4 s, enough for a laptop GPU on battery. Live text shows in the Overlay while the user speaks.
2. **Offline.** No network calls except model downloads the user starts ([ADR 0001](adr/0001-fully-offline.md)).
3. **Uncapped.** No word limits and no session length limits.
4. **Native on Linux.** It works in GTK, Firefox, Chromium/Electron and terminal apps.
5. **UX before AI.** Phase 1 perfects the experience with speech recognition only. Cleanup comes in phase 2.

## Settled decisions

| Area | Decision |
|---|---|
| Audience | Open-source product (MIT), built and tuned on the maintainer's machine first |
| Scope v1 | GNOME 50 on Wayland, English. Each desktop-specific piece sits behind an interface so other desktops can be added later |
| Process model | A per-user background service owns the mic and the models. The GNOME extension and the Hub are thin clients over D-Bus ([ADR 0003](adr/0003-background-service-owns-models.md)) |
| GNOME integration | A thin GJS Shell extension is required on GNOME: hotkey, Overlay, focused app, Insertion, top-bar menu. Portal-only fallback without it ([ADR 0004](adr/0004-gnome-shell-extension-companion.md)) |
| Speech recognition | sherpa-onnx (`sherpa-onnx-go`, prebuilt) **on the CPU**. Default model: Nemotron Speech Streaming EN 0.6B, int8, hotwords on. Silero VAD for trimming. Models can be switched in the Hub |
| Cleanup (phase 2) | **On the GPU** (CUDA first, Vulkan for other discrete GPUs, CPU fallback), within a 3 GB VRAM budget. Stays resident on AC power, unloads after 10 idle minutes on battery ([ADR 0002](adr/0002-cleanup-on-gpu-speech-on-cpu.md)) |
| Hotkey | `Super+Z`: a tap under 350 ms starts a Hands-free Dictation, holding means Hold-to-talk. Esc cancels. Opt-in Right Ctrl mode reads evdev (needs `input` group access) |
| Insertion | Extension calls `inputMethod.commit()`. Falls back to clipboard plus paste (Ctrl+V, or Ctrl+Shift+V in terminals) and restores the clipboard. With nowhere to insert: clipboard plus history, and the Overlay says so |
| Live text | Shown in the Overlay. Inline preedit in the focused field is an experimental Hub setting |
| Overlay | A pill at the bottom centre of the monitor with the focused window: waveform, state, the last 1–2 lines of Live text |
| Mic | Opens on hotkey press and stays warm for 10 s after a Dictation. Always-open is opt-in, only if clipping turns out to be a problem |
| Sounds | Short start and stop sounds, on by default |
| Hub | Wails v3: first-run setup, settings, history, personal dictionary |
| Storage | `~/.config/dictation/config.toml`, plus history in SQLite and models in `~/.local/share/dictation/` |
| Packaging | `.deb` (service, systemd user unit, extension, optional udev rule). No Flatpak. Local builds until the first release |
| Naming | Working name "Dictation", app ID `io.github.chirag3003.Dictation`. Final name before the first public release |
| Testing | No up-front eval harness. Models are compared by hand: the CLI and each History entry show the model and the release-to-text latency |

## Architecture

```
┌────────────────────────── gnome-shell ───────────────────────────┐
│  GNOME extension (GJS, no logic)                                  │
│   • hotkey press/release ─────────────┐                          │
│   • Overlay (St): state, level, Live text ◄── signals ─┐          │
│   • Insertion: inputMethod.commit / clipboard+paste ◄─ calls ─┐   │
│   • focused app (app id, WM_CLASS, is-terminal)               │   │
│   • top-bar indicator + menu                                  │   │
└───────────────────────────────────────┼───────────────────────┼───┘
                                        │ D-Bus (session bus)    │
┌───────────────────── dictationd (Go, systemd --user) ──────────┼───┐
│  hotkey state machine (tap vs hold, cancel)                    │   │
│  audio (malgo → PipeWire-Pulse, 16 kHz mono) ──► VAD (Silero)  │   │
│  STT engine interface ──► sherpa-onnx streaming (CPU) ──► Live text│
│  Dictation pipeline: Transcript ──► [Cleanup, phase 2] ──► Insertion
│  history (SQLite) · config (TOML) · model manager · timing        │
│  portal fallback: GlobalShortcuts + RemoteDesktop (no extension)  │
└──────────────────────────────────▲────────────────────────────────┘
                                   │ D-Bus
                     Hub (Wails v3): first run, settings, history, dictionary
                     dictation CLI: test client, model pulls, stats
```

### Repository layout

```
cmd/dictationd/          background service
cmd/dictation/           CLI (test client, models, stats)
cmd/dictation-hub/       Wails v3 Hub (frontend/ inside)
extension/dictation@chirag3003.github.io/   GNOME Shell extension (GJS)
internal/audio/          capture, device list, level meter, warm-mic timer
internal/stt/            Engine interface + sherpa implementation
internal/vad/            Silero VAD wrapper
internal/dictation/      Dictation state machine and pipeline, timing
internal/desktop/        Hotkey, Inserter, FocusTracker, Overlay interfaces
internal/desktop/gnome/  extension-backed implementation
internal/desktop/portal/ portal-only fallback
internal/dbusapi/        D-Bus service definition
internal/history/        SQLite store
internal/config/         TOML config, live reload
internal/models/         model catalogue, download, checksum, delete
packaging/               systemd unit, .desktop, udev rule, deb build
```

### D-Bus API (implemented in phase 1a; methods marked later are not there yet)

The service is `io.github.chirag3003.Dictation` at `/io/github/chirag3003/Dictation`, interface `io.github.chirag3003.Dictation1`.

- **Methods:**
  - `HotkeyDown()`, `HotkeyUp()`: the extension forwards raw events, and the service runs the tap/hold logic, so the portal and evdev paths share it.
  - `Start(mode)`, `Stop()`, `Cancel()`. `Stop` returns at once; the result arrives as `DictationFinished`
  - `GetState()`
  - `GetStats() → (rss, model, latenciesMs)`: resident memory, loaded model, recent release-to-text latencies
  - `ListHistory(limit)`, `SearchHistory(query, limit)` → `a(xxssussss)`, `GetHistory(id)` → `(xxssussss)`, `DeleteHistory(id)`: each entry is (id, time in Unix ms, text, model, release-to-text ms, insertion method, target app, Transcript)
  - Errors: `…Dictation1.Error.NotReady` (model still loading), `.NotListening`, `.Failed`, `.HistoryOff`, `.NotFound`
  - `ListModels()`, `SetModel(id)`, `PullModel(id)`
  - `ReloadDictionary()`
  - `Reinsert(historyId)`
- **Signals:**
  - `StateChanged(state)`, where state is idle | listening | finishing | inserting | error
  - `Level(rms)`, rate-limited to about 30 Hz
  - `LiveText(text)`
  - `DictationFinished(id, text, insertionMethod, latencyMs)`
  - `Error(code, message)`
  - `ModelProgress(id, bytes, total)`

The extension exports `io.github.chirag3003.Dictation.Shell1`, which the service calls:

- `Insert(text) → method`, where method is commit | paste | clipboard-only
- `SetPreedit(text)`, for the experimental inline Live text
- `GetFocusedApp() → (appId, wmClass, isTerminal)`

### Latency budget (release → text, no Cleanup)

| Step | Budget | Notes |
|---|---|---|
| Release detected | ≤ 50 ms | Try `TRIGGER_RELEASE` first; fall back to polling modifier state (Voice Hold pattern) at ≤ 16–50 ms |
| Trailing audio | 0–150 ms (tunable) | Captures a word still being spoken at release. Start at 100 ms and tune by hand |
| Final chunk + `stream_finish` | ~60–90 ms (measured) | Most decoding already happened during speech. Per-chunk decode while speaking: ~65 ms per 560 ms chunk at 4 threads |
| D-Bus + Insertion | ≤ 20 ms | Commit is near-instant. The paste fallback is slower |
| **Total** | **~120–300 ms** | Each step is timed and logged per Dictation. Measured with `dictation listen --wav`, no Insertion: release-to-text ~165 ms at 4 threads, ~290 ms at 1 thread |

## Phase 1: speech recognition only, perfected UX

Phase 1 is done when all of these hold:

- release-to-text is < 300 ms;
- Live text shows in the Overlay;
- Hold-to-talk and Hands-free both work;
- Insertion works in GTK apps, Chromium/Electron, Firefox and terminals;
- the Hub covers settings and history;
- you use it every day for a week without going back to typing long text.

### 1a: service and speech recognition

- [ ] Go module skeleton and Makefile. Add the `sherpa-onnx-go` dependency (cgo, prebuilt libraries).
- [ ] `internal/config`: TOML config with defaults and live reload.
- [ ] `internal/models`: model catalogue (Nemotron Streaming EN 0.6B int8 first, Silero VAD), download only on explicit request, checksum check, delete.
- [ ] `internal/audio`: malgo capture at 16 kHz mono float32, device selection, RMS level, open-on-demand with a 10 s warm timer.
- [ ] `internal/stt`: `Engine` interface (stream start, push audio, partial results, finish, hotwords) and the sherpa streaming implementation.
- [ ] `internal/vad`: Silero VAD to trim leading and trailing silence and split long Dictations into segments.
- [ ] `internal/dictation`: state machine covering tap vs hold (350 ms), Hands-free, cancel, a new Dictation starting while the last one is still being inserted, trailing-audio padding and per-step timing. Unit-tested.
- [ ] `internal/dbusapi`: service API as drafted above.
- [ ] `internal/history`: SQLite store with text, model, latency, timestamp, target app and insertion method. Retention setting, and an off switch.
- [ ] `cmd/dictation` CLI:
  - `listen`: prints Live text, then the final text and timing;
  - `start` / `stop` / `cancel`;
  - `models pull|list|rm`;
  - `stats`: RSS, model, last latencies.
- [ ] systemd user unit for `dictationd`.
- [x] **Measure on this laptop:** RSS of the service with Nemotron loaded, per-chunk decode time, and release-to-text latency. Replace the estimates in ADR 0002 and this plan.
  - Ryzen 7 7840HS, Nemotron EN 0.6B int8 (560 ms chunks), 4 threads: **~0.9 GB RSS** (885–985 MB), **~65 ms** per-chunk decode, **~60–90 ms** final-chunk decode, **~165 ms release-to-text** (100 ms trailing audio included). Model load: ~2 s.

**Exit:** `dictation listen` shows Live text while you speak and prints final text within the budget. RAM and latency are measured and recorded.

### 1b: GNOME extension

End-to-end test: `make e2e` runs a headless GNOME Shell with the extension, plays a test WAV as the mic, drives `Super+Z` through a virtual keyboard and checks the text in a GTK 4 field and in GNOME Text Editor (`hold-to-talk.sh`), Hands-free, Esc and the Overlay (`hands-free.sh`), and Insertion in Ghostty, Chrome and VS Code, including the paste fallback, clipboard restore and clipboard-only (`insertion.sh`). Each script runs in a systemd scope with a memory cap, and the harness kills the whole run when available memory drops below 2 GB. Measured release-to-text through `inputMethod.commit()`: **~165–170 ms** (Insertion itself ~1 ms).
  - Chrome, VS Code and Ghostty all take the commit on Wayland; the paste path is exercised by running GTK apps without input-method support.
  - Not automatable here: the Firefox snap can't reach a headless Shell (it needs the real user bus and `/run/user` Wayland socket), and Ptyxis can't spawn its shell on the harness's private session bus (only its terminal detection is checked). Both are checked by hand.
  - Clipboard restore keeps text only: raw contents through `St.Clipboard.get_content`/`set_content` hung GNOME Shell 50 and filled shared memory.

- [ ] Extension scaffold for GNOME Shell 50: metadata, gsettings schema with the keybinding, D-Bus proxy to the service, and a reconnect/"service not running" state.
- [x] Hotkey: `Main.wm.addKeybinding` with `Super+Z`. Check whether `TRIGGER_RELEASE` delivers releases, else poll modifier state. Forward `HotkeyDown`/`HotkeyUp`; the service decides tap vs hold (`tap_threshold_ms`, default 350). Bind Esc only while a Dictation is listening. `<Super>Escape` is Mutter's `restore-shortcuts`, so while listening the extension takes over that binding's handler, letting Esc cancel while Super is still held.
  - **Verified on GNOME Shell 50 / Mutter 18** (headless shell, virtual keyboard): with `TRIGGER_RELEASE | IGNORE_AUTOREPEAT` the handler gets the press and the release, but the release only arrives when Z goes up before Super. When Super goes up first, no release arrives. So the extension uses both: the release trigger, plus polling the modifier state every 16 ms while the hotkey is held. Each Insertion logs which path detected the release. Without `IGNORE_AUTOREPEAT` the press repeats while held.
- [x] Insertion: `Main.inputMethod.commit()`. If the focused client can't take it (XWayland, no input-method focus), fall back to `St.Clipboard` plus a virtual-keyboard paste: Ctrl+V, or Ctrl+Shift+V for terminals identified by WM_CLASS / app-id list. Then restore the previous clipboard. Report the method used.
- [x] Focused-app reporting (`GetFocusedApp`), used now for the paste combo and later for per-app styles.
- [x] Overlay: St pill at the bottom centre of the focused window's monitor. Shows listening, finishing, error and "Copied: press Ctrl+V" states, a waveform from `Level` and Live text from `LiveText`. Never takes focus.
- [ ] Start and stop sounds, on by default.
- [ ] Top-bar indicator with a menu: state, open Hub, pause, switch model.

**Exit:** a full Dictation with Overlay and Insertion works in gedit/GNOME Text Editor, Firefox, Chromium, VS Code, and Ptyxis/GNOME Terminal.

### 1c: Hub (Wails v3)

- [x] Scaffold, single instance, godbus client, and the frontend design system (`cmd/dictation-hub`, `make hub`; plain HTML/JS, no npm). History screen: search, copy, re-insert, delete, model and latency per entry, a clear state when the service is down. Launch from the top-bar indicator waits on the indicator.
- [ ] First-run flow:
  1. model download with progress (explicit click);
  2. mic test with a level meter;
  3. check that the extension is installed and enabled, with an enable button or instructions;
  4. a practice Dictation with the hotkey.
- [ ] Settings:
  - hotkey (writes the extension's gsettings key);
  - microphone;
  - model select, download and delete;
  - Live text mode (Overlay / inline, experimental);
  - sounds;
  - Right Ctrl opt-in, with setup instructions;
  - history retention and off switch;
  - warm-mic duration.
- [ ] History: list, search, copy, re-insert, delete. Each entry shows the model, the release-to-text latency and the insertion method.
- [ ] Personal dictionary: add, edit and remove words and phrases with an optional boost. The service reloads hotwords without a restart.

**Exit:** everything above is configurable without editing files. A fresh install reaches a first Dictation through the Hub alone.

### 1d: polish to the done criteria

- [x] Portal fallback without the extension: GlobalShortcuts (with `Registry.Register` and its own debounce) and RemoteDesktop paste with a stored restore token.
  Known limits of the fallback (`internal/desktop/portal`):
  - No Overlay and no top-bar indicator: only the extension can draw them.
  - No per-app behaviour: the focused app is unknown, so History records no target app and Insertion always pastes with Shift+Insert (works in GUI apps and terminals) instead of committing through the input method.
  - GNOME shows the screen-sharing indicator while the RemoteDesktop session is open, which is from the first Insertion until the service stops.
  - The first Insertion asks for Remote Desktop permission (allow clipboard access too); the restore token in `~/.local/state/dictation/remote-desktop-token` skips the prompt afterwards. The first start also asks to confirm the shortcut (suggested Ctrl+Alt+D) in GNOME Settings, where it can be rebound.
  - Only text clipboard contents are restored after the paste; images or files on the clipboard are lost.
  - The hotkey cannot be a lone modifier, and the fallback is chosen at service start: start the extension later and restart the service to switch back.
- [x] Opt-in evdev Right Ctrl mode (`right_ctrl = true`, `dictation config set right_ctrl true`), with a udev rule and setup steps in `packaging/udev/70-dictation-right-ctrl.rules`. Press/release from every keyboard merge into `HotkeyDown`/`HotkeyUp`; turning it off closes the devices. Hub toggle with the security explanation still to do (Hub blocked). Devices plugged in later need the mode toggled again.
- [x] Experimental inline Live text: `live_text_in_app = true` (off by default; `dictation config set live_text_in_app true`, applied live). The extension reads it with `GetLiveTextInApp` (again on `ConfigChanged`) and shows each `LiveText` as the input-method preedit, so the service needs no `SetPreedit`. Insert clears it before the commit; any return to idle without Insert (cancel, nothing heard) clears it. Only clients the commit reaches show it: XWayland, Chromium and Electron without IME support show nothing inline. An IBus engine's own preedit shares the same slot, so they conflict. Hub toggle (labelled experimental) still to do (Hub blocked).
  Per-app compatibility (works / broken), to fill in by hand on GNOME Shell:

  | App | Toolkit | Inline Live text |
  |---|---|---|
  | GNOME Text Editor | GTK 4 | untested |
  | gedit / GTK 3 apps | GTK 3 | untested |
  | Firefox (Wayland) | Gecko | untested |
  | Kate / Qt apps | Qt 6 Wayland | untested |
  | Ptyxis / GNOME Console | VTE | untested |
  | Chromium, VS Code, Slack (XWayland or no IME) | Chromium / Electron | broken by design: nothing shown, final text pasted |
  | Any XWayland app | X11 | broken by design: nothing shown, final text pasted |
- [ ] Tune by hand: first-syllable clipping, trailing-audio padding, tap threshold, VAD thresholds.
- [ ] Compare models by hand in the Hub (Parakeet Unified EN, Parakeet TDT v2/ultra, Moonshine v2). Keep the best default.
- [x] `.deb` packaging (`make deb`, `packaging/deb/build.sh`): binaries, bundled sherpa-onnx libs in /usr/lib/dictation, systemd user unit (enabled --global), system-wide extension, `.desktop`, optional udev rule shipped in /usr/share/dictation/udev. Hub binary hook via `HUB_BIN` (Hub blocked). Enabling the extension per user is left to first-run setup.
- [ ] A week of daily use, logging and fixing every annoyance.

## Phase 2: Cleanup and the "Flow" features (outline only)

This gets its own planning session once phase 1 is in daily use, so real Transcripts drive the design.

- **Cleanup:** deterministic rules first (filler words, spoken punctuation, simple self-corrections like "2 actually 3"). Then an optional LLM pass on the GPU with a divergence guard: if the output strays too far from the Transcript, insert the rules-only text. The candidates are qwen3.5:0.8b (few-shot or fine-tuned) and larger models within 3 GB.
  - A quick zero-shot test found the 0.8b model fast (0.45–0.65 s on CPU) but poor: it kept fillers, dropped words and *answered* a dictated request instead of cleaning it.
  - The runtime is undecided: llama.cpp embedded in-process (no conflict with ONNX Runtime) vs a llama-server child vs Ollama.
- Snippets, per-app styles (via the focused app), voice editing of selected text, coding-safe behaviour in terminals and editors, and the dictionary learning from the user's corrections.
- GPU residency policy: resident on AC power, idle unload on battery.

## Later

- KDE Plasma 6, wlroots (Hyprland/Sway) and X11 implementations of the desktop interfaces.
- Multilingual models (fluid-speech-pro via sherpa; Cohere Transcribe Nano once supported).
- Release packaging, final name and app ID.

## Risks and things to verify early

| Risk / unknown | Verify in | Fallback |
|---|---|---|
| Nemotron streaming latency and RAM on the 7840HS: measured in 1a (~165 ms, ~0.9 GB RSS), within budget; RAM above the first estimate | 1a | Smaller chunks, a different model, or sherpa CUDA |
| Nemotron hotwords in sherpa: quality unproven | 1c | Correct against the dictionary after recognition |
| `TRIGGER_RELEASE` may not deliver releases to an extension | 1b: delivers them only when the key goes up before the modifier | Modifier polling at 16 ms covers the other order (both used) |
| `commit()` may not reach Electron/Chromium without IME flags | 1b | Clipboard plus paste |
| Clipboard restore can race with the target app's paste | 1b | A short delay before restoring. Tune by hand |
| Opening the mic on press may clip the first syllable | 1d | A start sound cues the user; opt-in always-open mic |
| malgo via the Pulse layer adds latency | 1a | A small cgo `pw_stream` wrapper |
| Wails v3 maturity on GNOME Wayland | 1c | gotk4 + libadwaita |
| Shell extension API breaks each GNOME release | ongoing | Keep the extension thin and test against each release |
