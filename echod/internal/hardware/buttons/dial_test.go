package buttons

import (
	"reflect"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/input"
)

// A knob a board names is heard as a tap of a button for every step, either way; an axis it does not
// name stays quiet, and a count no hand could turn is cut short.
func TestAKnobIsReportedAsTaps(t *testing.T) {
	defer func(m map[uint16]dial) { dials = m }(dials)
	dials = map[uint16]dial{0: {down: VolumeDown, up: VolumeUp}}
	c := &Controller{}
	var got []Event
	c.Events.Listen(func(e Event) { got = append(got, e) })

	c.turned(input.Event{Type: input.EvRel, Code: 0, Value: 1})
	c.turned(input.Event{Type: input.EvRel, Code: 0, Value: -2})
	c.turned(input.Event{Type: input.EvRel, Code: 8, Value: 1})
	want := []Event{{VolumeUp, Tap}, {VolumeDown, Tap}, {VolumeDown, Tap}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	got = nil
	c.turned(input.Event{Type: input.EvRel, Code: 0, Value: 5000})
	if len(got) != maxTurn {
		t.Fatalf("%d taps for a glitch, want %d", len(got), maxTurn)
	}
}
