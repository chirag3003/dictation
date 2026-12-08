package models

import "github.com/chirag3003/dictation/internal/stt"

// KindVAD marks the voice-activity detector, which is not a speech model
// itself but is needed by every non-streaming one.
const KindVAD = "vad"

// NemotronEN is the default speech model: Nemotron Speech Streaming EN 0.6B,
// int8, 560 ms chunks, exported for sherpa-onnx.
var NemotronEN = Model{
	ID:     "nemotron-en-0.6b-560ms-int8",
	Name:   "Nemotron Speech Streaming EN 0.6B (int8, 560 ms)",
	Kind:   stt.KindStreamingTransducer,
	URL:    "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25.tar.bz2",
	SHA256: "78e2b79fcf7271553a74402a76b771b09ea40117a39566a79f52235b23db6358",
	Size:   463945051,
	Dir:    "sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25",
}

// SileroVAD segments audio for the non-streaming speech models.
var SileroVAD = Model{
	ID:     "silero-vad",
	Name:   "Silero VAD (needed by non-streaming models)",
	Kind:   KindVAD,
	URL:    "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/silero_vad.onnx",
	SHA256: "9e2449e1087496d8d4caba907f23e0bd3f78d91fa552479bb9c23ac09cbb1fd6",
	Size:   643854,
	Dir:    "silero-vad",
	File:   "silero_vad.onnx",
}

const releases = "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/"

// Catalogue lists every model the app knows how to download.
var Catalogue = []Model{
	NemotronEN,
	{
		ID:     "parakeet-unified-en-0.6b-int8",
		Name:   "Parakeet Unified EN 0.6B (int8, non-streaming)",
		Kind:   stt.KindNemoTransducer,
		URL:    releases + "sherpa-onnx-nemo-parakeet-unified-en-0.6b-int8-non-streaming.tar.bz2",
		SHA256: "99f63605b3a85a54c250c0869670a687b7d6598a47bf2421515e1f839a76e150",
		Size:   501350460,
		Dir:    "sherpa-onnx-nemo-parakeet-unified-en-0.6b-int8-non-streaming",
	},
	{
		ID:     "parakeet-tdt-0.6b-v2-int8",
		Name:   "Parakeet TDT 0.6B v2 (int8)",
		Kind:   stt.KindNemoTransducer,
		URL:    releases + "sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2",
		SHA256: "6fc4426b54aa549a0019b8a75b8dea59164e71790a37ac56a045ad57f915f714",
		Size:   482440461,
		Dir:    "sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8",
	},
	{
		ID:     "parakeet-tdt-0.6b-ultra-int8",
		Name:   "Parakeet TDT 0.6B ultra (int8)",
		Kind:   stt.KindNemoTransducer,
		URL:    releases + "sherpa-onnx-nemo-parakeet-tdt-0.6b-ultra-int8.tar.bz2",
		SHA256: "d216b71d7f628b3f2f2a20ee7ead39ff0b075984959eb4bf6ddf8dc8da737c09",
		Size:   487134290,
		Dir:    "sherpa-onnx-nemo-parakeet-tdt-0.6b-ultra-int8",
	},
	{
		ID:     "moonshine-v2-base-en",
		Name:   "Moonshine v2 Base EN (quantized)",
		Kind:   stt.KindMoonshine,
		URL:    releases + "sherpa-onnx-moonshine-base-en-quantized-2026-02-27.tar.bz2",
		SHA256: "43232c1d13013d37317163baec3135bd771a186a4356f28c889bab453bb0e891",
		Size:   111266225,
		Dir:    "sherpa-onnx-moonshine-base-en-quantized-2026-02-27",
	},
	SileroVAD,
}

// SpeechModels lists the catalogue models that can be selected for
// Dictation (everything but the VAD).
func SpeechModels() []Model {
	var out []Model
	for _, m := range Catalogue {
		if m.Kind != KindVAD {
			out = append(out, m)
		}
	}
	return out
}

// Lookup finds a catalogue model by ID.
func Lookup(id string) (Model, bool) {
	for _, m := range Catalogue {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}
