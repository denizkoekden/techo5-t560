package diag

import (
	"context"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
)

// powerSupplies is where the kernel lists batteries and chargers.
const powerSupplies = "/sys/class/power_supply"

// batteryEvery is how often the battery is read. The current is what says whether the power on the
// cable carries the device, and it settles within a few seconds of a change at the plug; half a minute
// catches a weak supply without filling the recorder, since a reading is only published when it moved.
const batteryEvery = 30 * time.Second

// The deadbands a reading has to move by before it is published again, and how long an unmoved reading
// may go unpublished: the current wanders by a few milliamps from one read to the next.
const (
	currentStep = 15   // mA
	voltageStep = 0.01 // V
	republish   = 10 * time.Minute
)

// heldBand is how close to nothing the battery's current has to be for the power on the cable to count
// as carrying the device: the fuel gauge reads a few tens of milliamps either side of zero at rest.
const heldBand = 50 // mA

// Battery states as Home Assistant shows them. Held is a charge limit at work: the charger holds the
// battery where it is and the cable carries the device. Too weak is the cable's supply falling short,
// so the battery makes up the rest and runs down although something is plugged in.
const (
	stateOnBattery = "On battery"
	stateCharging  = "Charging"
	stateHeld      = "Held"
	stateTooWeak   = "Supply too weak"
)

// battery is the battery and its charger as the kernel's power_supply class reports them, on a board
// that has one (the Galaxy Tab E; no Echo does). It only reads: what to charge to is gtelwifi-power's,
// in the image, and this shows whether it works where the device hangs.
type battery struct {
	root    string
	cell    string // the Battery supply's directory
	charger string // the USB or Mains supply's, "" when none reports online

	level   *esphome.Sensor
	voltage *esphome.Sensor
	current *esphome.Sensor
	limit   *esphome.Sensor
	state   *esphome.TextSensor
	plugged *esphome.BinarySensor

	sent    batteryReading
	sentAt  time.Time
	sentAny bool
	// pending is a state seen once; it is published when the next reading agrees, so a current
	// wandering across a band's edge does not fill the logbook.
	pending string
}

// batteryReading is one read of the supplies. A field the kernel did not give is NaN, or for plugged
// false with pluggedKnown false.
type batteryReading struct {
	level, volts, milliamps, limit float64
	plugged, pluggedKnown          bool
}

// newBattery finds the battery and its charger under root. It returns nil when there is no battery,
// so a device without one is offered no sensors that could never have a value.
func newBattery(root string) *battery {
	b := &battery{root: root}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		switch readText(dir, "type") {
		case "Battery":
			if b.cell == "" {
				b.cell = dir
			}
		case "USB", "Mains":
			// The charger is the supply that says whether it is plugged in; with several (a USB and a
			// Mains supply from the same charger), the one that carries the charge voltage.
			if _, err := os.Stat(filepath.Join(dir, "online")); err != nil {
				continue
			}
			if b.charger == "" || fileExists(dir, "constant_charge_voltage") {
				b.charger = dir
			}
		}
	}
	if b.cell == "" {
		return nil
	}

	b.level = &esphome.Sensor{
		Base:        esphome.Base{ObjectID: "battery_level", Name: "Battery", Icon: "mdi:battery"},
		Unit:        "%",
		DeviceClass: "battery",
		StateClass:  esphome.StateClassMeasurement,
	}
	b.current = &esphome.Sensor{
		Base:        esphome.Base{ObjectID: "battery_current", Name: "Battery current", Icon: "mdi:current-dc"},
		Unit:        "mA",
		DeviceClass: "current",
		StateClass:  esphome.StateClassMeasurement,
	}
	b.state = &esphome.TextSensor{
		Base: esphome.Base{ObjectID: "battery_state", Name: "Battery state", Icon: "mdi:battery-charging"},
	}
	b.voltage = &esphome.Sensor{
		Base: esphome.Base{
			ObjectID: "battery_voltage", Name: "Battery voltage", Icon: "mdi:flash-triangle-outline",
			Category: esphome.CategoryDiagnostic,
		},
		Unit:        "V",
		DeviceClass: "voltage",
		StateClass:  esphome.StateClassMeasurement,
		Decimals:    2,
	}
	if b.charger != "" {
		b.plugged = &esphome.BinarySensor{
			Base:        esphome.Base{ObjectID: "battery_plugged", Name: "Power plugged in", Icon: "mdi:power-plug"},
			DeviceClass: "plug",
		}
		if fileExists(b.charger, "constant_charge_voltage") {
			b.limit = &esphome.Sensor{
				Base: esphome.Base{
					ObjectID: "battery_charge_limit", Name: "Battery charge limit", Icon: "mdi:battery-lock",
					Category: esphome.CategoryDiagnostic,
				},
				Unit:        "V",
				DeviceClass: "voltage",
				StateClass:  esphome.StateClassMeasurement,
				Decimals:    2,
			}
		}
	}
	slog.Info("battery found", "battery", filepath.Base(b.cell), "charger", filepath.Base(b.charger))
	return b
}

func (b *battery) entities() []esphome.Entity {
	if b == nil {
		return nil
	}
	out := []esphome.Entity{b.level, b.current, b.state, b.voltage}
	if b.plugged != nil {
		out = append(out, b.plugged)
	}
	if b.limit != nil {
		out = append(out, b.limit)
	}
	return out
}

// follow reads the battery every batteryEvery until ctx ends.
func (b *battery) follow(ctx context.Context) {
	if b == nil {
		return
	}
	for {
		b.sample(time.Now())
		t := time.NewTimer(batteryEvery)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// read takes one reading of the supplies.
func (b *battery) read() batteryReading {
	r := batteryReading{
		level:     readNumber(b.cell, "capacity", 1),
		volts:     readNumber(b.cell, "voltage_now", 1e6),
		milliamps: readNumber(b.cell, "current_now", 1e3),
		limit:     math.NaN(),
	}
	if b.charger != "" {
		if on := readText(b.charger, "online"); on != "" {
			r.plugged, r.pluggedKnown = on != "0", true
		}
		if b.limit != nil {
			r.limit = readNumber(b.charger, "constant_charge_voltage", 1e6)
		}
	}
	return r
}

// sample reads the supplies and publishes what moved.
func (b *battery) sample(now time.Time) {
	r := b.read()
	stale := !b.sentAny || now.Sub(b.sentAt) >= republish

	if moved(r.level, b.sent.level, 1, stale) {
		b.level.Set(float32(r.level))
		b.sent.level = r.level
	}
	if moved(r.milliamps, b.sent.milliamps, currentStep, stale) {
		b.current.Set(float32(math.Round(r.milliamps)))
		b.sent.milliamps = r.milliamps
	}
	if moved(r.volts, b.sent.volts, voltageStep, stale) {
		b.voltage.Set(float32(r.volts))
		b.sent.volts = r.volts
	}
	if b.limit != nil && moved(r.limit, b.sent.limit, voltageStep, stale) {
		b.limit.Set(float32(r.limit))
		b.sent.limit = r.limit
	}
	if b.plugged != nil && r.pluggedKnown && (stale || r.plugged != b.sent.plugged || !b.sent.pluggedKnown) {
		b.plugged.Set(r.plugged)
		b.sent.plugged, b.sent.pluggedKnown = r.plugged, true
	}

	// The state goes out at once when it is the first, or when the plug changed (that is no wandering
	// current); otherwise only when two readings in a row agree on it.
	s := batteryState(r)
	switch {
	case s == "":
	case !b.sentAny || b.state.Get() == "" || s == b.state.Get():
		if s != b.state.Get() || stale {
			b.state.Set(s)
		}
		b.pending = ""
	case s == stateOnBattery || b.state.Get() == stateOnBattery || s == b.pending:
		b.state.Set(s)
		b.pending = ""
	default:
		b.pending = s
	}

	if stale {
		b.sentAt, b.sentAny = now, true
	}
}

// batteryState is what the reading says about the supply: on the battery alone, charging, held by a
// charge limit with the cable carrying the device, or plugged in but too weak to carry it. "" when the
// current is not known.
func batteryState(r batteryReading) string {
	if r.pluggedKnown && !r.plugged {
		return stateOnBattery
	}
	if math.IsNaN(r.milliamps) {
		return ""
	}
	switch {
	case !r.pluggedKnown && r.milliamps < -heldBand:
		return stateOnBattery
	case r.milliamps > heldBand:
		return stateCharging
	case r.milliamps >= -heldBand:
		return stateHeld
	default:
		return stateTooWeak
	}
}

// moved is whether a reading should be published: it is known and either nothing was sent before, it
// has been long enough, or it moved by at least step from what was sent.
func moved(now, sent, step float64, stale bool) bool {
	if math.IsNaN(now) {
		return false
	}
	return stale || math.IsNaN(sent) || math.Abs(now-sent) >= step-1e-9
}

func readText(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// readNumber reads a sysfs integer and divides it by scale; NaN when it is missing or not a number.
func readNumber(dir, name string, scale float64) float64 {
	v, err := strconv.ParseFloat(readText(dir, name), 64)
	if err != nil {
		return math.NaN()
	}
	return v / scale
}

func fileExists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}
