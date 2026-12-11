// Package cloud runs the Speech model on a Provider (ADR 0007). OpenAI
// realtime transcription models stream each Dictation over a WebSocket,
// with Live text; other OpenAI-spec models buffer the audio, with no Live
// text, and upload it at release; on Sarvam, audio is split at pauses and
// each piece uploaded while the user speaks. New picks the engine for the
// Provider and model.
package cloud

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
)

// Error codes, passed on to Events.Error for the Overlay.
const (
	CodeOffline     = "offline"      // the system reports no network
	CodeNetwork     = "network"      // the Provider could not be reached
	CodeRejectedKey = "rejected-key" // 401/403
	CodeRateLimited = "rate-limited" // 429
	CodeTimeout     = "timeout"      // past TimeLimit
	CodeTooLong     = "too-long"     // over the upload limit
	CodeProvider    = "provider"     // any other failure, with the Provider's message
)

// Error is a failed Cloud transcription.
type Error struct {
	Code    string
	Message string // shown in the Overlay
	Err     error
}

func (e *Error) Error() string     { return e.Message }
func (e *Error) Unwrap() error     { return e.Err }
func (e *Error) ErrorCode() string { return e.Code }

// MaxUpload is the upload limit of OpenAI-spec transcription endpoints;
// MaxAudio is how much 16 kHz 16-bit mono audio fits in it (about 13 min).
const (
	MaxUpload = 25 << 20
	MaxAudio  = time.Duration((MaxUpload - wavHeader) / 2 / stt.SampleRate * int64(time.Second))
)

// TimeLimit is the request time limit for audio: 10 s plus 1 s per 10 s
// of audio, capped at 60 s.
func TimeLimit(audio time.Duration) time.Duration {
	return min(10*time.Second+audio/10/time.Second*time.Second, 60*time.Second)
}

// Network reports whether the system is online.
type Network interface {
	Online() bool
}

// Options configure a Cloud engine.
type Options struct {
	// HTTP is the client used; nil means http.DefaultClient (each request
	// has its own time limit).
	HTTP *http.Client
	// Network, if set, refuses Dictations while offline.
	Network Network
	// TimeLimit overrides the package TimeLimit, for tests. For a
	// realtime engine it bounds the wait for the Transcript after release.
	TimeLimit func(audio time.Duration) time.Duration
	// VAD makes the voice-activity detector that splits Sarvam audio at
	// pauses; required for the Sarvam format.
	VAD func() stt.VAD
}

// New returns the Cloud speech engine for p's SpeechFormat.
func New(p provider.Provider, key, model string, opts Options) (stt.Engine, error) {
	if opts.HTTP == nil {
		opts.HTTP = http.DefaultClient
	}
	if opts.TimeLimit == nil {
		opts.TimeLimit = TimeLimit
	}
	switch p.SpeechFormat {
	case provider.FormatOpenAI, "":
		if realtime(p, model) {
			return newOpenAIRealtime(p, key, model, opts), nil
		}
		return &openAIEngine{p: p, key: key, model: model, opts: opts}, nil
	case provider.FormatSarvam:
		if opts.VAD == nil {
			return nil, fmt.Errorf("Cloud speech on %s needs the voice-activity model", p.Name)
		}
		return &sarvamEngine{p: p, key: key, model: model, opts: opts}, nil
	}
	return nil, fmt.Errorf("Cloud speech on %s (%s format) is not supported yet", p.Name, p.SpeechFormat)
}

// openAIEngine posts to the Provider's /audio/transcriptions.
type openAIEngine struct {
	p          provider.Provider
	key, model string
	opts       Options

	mu     sync.Mutex
	prompt string
}

func (e *openAIEngine) Name() string  { return "cloud:" + e.p.ID + ":" + e.model }
func (e *openAIEngine) Where() string { return e.p.Name + " · " + e.model }
func (e *openAIEngine) Close()        {}

// SetHotwords makes the Personal dictionary the prompt hint.
func (e *openAIEngine) SetHotwords(hws []stt.Hotword) error {
	var ps []string
	for _, h := range hws {
		if p := strings.TrimSpace(h.Phrase); p != "" {
			ps = append(ps, p)
		}
	}
	e.mu.Lock()
	e.prompt = strings.Join(ps, ", ")
	e.mu.Unlock()
	return nil
}

// CheckStart refuses a Dictation while the system reports no network.
func (e *openAIEngine) CheckStart() error { return checkStart(e.opts) }

func checkStart(opts Options) error {
	if opts.Network != nil && !opts.Network.Online() {
		return &Error{Code: CodeOffline, Message: "Offline: cloud speech unavailable"}
	}
	return nil
}

func (e *openAIEngine) NewStream() stt.Stream {
	e.mu.Lock()
	defer e.mu.Unlock()
	return &stream{e: e, prompt: e.prompt}
}

type stream struct {
	e       *openAIEngine
	prompt  string
	samples []float32
}

func (s *stream) Accept(samples []float32) { s.samples = append(s.samples, samples...) }
func (s *stream) LiveText() string         { return "" }
func (s *stream) Close()                   { s.samples = nil }

func (s *stream) Finish() (stt.Transcript, error) {
	audio := time.Duration(len(s.samples)) * time.Second / stt.SampleRate
	if wavHeader+2*len(s.samples) > MaxUpload {
		return "", &Error{Code: CodeTooLong, Message: fmt.Sprintf(
			"Too long for cloud speech: %d min of audio, the limit is about %d min",
			int(audio.Minutes()), int(MaxAudio.Minutes()))}
	}
	if !hasSpeech(s.samples) {
		return "", nil
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("model", s.e.model)
	if s.prompt != "" {
		w.WriteField("prompt", s.prompt)
	}
	w.WriteField("response_format", "json")
	f, _ := w.CreateFormFile("file", "audio.wav")
	f.Write(encodeWAV(s.samples))
	w.Close()

	b, err := post(context.Background(), s.e.p, s.e.opts, audio, &body, w.FormDataContentType(),
		provider.Bearer(s.e.key))
	if err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"text"`
	}
	if jerr := json.Unmarshal(b, &out); jerr != nil {
		return "", &Error{Code: CodeProvider, Message: s.e.p.Name + " sent an answer that is not a transcript", Err: jerr}
	}
	text := strings.TrimSpace(out.Text)
	if echoesPrompt(text, s.prompt) {
		return "", nil
	}
	return text, nil
}

// speechLevel is the loudest 30 ms window's RMS that counts as speech;
// a quiet room stays well under it. Below it nothing is uploaded:
// Whisper-style models make text up from silence.
const speechLevel = 0.01

// hasSpeech says whether any 30 ms window of samples is loud enough to
// hold speech.
func hasSpeech(samples []float32) bool {
	const win = stt.SampleRate * 30 / 1000
	for i := 0; i < len(samples); i += win {
		var sum float64
		w := samples[i:min(i+win, len(samples))]
		for _, v := range w {
			sum += float64(v) * float64(v)
		}
		if math.Sqrt(sum/float64(len(w))) >= speechLevel {
			return true
		}
	}
	return false
}

// echoesPrompt says whether text is only the prompt hint read back, as a
// model does when it hears no words: every word of it is a word of the
// Personal dictionary, and it holds at least two of them.
func echoesPrompt(text, prompt string) bool {
	if prompt == "" {
		return false
	}
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		})
	}
	dict := map[string]bool{}
	for _, w := range words(prompt) {
		dict[w] = true
	}
	ws := words(text)
	if len(ws) < 2 {
		return false
	}
	for _, w := range ws {
		if !dict[w] {
			return false
		}
	}
	return true
}

// post sends a speech request for audio to p's SpeechURL within its time
// limit and returns the successful answer's body, or an *Error.
func post(ctx context.Context, p provider.Provider, opts Options, audio time.Duration, body io.Reader, contentType string, auth provider.Auth) ([]byte, error) {
	limit := opts.TimeLimit(audio)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", p.SpeechURL(), body)
	if err != nil {
		return nil, &Error{Code: CodeProvider, Message: "Cloud speech failed: " + err.Error(), Err: err}
	}
	req.Header.Set("Content-Type", contentType)
	b, err := provider.Send(opts.HTTP, req, auth)
	var pe *provider.Error
	if errors.As(err, &pe) {
		return nil, classify(p, pe)
	}
	if err == nil {
		return b, nil
	}
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return nil, &Error{Code: CodeTimeout, Message: fmt.Sprintf("%s took longer than %v", p.Name, limit), Err: err}
	}
	return nil, &Error{Code: CodeNetwork, Message: "Couldn't reach " + p.Name + ": check your network", Err: err}
}

// classify turns a Provider's error answer into an Error.
func classify(p provider.Provider, err *provider.Error) *Error {
	switch {
	case errors.Is(err, provider.ErrRejectedKey):
		return &Error{Code: CodeRejectedKey, Message: p.Name + " rejected the key; replace it on Settings → Providers", Err: err}
	case errors.Is(err, provider.ErrRateLimited):
		return &Error{Code: CodeRateLimited, Message: p.Name + " is rate limiting requests; try again shortly", Err: err}
	case err.Status == http.StatusRequestEntityTooLarge:
		return &Error{Code: CodeTooLong, Message: "Too long for " + p.Name + ": " + err.Message, Err: err}
	}
	return &Error{Code: CodeProvider, Message: p.Name + ": " + err.Message, Err: err}
}

const wavHeader = 44

// encodeWAV encodes samples as a 16 kHz mono 16-bit PCM WAV.
func encodeWAV(samples []float32) []byte {
	n := len(samples)
	b := make([]byte, wavHeader+2*n)
	le := binary.LittleEndian
	copy(b[0:], "RIFF")
	le.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1) // PCM
	le.PutUint16(b[22:], 1) // mono
	le.PutUint32(b[24:], stt.SampleRate)
	le.PutUint32(b[28:], 2*stt.SampleRate)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(2*n))
	copy(b[wavHeader:], pcm16(samples))
	return b
}
