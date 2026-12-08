package stt

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux/v2"
)

// SherpaConfig locates a streaming transducer model exported for
// sherpa-onnx.
type SherpaConfig struct {
	Name       string // reported by Engine.Name
	Dir        string // directory holding encoder/decoder/joiner and tokens.txt
	NumThreads int
	// Hotwords are favoured during decoding (the Personal dictionary).
	Hotwords []Hotword
}

type sherpaEngine struct {
	name string
	rec  *sherpa.OnlineRecognizer
}

// NewSherpa loads a streaming transducer model on the CPU.
func NewSherpa(cfg SherpaConfig) (Engine, error) {
	pick := func(part string) (string, error) {
		for _, name := range []string{part + ".int8.onnx", part + ".onnx"} {
			p := filepath.Join(cfg.Dir, name)
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
		return "", fmt.Errorf("stt: no %s model in %s", part, cfg.Dir)
	}
	var paths [3]string
	for i, part := range []string{"encoder", "decoder", "joiner"} {
		p, err := pick(part)
		if err != nil {
			return nil, err
		}
		paths[i] = p
	}
	tokens := filepath.Join(cfg.Dir, "tokens.txt")
	if _, err := os.Stat(tokens); err != nil {
		return nil, fmt.Errorf("stt: %w", err)
	}

	c := sherpa.OnlineRecognizerConfig{}
	c.FeatConfig = sherpa.FeatureConfig{SampleRate: SampleRate, FeatureDim: 80}
	c.ModelConfig.Transducer = sherpa.OnlineTransducerModelConfig{
		Encoder: paths[0], Decoder: paths[1], Joiner: paths[2],
	}
	c.ModelConfig.Tokens = tokens
	c.ModelConfig.NumThreads = max(cfg.NumThreads, 1)
	c.ModelConfig.Provider = "cpu"
	c.DecodingMethod = "greedy_search"
	if len(cfg.Hotwords) > 0 {
		buf, skipped, err := hotwordsBuf(tokens, cfg.Hotwords)
		if err != nil {
			return nil, err
		}
		if len(skipped) > 0 {
			log.Printf("stt: %s cannot spell these dictionary entries, skipping: %q", cfg.Name, skipped)
		}
		if buf != "" {
			// Hotwords only apply with beam search.
			c.DecodingMethod = "modified_beam_search"
			c.MaxActivePaths = 4
			c.HotwordsBuf = buf
			c.HotwordsBufSize = len(buf)
			c.HotwordsScore = DefaultHotwordBoost
		}
	}

	rec := sherpa.NewOnlineRecognizer(&c)
	if rec == nil {
		return nil, fmt.Errorf("stt: failed to load model from %s", cfg.Dir)
	}
	return &sherpaEngine{name: cfg.Name, rec: rec}, nil
}

func (e *sherpaEngine) Name() string { return e.name }
func (e *sherpaEngine) Close()       { sherpa.DeleteOnlineRecognizer(e.rec) }

func (e *sherpaEngine) NewStream() Stream {
	return &sherpaStream{rec: e.rec, s: sherpa.NewOnlineStream(e.rec)}
}

type sherpaStream struct {
	rec *sherpa.OnlineRecognizer
	s   *sherpa.OnlineStream
}

func (s *sherpaStream) Accept(samples []float32) {
	s.s.AcceptWaveform(SampleRate, samples)
	for s.rec.IsReady(s.s) {
		s.rec.Decode(s.s)
	}
}

func (s *sherpaStream) LiveText() string {
	return strings.TrimSpace(s.rec.GetResult(s.s).Text)
}

func (s *sherpaStream) Finish() string {
	// Pad with silence so the last real chunk fills the model's window.
	s.s.AcceptWaveform(SampleRate, make([]float32, SampleRate*3/10))
	s.s.InputFinished()
	for s.rec.IsReady(s.s) {
		s.rec.Decode(s.s)
	}
	return s.LiveText()
}

func (s *sherpaStream) Close() { sherpa.DeleteOnlineStream(s.s) }
