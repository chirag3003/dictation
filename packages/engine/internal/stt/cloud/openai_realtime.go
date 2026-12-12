package cloud

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/coder/websocket"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
)

// realtime reports whether model on p is an OpenAI realtime transcription
// model, which only takes audio over a WebSocket: gpt-live-transcribe,
// gpt-realtime-whisper, gpt-transcribe and their snapshots.
func realtime(p provider.Provider, model string) bool {
	if p.SpeechFormat != provider.FormatOpenAI && p.SpeechFormat != "" {
		return false
	}
	if p.Preset != provider.OpenAI && p.Preset != provider.Custom {
		return false
	}
	m := strings.ToLower(model)
	return strings.Contains(m, "realtime") || strings.Contains(m, "live-transcribe") ||
		m == "gpt-transcribe" || strings.HasPrefix(m, "gpt-transcribe-")
}

// MaxKeywords bounds the Personal dictionary entries sent as OpenAI
// keywords.
const MaxKeywords = 50

func newOpenAIRealtime(p provider.Provider, key, model string, opts Options) *realtimeEngine {
	e := &realtimeEngine{p: p, model: model, opts: opts,
		auth: provider.Bearer(key), rate: 24000}
	e.newSession = func(hws []stt.Hotword) session {
		s := &openAISession{p: p, model: model, auth: e.auth, items: map[string]string{}, finals: map[string]string{}}
		// Whisper takes a prompt; the transcribe models take keywords,
		// which may not hold <, > or line breaks.
		if strings.Contains(strings.ToLower(model), "whisper") {
			var ps []string
			for _, h := range hws {
				if p := strings.TrimSpace(h.Phrase); p != "" {
					ps = append(ps, p)
				}
			}
			s.prompt = strings.Join(ps, ", ")
		} else {
			s.keywords = keyTerms(hws, MaxKeywords, MaxKeyTermLen, func(t string) bool {
				return !strings.ContainsAny(t, "<>\r\n")
			})
		}
		return s
	}
	return e
}

// openAISession is an OpenAI realtime transcription session: one turn,
// committed at release (turn detection off).
type openAISession struct {
	p        provider.Provider
	model    string
	auth     provider.Auth
	prompt   string
	keywords []string

	order     []string          // item IDs in the order first seen
	items     map[string]string // item ID → text so far, or its final
	finals    map[string]string // item ID → final transcript
	committed string            // the committed item's ID
}

func (s *openAISession) url() string {
	return wsURL(s.p.BaseURL, "/realtime", false, url.Values{"intent": {"transcription"}})
}

func (s *openAISession) start() [][]byte {
	tr := map[string]any{"model": s.model}
	if s.prompt != "" {
		tr["prompt"] = s.prompt
	}
	if len(s.keywords) > 0 {
		tr["keywords"] = s.keywords
	}
	b, _ := json.Marshal(map[string]any{
		"type": "session.update",
		"session": map[string]any{
			"type": "transcription",
			"audio": map[string]any{"input": map[string]any{
				"format":         map[string]any{"type": "audio/pcm", "rate": 24000},
				"transcription":  tr,
				"turn_detection": nil,
			}},
		},
	})
	return [][]byte{b}
}

func (s *openAISession) audio(pcm []byte) []byte {
	b, _ := json.Marshal(map[string]string{"type": "input_audio_buffer.append",
		"audio": base64.StdEncoding.EncodeToString(pcm)})
	return b
}

func (s *openAISession) release() [][]byte {
	return [][]byte{[]byte(`{"type":"input_audio_buffer.commit"}`)}
}

func (s *openAISession) event(msg []byte) (bool, error) {
	var ev struct {
		Type       string `json:"type"`
		ItemID     string `json:"item_id"`
		Delta      string `json:"delta"`
		Transcript string `json:"transcript"`
		Error      struct {
			Type    string `json:"type"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(msg, &ev) != nil {
		return false, nil
	}
	switch ev.Type {
	case "conversation.item.input_audio_transcription.delta":
		s.see(ev.ItemID)
		s.items[ev.ItemID] += ev.Delta
	case "conversation.item.input_audio_transcription.completed":
		s.see(ev.ItemID)
		s.items[ev.ItemID] = ev.Transcript
		s.finals[ev.ItemID] = strings.TrimSpace(ev.Transcript)
	case "input_audio_buffer.committed":
		s.committed = ev.ItemID
	case "error":
		code := CodeProvider
		switch ev.Error.Code {
		case "invalid_api_key":
			code = CodeRejectedKey
		case "rate_limit_exceeded", "insufficient_quota":
			code = CodeRateLimited
		}
		m := ev.Error.Message
		if m == "" {
			m = ev.Error.Code
		}
		return false, providerError(s.p, s.auth, code, m)
	}
	_, done := s.finals[s.committed]
	return s.committed != "" && done, nil
}

func (s *openAISession) see(id string) {
	if _, ok := s.items[id]; !ok {
		s.order = append(s.order, id)
		s.items[id] = ""
	}
}

func (s *openAISession) closed(status websocket.StatusCode, reason string) (bool, error) {
	if status == -1 {
		return false, nil
	}
	if reason == "" {
		reason = "the session closed before the transcript arrived"
	}
	return false, providerError(s.p, s.auth, CodeProvider, reason)
}

func (s *openAISession) liveText() string {
	var ts []string
	for _, id := range s.order {
		if t := strings.TrimSpace(s.items[id]); t != "" {
			ts = append(ts, t)
		}
	}
	return strings.Join(ts, " ")
}

// text is the committed turn's transcript, or "" when it only reads the
// Personal dictionary hint back.
func (s *openAISession) text() string {
	final := s.finals[s.committed]
	hint := s.prompt
	if hint == "" {
		hint = strings.Join(s.keywords, ", ")
	}
	if echoesPrompt(final, hint) {
		return ""
	}
	return final
}

func (s *openAISession) language() string { return "" }
