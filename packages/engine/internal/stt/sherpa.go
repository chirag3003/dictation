package stt

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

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
	name   string
	tokens string // tokens.txt, to spell hotwords
	rec    *sherpa.OnlineRecognizer

	mu       sync.Mutex
	beam     bool   // decodes with modified_beam_search, so hotwords apply
	hotwords string // passed to each new stream; see hotwordsBuf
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
	e := &sherpaEngine{name: cfg.Name, tokens: tokens}
	buf, err := e.encode(cfg.Hotwords)
	if err != nil {
		return nil, err
	}
	if buf != "" {
		// Hotwords only apply with beam search. They are passed to each
		// stream rather than to the recognizer, which would add them to
		// every stream for good, so SetHotwords can change them.
		c.DecodingMethod = "modified_beam_search"
		c.MaxActivePaths = 4
		c.HotwordsScore = DefaultHotwordBoost
		e.beam, e.hotwords = true, buf
	}

	e.rec = sherpa.NewOnlineRecognizer(&c)
	if e.rec == nil {
		return nil, fmt.Errorf("stt: failed to load model from %s", cfg.Dir)
	}
	return e, nil
}

// encode turns hotwords into the recognizer's format, logging those it
// cannot spell.
func (e *sherpaEngine) encode(hws []Hotword) (string, error) {
	if len(hws) == 0 {
		return "", nil
	}
	buf, skipped, err := hotwordsBuf(e.tokens, hws)
	if err != nil {
		return "", err
	}
	if len(skipped) > 0 {
		log.Printf("stt: %s cannot spell these dictionary entries, skipping: %q", e.name, skipped)
	}
	return buf, nil
}

func (e *sherpaEngine) Name() string { return e.name }
func (e *sherpaEngine) Close()       { sherpa.DeleteOnlineRecognizer(e.rec) }

func (e *sherpaEngine) NewStream() Stream {
	e.mu.Lock()
	beam, hw := e.beam, e.hotwords
	e.mu.Unlock()
	if beam {
		return &sherpaStream{rec: e.rec, s: newStreamWithHotwords(e.rec, hw)}
	}
	return &sherpaStream{rec: e.rec, s: sherpa.NewOnlineStream(e.rec)}
}

// SetHotwords implements HotwordSetter: Dictations started from now on
// favour hws. A model loaded without hotwords decodes greedily, which
// cannot apply them, so adding the first ones needs a reload.
func (e *sherpaEngine) SetHotwords(hws []Hotword) error {
	buf, err := e.encode(hws)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.beam {
		if buf == "" {
			return nil
		}
		return ErrReloadNeeded
	}
	e.hotwords = buf
	return nil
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

func (s *sherpaStream) Finish() (Transcript, error) {
	// Pad with silence so the last real chunk fills the model's window.
	s.s.AcceptWaveform(SampleRate, make([]float32, SampleRate*3/10))
	s.s.InputFinished()
	for s.rec.IsReady(s.s) {
		s.rec.Decode(s.s)
	}
	return s.LiveText(), nil
}

func (s *sherpaStream) Close() { sherpa.DeleteOnlineStream(s.s) }
