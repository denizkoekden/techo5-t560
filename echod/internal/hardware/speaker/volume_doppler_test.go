//go:build dot && doppler

package speaker

import (
	"math"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// roomGain is the DSP's and the DAC's own level on top of what is written.
func roomGain() float64 {
	return math.Pow(10, deviceDB(deviceValue(int(deviceStep.Load())))/20)
}

// roomShare is a sample's rounding, which counts for more where the DSP turns it up.
const roomShare = 0.03

func TestDeviceValueIsFireOSsCurve(t *testing.T) {
	// Steps that fall on a tenth of the range, read off the unit's audioproxyd.
	for step, want := range map[int]int{0: 0, 3: 58, 6: 79, 9: 99, 12: 115, 15: 125, 18: 135, 21: 145, 24: 155, 27: 165, 30: 175} {
		if got := deviceValue(step); got != want {
			t.Errorf("step %d plays at %d, Fire OS's is %d", step, got, want)
		}
	}
	for s := 1; s <= VolumeSteps; s++ {
		if deviceValue(s) <= deviceValue(s-1) {
			t.Errorf("step %d is no louder than step %d", s, s-1)
		}
	}
}

func stubVolume(t *testing.T) *[]int {
	var told []int
	was := tellVolume
	tellVolume = func(v int, _ time.Duration, _ bool) { told = append(told, v) }
	t.Cleanup(func() {
		tellVolume = was
		ringStep.Store(0)
		mediaStep.Store(VolumeSteps)
		deviceStep.Store(VolumeSteps)
	})
	return &told
}

func TestMusicPlaysAtUnityAndRingRaisesTheDevice(t *testing.T) {
	told := stubVolume(t)
	p := &Player{}
	p.SetVolume(9)
	if g := p.Volume(); g != 1 {
		t.Errorf("music in front of the DSP plays at %v, want 1", g)
	}
	p.followRing(true, 21)
	if got := (*told)[len(*told)-1]; got != deviceValue(21) {
		t.Errorf("a ring at step 21 sets the DSP to %d, want %d", got, deviceValue(21))
	}
	if g := gainForStep(OutputSpeaker, 21); g != 1 {
		t.Errorf("the ring plays at %v, want 1", g)
	}
	want := deviceDB(deviceValue(9)) - deviceDB(deviceValue(21))
	if got := 20 * math.Log10(float64(p.Volume())); math.Abs(got-want) > .01 {
		t.Errorf("the music under the ring is at %.1f dB, want %.1f", got, want)
	}
	p.followRing(false, 0)
	if g := p.Volume(); g != 1 {
		t.Errorf("after the ring the music plays at %v, want 1", g)
	}
}

func TestMutedMusicIsSilentUnderARing(t *testing.T) {
	stubVolume(t)
	p := &Player{}
	p.SetVolume(0)
	p.followRing(true, 15)
	if g := p.Volume(); g != 0 {
		t.Errorf("muted music plays at %v", g)
	}
}

func TestSendVolumesGlidesToTheLatest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		asks := make(chan volumeAsk)
		var sent, rests []int
		go sendVolumes(asks, func(v int, rest bool) error {
			sent = append(sent, v)
			if rest {
				rests = append(rests, v)
			}
			return nil
		})
		asks <- volumeAsk{175, time.Now(), true} // the player starts at the top
		time.Sleep(volumeSettle / 2)
		asks <- volumeAsk{90, time.Now(), true} // the saved volume, at once: nothing has played yet
		time.Sleep(volumeSettle)
		asks <- volumeAsk{100, time.Now(), true}
		time.Sleep(volumeEvery / 2)
		asks <- volumeAsk{110, time.Now(), true} // turned on before it got there
		time.Sleep(time.Second)
		asks <- volumeAsk{150, time.Now().Add(volumeLag), false} // a ring
		time.Sleep(time.Second)
		close(asks)
		synctest.Wait()
		if want := []int{90, 96, 102, 108, 110, 150}; !slices.Equal(sent, want) {
			t.Errorf("sent %v, want %v", sent, want)
		}
		if want := []int{90, 110, 150}; !slices.Equal(rests, want) {
			t.Errorf("kept %v for the system image, want %v", rests, want)
		}
	})
}
