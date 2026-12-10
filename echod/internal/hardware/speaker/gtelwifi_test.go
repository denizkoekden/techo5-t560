//go:build !dot && !spot && !panel

package speaker

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// On the Galaxy Tab E the start is its own UCM values: both DACs into the speaker with the amplifier
// on, at the gains the listening test settled on, and nothing of another board's.
func TestTheGalaxyTabEStartsWithItsOwnControls(t *testing.T) {
	defer func(b string) { layout.Board = b }(layout.Board)
	layout.Board = "gtelwifi"
	want := map[string]int32{
		"SPKL Mixer DACL Switch": 1, "SPKL Mixer DACR Switch": 1, "Speaker Switch": 1,
		"DAC Playback Volume": 7, "Speaker Playback Volume": 14,
	}
	got := map[string]int32{}
	for _, k := range boardInit() {
		got[k.name] = k.level
	}
	for name, level := range want {
		if l, ok := got[name]; !ok || l != level {
			t.Errorf("%s: %d (set %v), want %d", name, l, ok, level)
		}
	}
	if _, ok := got["Speaker Safe Mode A"]; ok {
		t.Error("the 2nd gen Show 8's safe mode control is written on the Galaxy Tab E")
	}
	if got := onGtelwifi(0, 23); got != 0 {
		t.Errorf("onGtelwifi picked %d on the Galaxy Tab E", got)
	}
	layout.Board = "cronos"
	if got := onGtelwifi(0, 23); got != 23 {
		t.Errorf("onGtelwifi picked %d on a Show 5", got)
	}
}
