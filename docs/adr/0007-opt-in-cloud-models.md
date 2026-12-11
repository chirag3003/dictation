---
status: accepted
---

# Opt-in Cloud models with the user's own keys

This replaces ADR 0001's "no cloud fallback" rule; the rest of ADR 0001 stands. Users without a capable machine, or who want a stronger model, can run the Speech model, the Cleanup model, or both on a Provider they set up with their own key. Each stage is Local or Cloud on its own, and a stage goes to the Cloud only once it has a Provider with a key and a model, after a one-time consent screen that says what is sent (audio for speech, Transcript text for Cleanup). A fresh install is still fully offline, and nothing reaches the network until the user sets this up.

A Cloud stage frees its Local model. The speech engine is unloaded and the llama-server child is never started, with no Local model kept loaded as a backup, because saving RAM and GPU memory is the point. So there is no Local fallback: a failed Cloud Cleanup gives the rules-only text, as a missed Local deadline already does, and a failed Cloud transcription loses the Dictation. No audio is kept for a retry.

Providers speak the OpenAI API: `/chat/completions` for Cleanup (the same Style prompts and divergence guard as Local) and `/audio/transcriptions` for speech, so any compatible service works through a Custom Provider. The one exception is Sarvam's speech API, which has its own request format and a 30 s limit per request. The Sarvam preset uses that format, splits the audio at pauses into pieces of 30 s or less, and uploads each piece while the user speaks.

## Considered options

- **Keep a Local model loaded as a fallback.** Dictation would survive network failures, but the memory the user wanted to save would still be used.
- **Streaming speech APIs (OpenAI Realtime and others).** They would bring back Live text, but each provider does them differently, which defeats a single OpenAI-spec integration.
- **Store keys in config.toml.** Simple, but it is plain text that users copy and share; keys go only in the desktop keyring (Secret Service).

## Consequences

- Cloud speech has no Live text (Sarvam shows each piece as it arrives), the Personal dictionary is only a hint (`prompt`, or Sarvam `keyterms`), and release-to-text includes the upload.
- Cloud Cleanup gets a longer deadline than Local (3 s plus 60 ms for each word over 15, capped at 10 s), and the per-second GPU keep-awake from ADR 0002 is off, since each wake would be a paid request.
- Choosing Cloud Cleanup turns on the Cleanup model and Formatting without a discrete GPU.
- Sarvam can return languages other than English: the English Cleanup rules run only for English, and the Cleanup model is told to keep the language it was given.
- The Overlay and history show when, and which, Provider handled a Dictation. A Dictation does not start when Cloud speech is selected and the system is offline.
