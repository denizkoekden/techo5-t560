package led

import (
	"os"
	"path/filepath"
	"testing"
)

// The Echo 1st gen's ring is found by its twelve LEDs' names, three on each of four chips, and a color
// goes out in the order the kernel lists the channels. Clockwise from the front is down through q3 to q1,
// then down from q4.
func TestTheEcho1RingIsTwelveLEDsOnFourChips(t *testing.T) {
	dir := t.TempDir()
	dirs := quadRing(dir)
	if len(dirs) != Segments || dirs[0] != filepath.Join(dir, "q3:channel2") ||
		dirs[8] != filepath.Join(dir, "q1:channel0") || dirs[9] != filepath.Join(dir, "q4:channel2") {
		t.Fatalf("names %v", dirs)
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Skip("this host allows no colon in a name")
		}
		for name, v := range map[string]string{"multi_intensity": "0 0 0\n", "multi_index": "green blue red\n",
			"brightness": "0\n", "max_brightness": "255\n", "trigger": "[none]\n"} {
			if err := os.WriteFile(filepath.Join(d, name), []byte(v), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	r, ok := newClassRingOf(dirs)
	if !ok {
		t.Fatal("no ring")
	}
	if err := r.SetSegment(11, Color{R: 10, G: 20, B: 30}); err != nil {
		t.Fatal(err)
	}
	if got := readAttr(t, dirs[11]+"/multi_intensity"); got != "20 30 10" {
		t.Errorf("last LED's intensities %q, want green, blue, red", got)
	}

	if err := os.RemoveAll(dirs[7]); err != nil {
		t.Fatal(err)
	}
	if _, ok := newClassRingOf(dirs); ok {
		t.Error("a ring with an LED missing was taken")
	}
}
