# Fully offline: no network calls except user-initiated model downloads

> Amended by ADR 0007: Cloud models are allowed as an opt-in the user sets up. The app is still fully offline by default.

The app's core promise, and its main difference from Wispr Flow, is that speech never leaves the machine. So the app makes no network calls at all: no telemetry, no crash reporting, no update checks, no cloud fallback. The only exception is downloading model files, and only when the user explicitly starts it (on first run or from the Hub). Dictation history is stored locally, with a retention setting and an option to turn it off.

## Consequences

- Every feature, including Cleanup, must run on local models. A "cloud mode" would break this ADR and needs a new one.
- Updates come through the package manager, not an in-app updater.
