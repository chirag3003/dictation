# Dictation

An offline voice-dictation app for Linux, Windows and macOS: the user speaks, and clean text appears in whatever application has focus.

## Language

### Capture

**Dictation**:
One spoken input from the moment capture starts until it stops, together with the text it produces.
_Avoid_: session, recording, utterance

**Hold-to-talk**:
A Dictation that lasts exactly as long as the hotkey is held and ends on release.
_Avoid_: push-to-talk, PTT

**Hands-free**:
A Dictation started by one tap of the hotkey and stopped by another.
_Avoid_: toggle mode, lock mode

### Text

**Transcript**:
The raw text the speech recognizer produces for a Dictation, before any Cleanup.
_Avoid_: raw text, STT output

**Personal dictionary**:
Words and phrases the user adds (names, jargon, product terms), each with a Recognition strength, that the speech recognizer favours as hotwords.
_Avoid_: vocabulary, custom words, glossary

**Recognition strength**:
How strongly the speech recognizer favours a Personal dictionary entry. Higher means it is missed less often, but it may also appear when it wasn't said.
_Avoid_: boost, weight, hotword score

**Live text**:
Provisional text shown while a Dictation is still in progress; it may change until the Dictation ends.
_Avoid_: preview, partial, interim result

**Cleanup**:
Turning a Transcript into final text: dropping filler words, applying the speaker's self-corrections, and fixing grammar, punctuation and capitalization, while keeping the speaker's own wording.
_Avoid_: filter, post-processing, polishing, rephrasing

**Formatting**:
Giving a Dictation's final text a structure that fits its content, such as a list for spoken list items or paragraphs for a long message.
_Avoid_: rich text, styling, layout

**Style**:
A named, editable set of instructions and examples that shapes Cleanup and Formatting for the Apps it applies to. A Style may allow rephrasing, but never adds content.
_Avoid_: template, format, mode, preset

**App**:
The focused application a Dictation's text goes to; for a browser, the website in the focused window (such as LinkedIn or Gmail) can count as its own App.
_Avoid_: tool, target, program

**Insertion**:
Placing a Dictation's final text into the focused application.
_Avoid_: typing, pasting, injection

### Models

**Speech model**:
The model that turns a Dictation's audio into its Transcript.
_Avoid_: STT model, ASR, recognizer model

**Cleanup model**:
The language model that does the model-driven part of Cleanup and Formatting.
_Avoid_: data model, text model, LLM

**Cloud**:
Where a Speech model or Cleanup model runs when a Provider runs it rather than the app itself; a Provider on the user's own machine still counts as Cloud. The opposite is **Local**.
_Avoid_: online, remote, API mode

**Provider**:
A service the user has set up, with their own key, to run Cloud models.
_Avoid_: backend, endpoint, vendor, account

**Provider preset**:
A built-in starting point for a Provider (such as OpenAI, OpenRouter or Groq) that already knows where the service is, so the user only adds a key and picks models.
_Avoid_: template, integration, preset (alone: it reads as a Style)

### Surfaces

**Overlay**:
The small floating indicator visible while a Dictation is in progress.
_Avoid_: pill, popup, HUD, flow bar

**Hub**:
The window for settings and Dictation history.
_Avoid_: dashboard, main window, settings app
