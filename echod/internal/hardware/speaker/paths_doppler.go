//go:build dot && doppler

package speaker

import (
	"math"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/asp"
)

// The Echo 1st gen (doppler) plays through its DSP: the daemon writes a plain stream (playback_doppler.go),
// and the audio front end processes it and hands it to the DAC. There is no ALSA mixer, no jack and no
// choice of output.

// Output is the device's audio output: the speaker, and nothing else.
type Output string

const (
	OutputSpeaker   Output = "speaker"
	OutputHeadphone Output = "headphone"
	OutputBoth      Output = "both"
)

var (
	initSequence []kctl
	pathSequence = map[Output][]kctl{}
	headphoneOff []kctl
	openSequence []kctl
)

// The write loop's period, 20 ms, and how many of them lie ahead of the speaker: the pipe (21 ms,
// playback_doppler.go) and the queue in front of the DSP, which the system image makes 96 ms long.
// Amazon's is half a second, which every reply and every volume change would be late by; measured on a
// unit 2026-12-12, even 72 ms played without a gap.
const (
	period  = Rate / 50
	periods = 6
)

// gainOnPath is false, and the two that go with it do nothing: there is no driver gain to set.
const gainOnPath = false

func withSpeakerGain(seq []kctl, _ Output, _ int) []kctl { return seq }
func speakerGainControls(int) []kctl                     { return nil }

// DRAMHold is an Echo Show workaround; nothing here.
const DRAMHold = ""

const jackPoll = time.Second

// DetectOutput is always the speaker.
func DetectOutput() Output { return OutputSpeaker }

// VolumeSteps is the number of volume steps, config's range.
const VolumeSteps = config.VolumeSteps

// mute is the attenuation for step 0.
const mute = -90

// gainForStep is an even 40 dB from the first step to the top, as a Bluetooth sink's is: no curve has
// been read off a unit.
func gainForStep(_ Output, step int) float32 {
	if step <= 0 {
		return 0
	}
	step = min(step, VolumeSteps)
	return float32(math.Pow(10, (float64(step)/VolumeSteps-1)*40/20))
}

// softRef is false: the DSP has its own reference.
const softRef = false

// MediaService is empty: nothing has to be stopped to play.
const MediaService = ""

const (
	AmpSwitch  = ""
	MuteSwitch = ""
)

// idleGate is none: the amplifier is a GPIO the system image switches, not a mixer control.
var idleGate *ampGate

const mayHaveTAS5805M = false

const OutputBoost = 1.0

// DriverTuning is off: what the vendor does to the sound is done in the DSP.
const DriverTuning = false

var tuningSet *asp.Set

var firstCurves = map[string][VolumeSteps + 1]float64{}

var builtinMusicRows = map[string][VolumeSteps + 1]int{}

const (
	HasJack = false
	HasBoth = false
)

// PlaybackDevice is not used: there is no sound card.
const (
	PlaybackDevice = 0
	hwRate         = Rate
	hwTrimDB       = 0.0
	hwBits         = Bits
)

func ownVolumeTable() bool { return false }
