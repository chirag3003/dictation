package dictation

import (
	"errors"
	"sync"
	"time"

	"github.com/chirag3003/dictation/internal/stt"
)

// State is what the service is doing.
type State string

const (
	Idle      State = "idle"
	Listening State = "listening" // capturing a Dictation
	Finishing State = "finishing" // decoding the last audio after Stop
	Inserting State = "inserting" // placing the final text in the focused app
)

// Mic is the capture device the service opens on demand.
type Mic interface {
	Open(onAudio func([]float32)) error
	Close()
}

// Events receive what the service does. Every field is optional. Callbacks
// may run with the service's lock held, so they must not call back into the
// Service.
type Events struct {
	StateChanged func(State)
	Level        func(rms float64) // about 30 Hz while listening
	LiveText     func(string)
	Finished     func(Result)
	Error        func(code, message string)
}

// ServiceOptions configure a Service.
type ServiceOptions struct {
	Events Events
	// TrailingAudio is passed to every Dictation.
	TrailingAudio time.Duration
	// WarmMic is how long the mic stays open after a Dictation.
	WarmMic time.Duration
	// Finish, if set, runs on every finished Dictation before Finished is
	// emitted, with the state set to Inserting; it returns how the text was
	// inserted. Used for Insertion.
	Finish func(Result) (insertionMethod string)
}

// Error codes passed to Events.Error.
const (
	ErrMic = "mic"
)

// ErrNotListening is returned by Stop when no Dictation is in progress.
var ErrNotListening = errors.New("no Dictation in progress")

const (
	levelInterval   = time.Second / 30
	recentLatencies = 20
)

// Service owns the loaded engine and the mic, and runs one Dictation at a
// time. A new Dictation may start while the previous one is still finishing.
type Service struct {
	engine stt.Engine
	mic    Mic
	opts   ServiceOptions

	mu        sync.Mutex
	state     State
	active    *Dictation
	finishing map[*Dictation]bool
	micOpen   bool
	warm      *time.Timer
	lastLevel time.Time
	nextID    uint64
	latencies []time.Duration
	closed    bool
}

// NewService creates a service around a loaded engine.
func NewService(engine stt.Engine, mic Mic, opts ServiceOptions) *Service {
	return &Service{
		engine:    engine,
		mic:       mic,
		opts:      opts,
		state:     Idle,
		finishing: map[*Dictation]bool{},
	}
}

// Model is the loaded engine's name.
func (s *Service) Model() string { return s.engine.Name() }

// State returns the current state.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// RecentLatencies returns the release-to-text latency of the last few
// Dictations, oldest first.
func (s *Service) RecentLatencies() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.latencies...)
}

func (s *Service) setState(st State) {
	if s.state == st {
		return
	}
	s.state = st
	if f := s.opts.Events.StateChanged; f != nil {
		f(st)
	}
}

func (s *Service) emitError(code, msg string) {
	if f := s.opts.Events.Error; f != nil {
		f(code, msg)
	}
}

// Start begins a Dictation, opening the mic if it is not already warm.
// Starting while already listening does nothing.
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("service closed")
	}
	if s.active != nil {
		return nil
	}
	if s.warm != nil {
		s.warm.Stop()
		s.warm = nil
	}
	if !s.micOpen {
		if err := s.mic.Open(s.onAudio); err != nil {
			s.emitError(ErrMic, err.Error())
			return err
		}
		s.micOpen = true
	}
	s.active = Begin(s.engine, Options{
		TrailingAudio: s.opts.TrailingAudio,
		OnLiveText:    s.opts.Events.LiveText,
	})
	s.setState(Listening)
	return nil
}

// Stop ends the current Dictation. It returns at once; the result arrives
// through Events.Finished.
func (s *Service) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.active
	if d == nil {
		return ErrNotListening
	}
	s.active = nil
	s.finishing[d] = true
	s.setState(Finishing)
	go s.finish(d)
	return nil
}

func (s *Service) finish(d *Dictation) {
	res := d.Stop()

	s.mu.Lock()
	s.nextID++
	res.ID = s.nextID
	insert := s.opts.Finish
	if res.Transcript == "" {
		insert = nil
	}
	if insert != nil && s.active == nil {
		s.setState(Inserting)
	}
	s.mu.Unlock()

	if insert != nil {
		t0 := time.Now()
		res.InsertionMethod = insert(res)
		res.Timings.Insert = time.Since(t0)
		res.Timings.ReleaseToText += res.Timings.Insert
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.latencies = append(s.latencies, res.Timings.ReleaseToText)
	if len(s.latencies) > recentLatencies {
		s.latencies = s.latencies[len(s.latencies)-recentLatencies:]
	}
	delete(s.finishing, d)
	if f := s.opts.Events.Finished; f != nil {
		f(res)
	}
	s.settle()
}

// Cancel discards the current Dictation.
func (s *Service) Cancel() {
	s.mu.Lock()
	d := s.active
	s.active = nil
	s.mu.Unlock()
	if d == nil {
		return
	}
	d.Cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settle()
}

// settle returns to Idle once nothing is in progress and arms the warm-mic
// timer. Called with s.mu held.
func (s *Service) settle() {
	if s.active != nil {
		return
	}
	if len(s.finishing) > 0 {
		s.setState(Finishing)
		return
	}
	s.setState(Idle)
	if s.micOpen && s.warm == nil {
		s.warm = time.AfterFunc(s.opts.WarmMic, s.coolDown)
	}
}

func (s *Service) coolDown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.warm = nil
	if s.active == nil && len(s.finishing) == 0 && s.micOpen {
		s.mic.Close()
		s.micOpen = false
	}
}

// onAudio routes captured audio to the Dictations that still accept it.
func (s *Service) onAudio(samples []float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil {
		s.active.Feed(samples)
		if f := s.opts.Events.Level; f != nil {
			if now := time.Now(); now.Sub(s.lastLevel) >= levelInterval {
				s.lastLevel = now
				f(rms(samples))
			}
		}
	}
	for d := range s.finishing {
		d.Feed(samples) // dropped once its trailing window has passed
	}
}

// Close cancels any Dictation and closes the mic.
func (s *Service) Close() {
	s.Cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.warm != nil {
		s.warm.Stop()
		s.warm = nil
	}
	if s.micOpen {
		s.mic.Close()
		s.micOpen = false
	}
}
