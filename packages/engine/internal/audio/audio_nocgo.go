//go:build !cgo

package audio

import "errors"

var errNoAudio = errors.New("audio: microphone capture requires cgo")

// Mic is the capture device stub when built without cgo.
type Mic struct {
	Device string
}

func (m *Mic) Open(func([]float32)) error { return errNoAudio }
func (m *Mic) Close()                     {}

func CaptureDevices() ([]string, error) { return nil, errNoAudio }

