//go:build !dot && !spot && !panel

package speaker

import "github.com/HuskerMinion/techo5/echod/internal/layout"

// The Galaxy Tab E plays through the SC7730's VBC into the SC2723 PMIC's codec: the
// simple-audio-card "gtelwifi" with one playback device, hw:0,0, at 48 kHz. Both DACs are mixed into
// the one mono speaker amplifier (AOL); the headphone mixers are set too, but the jack is not
// switched yet, so the speaker always plays. The values are those of the gtelwifi-mainline UCM
// profile (LineageOS and Nura): DAC at 0 dB (7), the speaker at +18 dB (14; 15 distorted slightly at
// full volume in a listening test, 2026-11-07), headphones at -12 dB (8). The volume curve is
// applied in software, as on every Show.
//
// The SC7730's audio DMA moves 640-byte bursts and its PCM driver takes periods and rings only in
// whole bursts: 160 frames of 16-bit stereo. The player's 768 is refused (hw_params: EINVAL, seen on
// the unit), so the ring's period is rounded up to 800 (periodStep).
//
// There is no loopback of what plays, so the echo reference is the software one (softRef), and no
// vendor tuning to read.
var gtelwifiInit = []kctl{
	{name: "SPKL Mixer DACL Switch", level: 1},
	{name: "SPKL Mixer DACR Switch", level: 1},
	{name: "HPL Mixer DACL Switch", level: 1},
	{name: "HPR Mixer DACR Switch", level: 1},
	{name: "Headphone Playback Volume", level: 8},
	{name: "DAC Playback Volume", level: 7},
	{name: "Speaker Playback Volume", level: 14},
	{name: "Speaker Switch", level: 1},
}

// onGtelwifi picks the Galaxy Tab E's value over any other.
func onGtelwifi[T any](gtelwifi, other T) T {
	if layout.Gtelwifi() {
		return gtelwifi
	}
	return other
}

func init() {
	if layout.Gtelwifi() {
		DriverTuning = false
		periodStep = 160
	}
}
