package cloud_test

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
	"github.com/chirag3003/dictation/internal/stt"
	"github.com/chirag3003/dictation/internal/stt/cloud"
)

func openAI(s *providertest.Server) provider.Provider {
	return provider.Provider{ID: "openai-1", Name: "OpenAI", Preset: provider.OpenAI,
		BaseURL: s.URL + "/v1", SpeechFormat: provider.FormatOpenAI}
}

func engine(t *testing.T, s *providertest.Server, opts cloud.Options) stt.Engine {
	t.Helper()
	e, err := cloud.New(openAI(s), "sk-good", "whisper-1", opts)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func feed(st stt.Stream, d time.Duration) {
	n := int(d.Seconds() * stt.SampleRate)
	for n > 0 {
		c := min(n, 1600)
		st.Accept(tone(c))
		n -= c
	}
}

// tone is c samples loud enough to count as speech.
func tone(c int) []float32 {
	b := make([]float32, c)
	for i := range b {
		b[i] = float32(0.1 * math.Sin(float64(i)*0.2))
	}
	return b
}

func TestSilenceIsNotUploaded(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sk-good")
	s.SetTranscript("Kubernetes, sherpa onnx", "")
	st := engine(t, s, cloud.Options{}).NewStream()
	st.Accept(make([]float32, 2*stt.SampleRate))
	text, err := st.Finish()
	if err != nil || text != "" || len(s.Requests()) != 0 {
		t.Fatalf("Finish = %q, %v; %d requests, want none", text, err, len(s.Requests()))
	}
}

func TestDictionaryEchoedBackIsDropped(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sk-good")
	e := engine(t, s, cloud.Options{})
	e.(stt.HotwordSetter).SetHotwords([]stt.Hotword{{Phrase: "Kubernetes"}, {Phrase: "sherpa onnx"}})
	for answer, want := range map[string]string{
		"Kubernetes, sherpa onnx.":         "",
		"Kubernetes":                       "Kubernetes",
		"deploy sherpa onnx on Kubernetes": "deploy sherpa onnx on Kubernetes",
	} {
		s.SetTranscript(answer, "")
		st := e.NewStream()
		feed(st, time.Second)
		if text, err := st.Finish(); err != nil || text != want {
			t.Errorf("answer %q: Finish = %q, %v; want %q", answer, text, err, want)
		}
	}
}

func code(t *testing.T, err error) string {
	t.Helper()
	var ce *cloud.Error
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want a *cloud.Error", err)
	}
	return ce.Code
}

func TestUploadsWAVWithModelPromptAndBearer(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sk-good")
	s.SetTranscript("hello Kubernetes", "")
	e := engine(t, s, cloud.Options{})
	e.(stt.HotwordSetter).SetHotwords([]stt.Hotword{{Phrase: "Kubernetes"}, {Phrase: "sherpa onnx", Boost: 2}})
	st := e.NewStream()
	feed(st, 2*time.Second)
	if st.LiveText() != "" {
		t.Fatalf("Live text = %q, want none", st.LiveText())
	}
	text, err := st.Finish()
	if err != nil || text != "hello Kubernetes" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
	r := s.Requests()[0]
	if r.Path != "/v1/audio/transcriptions" || r.Key != "sk-good" || r.Form["model"] != "whisper-1" ||
		r.Form["prompt"] != "Kubernetes, sherpa onnx" || r.AudioDuration != 2*time.Second {
		t.Fatalf("request = path %s key %s form %v duration %v", r.Path, r.Key, r.Form, r.AudioDuration)
	}
	if string(r.Audio[22:24]) != "\x01\x00" || string(r.Audio[24:28]) != "\x80\x3e\x00\x00" {
		t.Fatal("not 16 kHz mono")
	}
}

func TestNoPromptWithoutDictionary(t *testing.T) {
	s := providertest.New(t)
	st := engine(t, s, cloud.Options{}).NewStream()
	feed(st, time.Second)
	if _, err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Requests()[0].Form["prompt"]; ok {
		t.Fatal("empty prompt sent")
	}
}

func TestErrorKinds(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{{401, cloud.CodeRejectedKey}, {429, cloud.CodeRateLimited}, {500, cloud.CodeProvider}} {
		s := providertest.New(t)
		s.Fail(tc.status, "boom here")
		st := engine(t, s, cloud.Options{}).NewStream()
		feed(st, time.Second)
		_, err := st.Finish()
		if c := code(t, err); c != tc.code {
			t.Fatalf("%d: code %s, want %s", tc.status, c, tc.code)
		}
		if tc.code == cloud.CodeProvider && !strings.Contains(err.Error(), "boom here") {
			t.Fatalf("message %q lacks the Provider's", err)
		}
	}
}

func TestNetworkFailure(t *testing.T) {
	p := provider.Provider{ID: "x", Name: "X", BaseURL: "http://127.0.0.1:1/v1", SpeechFormat: provider.FormatOpenAI}
	e, _ := cloud.New(p, "k", "m", cloud.Options{})
	st := e.NewStream()
	feed(st, time.Second)
	_, err := st.Finish()
	if c := code(t, err); c != cloud.CodeNetwork {
		t.Fatalf("code %s", c)
	}
}

func TestTimeout(t *testing.T) {
	s := providertest.New(t)
	s.Stall(true)
	st := engine(t, s, cloud.Options{TimeLimit: func(time.Duration) time.Duration { return 50 * time.Millisecond }}).NewStream()
	feed(st, time.Second)
	_, err := st.Finish()
	if c := code(t, err); c != cloud.CodeTimeout {
		t.Fatalf("code %s", c)
	}
}

func TestTimeLimit(t *testing.T) {
	for audio, want := range map[time.Duration]time.Duration{
		0: 10 * time.Second, 5 * time.Second: 10 * time.Second, 10 * time.Second: 11 * time.Second,
		95 * time.Second: 19 * time.Second, 10 * time.Minute: 60 * time.Second,
	} {
		if got := cloud.TimeLimit(audio); got != want {
			t.Errorf("TimeLimit(%v) = %v, want %v", audio, got, want)
		}
	}
}

func TestTooLongIsRefusedWithoutUpload(t *testing.T) {
	s := providertest.New(t)
	st := engine(t, s, cloud.Options{}).NewStream()
	feed(st, cloud.MaxAudio+time.Second)
	_, err := st.Finish()
	if c := code(t, err); c != cloud.CodeTooLong {
		t.Fatalf("code %s", c)
	}
	if len(s.Requests()) != 0 {
		t.Fatal("uploaded anyway")
	}
}

type net struct{ online bool }

func (n net) Online() bool { return n.online }

func TestCheckStartRefusesOffline(t *testing.T) {
	s := providertest.New(t)
	e := engine(t, s, cloud.Options{Network: net{false}})
	err := e.(stt.StartChecker).CheckStart()
	if code(t, err) != cloud.CodeOffline || err.Error() != "Offline: cloud speech unavailable" {
		t.Fatalf("err = %v", err)
	}
	if err := engine(t, s, cloud.Options{Network: net{true}}).(stt.StartChecker).CheckStart(); err != nil {
		t.Fatal(err)
	}
	if err := engine(t, s, cloud.Options{}).(stt.StartChecker).CheckStart(); err != nil {
		t.Fatal(err)
	}
}

func TestSarvamNeedsTheVAD(t *testing.T) {
	_, err := cloud.New(provider.Provider{SpeechFormat: provider.FormatSarvam}, "k", "m", cloud.Options{})
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestProviderErrorNeverShowsTheKey(t *testing.T) {
	s := providertest.New(t)
	s.Fail(500, "bad header Authorization: Bearer sk-good (key sk-good)")
	st := engine(t, s, cloud.Options{}).NewStream()
	feed(st, time.Second)
	_, err := st.Finish()
	if err == nil || strings.Contains(err.Error(), "sk-good") {
		t.Fatalf("err = %v", err)
	}
}

func TestSarvamErrorNeverShowsTheKey(t *testing.T) {
	s := providertest.New(t)
	s.Fail(500, "subscription key sv-good is over quota")
	st := sarvamEngine(t, s, cloud.Options{}).NewStream()
	speak(st, time.Second)
	_, err := st.Finish()
	if err == nil || strings.Contains(err.Error(), "sv-good") {
		t.Fatalf("err = %v", err)
	}
}
