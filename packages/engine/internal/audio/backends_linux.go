//go:build linux && cgo

package audio

import "github.com/gen2brain/malgo"

func captureBackends() []malgo.Backend {
	return []malgo.Backend{malgo.BackendPulseaudio, malgo.BackendAlsa}
}

