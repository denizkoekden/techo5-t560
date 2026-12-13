package buttons

import (
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/input"
)

// A knob a board names is heard as taps of a button, either way: the first step at once, the ones after
// it together, with how many they were. An axis it does not name stays quiet, and a count no hand could
// turn is cut short.
func TestAKnobIsReportedAsTaps(t *testing.T) {
	defer func(m map[uint16]dial) { dials = m }(dials)
	dials = map[uint16]dial{0: {down: VolumeDown, up: VolumeUp}}
	synctest.Test(t, func(t *testing.T) {
		c := &Controller{}
		var got []Event
		c.Events.Listen(func(e Event) { got = append(got, e) })
		turn := func(code uint16, v int32) { c.turned(input.Event{Type: input.EvRel, Code: code, Value: v}) }
		check := func(want ...Event) {
			t.Helper()
			synctest.Wait()
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
			got = nil
		}
		up := func(n int) Event { return Event{Name: VolumeUp, Kind: Tap, Steps: n} }
		down := func(n int) Event { return Event{Name: VolumeDown, Kind: Tap, Steps: n} }

		turn(0, 1)
		check(up(1))
		for range 4 {
			turn(0, 1)
		}
		check()
		time.Sleep(turnEvery)
		check(up(4))
		turn(0, -2)
		turn(0, 1)
		time.Sleep(turnEvery)
		check(down(1))
		turn(0, 1) // there and back again is no turn
		turn(0, -1)
		time.Sleep(turnEvery)
		check()

		turn(0, -1) // it rested, so the next step is at once again
		check(down(1))
		time.Sleep(turnEvery)
		turn(8, 1)
		check()
		turn(0, 5000)
		check(up(maxTurn))
		time.Sleep(turnEvery)
	})
}
