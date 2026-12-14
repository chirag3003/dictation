package stt

// SherpaConfig locates a streaming transducer model exported for
// sherpa-onnx.
type SherpaConfig struct {
	Name       string // reported by Engine.Name
	Dir        string // directory holding encoder/decoder/joiner and tokens.txt
	NumThreads int
	// Hotwords are favoured during decoding (the Personal dictionary).
	Hotwords []Hotword
}

// Model kinds that Load understands.
const (
	KindStreamingTransducer = "streaming-transducer" // e.g. Nemotron Streaming
	KindNemoTransducer      = "nemo-transducer"      // non-streaming Parakeet TDT / Unified
	KindMoonshine           = "moonshine"            // non-streaming Moonshine v2
)

// LoadConfig says which model to load and how.
type LoadConfig struct {
	Kind       string
	Name       string // reported by Engine.Name
	Dir        string // the model's directory
	VADModel   string // Silero VAD .onnx file; needed by non-streaming kinds
	NumThreads int
	// Hotwords (the Personal dictionary) apply to streaming kinds only.
	Hotwords []Hotword
}

// Streaming reports whether a model kind decodes audio as it arrives;
// other kinds are segmented by voice-activity detection.
func Streaming(kind string) bool { return kind == KindStreamingTransducer }

