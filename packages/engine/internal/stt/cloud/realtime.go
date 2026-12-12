package cloud

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
)

// connectTimeout bounds opening a realtime session.
const connectTimeout = 5 * time.Second

// frame is how much audio each realtime audio message carries.
const frame = stt.SampleRate / 10 // 100 ms

// session is one realtime Dictation's protocol: the events it sends and
// how it reads the Provider's. Its methods are called with the stream's
// lock held.
type session interface {
	// url is the WebSocket URL to dial.
	url() string
	// start is the events sent first, once connected.
	start() [][]byte
	// audio is the event carrying pcm, 16-bit little-endian at the
	// engine's rate.
	audio(pcm []byte) []byte
	// release is the events sent at release, when speech was heard.
	release() [][]byte
	// event reads one server event. done means the Transcript is
	// complete; a non-nil error fails the Dictation.
	event(msg []byte) (done bool, err error)
	// closed reads the server closing the session (its close status, -1
	// for none): done if that completes the Transcript, otherwise the
	// error to fail with (nil for a network error).
	closed(status websocket.StatusCode, reason string) (done bool, err error)
	liveText() string
	text() string
	language() string
}

// realtimeEngine streams each Dictation over a WebSocket to the Provider,
// which sends Live text back while the user speaks.
type realtimeEngine struct {
	p          provider.Provider
	model      string
	opts       Options
	auth       provider.Auth
	rate       int // audio rate the Provider takes
	newSession func(hws []stt.Hotword) session

	mu  sync.Mutex
	hws []stt.Hotword
}

func (e *realtimeEngine) Name() string      { return "cloud:" + e.p.ID + ":" + e.model }
func (e *realtimeEngine) Where() string     { return e.p.Name + " · " + e.model }
func (e *realtimeEngine) Close()            {}
func (e *realtimeEngine) CheckStart() error { return checkStart(e.opts) }

// SetHotwords keeps the Personal dictionary for the next Dictations; each
// session sends it as its Provider's hint.
func (e *realtimeEngine) SetHotwords(hws []stt.Hotword) error {
	e.mu.Lock()
	e.hws = append([]stt.Hotword(nil), hws...)
	e.mu.Unlock()
	return nil
}

func (e *realtimeEngine) NewStream() stt.Stream {
	e.mu.Lock()
	sess := e.newSession(e.hws)
	e.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	s := &realtimeStream{e: e, sess: sess, ctx: ctx, cancel: cancel,
		wake: make(chan struct{}, 1), done: make(chan struct{})}
	if e.rate != stt.SampleRate {
		s.up = &upsampler{}
	}
	s.queue = sess.start()
	s.wg.Add(1)
	go s.run()
	return s
}

// realtimeStream is one Dictation's session. Accept queues audio, sent
// once the session is open, so nothing said while it opens is lost.
type realtimeStream struct {
	e      *realtimeEngine
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	up     *upsampler

	// Used by Accept and Finish only.
	pending []float32 // audio not yet framed
	samples int
	heard   bool

	mu    sync.Mutex
	sess  session
	queue [][]byte
	wake  chan struct{}
	once  sync.Once
	done  chan struct{} // closed when the Transcript is complete or failed
	err   error
}

func (s *realtimeStream) Accept(samples []float32) {
	s.samples += len(samples)
	s.heard = s.heard || hasSpeech(samples)
	s.pending = append(s.pending, samples...)
	for len(s.pending) >= frame {
		s.sendAudio(s.pending[:frame])
		s.pending = s.pending[frame:]
	}
}

func (s *realtimeStream) sendAudio(samples []float32) {
	if s.up != nil {
		samples = s.up.next(samples)
	}
	s.mu.Lock()
	msg := s.sess.audio(pcm16(samples))
	s.mu.Unlock()
	s.send(msg)
}

func (s *realtimeStream) send(msgs ...[]byte) {
	select {
	case <-s.done: // failed or complete: nothing more to send
		return
	default:
	}
	s.mu.Lock()
	s.queue = append(s.queue, msgs...)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *realtimeStream) LiveText() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sess.liveText()
}

// Finish sends the last audio and the release, then waits within the
// time limit for the Transcript. Nothing loud enough to be speech is
// never released: models make text up from silence.
func (s *realtimeStream) Finish() (stt.Transcript, error) {
	if len(s.pending) > 0 {
		s.sendAudio(s.pending)
		s.pending = nil
	}
	if !s.heard {
		return "", nil
	}
	s.mu.Lock()
	rel := s.sess.release()
	s.mu.Unlock()
	s.send(rel...)
	limit := s.e.opts.TimeLimit(time.Duration(s.samples) * time.Second / stt.SampleRate)
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case <-s.done:
	case <-t.C:
		return "", &Error{Code: CodeTimeout, Message: fmt.Sprintf("%s took longer than %v", s.e.p.Name, limit)}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return "", s.err
	}
	return s.sess.text(), nil
}

// Language is the language the Provider detected, if it reports one.
func (s *realtimeStream) Language() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sess.language()
}

func (s *realtimeStream) Close() {
	s.cancel()
	s.wg.Wait()
}

// end completes the Dictation, with err if it failed; only the first call
// counts.
func (s *realtimeStream) end(err error) {
	s.once.Do(func() {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		close(s.done)
	})
}

// run opens the session, then sends queued events until Close.
func (s *realtimeStream) run() {
	defer s.wg.Done()
	c, err := s.dial()
	if err != nil {
		if s.ctx.Err() == nil {
			s.end(err)
		}
		return
	}
	defer c.CloseNow()
	s.wg.Add(1)
	go s.read(c)
	for {
		s.mu.Lock()
		q := s.queue
		s.queue = nil
		s.mu.Unlock()
		for _, m := range q {
			if err := c.Write(s.ctx, websocket.MessageText, m); err != nil {
				if s.ctx.Err() == nil {
					s.end(s.networkError(err))
				}
				return
			}
		}
		if len(q) > 0 {
			continue
		}
		select {
		case <-s.wake:
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *realtimeStream) dial() (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(s.ctx, connectTimeout)
	defer cancel()
	s.mu.Lock()
	u := s.sess.url()
	s.mu.Unlock()
	h := http.Header{}
	h.Set(s.e.auth.Header, s.e.auth.Value)
	c, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		c.SetReadLimit(1 << 20)
		return c, nil
	}
	if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
		var body []byte
		if resp.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(resp.Body, 1024))
		}
		return nil, classify(s.e.p, provider.ErrorFrom(resp.StatusCode, s.e.auth.Redact(body)))
	}
	return nil, s.networkError(err)
}

func (s *realtimeStream) networkError(err error) *Error {
	return &Error{Code: CodeNetwork, Message: "Couldn't reach " + s.e.p.Name + ": check your network", Err: err}
}

// read hands the Provider's events to the session until the connection
// closes.
func (s *realtimeStream) read(c *websocket.Conn) {
	defer s.wg.Done()
	for {
		_, b, err := c.Read(s.ctx)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			var ce websocket.CloseError
			errors.As(err, &ce)
			s.mu.Lock()
			done, ferr := s.sess.closed(websocket.CloseStatus(err), string(s.e.auth.Redact([]byte(ce.Reason))))
			s.mu.Unlock()
			switch {
			case done:
				s.end(nil)
			case ferr != nil:
				s.end(ferr)
			default:
				s.end(s.networkError(err))
			}
			return
		}
		s.mu.Lock()
		done, err := s.sess.event(b)
		s.mu.Unlock()
		if err != nil {
			s.end(err)
		} else if done {
			s.end(nil)
		}
	}
}

// providerError is the Provider's own failure, with its message (key
// redacted) and how it classifies.
func providerError(p provider.Provider, a provider.Auth, code, message string) *Error {
	message = string(a.Redact([]byte(message)))
	switch code {
	case CodeRejectedKey:
		return &Error{Code: code, Message: p.Name + " rejected the key; replace it on Settings → Providers"}
	case CodeRateLimited:
		return &Error{Code: code, Message: p.Name + " is rate limiting requests; try again shortly"}
	}
	return &Error{Code: CodeProvider, Message: p.Name + ": " + message}
}

// wsURL turns an http(s) base URL into a ws(s) one with path: under the
// base's path, or with root at the root of its host.
func wsURL(base, path string, root bool, q url.Values) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	}
	if root {
		u.Path = path
	} else {
		u.Path = strings.TrimRight(u.Path, "/") + path
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// pcm16 encodes samples as 16-bit little-endian PCM.
func pcm16(samples []float32) []byte {
	b := make([]byte, 2*len(samples))
	for i, v := range samples {
		v = max(-1, min(1, v))
		binary.LittleEndian.PutUint16(b[2*i:], uint16(int16(math.Round(float64(v)*32767))))
	}
	return b
}

// upsampler turns 16 kHz audio into 24 kHz by linear interpolation,
// carrying its position across chunks.
type upsampler struct {
	started bool
	prev    float32 // the last sample of the previous chunk
	t       int     // next output position, in thirds of an input sample, from prev
}

func (u *upsampler) next(x []float32) []float32 {
	if len(x) == 0 {
		return nil
	}
	if !u.started {
		u.started, u.t = true, 3 // the first output is x[0]
	}
	ext := append([]float32{u.prev}, x...)
	out := make([]float32, 0, len(x)*3/2+1)
	for {
		i, f := u.t/3, u.t%3
		if f == 0 {
			if i >= len(ext) {
				break
			}
			out = append(out, ext[i])
		} else {
			if i+1 >= len(ext) {
				break
			}
			out = append(out, (ext[i]*float32(3-f)+ext[i+1]*float32(f))/3)
		}
		u.t += 2
	}
	u.t -= 3 * len(x)
	u.prev = x[len(x)-1]
	return out
}
