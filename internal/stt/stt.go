// Package stt defines the speech recognition engine interface.
package stt

import "errors"

// SampleRate is the audio rate every Engine expects: 16 kHz mono float32.
const SampleRate = 16000

// Transcript is the text a Stream recognized for one Dictation.
type Transcript = string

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
	// Transcript, or an error when recognition failed (Local engines never
	// fail).
	Finish() (Transcript, error)
	// Close releases the stream.
	Close()
}

// HotwordSetter is an Engine that can change its hotwords (the Personal
// dictionary) without reloading its model. Dictations already started
// keep the hotwords they began with.
type HotwordSetter interface {
	// SetHotwords favours hws in Dictations started from now on. It
	// returns ErrReloadNeeded when the loaded model cannot take them.
	SetHotwords(hws []Hotword) error
}

// ErrReloadNeeded is returned by SetHotwords when only loading the model
// again can apply the hotwords.
var ErrReloadNeeded = errors.New("stt: hotwords need a model reload")

// LanguageReporter is a Stream that knows the language it recognized, as an
// ISO 639-1 code. Streams of Local models that do not detect one need not
// implement it; the language is then unknown (empty).
type LanguageReporter interface {
	// Language is valid after Finish.
	Language() string
}

// StartChecker is an Engine that can refuse a Dictation before it starts,
// such as a Cloud engine while the system is offline.
type StartChecker interface {
	CheckStart() error
}

// Remote is an Engine that runs in the Cloud (ADR 0007).
type Remote interface {
	// Where names the Provider and model, e.g. "OpenAI · whisper-1".
	Where() string
}

// CodedError is a recognition error with a code for the Overlay, such as
// "offline" or "rate-limited".
type CodedError interface {
	error
	ErrorCode() string
}
