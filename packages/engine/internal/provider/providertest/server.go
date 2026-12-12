// Package providertest is a fake Provider over HTTP for tests. It speaks
// the OpenAI API (model list, chat completions, audio transcriptions,
// realtime transcription, and OpenRouter's transcription model list) and
// Sarvam's speech-to-text, REST and realtime, and
// can be told to fail, stall, or reject audio over 30 s. It records every
// request it receives.
//
// Routes match on the path's suffix, so a Provider's base URL may carry
// any prefix (/v1, /api/v1, /v2):
//
//	GET  …/models                       OpenAI model list
//	GET  …/models/user                  OpenRouter's per-key model list
//	GET  …/audio/transcriptions/models  OpenRouter transcription models
//	POST …/chat/completions             OpenAI chat completions
//	POST …/audio/transcriptions         OpenAI transcription (multipart)
//	POST …/speech-to-text               Sarvam transcription (multipart)
//	GET  …/realtime                     OpenAI realtime transcription (WebSocket)
//	GET  …/speech-to-text-realtime/ws   Sarvam realtime speech-to-text (WebSocket)
//
// OpenAI-spec routes take the key as "Authorization: Bearer <key>"; the
// Sarvam route takes it as "api-subscription-key" and answers 403 to a
// wrong key, as Sarvam does.
package providertest

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Request is one request the server received.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	// Key is the key sent: the bearer token, or Sarvam's
	// api-subscription-key.
	Key    string
	Header http.Header
	// Body is the raw body; for multipart requests see Form and Audio.
	Body []byte
	// Form holds the multipart text fields (model, prompt, mode, …); a
	// field sent more than once keeps its values joined by "\n".
	Form map[string]string
	// Audio is the uploaded file; AudioDuration its length when it is a
	// 16-bit PCM WAV (0 otherwise). On realtime routes Audio is the raw
	// 16-bit PCM streamed so far, and AudioDuration its length.
	Audio         []byte
	AudioDuration time.Duration
	// Messages are the client events of a realtime session, but audio.
	Messages []json.RawMessage
}

// Server is a running fake Provider. Configure it with its setters at any
// time; they are safe to call while requests are in flight.
type Server struct {
	// URL is the server's root, such as http://127.0.0.1:1234. Use it with
	// any path prefix as a Provider's base URL (URL+"/v1").
	URL string

	srv *httptest.Server

	mu          sync.Mutex
	key         string
	models      []string
	sttModels   []string
	chatReply   string
	transcript  string
	language    string
	failStatus  int
	failMessage string
	stall       bool
	rejectLong  bool
	partials    []string
	sessCode    string
	sessMessage string
	requests    []Request
	release     chan struct{}
}

// New starts a fake Provider that accepts any key, lists no models,
// replies to chat with "" and transcribes to "". It is closed when the
// test ends.
func New(t testing.TB) *Server {
	s := &Server{release: make(chan struct{})}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	t.Cleanup(func() {
		s.mu.Lock()
		if s.stall {
			s.stall = false
			close(s.release)
		}
		s.mu.Unlock()
		s.srv.Close()
	})
	return s
}

// SetKey makes the server accept only key; "" accepts any key.
func (s *Server) SetKey(key string) { s.set(func() { s.key = key }) }

// SetModels sets the model IDs that /models lists.
func (s *Server) SetModels(ids ...string) { s.set(func() { s.models = ids }) }

// SetTranscriptionModels sets the IDs that /audio/transcriptions/models
// lists (OpenRouter's transcription model list).
func (s *Server) SetTranscriptionModels(ids ...string) { s.set(func() { s.sttModels = ids }) }

// SetChatReply sets the assistant message every chat completion returns.
func (s *Server) SetChatReply(text string) { s.set(func() { s.chatReply = text }) }

// SetTranscript sets the text every transcription returns, and the
// language code Sarvam reports with it ("" reports none).
func (s *Server) SetTranscript(text, language string) {
	s.set(func() { s.transcript, s.language = text, language })
}

// Fail makes every request answer status with message in the Provider's
// error shape ({"error":{"message":…}}). Fail(0, "") stops failing.
func (s *Server) Fail(status int, message string) {
	s.set(func() { s.failStatus, s.failMessage = status, message })
}

// Stall makes every request hang, without answering, until the client
// gives up, Stall(false) is called, or the test ends.
func (s *Server) Stall(on bool) {
	s.set(func() {
		if s.stall && !on {
			close(s.release)
			s.release = make(chan struct{})
		}
		s.stall = on
	})
}

// RejectOver30s makes transcription routes answer 400 to audio longer
// than 30 s, as Sarvam's speech-to-text does.
func (s *Server) RejectOver30s(on bool) { s.set(func() { s.rejectLong = on }) }

// Requests returns the requests received so far, oldest first.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if ok, sarvam := realtimeRoute(r.URL.Path); ok && r.Method == "GET" {
		s.serveRealtime(w, r, sarvam)
		return
	}
	sarvam := strings.HasSuffix(r.URL.Path, "/speech-to-text")
	req := record(r, sarvam)

	s.mu.Lock()
	s.requests = append(s.requests, req)
	key, stall, release := s.key, s.stall, s.release
	failStatus, failMessage := s.failStatus, s.failMessage
	models, sttModels := s.models, s.sttModels
	chatReply, transcript, language, rejectLong := s.chatReply, s.transcript, s.language, s.rejectLong
	s.mu.Unlock()

	if stall {
		select {
		case <-r.Context().Done():
		case <-release:
		}
		return
	}
	if failStatus != 0 {
		writeError(w, failStatus, failMessage)
		return
	}
	if key != "" && req.Key != key {
		if sarvam {
			writeError(w, http.StatusForbidden, "Invalid or missing authentication credentials")
		} else {
			writeError(w, http.StatusUnauthorized, "Incorrect API key provided")
		}
		return
	}
	p := r.URL.Path
	switch {
	case r.Method == "GET" && strings.HasSuffix(p, "/audio/transcriptions/models"):
		writeModels(w, sttModels)
	case r.Method == "GET" && (strings.HasSuffix(p, "/models") || strings.HasSuffix(p, "/models/user")):
		writeModels(w, models)
	case r.Method == "POST" && strings.HasSuffix(p, "/chat/completions"):
		writeJSON(w, map[string]any{
			"object": "chat.completion",
			"choices": []any{map[string]any{
				"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": chatReply},
			}},
		})
	case r.Method == "POST" && (sarvam || strings.HasSuffix(p, "/audio/transcriptions")):
		if req.Audio == nil {
			writeError(w, http.StatusBadRequest, "no audio file")
			return
		}
		if rejectLong && req.AudioDuration > 30*time.Second {
			writeError(w, http.StatusBadRequest, "Audio duration exceeds the maximum limit of 30 seconds")
			return
		}
		if sarvam {
			out := map[string]any{"request_id": "fake", "transcript": transcript}
			if language != "" {
				out["language_code"] = language
			}
			writeJSON(w, out)
		} else {
			writeJSON(w, map[string]any{"text": transcript})
		}
	default:
		writeError(w, http.StatusNotFound, fmt.Sprintf("no route for %s %s", r.Method, p))
	}
}

func record(r *http.Request, sarvam bool) Request {
	body, _ := io.ReadAll(r.Body)
	req := Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body}
	if sarvam {
		req.Key = r.Header.Get("api-subscription-key")
	} else {
		req.Key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return req
	}
	req.Form = map[string]string{}
	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(part)
		if part.FileName() != "" {
			req.Audio = b
			req.AudioDuration = wavDuration(b)
			continue
		}
		name := part.FormName()
		if v, ok := req.Form[name]; ok {
			req.Form[name] = v + "\n" + string(b)
		} else {
			req.Form[name] = string(b)
		}
	}
	return req
}

// wavDuration reads the length of a PCM WAV; 0 if b is not one.
func wavDuration(b []byte) time.Duration {
	if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0
	}
	byteRate := binary.LittleEndian.Uint32(b[28:32])
	for i := 12; i+8 <= len(b); {
		id, size := string(b[i:i+4]), int(binary.LittleEndian.Uint32(b[i+4:i+8]))
		if id == "data" {
			if byteRate == 0 {
				return 0
			}
			return time.Duration(float64(size) / float64(byteRate) * float64(time.Second))
		}
		i += 8 + size
	}
	return 0
}

func writeModels(w http.ResponseWriter, ids []string) {
	data := []any{}
	for _, id := range ids {
		data = append(data, map[string]any{"id": id, "object": "model"})
	}
	writeJSON(w, map[string]any{"object": "list", "data": data})
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": message, "code": status}})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
