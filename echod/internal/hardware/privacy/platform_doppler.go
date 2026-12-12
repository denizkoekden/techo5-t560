//go:build dot && doppler

package privacy

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/i2c"
	"github.com/HuskerMinion/techo5/echod/internal/lib/input"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// The Echo 1st gen's mute is a latch in the hardware that disconnects the microphones. Its state is on
// gpio_70, high while they are connected, which the mainline device tree gives to gpio-keys as an
// active-low KEY_MUTE: the key reads as held for as long as the microphones are cut. Software moves the
// latch with a 20 ms low pulse on one of two lines, the INT pins of two of the ring's LP5523 LED drivers
// used as outputs: the chip at 0x33 connects the microphones and the one at 0x35 cuts them.
//
// What the button does to the latch has not been seen yet, so a press is followed (Observe) and never
// acted on: either way the latch says what is so.
const (
	keyMute = 113

	latchBus        = 1 // i2c2 in the manual, i2c-1 in Linux
	latchConnect    = 0x33
	latchCut        = 0x35
	latchReg        = 0x3b // LP5523 GPO register: 5 drives INT high, 4 low
	latchHigh       = 5
	latchLow        = 4
	latchPulse      = 20 * time.Millisecond
	latchSettleTime = 100 * time.Millisecond
)

// latchRead and latchMove are the hardware. Tests replace them.
var (
	latchRead = func() (bool, error) {
		dev, err := input.Find("gpio-keys")
		if err != nil {
			return false, fmt.Errorf("privacy: %w", err)
		}
		defer dev.Close()
		return dev.Key(keyMute)
	}

	latchMove = func(muted bool) error {
		addr := uint8(latchConnect)
		if muted {
			addr = latchCut
		}
		// Forced, because the LED driver owns the address. It never touches this register.
		bus, err := i2c.Open(latchBus, addr, true)
		if err != nil {
			return fmt.Errorf("privacy: %w", err)
		}
		defer bus.Close()
		if err := bus.WriteReg(latchReg, latchLow); err != nil {
			return fmt.Errorf("privacy: %w", err)
		}
		time.Sleep(latchPulse)
		if err := bus.WriteReg(latchReg, latchHigh); err != nil {
			return fmt.Errorf("privacy: %w", err)
		}
		return nil
	}
)

type latch struct{}

func (latch) Get() (bool, error) { return latchRead() }

// Set moves the latch and checks that it went: the pulse has no answer of its own, and a mute that did
// not take must not be reported as one.
func (l latch) Set(muted bool) error {
	switch is, err := l.Get(); {
	case err != nil:
		return err
	case is == muted:
		return nil
	}
	if err := latchMove(muted); err != nil {
		return err
	}
	time.Sleep(latchSettleTime)
	switch is, err := l.Get(); {
	case err != nil:
		return err
	case is != muted:
		return fmt.Errorf("privacy: the microphone latch did not move (muted %v, asked %v)", is, muted)
	}
	return nil
}

func (l latch) Toggle() (bool, error) {
	is, err := l.Get()
	if err != nil {
		return false, err
	}
	return !is, l.Set(!is)
}

func (latch) HardwareActs(bool) bool { return true }

func (latch) Lag() time.Duration { return latchSettleTime }

// Observe calls fn whenever the latch has moved, whoever moved it.
func (latch) Observe(fn func()) (cancel func()) {
	var stop atomic.Bool
	var current atomic.Pointer[input.Device]
	safe.Go("mute latch watch", func() {
		for !stop.Load() {
			dev, err := input.Find("gpio-keys")
			if err != nil {
				time.Sleep(5 * time.Second)
				continue
			}
			current.Store(dev)
			for !stop.Load() {
				e, err := dev.Read()
				if err != nil {
					break
				}
				if e.Type == input.EvKey && e.Code == keyMute {
					fn()
				}
			}
			_ = dev.Close()
			if !stop.Load() {
				time.Sleep(time.Second)
			}
		}
	})
	return func() {
		stop.Store(true)
		if dev := current.Load(); dev != nil {
			_ = dev.Close()
		}
	}
}

// noLED stands in for a mute light: the ring shows the mute.
type noLED struct{}

func (noLED) SetBright(bool) error  { return nil }
func (noLED) Bright() (bool, error) { return true, nil }

func platformMute() (Mute, error) { return latch{}, nil }

func platformLight() (LED, error) { return noLED{}, nil }

// Nothing to seed: the hardware holds the microphones (platform_dot.go).
func seedSoftwareCut(bool) {}
