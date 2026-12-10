//go:build !dot && !spot && !panel

package layout

import (
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
)

// The Samsung Galaxy Tab E 9.6 is a 2015 tablet on a Spreadtrum/Unisoc SC7730SE (four Cortex-A7s, a
// Mali-400 MP2, 1.5 GB) with an SC2723 PMIC: an 800 by 1280 portrait panel (Novatek NT51017, MIPI
// DSI video mode) that the device here stands landscape, a Zinitix ZT7554 touch controller, the
// SC2723's codec behind the SoC's VBC (one speaker, a headphone jack, one microphone), a BCM43430A1
// for Wi-Fi and Bluetooth, and a 5000 mAh battery on an SMB358 charger. The SM-T560 has Wi-Fi only;
// the SM-T561 adds the SC7730's 3G modem, which TECHO5 leaves off. It is not an Echo, but it is a
// screen device with the Show's kind of userland, as the ThinkSmart View is.
//
// It runs a 32-bit mainline kernel (Linux 7.3 with the gtelwifi-mainline patches,
// github.com/denizkoekden/gtelwifi-mainline), so the board is read from the device tree: the SM-T560's
// root compatible is "samsung,gtelwifi", "sprd,sc7730", and the SM-T561's "samsung,gtel3g",
// "samsung,gtelwifi", "sprd,sc7730". One board serves both.
const (
	gtelwifiCompatible = "samsung,gtelwifi"
	gtel3gCompatible   = "samsung,gtel3g"
)

// Gtelwifi is whether this is the Samsung Galaxy Tab E 9.6, SM-T560 or SM-T561.
func Gtelwifi() bool { return Board == boardGtelwifi }

// The SM-T561 is told apart for its name only: everything TECHO5 uses is the SM-T560's.
func init() {
	if Board != boardGtelwifi {
		return
	}
	if slices.Contains(deviceTreeCompatible(), gtel3gCompatible) {
		Model = "Samsung Galaxy Tab E 9.6 (SM-T561)"
	}
	// The simple-audio-card's name in the device tree; the codec is the only card, so 0, but it is
	// found by name all the same.
	soundCard = "gtelwifi"
}

// The tablet has no idme. Its factory Wi-Fi address is in the efs partition, which TECHO5 does not
// read, and the brcmfmac NVRAM's is a placeholder, so the MAC is made from the eMMC's CID, as the
// Skylight's and the ThinkSmart View's are: one name in Home Assistant whatever the driver comes up
// with.
func init() {
	if Board != boardGtelwifi {
		return
	}
	boardIdme = func(name string) (string, bool) {
		if name != "mac_addr" {
			return "", false
		}
		b, err := os.ReadFile(emmcCID)
		if err != nil {
			return "", false
		}
		return gtelwifiMAC(string(b))
	}
}

// gtelwifiMAC is the address a CID (32 hex digits, as the kernel prints it) gives: the first six
// bytes of a SHA-256 over it, marked locally administered and unicast.
func gtelwifiMAC(cid string) (string, bool) {
	cid = strings.ToLower(strings.TrimSpace(cid))
	if len(cid) != 32 || strings.Trim(cid, "0123456789abcdef") != "" {
		return "", false
	}
	h := sha256.Sum256([]byte("techo5-gtelwifi-mac:" + cid))
	h[0] = h[0]&0xfc | 0x02
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", h[0], h[1], h[2], h[3], h[4], h[5]), true
}
