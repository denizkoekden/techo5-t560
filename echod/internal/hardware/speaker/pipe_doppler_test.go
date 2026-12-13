//go:build dot && doppler

package speaker

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// openTestPipe is a pipePlayback on a named pipe of the test's, and the pipe's other end.
func openTestPipe(t *testing.T) (playback, *os.File) {
	t.Helper()
	name := filepath.Join(t.TempDir(), "speaker")
	if err := syscall.Mkfifo(name, 0o600); err != nil {
		t.Skip(err)
	}
	r, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	w, err := os.OpenFile(name, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPipePlayback(w)
	if err != nil {
		t.Fatal(err)
	}
	p.(*pipePlayback).first.Do(func() {}) // not the test's thread
	return p, r
}

func TestAFullPipeIsWaitedFor(t *testing.T) {
	p, r := openTestPipe(t)
	defer p.Close()
	buf := make([]byte, 5*pipeSize)
	for i := range buf {
		buf[i] = byte(i / 7)
	}
	got := make([]byte, len(buf))
	done := make(chan error, 1)
	go func() { _, err := io.ReadFull(r, got); done <- err }()
	if n, err := p.Write(buf); n != len(buf) || err != nil {
		t.Fatalf("wrote %d of %d: %v", n, len(buf), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if string(got) != string(buf) {
		t.Error("what came out is not what went in")
	}
}

func TestCloseEndsAWaitingWrite(t *testing.T) {
	p, _ := openTestPipe(t)
	done := make(chan error, 1)
	go func() { _, err := p.Write(make([]byte, 100*pipeSize)); done <- err }()
	time.Sleep(50 * time.Millisecond)
	closed := make(chan struct{})
	go func() { _ = p.Close(); close(closed) }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a write into a full pipe ended as if it had gone out")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the write still waits after Close")
	}
	<-closed
}

func TestAReaderGoneIsAnError(t *testing.T) {
	p, r := openTestPipe(t)
	defer p.Close()
	_ = r.Close()
	if _, err := p.Write(make([]byte, 100)); !errors.Is(err, syscall.EPIPE) {
		t.Errorf("writing with no reader: %v, want EPIPE", err)
	}
}
