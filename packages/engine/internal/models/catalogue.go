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
	qwen35_08B, qwen35_2B, gemma4E2B, qwen35_4B, qwen35_9B,
}

// SpeechModels lists the catalogue models that can be selected for
// Dictation (everything but the VAD).
func SpeechModels() []Model {
	var out []Model
	for _, m := range Catalogue {
		if m.Kind != KindVAD && m.Kind != KindCleanupLLM {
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

// KindCleanupLLM marks a GGUF model served by the llama-server child for the
// Cleanup LLM pass (ADR 0005).
const KindCleanupLLM = "cleanup-llm"

// CleanupVRAMBudget is the GPU memory the default Cleanup model must fit in
// (ADR 0002). Larger models are opt-in.
const CleanupVRAMBudget = 3 << 30

// DefaultCleanup is the default Cleanup LLM: Qwen3.5 2B, because 0.8B
// barely edits the text in practice.
var DefaultCleanup = qwen35_2B

const hf = "https://huggingface.co/"

// VRAM figures are estimates, not yet measured on hardware: weights plus
// about 350 MB of KV cache (2k context) and compute buffers, excluding the
// CUDA context itself. Gemma 4 E2B's per-layer embeddings stay in host RAM.
var (
	qwen35_08B = Model{
		ID: "qwen3.5-0.8b-q8_0", Name: "Qwen3.5 0.8B (Q8_0)", Kind: KindCleanupLLM,
		URL:    hf + "unsloth/Qwen3.5-0.8B-GGUF/resolve/main/Qwen3.5-0.8B-Q8_0.gguf",
		SHA256: "0ad885ffd4bb022fc4f0d33a3308fa108ef8613159d3b3a67e23abca056b7a6c",
		Size:   811843840, Dir: "qwen3.5-0.8b-q8_0", File: "Qwen3.5-0.8B-Q8_0.gguf",
		VRAM: 1150 << 20,
	}
	qwen35_2B = Model{
		ID: "qwen3.5-2b-q4_k_m", Name: "Qwen3.5 2B (Q4_K_M)", Kind: KindCleanupLLM,
		URL:    hf + "unsloth/Qwen3.5-2B-GGUF/resolve/main/Qwen3.5-2B-Q4_K_M.gguf",
		SHA256: "aaf42c8b7c3cab2bf3d69c355048d4a0ee9973d48f16c731c0520ee914699223",
		Size:   1280835840, Dir: "qwen3.5-2b-q4_k_m", File: "Qwen3.5-2B-Q4_K_M.gguf",
		VRAM: 1600 << 20,
	}
	gemma4E2B = Model{
		ID: "gemma-4-e2b-it-q4_k_m", Name: "Gemma 4 E2B (Q4_K_M)", Kind: KindCleanupLLM,
		URL:    hf + "unsloth/gemma-4-E2B-it-GGUF/resolve/main/gemma-4-E2B-it-Q4_K_M.gguf",
		SHA256: "740185b21d22ceb83a11c3aa62ad5842ef32c70f6096d756bbee85a1e4ec34b8",
		Size:   3106738272, Dir: "gemma-4-e2b-it-q4_k_m", File: "gemma-4-E2B-it-Q4_K_M.gguf",
		VRAM: 2300 << 20,
	}
	qwen35_4B = Model{
		ID: "qwen3.5-4b-q4_k_m", Name: "Qwen3.5 4B (Q4_K_M)", Kind: KindCleanupLLM,
		URL:    hf + "unsloth/Qwen3.5-4B-GGUF/resolve/main/Qwen3.5-4B-Q4_K_M.gguf",
		SHA256: "00fe7986ff5f6b463e62455821146049db6f9313603938a70800d1fb69ef11a4",
		Size:   2740937888, Dir: "qwen3.5-4b-q4_k_m", File: "Qwen3.5-4B-Q4_K_M.gguf",
		VRAM: 2950 << 20,
	}
	qwen35_9B = Model{
		ID: "qwen3.5-9b-q4_k_m", Name: "Qwen3.5 9B (Q4_K_M, opt-in, over budget)", Kind: KindCleanupLLM,
		URL:    hf + "unsloth/Qwen3.5-9B-GGUF/resolve/main/Qwen3.5-9B-Q4_K_M.gguf",
		SHA256: "03b74727a860a56338e042c4420bb3f04b2fec5734175f4cb9fa853daf52b7e8",
		Size:   5680522464, Dir: "qwen3.5-9b-q4_k_m", File: "Qwen3.5-9B-Q4_K_M.gguf",
		VRAM: 5800 << 20, OptIn: true,
	}
)

// CleanupModels lists the Cleanup LLMs, smallest first.
func CleanupModels() []Model {
	var out []Model
	for _, m := range Catalogue {
		if m.Kind == KindCleanupLLM {
			out = append(out, m)
		}
	}
	return out
}
