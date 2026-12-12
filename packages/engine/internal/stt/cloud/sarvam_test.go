package cloud_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
	"github.com/chirag3003/dictation/internal/stt"
	"github.com/chirag3003/dictation/internal/stt/cloud"
)

func sarvam(s *providertest.Server) provider.Provider {
	return provider.Provider{ID: "sarvam-1", Name: "Sarvam", Preset: provider.Sarvam,
		BaseURL: s.URL + "/v2", SpeechFormat: provider.FormatSarvam}
}

func sarvamEngine(t *testing.T, s *providertest.Server, opts cloud.Options) stt.Engine {
	t.Helper()
	e, err := cloud.New(sarvam(s), "sv-good", "saaras:v4", opts)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func waitFor(t *testing.T, f func() bool) {
	t.Helper()
	for i := 0; i < 500 && !f(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !f() {
		t.Fatal("timed out")
	}
}

func TestSarvamStreamsAudioAndReturnsTheFinal(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sv-good")
	s.SetTranscript("नमस्ते", "hi-IN")
	st := sarvamEngine(t, s, cloud.Options{}).NewStream()
	defer st.Close()
	feed(st, time.Second)
	text, err := st.Finish()
	if err != nil || text != "नमस्ते" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
	if l := st.(stt.LanguageReporter).Language(); l != "hi" {
		t.Fatalf("Language = %q, want hi", l)
	}
	rs := s.Requests()
	if len(rs) != 1 {
		t.Fatalf("%d requests", len(rs))
	}
	r := rs[0]
	if r.Path != "/speech-to-text-realtime/ws" || r.Key != "sv-good" || r.Header.Get("Authorization") != "" {
		t.Fatalf("session %s key %q", r.Path, r.Key)
	}
	q := r.Query
	if q.Get("model") != "saaras:v4" || q.Get("mode") != "transcribe" || q.Get("language_code") != "auto" ||
		q.Get("encoding") != "linear16" || q.Get("sample_rate") != "16000" || q.Has("keyterms") {
		t.Fatalf("query %v", q)
	}
	if evs := events(t, r); len(evs) != 1 || evs[0]["event"] != "end" {
		t.Fatalf("events %v, want only end", evs)
	}
	if len(r.Audio) != 2*stt.SampleRate {
		t.Fatalf("%d bytes of audio, want 1 s at 16 kHz", len(r.Audio))
	}
}

func TestSarvamPartialsAreLiveText(t *testing.T) {
	s := providertest.New(t)
	s.SetPartials("मेरा", "नाम")
	s.SetTranscript("मेरा नाम", "hi-IN")
	st := sarvamEngine(t, s, cloud.Options{}).NewStream()
	defer st.Close()
	feed(st, 300*time.Millisecond)
	waitFor(t, func() bool { return st.LiveText() == "मेरा नाम" })
	if text, err := st.Finish(); err != nil || text != "मेरा नाम" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
}

func TestSarvamKeyTerms(t *testing.T) {
	s := providertest.New(t)
	e := sarvamEngine(t, s, cloud.Options{})
	var hws []stt.Hotword
	for i := range 60 {
		hws = append(hws, stt.Hotword{Phrase: fmt.Sprintf("w%02d", i), Boost: float64(i)})
	}
	hws = append(hws, stt.Hotword{Phrase: strings.Repeat("x", 65), Boost: 100})
	e.(stt.HotwordSetter).SetHotwords(hws)
	st := e.NewStream()
	defer st.Close()
	feed(st, 200*time.Millisecond)
	if _, err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	var terms []string
	if err := json.Unmarshal([]byte(s.Requests()[0].Query.Get("keyterms")), &terms); err != nil {
		t.Fatal(err)
	}
	if len(terms) != 50 || terms[0] != "w59" || terms[49] != "w10" {
		t.Fatalf("terms = %v", terms)
	}
	if slices.ContainsFunc(terms, func(x string) bool { return len(x) > 64 }) {
		t.Fatal("a term over 64 characters")
	}
}

func TestSarvamSilenceIsNotEnded(t *testing.T) {
	s := providertest.New(t)
	s.SetTranscript("हाँ", "hi-IN")
	st := sarvamEngine(t, s, cloud.Options{}).NewStream()
	st.Accept(make([]float32, stt.SampleRate))
	text, err := st.Finish()
	st.Close()
	if text != "" || err != nil {
		t.Fatalf("Finish = %q, %v", text, err)
	}
	for _, r := range s.Requests() {
		if len(events(t, r)) != 0 {
			t.Fatal("silence ended a session")
		}
	}
}

func TestSarvamErrorKinds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(s *providertest.Server)
		code  string
		says  string
	}{
		{"wrong key", func(s *providertest.Server) { s.SetKey("sv-other") }, cloud.CodeRejectedKey, "rejected the key"},
		{"429", func(s *providertest.Server) { s.Fail(429, "quota") }, cloud.CodeRateLimited, "rate limiting"},
		{"error event", func(s *providertest.Server) {
			s.SessionError("invalid_request", "subscription key sv-good: bad keyterms")
		}, cloud.CodeProvider, "[key]: bad keyterms"},
	} {
		s := providertest.New(t)
		tc.setup(s)
		st := sarvamEngine(t, s, cloud.Options{}).NewStream()
		feed(st, 200*time.Millisecond)
		_, err := st.Finish()
		st.Close()
		if c := code(t, err); c != tc.code {
			t.Errorf("%s: code %s (%v), want %s", tc.name, c, err, tc.code)
		}
		if !strings.Contains(err.Error(), tc.says) || strings.Contains(err.Error(), "sv-good") {
			t.Errorf("%s: message %q", tc.name, err)
		}
	}
}

func TestSarvamCheckStartRefusesOffline(t *testing.T) {
	s := providertest.New(t)
	e := sarvamEngine(t, s, cloud.Options{Network: net{false}})
	if code(t, e.(stt.StartChecker).CheckStart()) != cloud.CodeOffline {
		t.Fatal()
	}
}
