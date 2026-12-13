package softap

import (
	"bytes"
	"encoding/binary"
	"net"
	"sync"
)

// The DHCP a phone needs to use the hotspot, and no more: one address per hardware address, out of a
// small pool, and this device as the router and the name server (RFC 2131).

const (
	dhcpDiscover = 1
	dhcpOffer    = 2
	dhcpRequest  = 3
	dhcpAck      = 5
	dhcpNak      = 6

	// leaseSecs is short: the hotspot is gone in minutes.
	leaseSecs = 300

	poolFirst = 10
	poolSize  = 40

	dhcpHeader = 236 // up to the magic cookie
)

var dhcpMagic = []byte{99, 130, 83, 99}

// pool is who has which address.
type pool struct {
	ip net.IP // the hotspot's own, in a /24

	mu   sync.Mutex
	by   map[string]byte // hardware address -> last byte
	next int
}

func newPool(ip net.IP) *pool { return &pool{ip: ip.To4(), by: map[string]byte{}} }

// address is hw's address, the same one each time. Once the pool is used up the oldest goes to the new one.
func (p *pool) address(hw string) net.IP {
	p.mu.Lock()
	defer p.mu.Unlock()
	last, ok := p.by[hw]
	if !ok {
		last = byte(poolFirst + p.next%poolSize)
		p.next++
		for k, v := range p.by {
			if v == last {
				delete(p.by, k)
			}
		}
		p.by[hw] = last
	}
	return net.IPv4(p.ip[0], p.ip[1], p.ip[2], last).To4()
}

// answer is the reply to one DHCP message, nil for one that gets none.
func (p *pool) answer(b []byte) []byte {
	if len(b) < dhcpHeader+4 || b[0] != 1 || b[1] != 1 || b[2] != 6 || !bytes.Equal(b[dhcpHeader:dhcpHeader+4], dhcpMagic) {
		return nil
	}
	opts := dhcpOptions(b[dhcpHeader+4:])
	kind := opts[53]
	if len(kind) != 1 {
		return nil
	}
	ip := p.address(string(b[28:34]))
	reply := byte(dhcpOffer)
	switch kind[0] {
	case dhcpDiscover:
	case dhcpRequest:
		if id := opts[54]; id != nil && !bytes.Equal(id, p.ip) {
			return nil // it took another server's offer
		}
		// What it asks for is in option 50, or, for a lease it already has, in ciaddr. One from another
		// network is refused, so the phone asks anew instead of keeping it.
		want := opts[50]
		if want == nil {
			want = b[12:16]
		}
		reply = dhcpAck
		if !bytes.Equal(want, ip) {
			reply = dhcpNak
		}
	default:
		return nil
	}

	r := make([]byte, dhcpHeader, 300)
	copy(r, b[:dhcpHeader])
	r[0] = 2                // a reply
	r[3] = 0                // hops
	clear(r[8:10])          // secs
	clear(r[12:28])         // ciaddr, yiaddr, siaddr, giaddr
	clear(r[44:dhcpHeader]) // sname, file
	r = append(r, dhcpMagic...)
	add := func(code byte, v ...byte) { r = append(append(r, code, byte(len(v))), v...) }
	add(53, reply)
	add(54, p.ip...)
	if reply != dhcpNak {
		copy(r[16:20], ip)
		add(51, binary.BigEndian.AppendUint32(nil, leaseSecs)...)
		add(1, 255, 255, 255, 0)
		add(3, p.ip...)
		add(6, p.ip...)
	}
	r = append(r, 255)
	for len(r) < 300 { // BOOTP's least, which some clients hold a reply to
		r = append(r, 0)
	}
	return r
}

// dhcpOptions are a message's options by their code. One cut short ends them.
func dhcpOptions(b []byte) map[byte][]byte {
	out := map[byte][]byte{}
	for i := 0; i < len(b); {
		code := b[i]
		if code == 255 {
			break
		}
		if code == 0 {
			i++
			continue
		}
		if i+2 > len(b) || i+2+int(b[i+1]) > len(b) {
			break
		}
		out[code] = b[i+2 : i+2+int(b[i+1])]
		i += 2 + int(b[i+1])
	}
	return out
}
