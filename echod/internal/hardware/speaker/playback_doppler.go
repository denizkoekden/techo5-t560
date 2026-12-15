//go:build dot && doppler

package speaker

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/HuskerMinion/techo5/echod/internal/lib/alsa"
)

// speakerPipe is a named pipe the audio front end's host side plays from: 48 kHz stereo S16_LE, as it
// comes. The DSP takes the sound at its own pace, so a full pipe is what paces the write loop. The
// system image makes the pipe and keeps its reader running (techo5-dot docs/hardware-doppler.md).
const speakerPipe = "/run/techo5/speaker"

// pipeWait is how long a start waits for the pipe's reader. At boot the daemon is up some 13 s before the
// DSP, and a speaker that isn't there by then stays away until the daemon restarts.
const pipeWait = 40 * time.Second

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
	f      *os.File
	rc     syscall.RawConn
	first  sync.Once
	closed atomic.Bool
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
	rc, err := f.SyscallConn()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("speaker: %s: %w", speakerPipe, err)
	}
	_ = rc.Control(func(fd uintptr) {
		_, _, _ = syscall.Syscall(syscall.SYS_FCNTL, fd, fSetPipeSize, pipeSize)
	})
	return &pipePlayback{f: f, rc: rc}, nil
}

// Write waits for room in the pipe on the write loop's own thread. Left to the os package, the runtime's
// poller waits for it, on a thread without the priority: it saw the room late, and then had to hand over,
// and the queue in front of the DSP ran dry as the volume ring was turned.
func (p *pipePlayback) Write(b []byte) (n int, err error) {
	p.first.Do(urgent)
	werr := p.rc.Write(func(fd uintptr) bool {
		n, err = p.writeAll(int32(fd), b)
		return true
	})
	if err == nil {
		err = werr
	}
	return n, err
}

// pollFD is the kernel's struct pollfd.
type pollFD struct {
	fd              int32
	events, revents int16
}

const pollOut = 4

// pipeLook is how often a full pipe's writer looks whether it was closed.
const pipeLook = 100 * time.Millisecond

func (p *pipePlayback) writeAll(fd int32, b []byte) (int, error) {
	done := 0
	for done < len(b) {
		n, err := syscall.Write(int(fd), b[done:])
		if n > 0 {
			done += n
		}
		switch {
		case err == nil, errors.Is(err, syscall.EINTR):
			continue
		case !errors.Is(err, syscall.EAGAIN):
			return done, fmt.Errorf("speaker: %s: %w", speakerPipe, err)
		}
		if p.closed.Load() {
			return done, os.ErrClosed
		}
		w := pollFD{fd: fd, events: pollOut}
		look := syscall.NsecToTimespec(pipeLook.Nanoseconds())
		_, _, _ = syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&w)), 1, uintptr(unsafe.Pointer(&look)), 0, 0, 0)
	}
	return done, nil
}

// urgent puts the write loop, which calls it, in front of everything else on the one core. The runtime
// runs as many goroutines at a time as there are cores, so here the write loop had to wait for the
// decoder, the decryption and the wake word in turn, and the queue in front of the DSP ran dry as a track
// started. With more than one at a time the kernel shares out the core instead, and it can be told that
// this thread goes first.
//
// The highest nice, not a real-time priority: the Go runtime busy-waits for other threads (clock_gettime
// and sched_yield in a loop, as when the collector stops a goroutine), and on a real-time thread that
// loop kept every other thread off the core for a second at a time, sound and wake word included.
func urgent() {
	if runtime.GOMAXPROCS(0) < goThreads {
		runtime.GOMAXPROCS(goThreads)
	}
	runtime.LockOSThread()
	if err := syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), highestNice); err != nil {
		slog.Warn("speaker: the write loop has no priority", "err", err)
	}
}

const (
	// goThreads leaves one free for the write loop when it comes back from the kernel: with them all at
	// work, the runtime has it wait for one whatever its priority.
	goThreads   = 8
	highestNice = -20
)

func (p *pipePlayback) Close() error {
	p.closed.Store(true)
	return p.f.Close()
}

// errNoDelay is Delay's answer: what the queue ahead of the DSP holds is not known here, so Latency is
// DefaultLatency.
var errNoDelay = errors.New("speaker: the audio front end does not say how much it holds")

func (p *pipePlayback) Delay() (int, error) { return 0, errNoDelay }

// reopenPlayback is never asked for here: there is one output and one format.
func reopenPlayback(*alsa.Mixer, cardFormat) (playback, error) {
	return nil, errors.New("speaker: the audio front end's stream does not change format")
}
