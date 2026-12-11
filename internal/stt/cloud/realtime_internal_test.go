package cloud

import (
	"math"
	"testing"
)

func TestUpsamplerTurns16kInto24k(t *testing.T) {
	// A ramp stays a ramp: output k sits at input position 2k/3.
	var u upsampler
	var out []float32
	in := make([]float32, 16000)
	for i := range in {
		in[i] = float32(i) / 16000
	}
	for i := 0; i < len(in); i += 1600 {
		out = append(out, u.next(in[i:i+1600])...)
	}
	if len(out) < 23999 || len(out) > 24000 {
		t.Fatalf("%d samples out of 1 s, want 24000", len(out))
	}
	for k, v := range out {
		want := float64(k) * 2 / 3 / 16000
		if math.Abs(float64(v)-want) > 1e-6 {
			t.Fatalf("out[%d] = %v, want %v", k, v, want)
		}
	}
}
