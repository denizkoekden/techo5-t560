//go:build !dot && !spot && !panel

package layout

import (
	"strconv"
	"strings"
	"testing"
)

// Both the SM-T560 and the SM-T561 are read from the device tree as the one board, whatever the
// command line (sboot's, which names no panel) and the mute driver say.
func TestTheGalaxyTabEIsReadFromTheDeviceTree(t *testing.T) {
	const gone = "/nonexistent/amazon-gating"
	const sboot = "mem=1536M init=/init lcd_id=ID000003 hw_revision=10 console=null loglevel=0"
	for _, c := range []struct {
		name       string
		compatible []string
		want       string
	}{
		{"the SM-T560", []string{"samsung,gtelwifi", "sprd,sc7730"}, boardGtelwifi},
		{"the SM-T561", []string{"samsung,gtel3g", "samsung,gtelwifi", "sprd,sc7730"}, boardGtelwifi},
		{"another board on the same SoC", []string{"sprd,sc7730"}, boardCronos},
		{"a name that only starts the same", []string{"samsung,gtelwifi-x"}, boardCronos},
	} {
		if got := showBoard(sboot, gone, c.compatible); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A unit's MAC comes from its eMMC CID: the same for the same CID, another for another, not the
// ThinkSmart View's for the same CID, locally administered and unicast, and nothing for what is not
// a CID.
func TestTheGalaxyTabEMACComesFromTheCID(t *testing.T) {
	const cid = "150100524831344d42012345678a9b00" // made up
	a, ok := gtelwifiMAC(cid + "\n")
	if !ok {
		t.Fatalf("gtelwifiMAC(%q) said no", cid)
	}
	if b, _ := gtelwifiMAC(strings.ToUpper(cid)); b != a {
		t.Errorf("the same CID in capitals gave %q, want %q", b, a)
	}
	if b, _ := gtelwifiMAC("150100524831344d420187654321a500"); b == a {
		t.Errorf("another CID gave the same address %q", a)
	}
	if b, _ := thinkSmartMAC(cid); b == a {
		t.Errorf("the ThinkSmart View's address for the same CID is the same, %q", a)
	}
	first, err := strconv.ParseUint(a[:2], 16, 8)
	if err != nil {
		t.Fatalf("%q: %v", a, err)
	}
	if first&0x02 == 0 || first&0x01 != 0 {
		t.Errorf("%q is not locally administered unicast", a)
	}
	for _, bad := range []string{"", "xyz", "150100524831344d42012345678a9b"} {
		if _, ok := gtelwifiMAC(bad); ok {
			t.Errorf("gtelwifiMAC(%q) gave an address", bad)
		}
	}
}
