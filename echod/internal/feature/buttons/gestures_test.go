package buttons

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/buttons"
)

// A double or triple tap of the home and touch keys reaches Home Assistant, as the action button's
// does; one of a volume key or the mute does not.
func TestGestureEvents(t *testing.T) {
	for _, c := range []struct {
		name buttons.Name
		want bool
	}{
		{buttons.Action, true}, {buttons.Home, true}, {buttons.Back, true}, {buttons.AppSwitch, true},
		{buttons.VolumeUp, false}, {buttons.VolumeDown, false}, {buttons.Mute, false},
	} {
		for kind, typ := range map[buttons.Kind]string{buttons.DoubleTap: DoublePress, buttons.TripleTap: TriplePress} {
			got, ok := eventType(buttons.Event{Name: c.name, Kind: kind})
			if ok != c.want || ok && got != typ {
				t.Errorf("eventType(%s %s) = %q, %v; want told %v", c.name, kind, got, ok, c.want)
			}
		}
	}
}
