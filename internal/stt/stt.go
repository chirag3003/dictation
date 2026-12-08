// Package stt defines the speech recognition engine interface.
package stt

// SampleRate is the audio rate every Engine expects: 16 kHz mono float32.
const SampleRate = 16000

// Engine is a loaded speech model that can recognize several Dictations,
// one Stream each.
type Engine interface {
	// Name identifies the loaded model, e.g. its catalogue ID.
	Name() string
	// NewStream starts recognizing a new Dictation.
	NewStream() Stream
	// Close releases the model.
	Close()
}

// Stream recognizes one Dictation. Its methods are not safe for concurrent
// use.
type Stream interface {
	// Accept pushes audio and decodes every chunk that is ready.
	Accept(samples []float32)
	// LiveText is the Live text so far.
	LiveText() string
	// Finish marks the end of input, decodes what remains and returns the
	// Transcript.
	Finish() string
	// Close releases the stream.
	Close()
}
