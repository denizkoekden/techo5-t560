// Package afering reads the ring the Echo 1st gen's audio front end leaves its microphone signal in.
//
// On that Echo the microphones are the DSP's, not a sound card's: a DSP program combines the seven of
// them, and the host service beside it writes the result, 16 kHz mono S16_LE, into a ring in shared
// memory. The ring is a plain file on a tmpfs: a header, then the samples. The header holds the index
// the next sample goes to, which wraps with the ring. Any number of readers follow it and the writer
// waits for none of them, so a reader only ever maps the file read only.
package afering

import (
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	headerSize = 0x70
	writeAt    = 0x10 // u32: where the next sample goes
	sampleSize = 2
)

// Ring is the mapped file, followed from where it was opened.
type Ring struct {
	mem  []byte
	size uint32 // samples in the ring
	next uint32 // the next sample to read
}

// ErrBehind is a reader that fell so far behind that what it was about to read may be overwritten while
// it does. It has been moved up to the writer.
var ErrBehind = errors.New("afering: fell behind the writer")

// Open maps the ring at path and starts at its newest sample.
func Open(path string) (*Ring, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	samples := (st.Size() - headerSize) / sampleSize
	if samples <= 0 || samples > 1<<26 {
		return nil, fmt.Errorf("afering: %s is %d bytes, which is not a ring", path, st.Size())
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("afering: mapping %s: %w", path, err)
	}
	r := &Ring{mem: mem, size: uint32(samples)}
	r.Rejoin()
	return r, nil
}

// Close lets the mapping go. Nothing may be read after it.
func (r *Ring) Close() error {
	mem := r.mem
	r.mem = nil
	if mem == nil {
		return nil
	}
	return syscall.Munmap(mem)
}

func (r *Ring) head() uint32 {
	return atomic.LoadUint32((*uint32)(unsafe.Pointer(&r.mem[writeAt]))) % r.size
}

// Rejoin moves to the newest sample, dropping what was waiting.
func (r *Ring) Rejoin() { r.next = r.head() }

// Waiting is how many samples are there to read.
func (r *Ring) Waiting() int {
	return int((r.head() + r.size - r.next) % r.size)
}

// Read fills out from the ring and reports whether there was enough to. It takes all of out or nothing.
func (r *Ring) Read(out []int16) (bool, error) {
	n := uint32(len(out))
	waiting := uint32(r.Waiting())
	if waiting < n {
		return false, nil
	}
	if waiting > r.size/2 {
		r.Rejoin()
		return false, ErrBehind
	}
	for i := range out {
		at := headerSize + sampleSize*int((r.next+uint32(i))%r.size)
		out[i] = int16(uint16(r.mem[at]) | uint16(r.mem[at+1])<<8)
	}
	r.next = (r.next + n) % r.size
	return true, nil
}
