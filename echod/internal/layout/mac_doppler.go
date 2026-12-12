//go:build dot && doppler

package layout

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// blockDevices is where the kernel lists the eMMC and the SD card, in either order.
const blockDevices = "/sys/class/block"

// readMAC is an address made from the unit's eMMC CID, the way the Skylight's is (skylight.go). The
// mainline kernel has no /proc/idme, and Wi-Fi's own address is no help: the calibration data gives it
// Atheros's placeholder, the same on every unit.
func readMAC() ([]byte, error) { return macFromEMMC(blockDevices) }

func macFromEMMC(dir string) ([]byte, error) {
	devices, _ := filepath.Glob(filepath.Join(dir, "mmcblk?", "device"))
	for _, d := range devices {
		kind, _ := os.ReadFile(filepath.Join(d, "type"))
		if strings.TrimSpace(string(kind)) != "MMC" { // the card is SD, and can be changed
			continue
		}
		b, err := os.ReadFile(filepath.Join(d, "cid"))
		if err != nil {
			return nil, err
		}
		cid := strings.ToLower(strings.TrimSpace(string(b)))
		if len(cid) != 32 || strings.Trim(cid, "0123456789abcdef") != "" {
			return nil, errors.New("the eMMC's CID is not 32 hex digits")
		}
		h := sha256.Sum256([]byte("techo5-doppler-mac:" + cid))
		h[0] = h[0]&0xfc | 0x02 // locally administered, unicast
		return fmt.Appendf(nil, "%02x:%02x:%02x:%02x:%02x:%02x", h[0], h[1], h[2], h[3], h[4], h[5]), nil
	}
	return nil, errors.New("no eMMC to make an address from")
}
