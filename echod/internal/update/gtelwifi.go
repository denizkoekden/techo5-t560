//go:build !dot && !spot && !panel

package update

import "github.com/HuskerMinion/techo5/echod/internal/layout"

// The Galaxy Tab E's root filesystem is keyed "arm-gtelwifi": the Show's arm daemon on the
// gtelwifi-mainline kernel, for the SM-T560 and the SM-T561 alike. No other board's rootfs may land on
// it, nor its on them, and a release carrying none leaves a Galaxy Tab E where it is.
func init() {
	if layout.Gtelwifi() {
		boardRootfs = "gtelwifi"
	}
}
