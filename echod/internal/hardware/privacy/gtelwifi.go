//go:build !dot && !spot && !panel

package privacy

import "github.com/HuskerMinion/techo5/echod/internal/layout"

// The Galaxy Tab E has nothing in the hardware that cuts its microphone, so its mute is the
// daemon's own (software), as the Echo Spot's is. The button is the tablet's power key: gpio-keys
// reports it as KEY_POWER (116), which hardware/buttons reads as the mute, as on the Show 5. Nothing
// else on the image takes the power key, so it never powers the tablet off from userspace.
func init() {
	if layout.Gtelwifi() {
		boardMute = software{}
	}
}
