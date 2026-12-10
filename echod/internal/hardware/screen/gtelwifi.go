//go:build !dot && !spot && !panel

package screen

import "github.com/HuskerMinion/techo5/echod/internal/layout"

// The Galaxy Tab E's /dev/fb0 is DRM's fbdev emulation on the SC7730's display controller
// (sprd-dispc, the gtelwifi-mainline kernel): 800 by 1280, 32 bits, the Novatek NT51017 in MIPI DSI
// video mode, portrait as the panel is made. It is drawn rotated, as the Show 8's and the ThinkSmart
// View's are, for a tablet that stands landscape. The fbdev emulation has one page and shows the
// buffer once unblanked.
//
// The backlight is the device tree's pwm-backlight, "backlight": 256 levels on the vendor's curve
// (0 off, 255 full), which the kernel also turns off with the display pipeline. The top is read from
// the driver.
const (
	gtelwifiBacklightDir = "/sys/class/backlight/backlight"
	gtelwifiBacklightMax = 255
)

func init() {
	if !layout.Gtelwifi() {
		return
	}
	unblankOnOpen = true
	singlePage = true
	boardBacklight = func() (string, int, bool) {
		return gtelwifiBacklightDir + "/brightness", readTop(gtelwifiBacklightDir+"/max_brightness", gtelwifiBacklightMax), true
	}
}
