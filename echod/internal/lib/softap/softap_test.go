//go:build linux

package softap

import (
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// On the loopback, as root: the ports are the real ones, and a DHCP answer is broadcast.
func TestServe(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root for ports 53, 67 and 80")
	}
	s, err := Serve("lo", net.IPv4(127, 0, 0, 1), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "page")
	}), nil)
	if err != nil {
		t.Skip("the ports are not free here:", err)
	}
	q := new(dns.Msg)
	q.SetQuestion("captive.apple.com.", dns.TypeA)
	a, _, err := (&dns.Client{Timeout: 2 * time.Second}).Exchange(q, "127.0.0.1:53")
	if err != nil || len(a.Answer) != 1 || a.Answer[0].(*dns.A).A.String() != "127.0.0.1" {
		t.Errorf("A: %v %v", a, err)
	}
	q.SetQuestion("captive.apple.com.", dns.TypeAAAA)
	if a, _, err := (&dns.Client{Timeout: 2 * time.Second}).Exchange(q, "127.0.0.1:53"); err != nil || a.Rcode != dns.RcodeSuccess || len(a.Answer) != 0 {
		t.Errorf("AAAA: %v %v", a, err)
	}
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	if r, err := c.Get("http://127.0.0.1/"); err != nil {
		t.Error(err)
	} else {
		r.Body.Close()
	}
	s.Close()
	again, err := Serve("lo", net.IPv4(127, 0, 0, 1), http.NotFoundHandler(), nil)
	if err != nil {
		t.Fatal("the ports were not let go of:", err)
	}
	again.Close()
}
