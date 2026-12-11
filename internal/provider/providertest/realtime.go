package providertest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// Realtime speech routes (WebSocket):
//
//	GET …/realtime?intent=transcription   OpenAI realtime transcription
//	GET …/speech-to-text-realtime/ws      Sarvam realtime speech-to-text
//
// Both record every client event but audio in Request.Messages, and the
// audio itself, decoded, in Request.Audio. They answer the first audio
// with the partials set by SetPartials (OpenAI: one delta each; Sarvam:
// each as the growing partial of utterance 0), and the release (OpenAI
// input_audio_buffer.commit, Sarvam end) with the transcript.
//
// Fail answers the handshake with an HTTP error. A wrong key is a 401
// handshake on OpenAI, and on Sarvam a fatal error event
// (invalid_subscription_key) followed by close code 1003, as Sarvam's
// docs describe. Stall accepts the session and never answers.

// SetPartials sets the partial text realtime sessions send while audio
// arrives.
func (s *Server) SetPartials(texts ...string) { s.set(func() { s.partials = texts }) }

// SessionError makes realtime sessions answer the first audio with a
// fatal error event carrying code and message; SessionError("", "") stops
// it. On Sarvam the session is then closed with code 4000.
func (s *Server) SessionError(code, message string) {
	s.set(func() { s.sessCode, s.sessMessage = code, message })
}

func realtimeRoute(path string) (ok, sarvam bool) {
	switch {
	case strings.HasSuffix(path, "/speech-to-text-realtime/ws"):
		return true, true
	case strings.HasSuffix(path, "/realtime"):
		return true, false
	}
	return false, false
}

func (s *Server) serveRealtime(w http.ResponseWriter, r *http.Request, sarvam bool) {
	req := Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()}
	if sarvam {
		req.Key = r.Header.Get("api-subscription-key")
	} else {
		req.Key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	s.mu.Lock()
	idx := len(s.requests)
	s.requests = append(s.requests, req)
	key, stall := s.key, s.stall
	failStatus, failMessage := s.failStatus, s.failMessage
	transcript, language, partials := s.transcript, s.language, s.partials
	sessCode, sessMessage := s.sessCode, s.sessMessage
	s.mu.Unlock()

	if failStatus != 0 {
		writeError(w, failStatus, failMessage)
		return
	}
	badKey := key != "" && req.Key != key
	if badKey && !sarvam {
		writeError(w, http.StatusUnauthorized, "Incorrect API key provided")
		return
	}
	if !sarvam && r.URL.Query().Get("intent") != "transcription" {
		writeError(w, http.StatusBadRequest, "want intent=transcription")
		return
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(4 << 20)
	ctx := r.Context()
	send := func(v any) {
		b, _ := json.Marshal(v)
		c.Write(ctx, websocket.MessageText, b)
	}

	rate := 24000
	if sarvam {
		rate, _ = strconv.Atoi(r.URL.Query().Get("sample_rate"))
		send(map[string]any{"event": "session.begin", "session_id": "fake"})
		if badKey {
			send(map[string]any{"event": "error", "code": "invalid_subscription_key", "is_fatal": true,
				"status_code": 401, "message": "Invalid or missing API subscription key"})
			c.Close(1003, "invalid subscription key")
			return
		}
	}

	heard := false
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var ev struct {
			Type  string `json:"type"`
			Event string `json:"event"`
			Audio string `json:"audio"`
		}
		json.Unmarshal(b, &ev)
		kind := ev.Type
		if sarvam {
			kind = ev.Event
		}
		audio := kind == "input_audio_buffer.append" || kind == "audio_input"
		s.mu.Lock()
		r := &s.requests[idx]
		if audio {
			pcm, _ := base64.StdEncoding.DecodeString(ev.Audio)
			r.Audio = append(r.Audio, pcm...)
			if rate > 0 {
				r.AudioDuration = time.Duration(len(r.Audio)/2) * time.Second / time.Duration(rate)
			}
		} else {
			r.Messages = append(r.Messages, json.RawMessage(append([]byte(nil), b...)))
		}
		s.mu.Unlock()

		if stall {
			continue
		}
		switch {
		case audio && !heard:
			heard = true
			if sessCode != "" {
				if sarvam {
					send(map[string]any{"event": "error", "code": sessCode, "is_fatal": true, "message": sessMessage})
					c.Close(4000, sessMessage)
					return
				}
				send(map[string]any{"type": "error", "error": map[string]any{
					"type": "invalid_request_error", "code": sessCode, "message": sessMessage}})
				continue
			}
			text := ""
			for _, p := range partials {
				if sarvam {
					text = strings.TrimSpace(text + " " + p)
					send(map[string]any{"event": "transcript.partial", "utterance_idx": 0, "text": text})
				} else {
					send(map[string]any{"type": "conversation.item.input_audio_transcription.delta",
						"item_id": "item_1", "content_index": 0, "delta": p})
				}
			}
		case kind == "session.update":
			send(map[string]any{"type": "session.updated"})
		case kind == "input_audio_buffer.commit":
			send(map[string]any{"type": "input_audio_buffer.committed", "item_id": "item_1"})
			send(map[string]any{"type": "conversation.item.input_audio_transcription.completed",
				"item_id": "item_1", "content_index": 0, "transcript": transcript})
		case kind == "end":
			if heard {
				final := map[string]any{"event": "transcript.final", "utterance_idx": 0, "text": transcript}
				if language != "" {
					final["language"] = language
				}
				send(final)
			}
			send(map[string]any{"event": "session.end", "request_id": "fake"})
			c.Close(websocket.StatusNormalClosure, "")
			return
		}
	}
}
