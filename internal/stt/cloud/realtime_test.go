package cloud_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
	"github.com/chirag3003/dictation/internal/stt"
	"github.com/chirag3003/dictation/internal/stt/cloud"
)

func realtimeEngine(t *testing.T, s *providertest.Server, model string, opts cloud.Options) stt.Engine {
	t.Helper()
	e, err := cloud.New(openAI(s), "sk-good", model, opts)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// events decodes a realtime session's client events.
func events(t *testing.T, r providertest.Request) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, m := range r.Messages {
		var v map[string]any
		if err := json.Unmarshal(m, &v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

// dig follows keys through nested JSON objects.
func dig(v any, keys ...string) any {
	for _, k := range keys {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return v
}

func TestRealtimeTranscriptionStreamsAudioAndReturnsTheFinal(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sk-good")
	s.SetTranscript("hello Kubernetes", "")
	st := realtimeEngine(t, s, "gpt-live-transcribe", cloud.Options{}).NewStream()
	defer st.Close()
	feed(st, time.Second)
	text, err := st.Finish()
	if err != nil || text != "hello Kubernetes" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
	rs := s.Requests()
	if len(rs) != 1 {
		t.Fatalf("%d requests", len(rs))
	}
	r := rs[0]
	if r.Path != "/v1/realtime" || r.Query.Get("intent") != "transcription" || r.Query.Has("model") || r.Key != "sk-good" {
		t.Fatalf("session %s %v key %q", r.Path, r.Query, r.Key)
	}
	evs := events(t, r)
	if len(evs) != 2 || evs[0]["type"] != "session.update" || evs[1]["type"] != "input_audio_buffer.commit" {
		t.Fatalf("events %v", evs)
	}
	in := dig(evs[0], "session", "audio", "input")
	if dig(evs[0], "session", "type") != "transcription" ||
		dig(in, "format", "type") != "audio/pcm" || dig(in, "format", "rate") != 24000.0 ||
		dig(in, "transcription", "model") != "gpt-live-transcribe" {
		t.Fatalf("session.update %v", evs[0])
	}
	if v, ok := in.(map[string]any)["turn_detection"]; !ok || v != nil {
		t.Fatalf("turn_detection %v, want null", v)
	}
	// 1 s at 24 kHz, 16-bit: within a sample of 48000 bytes.
	if n := len(r.Audio); n < 47996 || n > 48004 {
		t.Fatalf("%d bytes of audio, want 1 s at 24 kHz", n)
	}
}

func TestRealtimeDeltasAreLiveText(t *testing.T) {
	s := providertest.New(t)
	s.SetPartials("Hello,", " how are", " you?")
	s.SetTranscript("Hello, how are you?", "")
	st := realtimeEngine(t, s, "gpt-live-transcribe", cloud.Options{}).NewStream()
	defer st.Close()
	feed(st, 500*time.Millisecond)
	waitFor(t, func() bool { return st.LiveText() == "Hello, how are you?" })
	if text, err := st.Finish(); err != nil || text != "Hello, how are you?" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
}

func TestRealtimeDictionaryHints(t *testing.T) {
	hws := []stt.Hotword{{Phrase: "Kubernetes"}, {Phrase: "sherpa onnx", Boost: 3}, {Phrase: "a<b>"}, {Phrase: " "}}
	for model, want := range map[string]map[string]any{
		"gpt-live-transcribe":  {"keywords": []any{"sherpa onnx", "Kubernetes"}},
		"gpt-transcribe":       {"keywords": []any{"sherpa onnx", "Kubernetes"}},
		"gpt-realtime-whisper": {"prompt": "Kubernetes, sherpa onnx, a<b>"},
	} {
		s := providertest.New(t)
		e := realtimeEngine(t, s, model, cloud.Options{})
		e.(stt.HotwordSetter).SetHotwords(hws)
		st := e.NewStream()
		feed(st, 200*time.Millisecond)
		if _, err := st.Finish(); err != nil {
			t.Fatal(err)
		}
		st.Close()
		tr := dig(events(t, s.Requests()[0])[0], "session", "audio", "input", "transcription").(map[string]any)
		for _, k := range []string{"keywords", "prompt"} {
			got, _ := json.Marshal(tr[k])
			exp, _ := json.Marshal(want[k])
			if string(got) != string(exp) {
				t.Errorf("%s: %s = %s, want %s", model, k, got, exp)
			}
		}
	}
}

func TestRealtimeDictionaryEchoedBackIsDropped(t *testing.T) {
	s := providertest.New(t)
	e := realtimeEngine(t, s, "gpt-live-transcribe", cloud.Options{})
	e.(stt.HotwordSetter).SetHotwords([]stt.Hotword{{Phrase: "Kubernetes"}, {Phrase: "sherpa onnx"}})
	for answer, want := range map[string]string{
		"Kubernetes, sherpa onnx.":    "",
		"deploy sherpa on Kubernetes": "deploy sherpa on Kubernetes",
	} {
		s.SetTranscript(answer, "")
		st := e.NewStream()
		feed(st, 200*time.Millisecond)
		if text, err := st.Finish(); err != nil || text != want {
			t.Errorf("answer %q: Finish = %q, %v; want %q", answer, text, err, want)
		}
		st.Close()
	}
}

func TestRealtimeSilenceIsNotCommitted(t *testing.T) {
	s := providertest.New(t)
	s.SetTranscript("Thank you.", "")
	st := realtimeEngine(t, s, "gpt-live-transcribe", cloud.Options{}).NewStream()
	st.Accept(make([]float32, stt.SampleRate))
	text, err := st.Finish()
	st.Close()
	if err != nil || text != "" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
	for _, r := range s.Requests() {
		for _, ev := range events(t, r) {
			if ev["type"] == "input_audio_buffer.commit" {
				t.Fatal("silence committed")
			}
		}
	}
}

func TestRealtimeErrorKinds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(s *providertest.Server)
		code  string
		says  string
	}{
		{"wrong key", func(s *providertest.Server) { s.SetKey("sk-other") }, cloud.CodeRejectedKey, "rejected the key"},
		{"429", func(s *providertest.Server) { s.Fail(429, "slow down") }, cloud.CodeRateLimited, "rate limiting"},
		{"500", func(s *providertest.Server) { s.Fail(500, "boom here") }, cloud.CodeProvider, "boom here"},
		{"error event", func(s *providertest.Server) {
			s.SessionError("invalid_value", "bad keyword for key sk-good")
		}, cloud.CodeProvider, "bad keyword for key [key]"},
		{"key error event", func(s *providertest.Server) { s.SessionError("invalid_api_key", "nope") }, cloud.CodeRejectedKey, "rejected the key"},
	} {
		s := providertest.New(t)
		tc.setup(s)
		st := realtimeEngine(t, s, "gpt-live-transcribe", cloud.Options{}).NewStream()
		feed(st, 200*time.Millisecond)
		_, err := st.Finish()
		st.Close()
		if c := code(t, err); c != tc.code {
			t.Errorf("%s: code %s (%v), want %s", tc.name, c, err, tc.code)
		}
		if !strings.Contains(err.Error(), tc.says) || strings.Contains(err.Error(), "sk-good") {
			t.Errorf("%s: message %q", tc.name, err)
		}
	}
}

func TestRealtimeTimeout(t *testing.T) {
	s := providertest.New(t)
	s.Stall(true)
	st := realtimeEngine(t, s, "gpt-live-transcribe", cloud.Options{
		TimeLimit: func(time.Duration) time.Duration { return 100 * time.Millisecond }}).NewStream()
	defer st.Close()
	feed(st, 200*time.Millisecond)
	if _, err := st.Finish(); code(t, err) != cloud.CodeTimeout {
		t.Fatalf("err = %v", err)
	}
}

func TestRealtimeNetworkFailure(t *testing.T) {
	p := provider.Provider{ID: "x", Name: "X", Preset: provider.Custom, BaseURL: "http://127.0.0.1:1/v1",
		SpeechFormat: provider.FormatOpenAI}
	e, _ := cloud.New(p, "k", "gpt-live-transcribe", cloud.Options{})
	st := e.NewStream()
	defer st.Close()
	feed(st, 200*time.Millisecond)
	if _, err := st.Finish(); code(t, err) != cloud.CodeNetwork {
		t.Fatalf("err = %v", err)
	}
}

func TestRealtimeModelsUseTheWebSocket(t *testing.T) {
	for _, tc := range []struct {
		preset provider.PresetID
		model  string
		path   string
	}{
		{provider.OpenAI, "gpt-live-transcribe", "/v1/realtime"},
		{provider.OpenAI, "gpt-realtime-whisper", "/v1/realtime"},
		{provider.OpenAI, "gpt-transcribe", "/v1/realtime"},
		{provider.Custom, "gpt-live-transcribe-2026-12-01", "/v1/realtime"},
		{provider.OpenAI, "gpt-4o-transcribe", "/v1/audio/transcriptions"},
		{provider.OpenAI, "whisper-1", "/v1/audio/transcriptions"},
		{provider.Groq, "gpt-realtime-whisper", "/v1/audio/transcriptions"},
	} {
		s := providertest.New(t)
		p := openAI(s)
		p.Preset = tc.preset
		e, err := cloud.New(p, "k", tc.model, cloud.Options{})
		if err != nil {
			t.Fatal(err)
		}
		st := e.NewStream()
		feed(st, 200*time.Millisecond)
		st.Finish()
		st.Close()
		if rs := s.Requests(); len(rs) != 1 || rs[0].Path != tc.path {
			t.Errorf("%s %s: requests %v, want one to %s", tc.preset, tc.model, rs, tc.path)
		}
	}
}
