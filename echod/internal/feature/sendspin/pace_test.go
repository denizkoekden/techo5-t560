package sendspin

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Sendspin/sendspin-go/pkg/protocol"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

func TestPaceWait(t *testing.T) {
	for _, c := range []struct{ queued, want time.Duration }{
		{0, 0},
		{paceFree - 1, 0},
		{paceFree, paceStep},
		{paceAhead - 1, paceStep},
		{paceAhead, paceStep},
		{paceAhead + time.Second, time.Second},
	} {
		if got := paceWait(c.queued); got != c.want {
			t.Errorf("with %v queued the next chunk waits %v, want %v", c.queued, got, c.want)
		}
	}
}

// Half a minute arriving at once is decoded a few seconds ahead, in order, and a clear drops the rest.
func TestHeldChunksAreDecodedAFewSecondsAhead(t *testing.T) {
	if !paced {
		t.Skip("not paced on this board")
	}
	synctest.Test(t, func(t *testing.T) {
		dec, err := decoderFor("pcm", speaker.Rate, speaker.Channels, speaker.Bits, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := &session{
			client: protocol.NewClientFromConn(protocol.Config{}, nil),
			clock:  converged(),
			out:    newOut(&speaker.Player{}),
			dec:    dec,
		}
		s.out.use(s.clock, &s.fed)
		if err := s.out.open(speaker.Rate, speaker.Channels, speaker.Bits); err != nil {
			t.Fatal(err)
		}
		const ms = 100
		from := s.clock.ServerMicrosNow() + 300_000
		for i := range int64(300) {
			s.take(protocol.AudioChunk{Timestamp: from + i*ms*1000, Data: make([]byte, speaker.Rate*ms/1000*4)})
		}
		n := 0
		for end := time.After(10 * time.Second); ; n++ {
			select {
			case <-s.dueC():
				s.next()
				continue
			case <-end:
			}
			break
		}
		// Nothing plays it here, so it creeps past paceAhead, slower and slower.
		if q := s.out.queuedMs(); q < 4000 || q > 6000 {
			t.Errorf("%d ms decoded ahead, want %v or a little more", q, paceAhead)
		}
		if len(s.held) < 200 {
			t.Errorf("%d chunks still held, want most of 300", len(s.held))
		}
		s.cleared()
		if len(s.held) != 0 || s.out.queuedMs() != 0 {
			t.Errorf("a clear left %d chunks held and %d ms queued", len(s.held), s.out.queuedMs())
		}
	})
}
