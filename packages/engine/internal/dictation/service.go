package dictation

import (
	"errors"
	"math"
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
	Paused    State = "paused"    // the hotkey is ignored until resumed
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
	// CloudChosen is called as each Dictation starts with the Cloud
	// "Provider · model" of its Speech and Cleanup stages, empty for Local.
	CloudChosen func(speech, cleanup string)
	Error       func(code, message string)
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
	// inserted. Used for Insertion. Calls run one at a time, in the order
	// the Dictations were stopped.
	Finish func(Result) (insertionMethod string)
	// TapThreshold separates a tap of the hotkey (Hands-free) from a hold
	// (Hold-to-talk). Zero means DefaultTapThreshold.
	TapThreshold time.Duration
	// PrepareCleanup, if set, is called as each Dictation starts, with the
	// service's lock held, so it must not block: it picks the LLM pass of
	// Cleanup (such as the Style of the focused App) for that Dictation.
	// A nil result means rules-only Cleanup; a nil Deadline the Local one.
	PrepareCleanup func() (LLMCleanup, Deadline)
	// CleanupCloud, if set, is called with PrepareCleanup and names the
	// Cloud Cleanup "Provider · model", or "" for Local.
	CleanupCloud func() string
}

// DefaultTapThreshold is the default TapThreshold.
const DefaultTapThreshold = 350 * time.Millisecond

// Error codes passed to Events.Error.
const (
	ErrMic = "mic"
	// ErrRecognition: the speech model failed to produce a Transcript.
	// A Cloud speech model reports its own codes instead (see stt/cloud:
	// offline, network, rejected-key, rate-limited, timeout, too-long,
	// provider).
	ErrRecognition = "recognition"
)

// ErrPaused is returned by Start while the service is paused.
var ErrPaused = errors.New("dictation is paused")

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
	insert    bool                // whether the active Dictation is inserted
	finishing map[*Dictation]bool // Dictations decoding their last audio
	lastDone  chan struct{}       // closed once the last stopped Dictation is reported
	micOpen   bool
	warm      *time.Timer
	warmGen   uint64 // bumped to invalidate a warm timer that already fired
	lastLevel time.Time
	nextID    uint64
	latencies []time.Duration
	closed    bool
	paused    bool
	onIdle    func()         // run once the Service is next idle
	wg        sync.WaitGroup // finishing goroutines

	// The Dictation the current hotkey press started, and when, or nil if
	// the press stopped one instead.
	pressed   *Dictation
	pressedAt time.Time
}

// NewService creates a service around a loaded engine.
func NewService(engine stt.Engine, mic Mic, opts ServiceOptions) *Service {
	if opts.TapThreshold <= 0 {
		opts.TapThreshold = DefaultTapThreshold
	}
	return &Service{
		engine:    engine,
		mic:       mic,
		opts:      opts,
		state:     Idle,
		finishing: map[*Dictation]bool{},
	}
}

// ErrBusy is returned by SetEngine while a Dictation is in progress or
// still finishing.
var ErrBusy = errors.New("a Dictation is in progress")

// Model is the loaded engine's name.
func (s *Service) Model() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine.Name()
}

// Engine is the loaded engine; after Close the caller frees it.
func (s *Service) Engine() stt.Engine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine
}

// SetEngine switches to another loaded engine for the next Dictation and
// returns the previous one, which no Dictation uses any more; the caller
// closes it. It fails with ErrBusy while a Dictation is in progress or
// finishing.
func (s *Service) SetEngine(e stt.Engine) (stt.Engine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("service closed")
	}
	if s.active != nil || len(s.finishing) > 0 {
		return nil, ErrBusy
	}
	old := s.engine
	s.engine = e
	return old, nil
}

// OnIdle runs f, in its own goroutine, once no Dictation is in progress
// or finishing: at once if none is, else when the last one ends. A later
// call replaces an f that has not run yet.
func (s *Service) OnIdle(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil && len(s.finishing) == 0 {
		s.onIdle = nil
		go f()
		return
	}
	s.onIdle = f
}

// Settings are the Service options that can change while it runs.
type Settings struct {
	TrailingAudio time.Duration
	WarmMic       time.Duration
	TapThreshold  time.Duration // zero means DefaultTapThreshold
}

// SetSettings applies changed settings live. A Dictation already in
// progress keeps its TrailingAudio; an armed warm-mic timer keeps its
// deadline.
func (s *Service) SetSettings(st Settings) {
	if st.TapThreshold <= 0 {
		st.TapThreshold = DefaultTapThreshold
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opts.TrailingAudio = st.TrailingAudio
	s.opts.WarmMic = st.WarmMic
	s.opts.TapThreshold = st.TapThreshold
}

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

// errorCode is err's own code (stt.CodedError), else def.
func errorCode(err error, def string) string {
	var ce stt.CodedError
	if errors.As(err, &ce) {
		return ce.ErrorCode()
	}
	return def
}

func (s *Service) emitError(code, msg string) {
	if f := s.opts.Events.Error; f != nil {
		f(code, msg)
	}
}

// Start begins a Dictation, opening the mic if it is not already warm. With
// insert false the text is only reported, not inserted (e.g. for the CLI).
// Starting while already listening does nothing.
func (s *Service) Start(insert bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.start(insert)
}

// start is Start with s.mu held.
func (s *Service) start(insert bool) error {
	if s.closed {
		return errors.New("service closed")
	}
	if s.paused {
		return ErrPaused
	}
	if s.active != nil {
		return nil
	}
	if sc, ok := s.engine.(stt.StartChecker); ok {
		if err := sc.CheckStart(); err != nil {
			s.emitError(errorCode(err, ErrRecognition), err.Error())
			return err
		}
	}
	s.stopWarmTimer()
	if !s.micOpen {
		if err := s.mic.Open(s.onAudio); err != nil {
			s.emitError(ErrMic, err.Error())
			return err
		}
		s.micOpen = true
	}
	var llm LLMCleanup
	var deadline Deadline
	if s.opts.PrepareCleanup != nil {
		llm, deadline = s.opts.PrepareCleanup()
	}
	var speechCloud, cleanupCloud string
	if r, ok := s.engine.(stt.Remote); ok {
		speechCloud = r.Where()
	}
	if s.opts.CleanupCloud != nil && llm != nil {
		cleanupCloud = s.opts.CleanupCloud()
	}
	s.active = Begin(s.engine, Options{
		SpeechCloud:     speechCloud,
		CleanupCloud:    cleanupCloud,
		TrailingAudio:   s.opts.TrailingAudio,
		OnLiveText:      s.opts.Events.LiveText,
		LLMCleanup:      llm,
		CleanupDeadline: deadline,
	})
	s.insert = insert
	if f := s.opts.Events.CloudChosen; f != nil {
		f(speechCloud, cleanupCloud)
	}
	s.setState(Listening)
	return nil
}

// Stop ends the current Dictation. It returns at once; the result arrives
// through Events.Finished.
func (s *Service) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stop()
}

// stop is Stop with s.mu held.
func (s *Service) stop() error {
	d := s.active
	if d == nil {
		return ErrNotListening
	}
	s.active = nil
	s.finishing[d] = s.insert
	s.setState(Finishing)
	prev, done := s.lastDone, make(chan struct{})
	s.lastDone = done
	s.wg.Add(1)
	go s.finish(d, prev, done)
	return nil
}

// finish decodes d's last audio, then, once the Dictation stopped before it
// (prev) has been reported, inserts and reports it and closes done. So
// Dictations decode in parallel but are inserted in the order they stopped.
func (s *Service) finish(d *Dictation, prev, done chan struct{}) {
	defer s.wg.Done()
	defer close(done)
	res, err := d.Stop()
	if prev != nil {
		<-prev
	}
	if err != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.finishing, d)
		s.emitError(errorCode(err, ErrRecognition), err.Error())
		s.settle()
		return
	}

	s.mu.Lock()
	s.nextID++
	res.ID = s.nextID
	insert := s.opts.Finish
	if res.Text == "" || !s.finishing[d] {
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

// Paused reports whether the service is paused.
func (s *Service) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// SetPaused pauses or resumes the service. While paused the hotkey is
// ignored and Start fails; pausing cancels the Dictation in progress.
// Dictations already finishing still complete.
func (s *Service) SetPaused(on bool) {
	s.mu.Lock()
	s.paused = on
	s.pressed = nil
	s.mu.Unlock()
	s.Cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settle()
}

// settle returns to Idle (or Paused) once nothing is in progress and arms the warm-mic
// timer. Called with s.mu held.
func (s *Service) settle() {
	if s.active != nil {
		return
	}
	if len(s.finishing) > 0 {
		s.setState(Finishing)
		return
	}
	if s.paused {
		s.setState(Paused)
	} else {
		s.setState(Idle)
	}
	if f := s.onIdle; f != nil {
		s.onIdle = nil
		go f()
	}
	if s.micOpen && s.warm == nil && !s.closed {
		gen := s.warmGen
		s.warm = time.AfterFunc(s.opts.WarmMic, func() { s.coolDown(gen) })
	}
}

// stopWarmTimer cancels the warm-mic timer, including one that has already
// fired but not yet taken the lock. Called with s.mu held.
func (s *Service) stopWarmTimer() {
	s.warmGen++
	if s.warm != nil {
		s.warm.Stop()
		s.warm = nil
	}
}

func (s *Service) coolDown(gen uint64) {
	s.mu.Lock()
	if gen != s.warmGen || s.active != nil || len(s.finishing) > 0 || !s.micOpen {
		s.mu.Unlock()
		return
	}
	s.warm = nil
	s.micOpen = false
	s.mu.Unlock()
	// Outside the lock: closing waits for the audio thread, which may be
	// waiting for the lock in onAudio.
	s.mic.Close()
}

// onAudio routes captured audio to the Dictations that still accept it.
func (s *Service) onAudio(samples []float32) {
	level := -1.0
	s.mu.Lock()
	if s.active != nil {
		s.active.Feed(samples)
		if now := time.Now(); now.Sub(s.lastLevel) >= levelInterval {
			s.lastLevel = now
			level = rms(samples)
		}
	}
	for d := range s.finishing {
		d.Feed(samples) // dropped once its trailing window has passed
	}
	s.mu.Unlock()
	// Outside the lock, so a slow bus never stalls capture of other calls.
	if f := s.opts.Events.Level; f != nil && level >= 0 {
		f(level)
	}
}

// Close cancels the active Dictation, waits for finishing ones and closes
// the mic. The engine may be freed once it returns.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.Cancel()
	s.wg.Wait()

	s.mu.Lock()
	s.stopWarmTimer()
	open := s.micOpen
	s.micOpen = false
	s.mu.Unlock()
	if open {
		s.mic.Close()
	}
}

func rms(samples []float32) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, v := range samples {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(samples)))
}
