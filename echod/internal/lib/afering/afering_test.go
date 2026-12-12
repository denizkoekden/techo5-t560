package afering

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// writer is the host service's side: a file laid out as it lays it out.
type writer struct {
	t    *testing.T
	f    *os.File
	size int
	at   int
	v    int16 // the next sample, counting up
}

func newWriter(t *testing.T, size int) (*writer, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ring")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if err := f.Truncate(int64(headerSize + size*sampleSize)); err != nil {
		t.Fatal(err)
	}
	return &writer{t: t, f: f, size: size}, p
}

func (w *writer) write(n int) {
	w.t.Helper()
	var b [4]byte
	for range n {
		binary.LittleEndian.PutUint16(b[:], uint16(w.v))
		if _, err := w.f.WriteAt(b[:2], int64(headerSize+w.at*sampleSize)); err != nil {
			w.t.Fatal(err)
		}
		w.at = (w.at + 1) % w.size
		w.v++
	}
	binary.LittleEndian.PutUint32(b[:], uint32(w.at))
	if _, err := w.f.WriteAt(b[:], writeAt); err != nil {
		w.t.Fatal(err)
	}
}

func open(t *testing.T, p string) *Ring {
	t.Helper()
	r, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// A reader starts at what is written after it opened, and follows the writer around the end of the ring
// without losing or repeating a sample.
func TestFollowsTheWriterAroundTheRing(t *testing.T) {
	w, p := newWriter(t, 100)
	w.write(30)
	r := open(t, p)
	if n := r.Waiting(); n != 0 {
		t.Fatalf("%d samples waiting at the start, want none", n)
	}
	want := w.v
	out := make([]int16, 40)
	for range 10 {
		w.write(40)
		if ok, err := r.Read(out); !ok || err != nil {
			t.Fatalf("read: %v, %v", ok, err)
		}
		for i, v := range out {
			if v != want {
				t.Fatalf("sample %d is %d, want %d", i, v, want)
			}
			want++
		}
	}
}

// A read takes all it was asked for or leaves everything where it is.
func TestTakesAllOrNothing(t *testing.T) {
	w, p := newWriter(t, 100)
	r := open(t, p)
	w.write(10)
	out := make([]int16, 20)
	if ok, err := r.Read(out); ok || err != nil {
		t.Fatalf("read from too little: %v, %v", ok, err)
	}
	w.write(10)
	if ok, err := r.Read(out); !ok || err != nil || out[0] != 0 || out[19] != 19 {
		t.Fatalf("read: %v, %v, %v", ok, err, out)
	}
}

// A reader more than half a ring behind is moved up to the writer and told so.
func TestAReaderTooFarBehindIsMovedUp(t *testing.T) {
	w, p := newWriter(t, 100)
	r := open(t, p)
	w.write(60)
	out := make([]int16, 10)
	if ok, err := r.Read(out); ok || !errors.Is(err, ErrBehind) {
		t.Fatalf("read: %v, %v", ok, err)
	}
	if n := r.Waiting(); n != 0 {
		t.Fatalf("%d samples waiting after it, want none", n)
	}
}

func TestAFileTooShortIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ring")
	if err := os.WriteFile(p, make([]byte, headerSize), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(p); err == nil {
		t.Fatal("opened a ring with no samples in it")
	}
}
