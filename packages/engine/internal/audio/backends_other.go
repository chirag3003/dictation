//go:build !linux && cgo

package audio

import "github.com/gen2brain/malgo"

// captureBackends returns nil on Windows and macOS so miniaudio selects the
// native backend (WASAPI on Windows, CoreAudio on macOS).
func captureBackends() []malgo.Backend { return nil }

