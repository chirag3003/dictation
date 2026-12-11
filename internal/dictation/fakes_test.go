package dictation_test

import (
	"errors"
	"strings"
	"sync"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/stt"
)

// fakeEngine "recognizes" one word per 1600 samples (100 ms) of audio, so
// tests can predict the Transcript from how much audio was fed.
type fakeEngine struct {
	mu      sync.Mutex
	streams int
	name    string // "fake" when empty
}

func (e *fakeEngine) Name() string {
	if e.name == "" {
		return "fake"
	}
	return e.name
}
func (e *fakeEngine) Close() {}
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
func (s *fakeStream) LiveText() string         { return words(s.samples / 1600) }
func (s *fakeStream) Finish() (stt.Transcript, error) {
	return words((s.samples + 1599) / 1600), nil
}
func (s *fakeStream) Close()                   { s.closed = true }

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

// chunk is 100 ms of audio.
func chunk() []float32 { return make([]float32, 1600) }

// fakeMic lets tests push audio as if it came from the device.
type fakeMic struct {
	mu      sync.Mutex
	onAudio func([]float32)
	opens   int
	failErr error
}

func (m *fakeMic) Open(fn func([]float32)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	if m.onAudio == nil {
		m.opens++
	}
	m.onAudio = fn
	return nil
}

func (m *fakeMic) Close() {
	m.mu.Lock()
	m.onAudio = nil
	m.mu.Unlock()
}

func (m *fakeMic) isOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.onAudio != nil
}

func (m *fakeMic) openCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.opens
}

// speak pushes audio into the open mic; it does nothing when closed.
func (m *fakeMic) speak(samples []float32) {
	m.mu.Lock()
	fn := m.onAudio
	m.mu.Unlock()
	if fn != nil {
		fn(samples)
	}
}

// recorder collects Service events.
type recorder struct {
	mu       sync.Mutex
	states   []dictation.State
	live     []string
	levels   int
	finished chan dictation.Result
	errors   []string
}

func newRecorder() *recorder { return &recorder{finished: make(chan dictation.Result, 8)} }

func (r *recorder) events() dictation.Events {
	return dictation.Events{
		StateChanged: func(s dictation.State) { r.mu.Lock(); r.states = append(r.states, s); r.mu.Unlock() },
		LiveText:     func(s string) { r.mu.Lock(); r.live = append(r.live, s); r.mu.Unlock() },
		Level:        func(float64) { r.mu.Lock(); r.levels++; r.mu.Unlock() },
		Finished:     func(res dictation.Result) { r.finished <- res },
		Error:        func(code, msg string) { r.mu.Lock(); r.errors = append(r.errors, code); r.mu.Unlock() },
	}
}

func (r *recorder) stateLog() []dictation.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]dictation.State(nil), r.states...)
}

// failingEngine is a fakeEngine whose streams fail to finish, as a Cloud
// speech model does when it gets no Transcript.
type failingEngine struct{ fakeEngine }

func (e *failingEngine) NewStream() stt.Stream { return &failingStream{} }

type failingStream struct{ fakeStream }

func (s *failingStream) Finish() (stt.Transcript, error) { return "", errors.New("no transcript") }

// langEngine is a fakeEngine whose streams report a language.
type langEngine struct {
	fakeEngine
	lang string
}

func (e *langEngine) NewStream() stt.Stream {
	return &langStream{fakeStream: e.fakeEngine.NewStream().(*fakeStream), lang: e.lang}
}

type langStream struct {
	*fakeStream
	lang string
}

func (s *langStream) Language() string { return s.lang }
