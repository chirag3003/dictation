---
status: accepted
---

# Opt-in Cloud models with the user's own keys

This replaces ADR 0001's "no cloud fallback" rule; the rest of ADR 0001 stands. Users without a capable machine, or who want a stronger model, can run the Speech model, the Cleanup model, or both on a Provider they set up with their own key. Each stage is Local or Cloud on its own, and a stage goes to the Cloud only once it has a Provider with a key and a model, after a one-time consent screen that says what is sent (audio for speech, Transcript text for Cleanup). A fresh install is still fully offline, and nothing reaches the network until the user sets this up.

A Cloud stage frees its Local model. The speech engine is unloaded and the llama-server child is never started, with no Local model kept loaded as a backup, because saving RAM and GPU memory is the point. So there is no Local fallback: a failed Cloud Cleanup gives the rules-only text, as a missed Local deadline already does, and a failed Cloud transcription loses the Dictation. No audio is kept for a retry.

Providers speak the OpenAI API: `/chat/completions` for Cleanup (the same Style prompts and divergence guard as Local) and `/audio/transcriptions` for speech, so any compatible service works through a Custom Provider. Two speech APIs stream instead, over a WebSocket opened when the Dictation starts:

- **OpenAI realtime transcription** (`/realtime?intent=transcription`) for the models that only take audio that way: `gpt-live-transcribe` (the OpenAI preset's recommended speech model), `gpt-realtime-whisper` and `gpt-transcribe`, on the OpenAI preset or a Custom Provider. The audio goes up as 24 kHz PCM while the user speaks, with turn detection off, and is committed as one turn at release.
- **Sarvam realtime speech-to-text** (`/speech-to-text-realtime/ws`) for every Sarvam Dictation. Sarvam's own voice-activity detection cuts the audio into utterances, and ending the session at release finalizes the open one. This replaced the first Sarvam engine, which split the audio at pauses with a local VAD and uploaded 30 s pieces to the REST API.

*Amended December 2026:* streaming speech was first out of scope (see below). It came in because `gpt-realtime-whisper` and its siblings exist only as WebSocket models, and because it brings back Live text in the Cloud.

## Considered options

- **Keep a Local model loaded as a fallback.** Dictation would survive network failures, but the memory the user wanted to save would still be used.
- **Streaming speech APIs only through the OpenAI spec.** Rejected at first because each provider streams differently; now adopted for OpenAI realtime and Sarvam only, which both have a documented WebSocket API. Other providers' streaming APIs stay out of scope.
- **Store keys in config.toml.** Simple, but it is plain text that users copy and share; keys go only in the desktop keyring (Secret Service).

## Consequences

- Cloud speech shows Live text with OpenAI realtime models and Sarvam; other OpenAI-spec models show none, and their release-to-text includes the upload. The Personal dictionary is only a hint everywhere: `prompt`, OpenAI realtime `keywords` (or `prompt` for `gpt-realtime-whisper`), or Sarvam `keyterms`.
- A Dictation with nothing loud enough to be speech is never committed or uploaded, since models make text up from silence; on a streaming session the audio still went up as it was spoken.
- Cloud Cleanup gets a longer deadline than Local (3 s plus 60 ms for each word over 15, capped at 10 s), and the per-second GPU keep-awake from ADR 0002 is off, since each wake would be a paid request. Instead, as each Dictation starts, a free request (listing the Provider's models) opens the connection, so the Cleanup at release doesn't wait on DNS, TCP and TLS.
- Choosing Cloud Cleanup turns on the Cleanup model and Formatting without a discrete GPU.
- Sarvam can return languages other than English: the English Cleanup rules run only for English, and the Cleanup model is told to keep the language it was given.
- The Overlay and history show when, and which, Provider handled a Dictation. A Dictation does not start when Cloud speech is selected and the system is offline.
