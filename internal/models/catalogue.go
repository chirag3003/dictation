package models

// NemotronEN is the default speech model: Nemotron Speech Streaming EN 0.6B,
// int8, 560 ms chunks, exported for sherpa-onnx.
var NemotronEN = Model{
	ID:     "nemotron-en-0.6b-560ms-int8",
	Name:   "Nemotron Speech Streaming EN 0.6B (int8, 560 ms)",
	URL:    "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25.tar.bz2",
	SHA256: "78e2b79fcf7271553a74402a76b771b09ea40117a39566a79f52235b23db6358",
	Size:   463945051,
	Dir:    "sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25",
}

// Catalogue lists every model the app knows how to download.
var Catalogue = []Model{NemotronEN}

// Lookup finds a catalogue model by ID.
func Lookup(id string) (Model, bool) {
	for _, m := range Catalogue {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}
