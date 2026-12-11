package stt_test

import (
	"fmt"
	"testing"

	"github.com/chirag3003/dictation/internal/stt"
)

// fakeVAD treats non-zero samples as speech; a zero sample ends a segment.
type fakeVAD struct {
	cur    []float32
	ready  [][]float32
	closed *int
}

func (v *fakeVAD) Accept(samples []float32) {
	for _, x := range samples {
		if x != 0 {
			v.cur = append(v.cur, x)
		} else if len(v.cur) > 0 {
			v.ready = append(v.ready, v.cur)
			v.cur = nil
		}
	}
}

func (v *fakeVAD) Flush() {
	if len(v.cur) > 0 {
		v.ready = append(v.ready, v.cur)
		v.cur = nil
	}
}

func (v *fakeVAD) Pop() [][]float32 { r := v.ready; v.ready = nil; return r }
func (v *fakeVAD) Close()           { *v.closed++ }

// fakeRecognizer "recognizes" a segment as the number of samples in it.
type fakeRecognizer struct{ calls int }

func (r *fakeRecognizer) Recognize(samples []float32) string {
	r.calls++
	return fmt.Sprintf("n%d", len(samples))
}
func (r *fakeRecognizer) Close() {}

func speech(n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = 0.5
	}
	return s
}

func newEngine(rec *fakeRecognizer, closed *int) stt.Engine {
	return stt.NewSegmented("seg", rec, func() stt.VAD { return &fakeVAD{closed: closed} })
}

func TestSegmentedStreamDecodesEachVADSegmentAsLiveText(t *testing.T) {
	rec, closed := &fakeRecognizer{}, 0
	s := newEngine(rec, &closed).NewStream()

	s.Accept(speech(3))
	if got := s.LiveText(); got != "" {
		t.Fatalf("LiveText mid-segment = %q, want empty", got)
	}
	s.Accept(append(make([]float32, 2), speech(4)...))
	if got := s.LiveText(); got != "n3" {
		t.Fatalf("LiveText after first pause = %q, want n3", got)
	}
	s.Accept([]float32{0})
	if got := s.LiveText(); got != "n3 n4" {
		t.Fatalf("LiveText = %q, want %q", got, "n3 n4")
	}
	s.Close()
	if closed != 1 {
		t.Fatalf("VAD closed %d times, want 1", closed)
	}
}

func TestSegmentedStreamFinishDecodesTheLastSegment(t *testing.T) {
	rec, closed := &fakeRecognizer{}, 0
	s := newEngine(rec, &closed).NewStream()
	defer s.Close()

	s.Accept(speech(2))
	s.Accept([]float32{0})
	s.Accept(speech(5))
	if got, _ := s.Finish(); got != "n2 n5" {
		t.Fatalf("Finish = %q, want %q", got, "n2 n5")
	}
	if rec.calls != 2 {
		t.Fatalf("recognizer called %d times, want 2", rec.calls)
	}
}

func TestSegmentedStreamSilenceGivesEmptyTranscript(t *testing.T) {
	rec, closed := &fakeRecognizer{}, 0
	s := newEngine(rec, &closed).NewStream()
	defer s.Close()
	s.Accept(make([]float32, 100))
	if got, _ := s.Finish(); got != "" {
		t.Fatalf("Finish = %q, want empty", got)
	}
}
