package stt

import (
	"fmt"
	"os"
	"path/filepath"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux/v2"
)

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

// Load loads any supported model on the CPU.
func Load(cfg LoadConfig) (Engine, error) {
	if Streaming(cfg.Kind) {
		return NewSherpa(SherpaConfig{Name: cfg.Name, Dir: cfg.Dir, NumThreads: cfg.NumThreads, Hotwords: cfg.Hotwords})
	}
	c := sherpa.OfflineRecognizerConfig{}
	c.FeatConfig = sherpa.FeatureConfig{SampleRate: SampleRate, FeatureDim: 80}
	c.ModelConfig.NumThreads = max(cfg.NumThreads, 1)
	c.ModelConfig.Provider = "cpu"
	c.DecodingMethod = "greedy_search"
	file := func(names ...string) (string, error) {
		for _, n := range names {
			p := filepath.Join(cfg.Dir, n)
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
		return "", fmt.Errorf("stt: no %s in %s", names[0], cfg.Dir)
	}
	var err error
	if c.ModelConfig.Tokens, err = file("tokens.txt"); err != nil {
		return nil, err
	}
	switch cfg.Kind {
	case KindNemoTransducer:
		t := &c.ModelConfig.Transducer
		for _, f := range []struct {
			dst  *string
			part string
		}{{&t.Encoder, "encoder"}, {&t.Decoder, "decoder"}, {&t.Joiner, "joiner"}} {
			if *f.dst, err = file(f.part+".int8.onnx", f.part+".onnx"); err != nil {
				return nil, err
			}
		}
		c.ModelConfig.ModelType = "nemo_transducer"
	case KindMoonshine:
		m := &c.ModelConfig.Moonshine
		if m.Encoder, err = file("encoder_model.ort"); err != nil {
			return nil, err
		}
		if m.MergedDecoder, err = file("decoder_model_merged.ort"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("stt: unknown model kind %q", cfg.Kind)
	}

	newVAD, err := NewSileroVAD(cfg.VADModel)
	if err != nil {
		return nil, err
	}

	rec := sherpa.NewOfflineRecognizer(&c)
	if rec == nil {
		return nil, fmt.Errorf("stt: failed to load model from %s", cfg.Dir)
	}
	return NewSegmented(cfg.Name, &sherpaOffline{rec: rec}, newVAD), nil
}

// NewSileroVAD checks that the Silero VAD at path loads and returns a
// maker of detectors that cut speech at pauses into segments of at most
// 20 s.
func NewSileroVAD(path string) (func() VAD, error) {
	vadCfg := sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model:              path,
			Threshold:          0.5,
			MinSilenceDuration: 0.4,
			MinSpeechDuration:  0.1,
			WindowSize:         512,
			MaxSpeechDuration:  20,
		},
		SampleRate: SampleRate,
		NumThreads: 1,
		Provider:   "cpu",
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("stt: VAD model: %w", err)
	}
	probe := sherpa.NewVoiceActivityDetector(&vadCfg, vadBufferSeconds)
	if probe == nil {
		return nil, fmt.Errorf("stt: failed to load VAD model %s", path)
	}
	sherpa.DeleteVoiceActivityDetector(probe)
	return func() VAD {
		return &sherpaVAD{v: sherpa.NewVoiceActivityDetector(&vadCfg, vadBufferSeconds)}
	}, nil
}

// vadBufferSeconds bounds the audio the VAD holds; segments are popped as
// soon as they complete, so this only needs to exceed MaxSpeechDuration.
const vadBufferSeconds = 30

type sherpaOffline struct{ rec *sherpa.OfflineRecognizer }

func (r *sherpaOffline) Recognize(samples []float32) string {
	s := sherpa.NewOfflineStream(r.rec)
	defer sherpa.DeleteOfflineStream(s)
	s.AcceptWaveform(SampleRate, samples)
	r.rec.Decode(s)
	return s.GetResult().Text
}

func (r *sherpaOffline) Close() { sherpa.DeleteOfflineRecognizer(r.rec) }

type sherpaVAD struct{ v *sherpa.VoiceActivityDetector }

func (v *sherpaVAD) Accept(samples []float32) { v.v.AcceptWaveform(samples) }
func (v *sherpaVAD) Flush()                   { v.v.Flush() }
func (v *sherpaVAD) Close()                   { sherpa.DeleteVoiceActivityDetector(v.v) }

func (v *sherpaVAD) Pop() [][]float32 {
	var segs [][]float32
	for !v.v.IsEmpty() {
		if seg := v.v.Front(); len(seg.Samples) > 0 {
			segs = append(segs, seg.Samples)
		}
		v.v.Pop()
	}
	return segs
}
