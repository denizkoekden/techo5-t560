//go:build dot && doppler

package speaker

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

// The Echo 1st gen's volume belongs behind the DSP. Fire OS plays at full level and gives one value,
// 0 to 175 in half dB with 127 for 0 dB, to the DAC's digital volume and to the DSP, whose equalizer and
// multiband limiter go by it. Turned down in front of the DSP instead, quiet music loses resolution, and
// the value stays where it starts, 115, so the top 30 dB are never played. Fire OS's audio service takes
// it over its own D-Bus (techo5-dot docs/hardware-doppler.md).
//
// One value holds for everything played, so a ring or a reply louder than the music raises it and the
// music is turned down here by as much, as on a panel (paths_panel.go).

// The audio service's bus, which the system image starts in Fire OS's root, and what it calls the volume.
// lipc-set-prop, Amazon's command for it, makes this same call and takes 200 to 400 ms about it, most of
// them to start.
const (
	volumeBus     = "unix:path=/stock/var/run/dbus/system_bus_socket"
	volumeService = "com.doppler.audio"
	volumePath    = "/default"
	volumeMethod  = volumeService + ".setrawVolumeInt"
)

// volumeLast keeps the last value for the system image, which sets it again before the amplifier comes on.
const volumeLast = "/run/techo5/volume.last"

// volumeLag is how long a sample takes from the write loop to the DSP: the pipe (21 ms) and the queue
// (96 ms), less what passing a value on takes.
const volumeLag = 110 * time.Millisecond

// volumeEarly is how much sooner than that the DSP is turned down after a ring, whose end brings the music
// in front of it back up: a little early is a short dip, a little late is the music at the ring's level.
const volumeEarly = 20 * time.Millisecond

// The volume goes to where it is turned in steps of volumeStride, 3 dB, one every volumeEvery, so the DSP's
// limiter follows a loud jump: the whole range takes under half a second. A ring's level goes at once, as
// the music in front of the DSP is turned down for it at the same moment.
const (
	volumeStride = 6
	volumeEvery  = 20 * time.Millisecond
)

// volumeSettle holds the first value back: the player starts at the top step and gets the saved one a
// moment later, and the top one is +24 dB.
const volumeSettle = 5 * time.Second

const (
	fullValue   = 127 // 0 dB at the DAC
	deviceLeast = 1   // muted music is silenced here, so a ring is not held at zero
)

// deviceValue is Fire OS's value for a step: measured as percent of full, 40 at 1 %, 110 at 35 % and
// then one for each percent, up to 175.
func deviceValue(step int) int {
	if step <= 0 {
		return 0
	}
	pct := math.Round(float64(min(step, VolumeSteps)) * 100 / VolumeSteps)
	if pct > 35 {
		return int(pct) + 75
	}
	return int(40 + (pct-1)*70/34)
}

// deviceDB is what a value does to the level.
func deviceDB(value int) float64 { return float64(value-fullValue) / 2 }

// mediaStep is the media volume, ringStep what a ring or a reply asks for now (0 when none does), and
// deviceStep what the DSP is at, the louder of the two.
var (
	volumeMu                        sync.Mutex
	mediaStep, ringStep, deviceStep atomic.Int32
)

func init() {
	mediaStep.Store(VolumeSteps)
	deviceStep.Store(VolumeSteps)
}

// gainForStep is the gain in front of the DSP: unity at the step the DSP is at, and the difference
// between the two for anything quieter.
func gainForStep(_ Output, step int) float32 {
	if step <= 0 {
		return 0
	}
	at := max(int(deviceStep.Load()), deviceLeast)
	return float32(math.Min(1, math.Pow(10, (deviceDB(deviceValue(step))-deviceDB(deviceValue(at)))/20)))
}

// moveDevice works out deviceStep again, and tells the DSP after wait, a little sooner for a lower one. It
// reports whether the step moved. glide takes the DSP there in steps. volumeMu is held.
func moveDevice(wait time.Duration, glide bool) bool {
	step := int32(max(int(mediaStep.Load()), int(ringStep.Load()), deviceLeast))
	was := deviceStep.Swap(step)
	if step < was {
		wait = max(0, wait-volumeEarly)
	}
	tellVolume(deviceValue(int(step)), wait, glide)
	return step != was
}

// volumeChanged is the media step moving.
func volumeChanged(step int) {
	volumeMu.Lock()
	defer volumeMu.Unlock()
	mediaStep.Store(int32(step))
	moveDevice(0, ringStep.Load() == 0)
}

// followRing is the write loop's word, every period, on whether something louder than the music sounds
// and at what step. The DSP is moved when the samples scaled for it get there.
func (p *Player) followRing(on bool, step int) {
	need := 0
	if on {
		need = max(0, min(step, VolumeSteps))
	}
	if int(ringStep.Swap(int32(need))) == need {
		return
	}
	volumeMu.Lock()
	defer volumeMu.Unlock()
	if moveDevice(volumeLag, false) && p.sink.Load() == nil {
		p.volume.Store(math.Float32bits(gainForStep(p.Output(), int(p.step.Load()))))
	}
}

// tellVolume sends a value after wait, unless a newer one is asked for by then. It never waits for the
// DSP: the write loop calls it. A variable for the tests.
var tellVolume = func(value int, wait time.Duration, glide bool) {
	volumeAsks <- volumeAsk{value, time.Now().Add(wait), glide}
}

type volumeAsk struct {
	value int
	due   time.Time
	glide bool
}

var volumeAsks = func() chan volumeAsk {
	c := make(chan volumeAsk, 16)
	go sendVolumes(c, sendVolume)
	return c
}()

// sendVolumes takes the DSP to the latest value from when it is due, at most one value every volumeEvery.
func sendVolumes(asks <-chan volumeAsk, send func(value int, rest bool) error) {
	var next volumeAsk
	last := time.Now().Add(volumeSettle - volumeEvery)
	sent, failing := -1, false
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	for {
		select {
		case a, ok := <-asks:
			if !ok {
				return
			}
			next = a
			timer.Reset(max(time.Until(a.due), time.Until(last.Add(volumeEvery)), 0))
		case <-timer.C:
			if next.value == sent {
				continue
			}
			value := next.value
			if next.glide && sent >= 0 {
				value = max(sent-volumeStride, min(value, sent+volumeStride))
			}
			last = time.Now()
			if err := send(value, value == next.value); err != nil {
				if !failing {
					slog.Warn("speaker: the volume did not reach the DSP; trying again", "err", err)
				}
				failing = true
				timer.Reset(time.Second)
				continue
			}
			sent, failing = value, false
			if value != next.value {
				timer.Reset(volumeEvery)
			}
		}
	}
}

var volumeConn *dbus.Conn // sendVolumes' alone

// sendVolume gives the audio service a value, and keeps it for the system image if it is the one the
// volume rests at. The service does not answer, so a call that went out is all there is to know.
func sendVolume(value int, rest bool) error {
	if rest {
		if err := os.WriteFile(volumeLast, fmt.Appendln(nil, value), 0o644); err != nil {
			return err
		}
	}
	if volumeConn == nil || !volumeConn.Connected() {
		c, err := dbus.Connect(volumeBus)
		if err != nil {
			return fmt.Errorf("speaker: the audio service's bus: %w", err)
		}
		volumeConn = c
	}
	return volumeConn.Object(volumeService, volumePath).Call(volumeMethod, dbus.FlagNoReplyExpected, int32(value)).Err
}
