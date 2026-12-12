//go:build dot && doppler

package mic

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/afering"
)

// micRing is where the audio front end's host service leaves the DSP's signal (lib/afering).
const micRing = "/dev/shm/BMicsOut.shm"

const (
	// ringWait is how long a start waits for the ring: the service may still be loading the DSP.
	ringWait = 10 * time.Second

	// ringStall is how long the ring may stand still before the capture gives up, so that it is opened
	// again: a service that was restarted may have made a new one.
	ringStall = 2 * time.Second

	// ringPoll is the shortest wait for more samples. The DSP sends 128 of them every 8 ms.
	ringPoll = 2 * time.Millisecond
)

// ringCapture reads the DSP's signal as the frames the Source expects.
type ringCapture struct {
	mu     sync.Mutex // Close unmaps what Read reads
	ring   *afering.Ring
	closed bool
	in     []int16
}

var errCaptureClosed = errors.New("mic: the capture was closed")

func openDevice() (capture, error) {
	deadline := time.Now().Add(ringWait)
	for {
		ring, err := afering.Open(micRing)
		if err == nil {
			return &ringCapture{ring: ring}, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("opening the audio front end's ring: %w", err)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// afterOpen has nothing to do: the service behind the ring sets the converters up.
func afterOpen() {}

func (c *ringCapture) Read(p []byte) (int, error) {
	const frameBytes = Channels * Bits / 8
	frames := len(p) / frameBytes
	if frames == 0 {
		return 0, errors.New("mic: buffer smaller than one frame")
	}
	if cap(c.in) < frames {
		c.in = make([]int16, frames)
	}
	in := c.in[:frames]
	last, moved := 0, time.Now()
	for {
		ok, waiting, err := c.take(in)
		switch {
		case errors.Is(err, afering.ErrBehind):
			slog.Warn("the microphone was read too slowly, sound was lost")
			moved = time.Now()
			continue
		case err != nil:
			return 0, err
		}
		if ok {
			break
		}
		if waiting != last {
			last, moved = waiting, time.Now()
		}
		if time.Since(moved) > ringStall {
			return 0, errors.New("mic: the audio front end has stopped sending")
		}
		time.Sleep(max(time.Duration(frames-waiting)*time.Second/Rate, ringPoll))
	}
	for f, v := range in {
		// A 16-bit sample is the top two bytes of a 24-bit one.
		o := f * frameBytes
		p[o], p[o+1], p[o+2] = 0, byte(uint16(v)), byte(uint16(v)>>8)
		p[o+3], p[o+4], p[o+5] = 0, 0, 0
	}
	return frames * frameBytes, nil
}

// take fills in if the ring holds enough, and says how much it held.
func (c *ringCapture) take(in []int16) (ok bool, waiting int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false, 0, errCaptureClosed
	}
	waiting = c.ring.Waiting()
	ok, err = c.ring.Read(in)
	return ok, waiting, err
}

func (c *ringCapture) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	return c.ring.Close()
}
