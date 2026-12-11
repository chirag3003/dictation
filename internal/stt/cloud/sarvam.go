package cloud

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"mime/multipart"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
)

// Sarvam limits: audio per request, and key terms sent and their length.
const (
	MaxPiece      = 30 * time.Second
	MaxKeyTerms   = 50
	MaxKeyTermLen = 64
)

// sarvamEngine posts to Sarvam's /speech-to-text. Each Dictation's audio
// is merged at pauses into pieces of at most MaxPiece, each uploaded as
// soon as it can't grow further; the pieces' text is the Live text and, joined in
// order, the Transcript.
type sarvamEngine struct {
	p          provider.Provider
	key, model string
	opts       Options

	mu       sync.Mutex
	keyTerms string // JSON array, "" for none
}

func (e *sarvamEngine) Name() string      { return "cloud:" + e.p.ID + ":" + e.model }
func (e *sarvamEngine) Where() string     { return e.p.Name + " · " + e.model }
func (e *sarvamEngine) Close()            {}
func (e *sarvamEngine) CheckStart() error { return checkStart(e.opts) }

// SetHotwords sends the Personal dictionary as key terms: the MaxKeyTerms
// entries with the highest Recognition strength, skipping any longer than
// MaxKeyTermLen characters.
func (e *sarvamEngine) SetHotwords(hws []stt.Hotword) error {
	terms := keyTerms(hws, MaxKeyTerms, MaxKeyTermLen, nil)
	js := ""
	if len(terms) > 0 {
		b, _ := json.Marshal(terms)
		js = string(b)
	}
	e.mu.Lock()
	e.keyTerms = js
	e.mu.Unlock()
	return nil
}

func (e *sarvamEngine) NewStream() stt.Stream {
	e.mu.Lock()
	defer e.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	return &sarvamStream{e: e, keyTerms: e.keyTerms, vad: e.opts.VAD(), ctx: ctx, cancel: cancel}
}

type piece struct {
	done     bool
	text     string
	language string
	err      error
}

type sarvamStream struct {
	e        *sarvamEngine
	keyTerms string
	vad      stt.VAD
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	language string

	mu     sync.Mutex
	pieces []*piece

	pending []float32 // the piece still growing: whole segments, at most MaxPiece
}

func (s *sarvamStream) Accept(samples []float32) {
	if len(samples) == 0 {
		return
	}
	s.vad.Accept(samples)
	s.upload(false)
}

// upload merges the segments the VAD has completed into pieces of at
// most MaxPiece, cut at pauses, and sends each piece once the next segment
// no longer fits it. A segment longer than MaxPiece is cut at MaxPiece.
// With final, the piece still growing is sent too.
func (s *sarvamStream) upload(final bool) {
	limit := int(MaxPiece.Seconds()) * stt.SampleRate
	for _, seg := range s.vad.Pop() {
		if len(s.pending)+len(seg) > limit && len(s.pending) > 0 {
			s.sendPiece(s.pending)
			s.pending = nil
		}
		for len(seg) > limit {
			s.sendPiece(seg[:limit])
			seg = seg[limit:]
		}
		s.pending = append(s.pending, seg...)
	}
	if final && len(s.pending) > 0 {
		s.sendPiece(s.pending)
		s.pending = nil
	}
}

func (s *sarvamStream) sendPiece(samples []float32) {
	p := &piece{}
	s.mu.Lock()
	s.pieces = append(s.pieces, p)
	s.mu.Unlock()
	s.wg.Add(1)
	go s.send(p, samples)
}

func (s *sarvamStream) send(p *piece, samples []float32) {
	defer s.wg.Done()
	text, lang, err := s.transcribe(samples)
	s.mu.Lock()
	p.done, p.text, p.language, p.err = true, text, lang, err
	s.mu.Unlock()
}

func (s *sarvamStream) transcribe(samples []float32) (text, language string, err error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("model", s.e.model)
	w.WriteField("mode", "transcribe")
	if s.keyTerms != "" {
		w.WriteField("keyterms", s.keyTerms)
	}
	f, _ := w.CreateFormFile("file", "audio.wav")
	f.Write(encodeWAV(samples))
	w.Close()
	audio := time.Duration(len(samples)) * time.Second / stt.SampleRate
	b, err := post(s.ctx, s.e.p, s.e.opts, audio, &body, w.FormDataContentType(), provider.SubscriptionKey(s.e.key))
	if err != nil {
		return "", "", err
	}
	var out struct {
		Transcript   string `json:"transcript"`
		LanguageCode string `json:"language_code"`
	}
	if jerr := json.Unmarshal(b, &out); jerr != nil {
		return "", "", &Error{Code: CodeProvider, Message: s.e.p.Name + " sent an answer that is not a transcript", Err: jerr}
	}
	lang, _, _ := strings.Cut(out.LanguageCode, "-")
	return strings.TrimSpace(out.Transcript), strings.ToLower(lang), nil
}

// LiveText is the text of the pieces returned so far, up to the first one
// still in flight.
func (s *sarvamStream) LiveText() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ts []string
	for _, p := range s.pieces {
		if !p.done {
			break
		}
		if p.text != "" {
			ts = append(ts, p.text)
		}
	}
	return strings.Join(ts, " ")
}

// Finish uploads the last piece, waits for every piece and joins them in
// order; the first failed piece fails the Dictation.
func (s *sarvamStream) Finish() (stt.Transcript, error) {
	s.vad.Flush()
	s.upload(true)
	s.wg.Wait()
	count := map[string]int{}
	for _, p := range s.pieces {
		if p.err != nil {
			return "", p.err
		}
		if p.language != "" {
			count[p.language] += len(p.text) + 1
			if count[p.language] > count[s.language] {
				s.language = p.language
			}
		}
	}
	return s.LiveText(), nil
}

// Language is the language detected in most of the Transcript.
func (s *sarvamStream) Language() string { return s.language }

func (s *sarvamStream) Close() {
	s.cancel()
	s.wg.Wait()
	s.vad.Close()
}

// keyTerms picks the Personal dictionary entries to send as key terms:
// the n with the highest Recognition strength, skipping any longer than
// maxLen characters or that ok refuses.
func keyTerms(hws []stt.Hotword, n, maxLen int, ok func(string) bool) []string {
	strength := func(h stt.Hotword) float64 {
		if h.Boost == 0 {
			return stt.DefaultHotwordBoost
		}
		return h.Boost
	}
	hws = slices.Clone(hws)
	slices.SortStableFunc(hws, func(a, b stt.Hotword) int { return cmp.Compare(strength(b), strength(a)) })
	var terms []string
	for _, h := range hws {
		p := strings.TrimSpace(h.Phrase)
		if p == "" || len([]rune(p)) > maxLen || (ok != nil && !ok(p)) {
			continue
		}
		if terms = append(terms, p); len(terms) == n {
			break
		}
	}
	return terms
}
