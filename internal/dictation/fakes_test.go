package dictation_test

import (
	"strings"
	"sync"

	"github.com/chirag3003/dictation/internal/stt"
)

// fakeEngine "recognizes" one word per 1600 samples (100 ms) of audio, so
// tests can predict the Transcript from how much audio was fed.
type fakeEngine struct {
	mu      sync.Mutex
	streams int
}

func (e *fakeEngine) Name() string { return "fake" }
func (e *fakeEngine) Close()       {}
func (e *fakeEngine) NewStream() stt.Stream {
	e.mu.Lock()
	e.streams++
	e.mu.Unlock()
	return &fakeStream{}
}

type fakeStream struct {
	samples int
	closed  bool
}

func (s *fakeStream) Accept(samples []float32) { s.samples += len(samples) }
func (s *fakeStream) Partial() string          { return words(s.samples / 1600) }
func (s *fakeStream) Finish() string           { return words((s.samples + 1599) / 1600) }
func (s *fakeStream) Close()                   { s.closed = true }

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

// chunk is 100 ms of audio.
func chunk() []float32 { return make([]float32, 1600) }
