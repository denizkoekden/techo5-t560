package diag

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// supplies makes a power_supply tree like the Galaxy Tab E's: the fuel gauge's battery and the
// SMB358's USB supply with its charge voltage.
func supplies(t *testing.T, milliamps int, online bool) string {
	t.Helper()
	root := t.TempDir()
	write := func(dir, name, v string) {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, name), []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("battery", "type", "Battery")
	write("battery", "capacity", "93")
	write("battery", "voltage_now", "3977611")
	write("battery", "current_now", itoa(milliamps*1000))
	write("smb347-usb", "type", "USB")
	on := "0"
	if online {
		on = "1"
	}
	write("smb347-usb", "online", on)
	write("smb347-usb", "constant_charge_voltage", "4000000")
	return root
}

func itoa(v int) string { return strconv.Itoa(v) }

func setCurrent(t *testing.T, root string, milliamps int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "battery", "current_now"), []byte(itoa(milliamps*1000)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBatteryNoneWithoutBattery(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "usb"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, "usb", "type"), []byte("USB\n"), 0o644)
	if b := newBattery(root); b != nil {
		t.Fatalf("a board without a battery got sensors")
	}
	if got := (*battery)(nil).entities(); got != nil {
		t.Fatalf("nil battery entities = %v", got)
	}
	if b := newBattery(filepath.Join(root, "missing")); b != nil {
		t.Fatalf("no power_supply class got sensors")
	}
}

func TestBatteryReads(t *testing.T) {
	b := newBattery(supplies(t, -343, true))
	if b == nil {
		t.Fatal("no battery found")
	}
	if n := len(b.entities()); n != 6 {
		t.Fatalf("entities = %d, want 6", n)
	}
	b.sample(time.Unix(0, 0))
	if got := b.level.Get(); got != 93 {
		t.Errorf("level = %v", got)
	}
	if got := b.current.Get(); got != -343 {
		t.Errorf("current = %v", got)
	}
	if got := b.voltage.Get(); math.Abs(float64(got)-3.9776) > 1e-3 {
		t.Errorf("voltage = %v", got)
	}
	if got := b.limit.Get(); got != 4 {
		t.Errorf("limit = %v", got)
	}
	if !b.plugged.Get() {
		t.Errorf("not plugged")
	}
	if got := b.state.Get(); got != stateTooWeak {
		t.Errorf("state = %q, want %q", got, stateTooWeak)
	}
}

func TestBatteryState(t *testing.T) {
	for _, c := range []struct {
		ma      float64
		plugged bool
		known   bool
		want    string
	}{
		{-340, true, true, stateTooWeak},
		{-20, true, true, stateHeld},
		{30, true, true, stateHeld},
		{400, true, true, stateCharging},
		{-340, false, true, stateOnBattery},
		{-340, false, false, stateOnBattery},
		{math.NaN(), true, true, ""},
	} {
		r := batteryReading{milliamps: c.ma, plugged: c.plugged, pluggedKnown: c.known}
		if got := batteryState(r); got != c.want {
			t.Errorf("batteryState(%v mA, plugged %v/%v) = %q, want %q", c.ma, c.plugged, c.known, got, c.want)
		}
	}
}

// A current wandering across the edge of the held band changes the state only when two readings in a
// row agree.
func TestBatteryStateSettles(t *testing.T) {
	root := supplies(t, -10, true)
	b := newBattery(root)
	at := time.Unix(0, 0)
	b.sample(at)
	if got := b.state.Get(); got != stateHeld {
		t.Fatalf("state = %q", got)
	}
	setCurrent(t, root, -80)
	b.sample(at.Add(30 * time.Second))
	if got := b.state.Get(); got != stateHeld {
		t.Fatalf("one reading changed the state to %q", got)
	}
	setCurrent(t, root, -20)
	b.sample(at.Add(60 * time.Second))
	setCurrent(t, root, -90)
	b.sample(at.Add(90 * time.Second))
	if got := b.state.Get(); got != stateHeld {
		t.Fatalf("a reading between changed the state to %q", got)
	}
	b.sample(at.Add(120 * time.Second))
	if got := b.state.Get(); got != stateTooWeak {
		t.Fatalf("two readings left the state at %q", got)
	}
}

// The current is published again only when it moved by currentStep, or when republish has passed.
func TestBatteryDeadband(t *testing.T) {
	root := supplies(t, -100, true)
	b := newBattery(root)
	at := time.Unix(0, 0)
	b.sample(at)
	setCurrent(t, root, -110)
	b.sample(at.Add(30 * time.Second))
	if got := b.current.Get(); got != -100 {
		t.Fatalf("a 10 mA move was published: %v", got)
	}
	setCurrent(t, root, -120)
	b.sample(at.Add(60 * time.Second))
	if got := b.current.Get(); got != -120 {
		t.Fatalf("a 20 mA move was not published: %v", got)
	}
	setCurrent(t, root, -125)
	b.sample(at.Add(republish + time.Second))
	if got := b.current.Get(); got != -125 {
		t.Fatalf("not republished after %v: %v", republish, got)
	}
}
