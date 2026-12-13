//go:build dot && doppler

package speaker

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/HuskerMinion/techo5/echod/internal/lib/alsa"
)

// speakerPipe is a named pipe the audio front end's host side plays from: 48 kHz stereo S16_LE, as it
// comes. The DSP takes the sound at its own pace, so a full pipe is what paces the write loop. The
// system image makes the pipe and keeps its reader running (techo5-dot docs/hardware-doppler.md).
const speakerPipe = "/run/techo5/speaker"

// pipeWait is how long a start waits for the pipe's reader.
const pipeWait = 10 * time.Second

// pipeSize is what the pipe may hold, its smallest: 21 ms. The default holds a third of a second, which
// every sound would be late by.
const pipeSize = 4096

const fSetPipeSize = 1031 // F_SETPIPE_SZ

// openDevice opens the pipe. There is no mixer and nothing to hold.
func openDevice(cardFormat) (playback, *alsa.Mixer, *os.File, bool, error) {
	deadline := time.Now().Add(pipeWait)
	for {
		// Non-blocking: without a reader the open fails at once (ENXIO) instead of hanging, and Close wakes
		// a blocked Write.
		f, err := os.OpenFile(speakerPipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			pb, err := newPipePlayback(f)
			return pb, nil, nil, false, err
		}
		if time.Now().After(deadline) {
			return nil, nil, nil, false, fmt.Errorf("speaker: opening the audio front end's pipe: %w", err)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

type pipePlayback struct {
	f     *os.File
	first sync.Once
}

func newPipePlayback(f *os.File) (playback, error) {
	st, err := f.Stat()
	if err == nil && st.Mode()&os.ModeNamedPipe == 0 {
		// A plain file would take everything at once and fill the memory it is in.
		err = errors.New("not a pipe")
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("speaker: %s: %w", speakerPipe, err)
	}
	if rc, err := f.SyscallConn(); err == nil {
		_ = rc.Control(func(fd uintptr) {
			_, _, _ = syscall.Syscall(syscall.SYS_FCNTL, fd, fSetPipeSize, pipeSize)
		})
	}
	return &pipePlayback{f: f}, nil
}

func (p *pipePlayback) Write(b []byte) (int, error) {
	p.first.Do(urgent)
	return p.f.Write(b)
}

// urgent puts the write loop, which calls it, in front of everything else on the one core. The runtime
// runs as many goroutines at a time as there are cores, so here the write loop had to wait for the
// decoder, the decryption and the wake word in turn, and the queue in front of the DSP ran dry as a track
// started. With more than one at a time the kernel shares out the core instead, and it can be told that
// this thread goes first.
func urgent() {
	if runtime.GOMAXPROCS(0) < goThreads {
		runtime.GOMAXPROCS(goThreads)
	}
	runtime.LockOSThread()
	param := int32(1) // the lowest of the real-time priorities, above all that have none
	if _, _, errno := syscall.RawSyscall(syscall.SYS_SCHED_SETSCHEDULER, 0, schedFIFO, uintptr(unsafe.Pointer(&param))); errno != 0 {
		slog.Warn("speaker: the write loop has no priority", "err", errno)
	}
}

const (
	goThreads = 4
	schedFIFO = 1
)

func (p *pipePlayback) Close() error { return p.f.Close() }

// errNoDelay is Delay's answer: what the queue ahead of the DSP holds is not known here, so Latency is
// DefaultLatency.
var errNoDelay = errors.New("speaker: the audio front end does not say how much it holds")

func (p *pipePlayback) Delay() (int, error) { return 0, errNoDelay }

// reopenPlayback is never asked for here: there is one output and one format.
func reopenPlayback(*alsa.Mixer, cardFormat) (playback, error) {
	return nil, errors.New("speaker: the audio front end's stream does not change format")
}
