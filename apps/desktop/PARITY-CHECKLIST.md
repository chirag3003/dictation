# Hub parity checklist (issue #52)

Run on GNOME with the real engine, the Tauri Hub (`dictation-desktop`) next to
the Wails Hub (`dictation-hub`). Each line passes when the Tauri Hub behaves
exactly like the Wails Hub (same wording, same look, same result). Tick it,
or write what differed under it.

Tester: ____  Date: ____  GNOME version: ____  Commit: ____

## Before you start

- [ ] The service runs: `systemctl --user status dictationd`
- [ ] The extension is on: `gnome-extensions info dictation@chirag3003.github.io`
- [ ] The Tauri Hub runs on the real engine: `moon run desktop:dev-native`
      (no "Mock" panel in the corner), or the built `.deb` is installed
- [ ] Logs to watch: `tail -f ~/.local/share/codes.chirag.dictation/logs/dictation-desktop.log`

## Window and lifecycle

- [ ] Opens at 1100×740 and can't be shrunk below 760×520
- [ ] The title bar's minimise, maximise and close buttons work; dragging the title bar moves the window; double-click maximises
- [ ] Follows the system light/dark preference; the override in Settings › General wins and survives a restart
- [ ] Launching it again brings the open window forward; there's still one window and one `dictation-hub-bridge` (`pgrep -a dictation-hub-bridge`)
- [ ] Closing it quits it: no `dictation-desktop` or `dictation-hub-bridge` process remains, and Dictation keeps working
- [ ] Makes no network calls of its own with Providers unset (`ss -tp | grep dictation`)

## Connection states (sidebar status card and Home)

- [ ] Ready: says Dictation is ready, with the Cleanup mode and hotkey
- [ ] Loading: right after `systemctl --user restart dictationd`, says the Speech model is loading, then turns ready by itself
- [ ] Service down: `systemctl --user stop dictationd` → says Dictation isn't running; Home shows the `systemctl` command; settings still open
- [ ] Reconnects by itself after `systemctl --user start dictationd`, without reopening
- [ ] Helper crash: `pkill -f dictation-hub-bridge` → the Hub recovers by itself within a few seconds, and the log shows "restarting the helper"
- [ ] Helper keeps crashing: make it fail repeatedly (`while pkill -f dictation-hub-bridge; do sleep 0.3; done` for ~10 s) → a message that the Hub's helper isn't working, distinct from "Dictation isn't running"

## First-run Setup

Reset with `mv ~/.local/state/dictation/setup-done{,.bak}` (move it back afterwards), then open the Hub.

- [ ] Opens on Setup, full window, no sidebar
- [ ] Welcome step text and buttons match
- [ ] Mic step: the level meter moves when you speak; leaving the step frees the mic (`pactl list source-outputs short` shows no Hub stream)
- [ ] Model step: pick and download a Speech model; progress moves; Cancel/finish states match
- [ ] Model step, Cloud path: set up a Provider from Setup
- [ ] Integration step: enables the GNOME extension; the "extension missing" state matches
- [ ] Practice step: a real practice Dictation works
- [ ] Finishing lands on Home and Setup doesn't open again
- [ ] If Setup status can't be read (service binary missing), the Hub opens on Home, not an error

## Home and Dictation history

- [ ] Hotkey reminder shows the current hotkey
- [ ] Entries grouped by day (Today, Yesterday, dates) as in the Wails Hub
- [ ] Search filters as you type; the empty-search state matches
- [ ] Each entry shows its Speech/Cleanup stages (Local or Cloud, which Provider)
- [ ] Copy puts the final text on the clipboard; Copy transcript puts the Transcript; both still paste after the Hub closes
- [ ] Insert again: the Hub hides, the text goes into the app you were in, the Hub quits
- [ ] Insert again failing (e.g. stop the service first): the Hub comes back with an error toast and the text is not lost
- [ ] Delete hides the entry and shows a 5 s Undo toast; Undo brings it back
- [ ] Pending deletion commits on: another delete, navigating away, closing the Hub (check with `dictation history` or reopen), and after 5 s
- [ ] Focusing the Hub again shows new Dictations without committing a pending deletion
- [ ] History off, model loading and service-down empty states match

## Personal dictionary

- [ ] Add a word and a phrase; set Recognition strength Normal/Strong/Strongest
- [ ] Edit an entry (fix a typo)
- [ ] Remove with 5 s Undo; Undo works; commits on navigation and on close
- [ ] The "applied to the running service" note shows; the next Dictation recognizes the word

## Styles

- [ ] The list shows each Style with its Apps
- [ ] Structure (none / paragraphs and lists / short paragraphs) and the rephrase switch save
- [ ] Custom instructions and examples autosave ~0.6 s after typing stops, with the "saved" note
- [ ] Type, then navigate away at once: the edit is saved
- [ ] Type, then close the Hub at once: the edit is saved after reopening
- [ ] Assign Apps from the installed-apps list
- [ ] Add, delete and reset Styles; the empty state matches
- [ ] Try a Style on sample text

## Settings

- [ ] Sections: General, Writing, Models, Providers, History & privacy, Advanced
- [ ] Every setting saves on change and survives a restart of the Hub and the service
- [ ] Record a new hotkey by pressing it; the new hotkey starts a Dictation
- [ ] Right Ctrl shows its security explanation before turning on
- [ ] Mic test: the meter moves; stops on leaving the page and on closing the Hub
- [ ] Mic released on crash: start the mic test, `pkill -9 dictation-desktop` → `pactl list source-outputs short` shows no Hub stream within a second
- [ ] Models: Speech and Cleanup lists show size, memory, speed, download state
- [ ] Download with live progress, delete and switch models; the service picks up the switch
- [ ] Writing: Cleanup and Formatting switches and model picker
- [ ] Switch Speech/Cleanup stage Local ↔ Cloud, pick Provider and model; the one-time consent shows before data leaves the machine
- [ ] Providers: add (with a preset), test, replace key, remove; validation messages match
- [ ] History & privacy: keep period and off; turning off empties Home as in the Wails Hub

## Mock builds on other platforms

- [ ] The macOS mock build launches (CI artifact `hub-macOS`) with traffic-light controls
- [ ] The Windows mock build launches (CI artifact `hub-Windows`)

## Sign-off

- [ ] Every line above passes, or its difference is filed as an issue
- [ ] Cutover (Open Hub, `make install`, `.deb`, removing the Wails Hub) raised as its own decision

Signed: ____
