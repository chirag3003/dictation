// Package audio captures the microphone at 16 kHz mono float32.
package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/gen2brain/malgo"

	"github.com/chirag3003/dictation/internal/stt"
)

// Mic is the capture device. Open starts delivering audio to the callback;
// Close stops it. A Mic can be reopened.
type Mic struct {
	// Device is a substring of the capture device name; empty means the
	// default source.
	Device string

	mu     sync.Mutex
	ctx    *malgo.AllocatedContext
	device *malgo.Device
}

// Open starts capture. onFrames runs on the audio thread with a slice it
// must not keep.
func (m *Mic) Open(onFrames func([]float32)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.device != nil {
		return nil
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendPulseaudio, malgo.BackendAlsa}, malgo.ContextConfig{}, nil)
	if err != nil {
		return fmt.Errorf("audio: %w", err)
	}
	cfg := malgo.DefaultDeviceConfig(malgo.Capture)
	cfg.Capture.Format = malgo.FormatF32
	cfg.Capture.Channels = 1
	cfg.SampleRate = stt.SampleRate
	cfg.PeriodSizeInMilliseconds = 20
	if m.Device != "" {
		id, err := findDevice(ctx, m.Device)
		if err != nil {
			ctx.Uninit()
			ctx.Free()
			return err
		}
		cfg.Capture.DeviceID = id.Pointer()
	}

	var samples []float32
	dev, err := malgo.InitDevice(ctx.Context, cfg, malgo.DeviceCallbacks{
		Data: func(_, in []byte, frames uint32) {
			samples = decodeF32(samples[:0], in[:frames*4])
			onFrames(samples)
		},
	})
	if err != nil {
		ctx.Uninit()
		ctx.Free()
		return fmt.Errorf("audio: %w", err)
	}
	if err := dev.Start(); err != nil {
		dev.Uninit()
		ctx.Uninit()
		ctx.Free()
		return fmt.Errorf("audio: %w", err)
	}
	m.ctx, m.device = ctx, dev
	return nil
}

// Close stops capture and releases the device.
func (m *Mic) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.device == nil {
		return
	}
	m.device.Uninit()
	m.ctx.Uninit()
	m.ctx.Free()
	m.device, m.ctx = nil, nil
}

// IsOpen reports whether capture is running.
func (m *Mic) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.device != nil
}

func findDevice(ctx *malgo.AllocatedContext, name string) (malgo.DeviceID, error) {
	infos, err := ctx.Devices(malgo.Capture)
	if err != nil {
		return malgo.DeviceID{}, fmt.Errorf("audio: listing devices: %w", err)
	}
	for _, info := range infos {
		if strings.Contains(strings.ToLower(info.Name()), strings.ToLower(name)) {
			return info.ID, nil
		}
	}
	return malgo.DeviceID{}, fmt.Errorf("audio: no capture device matching %q", name)
}

func decodeF32(dst []float32, b []byte) []float32 {
	for i := 0; i+4 <= len(b); i += 4 {
		dst = append(dst, math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))
	}
	return dst
}

// RMS is the root-mean-square level of samples, 0..1.
func RMS(samples []float32) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, s := range samples {
		sum += float64(s) * float64(s)
	}
	return math.Sqrt(sum / float64(len(samples)))
}

// CaptureDevices lists the names of the capture devices, for the Hub's
// microphone picker. Mic.Device matches a substring of one of them.
func CaptureDevices() ([]string, error) {
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendPulseaudio, malgo.BackendAlsa}, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("audio: %w", err)
	}
	defer func() {
		ctx.Uninit()
		ctx.Free()
	}()
	infos, err := ctx.Devices(malgo.Capture)
	if err != nil {
		return nil, fmt.Errorf("audio: listing devices: %w", err)
	}
	out := make([]string, 0, len(infos))
	for _, info := range infos {
		out = append(out, info.Name())
	}
	return out, nil
}
