package softap

import (
	"bytes"
	"net"
	"testing"
)

var own = net.IPv4(192, 168, 77, 1).To4()

// ask is a DHCP message of kind from the phone ending in last, with more options after the kind.
func ask(kind, last byte, options ...byte) []byte {
	b := make([]byte, dhcpHeader)
	b[0], b[1], b[2], b[3] = 1, 1, 6, 3
	copy(b[4:8], []byte{0xde, 0xad, 0xbe, 0xef})
	copy(b[28:34], []byte{2, 0, 0, 0, 0, last})
	b = append(append(b, dhcpMagic...), 53, 1, kind)
	return append(append(b, options...), 255)
}

func TestAPhoneGetsAnAddressAndKeepsIt(t *testing.T) {
	p := newPool(own)
	offer := p.answer(ask(dhcpDiscover, 1))
	if len(offer) < 300 || offer[0] != 2 || offer[3] != 0 || !bytes.Equal(offer[4:8], []byte{0xde, 0xad, 0xbe, 0xef}) {
		t.Fatalf("offer % x", offer)
	}
	ip := offer[16:20]
	if !bytes.Equal(ip[:3], own[:3]) || ip[3] == own[3] {
		t.Fatalf("offered %v", net.IP(ip))
	}
	o := dhcpOptions(offer[dhcpHeader+4:])
	for code, want := range map[byte][]byte{53: {dhcpOffer}, 54: own, 1: {255, 255, 255, 0}, 3: own, 6: own} {
		if !bytes.Equal(o[code], want) {
			t.Errorf("option %d is % x, want % x", code, o[code], want)
		}
	}
	ack := p.answer(ask(dhcpRequest, 1, append([]byte{54, 4, 192, 168, 77, 1, 50, 4}, ip...)...))
	if o := dhcpOptions(ack[dhcpHeader+4:]); o[53][0] != dhcpAck || !bytes.Equal(ack[16:20], ip) {
		t.Fatalf("ack % x", ack)
	}
	if other := p.answer(ask(dhcpDiscover, 2)); bytes.Equal(other[16:20], ip) {
		t.Fatal("two phones were offered one address")
	}
}

func TestAnAddressFromAnotherNetworkIsRefused(t *testing.T) {
	r := newPool(own).answer(ask(dhcpRequest, 1, 50, 4, 10, 0, 0, 7))
	if o := dhcpOptions(r[dhcpHeader+4:]); o[53][0] != dhcpNak || o[51] != nil || !bytes.Equal(r[16:20], make([]byte, 4)) {
		t.Fatalf("got % x", r)
	}
}

func TestWhatGetsNoAnswer(t *testing.T) {
	p := newPool(own)
	whole := ask(dhcpDiscover, 1)
	reply := bytes.Clone(whole)
	reply[0] = 2
	for name, b := range map[string][]byte{
		"nothing":             nil,
		"cut short":           whole[:dhcpHeader+2],
		"no kind":             append(bytes.Clone(whole[:dhcpHeader+4]), 255),
		"an option cut short": append(bytes.Clone(whole[:dhcpHeader+4]), 53, 9, 1),
		"a reply":             reply,
		"another server's":    ask(dhcpRequest, 1, 54, 4, 10, 0, 0, 1),
		"a release":           ask(7, 1),
	} {
		if r := p.answer(b); r != nil {
			t.Errorf("%s was answered with % x", name, r)
		}
	}
}

func TestTheOldestAddressGoesToTheNewPhone(t *testing.T) {
	p := newPool(own)
	first := p.address("0")
	for i := 1; i < poolSize; i++ {
		p.address(string(rune(i + 100)))
	}
	if got := p.address("new"); !got.Equal(first) {
		t.Fatalf("got %v, want %v", got, first)
	}
	if got := p.address("0"); got.Equal(first) {
		t.Fatal("two have the same address")
	}
}
