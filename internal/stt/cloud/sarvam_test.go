package cloud_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
	"github.com/chirag3003/dictation/internal/stt"
	"github.com/chirag3003/dictation/internal/stt/cloud"
)

// fakeVAD ends a segment at every zero sample: speech is non-zero audio.
type fakeVAD struct {
	cur  []float32
	segs [][]float32
}

func (v *fakeVAD) Accept(samples []float32) {
	for _, x := range samples {
		if x == 0 {
			v.Flush()
		} else {
			v.cur = append(v.cur, x)
		}
	}
}
func (v *fakeVAD) Flush() {
	if len(v.cur) > 0 {
		v.segs = append(v.segs, v.cur)
		v.cur = nil
	}
}
func (v *fakeVAD) Pop() [][]float32 { s := v.segs; v.segs = nil; return s }
func (v *fakeVAD) Close()           {}

func sarvam(s *providertest.Server) provider.Provider {
	return provider.Provider{ID: "sarvam-1", Name: "Sarvam", Preset: provider.Sarvam,
		BaseURL: s.URL + "/v2", SpeechFormat: provider.FormatSarvam}
}

func sarvamEngine(t *testing.T, s *providertest.Server, opts cloud.Options) stt.Engine {
	t.Helper()
	opts.VAD = func() stt.VAD { return &fakeVAD{} }
	e, err := cloud.New(sarvam(s), "sv-good", "saaras:v4", opts)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// speak feeds d of speech, then a pause (one zero sample).
func speak(st stt.Stream, d time.Duration) {
	n := int(d.Seconds() * stt.SampleRate)
	for n > 0 {
		c := min(n, 1600)
		b := make([]float32, c)
		for i := range b {
			b[i] = 0.1
		}
		st.Accept(b)
		n -= c
	}
	st.Accept([]float32{0})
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

func TestSarvamRequest(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sv-good")
	s.SetTranscript("नमस्ते", "hi-IN")
	e := sarvamEngine(t, s, cloud.Options{})
	st := e.NewStream()
	speak(st, 2*time.Second)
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
	if r.Path != "/speech-to-text" || r.Key != "sv-good" || r.Header.Get("Authorization") != "" {
		t.Fatalf("request %s key %q", r.Path, r.Key)
	}
	if r.Form["model"] != "saaras:v4" || r.Form["mode"] != "transcribe" {
		t.Fatalf("form %v", r.Form)
	}
	if _, ok := r.Form["language_code"]; ok {
		t.Fatal("sent a language code")
	}
	if _, ok := r.Form["keyterms"]; ok {
		t.Fatal("sent key terms without a dictionary")
	}
	if r.AudioDuration < 1900*time.Millisecond || r.AudioDuration > 2100*time.Millisecond {
		t.Fatalf("audio %v", r.AudioDuration)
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
	speak(st, time.Second)
	if _, err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	var terms []string
	if err := json.Unmarshal([]byte(s.Requests()[0].Form["keyterms"]), &terms); err != nil {
		t.Fatal(err)
	}
	if len(terms) != 50 || terms[0] != "w59" || terms[49] != "w10" {
		t.Fatalf("terms = %v", terms)
	}
	if slices.ContainsFunc(terms, func(x string) bool { return len(x) > 64 }) {
		t.Fatal("a term over 64 characters")
	}
}

func TestSarvamMergesPausesIntoPiecesUpTo30sAndJoinsInOrder(t *testing.T) {
	s := providertest.New(t)
	s.RejectOver30s(true)
	s.SetTranscript("piece", "en-IN")
	e := sarvamEngine(t, s, cloud.Options{})
	st := e.NewStream()
	speak(st, 10*time.Second)
	speak(st, 15*time.Second) // 25 s so far: still one piece, not sent
	time.Sleep(50 * time.Millisecond)
	if n := len(s.Requests()); n != 0 {
		t.Fatalf("%d requests before the piece is full", n)
	}
	speak(st, 10*time.Second) // does not fit: the 25 s piece goes
	waitFor(t, func() bool { return len(s.Requests()) == 1 })
	waitFor(t, func() bool { return st.LiveText() == "piece" })
	speak(st, 45*time.Second) // 10 s piece goes; one pause-less stretch cut at 30 s
	waitFor(t, func() bool { return len(s.Requests()) == 3 })
	st.Accept(make([]float32, 100))
	text, err := st.Finish() // the last 15 s
	if err != nil || text != "piece piece piece piece" {
		t.Fatalf("Finish = %q, %v", text, err)
	}
	var got []time.Duration
	for _, r := range s.Requests() {
		got = append(got, r.AudioDuration.Round(time.Second))
	}
	want := []time.Duration{25 * time.Second, 10 * time.Second, 30 * time.Second, 15 * time.Second}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("pieces %v, want %v", got, want)
	}
	if st.(stt.LanguageReporter).Language() != "en" {
		t.Fatal("language")
	}
}

func TestSarvamFailedPieceFailsTheDictation(t *testing.T) {
	s := providertest.New(t)
	s.Fail(http.StatusForbidden, "bad key")
	e := sarvamEngine(t, s, cloud.Options{})
	st := e.NewStream()
	speak(st, time.Second)
	speak(st, time.Second)
	if _, err := st.Finish(); code(t, err) != cloud.CodeRejectedKey {
		t.Fatalf("err = %v", err)
	}
}

func TestSarvamSilenceSendsNothing(t *testing.T) {
	s := providertest.New(t)
	st := sarvamEngine(t, s, cloud.Options{}).NewStream()
	st.Accept(make([]float32, stt.SampleRate))
	if text, err := st.Finish(); text != "" || err != nil || len(s.Requests()) != 0 {
		t.Fatalf("Finish = %q, %v", text, err)
	}
}

func TestSarvamCheckStartRefusesOffline(t *testing.T) {
	s := providertest.New(t)
	e := sarvamEngine(t, s, cloud.Options{Network: net{false}})
	if code(t, e.(stt.StartChecker).CheckStart()) != cloud.CodeOffline {
		t.Fatal()
	}
}
