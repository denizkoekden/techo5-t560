//go:build (!dot && !spot && !panel) || donut || cannoli

package mic

import (
	"math"
	"testing"
)

// The DC blocker settles a constant offset to nothing and lets speech-band tones through.
func TestDCBlock(t *testing.T) {
	c := &pairedCapture{k: &athenaKernel{dcBlock: true}, micRate: 48000}
	var last float32
	for i := 0; i < 48000; i++ {
		last = c.dc(0, -0.04)
	}
	if math.Abs(float64(last)) > 1e-4 {
		t.Errorf("offset left after a second: %v", last)
	}
	c = &pairedCapture{k: &athenaKernel{dcBlock: true}, micRate: 48000}
	var peak float64
	for i := 0; i < 48000; i++ {
		x := float32(0.5*math.Sin(2*math.Pi*300*float64(i)/48000)) - 0.04
		y := c.dc(0, x)
		if i > 24000 {
			peak = math.Max(peak, math.Abs(float64(y)))
		}
	}
	if peak < 0.48 || peak > 0.52 {
		t.Errorf("a 300 Hz tone of 0.5 came out at %v", peak)
	}
	c = &pairedCapture{k: &athenaKernel{dcBlock: true}, micRate: 48000}
	for i := 0; i < 48000*3/10; i++ {
		if y := c.dc(0, 0.9); y != 0 {
			t.Fatalf("sample %d of the settling time came out as %v", i, y)
		}
	}
	c = &pairedCapture{k: &athenaKernel{}, micRate: 48000}
	if y := c.dc(0, 0.25); y != 0.25 {
		t.Errorf("without dcBlock the sample changed: %v", y)
	}
}
