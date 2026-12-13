//go:build linux

// Package softap serves the phones on a hotspot the device opened itself: an address over DHCP, a DNS
// that answers every name with the device, and a web page. That is what makes a phone open the page by
// itself, as for a hotel's sign-in. It neither opens the hotspot nor gives anyone the internet.
package softap

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/sys/unix"

	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// Server is the three of them, up until Close.
type Server struct {
	dhcp net.PacketConn
	dns  *dns.Server
	web  *http.Server
}

// Serve starts them on the interface ifc, where the device is ip (in a /24). page answers every request
// to port 80, whatever its host. joined is told of each phone that was given an address.
func Serve(ifc string, ip net.IP, page http.Handler, joined func()) (*Server, error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var err error
		if e := c.Control(func(fd uintptr) {
			err = errors.Join(
				unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1),
				unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BROADCAST, 1),
				unix.BindToDevice(int(fd), ifc))
		}); e != nil {
			return e
		}
		return err
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := &Server{}
	var err error
	if s.dhcp, err = lc.ListenPacket(ctx, "udp4", "0.0.0.0:67"); err != nil {
		return nil, err
	}
	names, err := lc.ListenPacket(ctx, "udp4", net.JoinHostPort(ip.String(), "53"))
	if err != nil {
		s.Close()
		return nil, err
	}
	s.dns = &dns.Server{PacketConn: names, Handler: everyName(ip)}
	http80, err := lc.Listen(ctx, "tcp4", net.JoinHostPort(ip.String(), "80"))
	if err != nil {
		_ = names.Close()
		s.dns = nil
		s.Close()
		return nil, err
	}
	s.web = &http.Server{Handler: page, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}

	p := newPool(ip)
	safe.Go("hotspot dhcp", func() {
		b := make([]byte, 1500)
		for {
			n, _, err := s.dhcp.ReadFrom(b)
			if err != nil {
				return
			}
			r := p.answer(b[:n])
			if r == nil {
				continue
			}
			// Broadcast: the phone has no address yet to be sent it at.
			if _, err := s.dhcp.WriteTo(r, &net.UDPAddr{IP: net.IPv4bcast, Port: 68}); err != nil {
				slog.Warn("softap: a DHCP answer was not sent", "err", err)
			} else if joined != nil && r[dhcpHeader+4+2] == dhcpAck {
				joined()
			}
		}
	})
	safe.Go("hotspot dns", func() { _ = s.dns.ActivateAndServe() })
	safe.Go("hotspot web", func() { _ = s.web.Serve(http80) })
	return s, nil
}

// Close stops them. A page being sent has a second to get out.
func (s *Server) Close() {
	if s.web != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if s.web.Shutdown(ctx) != nil {
			_ = s.web.Close()
		}
		cancel()
	}
	if s.dns != nil {
		_ = s.dns.Shutdown()
		_ = s.dns.PacketConn.Close()
	}
	if s.dhcp != nil {
		_ = s.dhcp.Close()
	}
}

// everyName answers every name with ip. A question for anything but an IPv4 address gets an answer with
// nothing in it, so a phone does not wait for an IPv6 one.
func everyName(ip net.IP) dns.HandlerFunc {
	return func(w dns.ResponseWriter, q *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(q)
		m.Authoritative = true
		for _, x := range q.Question {
			if x.Qtype == dns.TypeA && x.Qclass == dns.ClassINET {
				m.Answer = append(m.Answer, &dns.A{A: ip,
					Hdr: dns.RR_Header{Name: x.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 5}})
			}
		}
		_ = w.WriteMsg(m)
	}
}
