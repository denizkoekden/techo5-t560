//go:build dot && doppler

package mic

import "github.com/HuskerMinion/techo5/echod/internal/lib/alsa"

// The Echo 1st gen (doppler) hands over one channel: its seven microphones belong to the DSP, which
// steers and mixes them itself (capture_doppler.go). Frames are laid out as the other Echos'
// are, so everything downstream is unchanged: 16 kHz, S24_3LE, ch0 the DSP's signal and ch1 a playback
// reference, always silent because nothing here reads one (noCanceller).
const (
	Channels      = 2
	CaptureDevice = 0

	// Mics is how many channels are microphones: the DSP's one.
	Mics = 1

	// maxMics is the largest Mics this build has to hold.
	maxMics = 1

	// RefFirst is the reference channel and Refs how many there are.
	RefFirst = 1
	Refs     = 1

	CenterMic = 0

	CancelOnMix = false
)

// The CPU (one Cortex-A8, 600 MHz on the mainline kernel) cannot run the canceller: the built-in one's
// filter took 47% of it at 256 taps and more than all of it at 1024, measured on a unit 2026-12-12. The
// DSP's own canceller does little so far: on the same unit noise from the speaker came out of the DSP no
// weaker, against the bare microphones, than noise from across the desk. So config.DefaultCancel is off
// here, and a turn waits out its wake sound.
func init() { noCanceller = true }

// boardReferenceFollows is false (Source.ReferenceFollowsSpeaker): the reference is always silent.
func boardReferenceFollows() bool { return false }

// adcs is empty: the DSP's host service sets the converters up.
var adcs []string

// MediaService is empty: nothing has to be stopped to get the microphones.
const MediaService = ""

// VendorBeamformer is false: the DSP's own runs ahead of the daemon.
const VendorBeamformer = false

const vendorBeamformerSkipped = false

func resetsOnMute() bool { return false }

// hasMixer is false: the converters are not on a sound card, so a gain change opens no mixer.
const hasMixer = false

func setBoardGain(*alsa.Mixer, int) bool { return false }
