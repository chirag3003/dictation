package cloud

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/coder/websocket"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
)

// Sarvam key-term limits: terms sent and their length.
const (
	MaxKeyTerms   = 50
	MaxKeyTermLen = 64
)

// newSarvamRealtime streams to Sarvam's realtime speech-to-text. Sarvam's
// voice-activity detection cuts the Dictation into utterances; each one's
// partial, then final, text is the Live text, and the finals joined in
// order are the Transcript. At release the session is ended, which
// finalizes the utterance still open.
func newSarvamRealtime(p provider.Provider, key, model string, opts Options) *realtimeEngine {
	e := &realtimeEngine{p: p, model: model, opts: opts,
		auth: provider.SubscriptionKey(key), rate: stt.SampleRate}
	e.newSession = func(hws []stt.Hotword) session {
		s := &sarvamSession{p: p, model: model, auth: e.auth,
			partials: map[int]string{}, finals: map[int]sarvamFinal{}}
		if terms := keyTerms(hws, MaxKeyTerms, MaxKeyTermLen, nil); len(terms) > 0 {
			b, _ := json.Marshal(terms)
			s.keyTerms = string(b)
		}
		return s
	}
	return e
}

type sarvamFinal struct{ text, language string }

type sarvamSession struct {
	p        provider.Provider
	model    string
	auth     provider.Auth
	keyTerms string // JSON array, "" for none

	partials map[int]string // utterance → partial text
	finals   map[int]sarvamFinal
	ended    bool // session.end arrived
}

func (s *sarvamSession) url() string {
	q := url.Values{
		"language_code": {"auto"},
		"model":         {s.model},
		"mode":          {"transcribe"},
		"encoding":      {"linear16"},
		"sample_rate":   {strconv.Itoa(stt.SampleRate)},
	}
	if s.keyTerms != "" {
		q.Set("keyterms", s.keyTerms)
	}
	return wsURL(s.p.BaseURL, "/speech-to-text-realtime/ws", true, q)
}

func (s *sarvamSession) start() [][]byte { return nil }

func (s *sarvamSession) audio(pcm []byte) []byte {
	b, _ := json.Marshal(map[string]string{"event": "audio_input",
		"audio": base64.StdEncoding.EncodeToString(pcm)})
	return b
}

func (s *sarvamSession) release() [][]byte { return [][]byte{[]byte(`{"event":"end"}`)} }

func (s *sarvamSession) event(msg []byte) (bool, error) {
	var ev struct {
		Event      string `json:"event"`
		Utterance  int    `json:"utterance_idx"`
		Text       string `json:"text"`
		Language   string `json:"language"`
		Code       string `json:"code"`
		Fatal      bool   `json:"is_fatal"`
		Message    string `json:"message"`
		StatusCode int    `json:"status_code"`
	}
	if json.Unmarshal(msg, &ev) != nil {
		return false, nil
	}
	switch ev.Event {
	case "transcript.partial":
		s.partials[ev.Utterance] = strings.TrimSpace(ev.Text)
	case "transcript.final":
		lang, _, _ := strings.Cut(ev.Language, "-")
		s.finals[ev.Utterance] = sarvamFinal{strings.TrimSpace(ev.Text), strings.ToLower(lang)}
	case "session.end":
		s.ended = true
		return true, nil
	case "error":
		if !ev.Fatal {
			return false, nil
		}
		code := CodeProvider
		switch {
		case ev.Code == "invalid_subscription_key" || ev.StatusCode == 401 || ev.StatusCode == 403:
			code = CodeRejectedKey
		case ev.StatusCode == 429:
			code = CodeRateLimited
		}
		m := ev.Message
		if m == "" {
			m = ev.Code
		}
		return false, providerError(s.p, s.auth, code, m)
	}
	return false, nil
}

// closed reads Sarvam's close codes: 1003 a rate limit, quota or rejected
// key; 1008 inactivity; 1011 a server error; 4000 a refused parameter.
func (s *sarvamSession) closed(status websocket.StatusCode, reason string) (bool, error) {
	switch {
	case status == websocket.StatusNormalClosure && s.ended:
		return true, nil
	case status == -1:
		return false, nil
	case status == websocket.StatusUnsupportedData: // 1003
		r := strings.ToLower(reason)
		if strings.Contains(r, "key") {
			return false, providerError(s.p, s.auth, CodeRejectedKey, reason)
		}
		return false, providerError(s.p, s.auth, CodeRateLimited, reason)
	}
	if reason == "" {
		reason = "the session closed before the transcript arrived"
	}
	return false, providerError(s.p, s.auth, CodeProvider, reason)
}

// utterances lists the utterance numbers seen, in order.
func (s *sarvamSession) utterances() []int {
	var us []int
	for u := range s.partials {
		us = append(us, u)
	}
	for u := range s.finals {
		if _, ok := s.partials[u]; !ok {
			us = append(us, u)
		}
	}
	slices.Sort(us)
	return us
}

func (s *sarvamSession) liveText() string {
	var ts []string
	for _, u := range s.utterances() {
		t := s.partials[u]
		if f, ok := s.finals[u]; ok {
			t = f.text
		}
		if t != "" {
			ts = append(ts, t)
		}
	}
	return strings.Join(ts, " ")
}

func (s *sarvamSession) text() string {
	var ts []string
	for _, u := range s.utterances() {
		if f := s.finals[u]; f.text != "" {
			ts = append(ts, f.text)
		}
	}
	return strings.Join(ts, " ")
}

// language is the language detected in most of the Transcript.
func (s *sarvamSession) language() string {
	count := map[string]int{}
	best := ""
	for _, u := range s.utterances() {
		f := s.finals[u]
		if f.language == "" {
			continue
		}
		count[f.language] += len(f.text) + 1
		if count[f.language] > count[best] {
			best = f.language
		}
	}
	return best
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
