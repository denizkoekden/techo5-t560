package sendspin

import (
	"time"

	"github.com/Sendspin/sendspin-go/pkg/protocol"
)

// A server sends up to half a minute ahead as a stream starts, and decoding all of it at once takes a
// single slow core for several seconds: the write loop starves and the music is cut up. With paced set,
// what arrives is held as it came and decoded a few seconds ahead of the music. It is still taken off the
// connection at once, so an end, a clear and the clock's answers are not stuck behind it.

const (
	// paceFree is how much is decoded without a pause, so a stream starts as soon as ever.
	paceFree = 1500 * time.Millisecond
	// paceAhead is how far ahead of the music is decoded.
	paceAhead = 4 * time.Second
	// paceStep is the pause between two chunks on the way there, at about 90 ms a chunk.
	paceStep = 50 * time.Millisecond
)

// paceWait is how long the next chunk waits with queued decoded.
func paceWait(queued time.Duration) time.Duration {
	switch {
	case queued < paceFree:
		return 0
	case queued < paceAhead:
		return paceStep
	}
	return max(queued-paceAhead, paceStep)
}

// take is a chunk arriving: decoded now, or held for its turn.
func (s *session) take(c protocol.AudioChunk) {
	if !paced {
		s.heard(c)
		return
	}
	if s.dec == nil {
		return
	}
	s.held = append(s.held, c)
	if len(s.held) == 1 {
		s.wait()
	}
}

// next decodes the first chunk held, and waits for the one after it.
func (s *session) next() {
	if len(s.held) == 0 {
		return
	}
	c := s.held[0]
	s.held[0] = protocol.AudioChunk{}
	s.held = s.held[1:]
	s.heard(c)
	if len(s.held) > 0 {
		s.wait()
	}
}

// playHeld decodes all that is held.
func (s *session) playHeld() {
	for len(s.held) > 0 {
		c := s.held[0]
		s.held = s.held[1:]
		s.heard(c)
	}
}

func (s *session) wait() {
	d := paceWait(time.Duration(s.out.queuedMs()) * time.Millisecond)
	if s.due == nil {
		s.due = time.NewTimer(d)
		return
	}
	s.due.Reset(d)
}

// dueC is due's channel, nil before there is one.
func (s *session) dueC() <-chan time.Time {
	if s.due == nil {
		return nil
	}
	return s.due.C
}
