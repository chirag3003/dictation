package audio

import (
	"sync"
	"time"

	"github.com/chirag3003/dictation/internal/stt"
)

// WAVMic stands in for the microphone in end-to-end tests: each Open plays
// the samples in real time, followed by silence until Close.
type WAVMic struct {
	Samples []float32

	mu   sync.Mutex
	stop chan struct{}
}

func (m *WAVMic) Open(onFrames func([]float32)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stop != nil {
		return nil
	}
	stop := make(chan struct{})
	m.stop = stop
	go func() {
		const period = 20 * time.Millisecond
		n := stt.SampleRate * int(period/time.Millisecond) / 1000
		silence := make([]float32, n)
		tick := time.NewTicker(period)
		defer tick.Stop()
		for i := 0; ; i += n {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			if i < len(m.Samples) {
				onFrames(m.Samples[i:min(i+n, len(m.Samples))])
			} else {
				onFrames(silence)
			}
		}
	}()
	return nil
}

func (m *WAVMic) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stop != nil {
		close(m.stop)
		m.stop = nil
	}
}
