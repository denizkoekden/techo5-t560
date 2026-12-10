//go:build !dot && !spot && !panel

package mic

import "github.com/HuskerMinion/techo5/echod/internal/layout"

// The Galaxy Tab E has one analog microphone on the SC2723 codec's MIC input, recorded through the
// SC7730's VBC on the card's one capture device, hw:0,0: two channels of S16_LE (the codec's ADCL
// and ADCR, both mixed from the same microphone). Both go into the frame: this build's frame has two
// microphone channels off the Show 8 (Mics), and a silent second one would halve every mix of the
// two, so the one microphone fills both. The controls are the
// gtelwifi-mainline UCM profile's: both ADC mixers on the microphone, its boost at the top (3), the
// ADCs' analog volume at the top (63), and the VBC's digital capture gain at +9.75 dB (37 = 24 + 13
// steps of 0.75 dB), which the mainline HAL and PipeWire found the quiet microphone needs (speech at
// 30-40 cm around -30 to -40 dBFS RMS, peaks at -14 dBFS).
//
// The ADC path's own high-pass (the VBC's AD EQ) is not set up by the kernel, and the microphone sits
// about -28 dBFS off zero (-1300 of 32768, measured on the unit): dcBlock takes it away before the
// leveling's boost. Opening the stream also gives a thump of about 0.3 s while the bias settles.
//
// The card is read at 48 kHz, which every path of the VBC takes, and brought down to 16. It has no
// loopback of what plays, so the echo reference is the software one, made from what the speaker
// sent (lib/echoref).
var gtelwifiKernel = athenaKernel{
	micDevice:   0,
	micChannels: 2,
	micBits:     16,
	micFull:     1 << 15,
	refDevice:   -1,
	controls: []athenaControl{
		{"ADCL Mixer MIC Switch", 1},
		{"ADCR Mixer MIC Switch", 1},
		{"Mic Boost Volume", 3},
		{"ADC Capture Volume", 63},
		{"ADC Digital Capture Volume", 37},
	},
	softRef:    true,
	dcBlock:    true,
	micRates:   []int{48000},
	micPeriods: 8,
}

func init() {
	if layout.Gtelwifi() {
		boardKernel = &gtelwifiKernel
	}
}
