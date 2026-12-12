//go:build dot && doppler

package layout

import (
	"os"
	"path/filepath"
	"testing"
)

// The address is made from the eMMC, whichever number it has, and never from the SD card.
func TestTheEcho1MACComesFromTheEMMC(t *testing.T) {
	dir := t.TempDir()
	add := func(name, kind, cid string) {
		d := filepath.Join(dir, name, "device")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for f, v := range map[string]string{"type": kind, "cid": cid} {
			if err := os.WriteFile(filepath.Join(d, f), []byte(v+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("mmcblk0", "SD", "0123456789abcdef0123456789abcde0")
	if got, err := macFromEMMC(dir); err == nil {
		t.Fatalf("an SD card alone gave %s", got)
	}
	add("mmcblk1", "MMC", "0123456789abcdef0123456789abcde1")
	a, err := macFromEMMC(dir)
	if err != nil {
		t.Fatal(err)
	}
	if mac := MAC(string(a)); mac != string(a) || a[1] != '2' && a[1] != '6' && a[1] != 'a' && a[1] != 'e' {
		t.Errorf("%s is not a locally administered unicast address", a)
	}
	add("mmcblk0", "SD", "0123456789abcdef0123456789abcde2")
	if b, _ := macFromEMMC(dir); string(b) != string(a) {
		t.Errorf("another card changed the address from %s to %s", a, b)
	}
	add("mmcblk1", "MMC", "0123456789abcdef0123456789abcde3")
	if b, _ := macFromEMMC(dir); string(b) == string(a) {
		t.Errorf("two units share %s", a)
	}
	add("mmcblk1", "MMC", "short")
	if b, err := macFromEMMC(dir); err == nil {
		t.Errorf("a CID that is none gave %s", b)
	}
}
