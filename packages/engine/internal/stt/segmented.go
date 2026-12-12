package stt

import "strings"

// VAD splits audio into speech segments (voice-activity detection). Its
// methods are not safe for concurrent use.
type VAD interface {
	// Accept pushes audio.
	Accept(samples []float32)
	// Flush ends the input, so speech still open becomes a segment.
	Flush()
	// Pop returns the segments completed since the last call.
	Pop() [][]float32
	// Close releases the detector.
	Close()
}

// Recognizer decodes one whole segment of audio with a non-streaming model.
type Recognizer interface {
	Recognize(samples []float32) string
	Close()
}

// NewSegmented makes an Engine from a non-streaming model: each Dictation
// gets its own VAD, and every speech segment it finds is decoded as soon as
// the speaker pauses, so Live text grows one phrase at a time and Finish
// only decodes the last phrase.
func NewSegmented(name string, rec Recognizer, newVAD func() VAD) Engine {
	return &segmentedEngine{name: name, rec: rec, newVAD: newVAD}
}

type segmentedEngine struct {
	name   string
	rec    Recognizer
	newVAD func() VAD
}

func (e *segmentedEngine) Name() string { return e.name }

// SetHotwords implements HotwordSetter: non-streaming models take no
// hotwords, so there is nothing to apply and nothing to reload.
func (e *segmentedEngine) SetHotwords([]Hotword) error { return nil }
func (e *segmentedEngine) Close()                      { e.rec.Close() }

func (e *segmentedEngine) NewStream() Stream {
	return &segmentedStream{rec: e.rec, vad: e.newVAD()}
}

type segmentedStream struct {
	rec   Recognizer
	vad   VAD
	texts []string
}

func (s *segmentedStream) Accept(samples []float32) {
	if len(samples) == 0 {
		return
	}
	s.vad.Accept(samples)
	s.decode()
}

func (s *segmentedStream) decode() {
	for _, seg := range s.vad.Pop() {
		if t := strings.TrimSpace(s.rec.Recognize(seg)); t != "" {
			s.texts = append(s.texts, t)
		}
	}
}

func (s *segmentedStream) LiveText() string { return strings.Join(s.texts, " ") }

func (s *segmentedStream) Finish() (Transcript, error) {
	s.vad.Flush()
	s.decode()
	return s.LiveText(), nil
}

func (s *segmentedStream) Close() { s.vad.Close() }
