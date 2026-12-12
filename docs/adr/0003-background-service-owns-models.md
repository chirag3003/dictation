# A background service owns audio and models; the Overlay and Hub are separate clients

A per-user background service, started at login, owns the microphone, the speech model and the Cleanup model, and keeps the models loaded. The Overlay and the Hub are separate thin programs that talk to it over local IPC. This keeps model load time (seconds) out of every Dictation, means one process manages GPU memory and the hotkey, and lets the UI crash or restart without losing loaded models.

## Considered options

- **One process for everything.** Simpler, but closing the Hub would unload the models, and the Overlay may need a separate technology on GNOME anyway.
- **Start a process per Dictation.** Model loading makes this far too slow.
