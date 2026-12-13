//go:build linux && !panel

package improv

import (
	"context"
	"log/slog"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	proto "github.com/HuskerMinion/techo5/echod/internal/lib/improv"
	"github.com/HuskerMinion/techo5/echod/internal/lib/softap"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wifi"
)

// The second way into a session, beside Bluetooth, on a device that can do it (hasHotspot): an open
// hotspot of the device's own, whose page opens by itself on a phone that joins it, with the networks
// around to pick from. What the page sends goes the way a network sent over Bluetooth does, the press it
// needs first included.
//
// The radio does one thing at a time, so the hotspot goes away for as long as a network is tried, and
// comes back when that failed. It also keeps the device from finding a network it knows: where one is
// saved and no phone has come after hotspotAlone, it makes way for the rest of the session (a router
// that starts slower than the device, after a power cut).

const (
	hotspotIP    = "192.168.77.1"
	hotspotCIDR  = hotspotIP + "/24"
	hotspotAlone = 3 * time.Minute

	// hotspotLinger is how long the hotspot stays once a network is to be tried, so the phone's page
	// can say so: it asks every two seconds.
	hotspotLinger = 5 * time.Second
)

// step is what the page shows.
type step int

const (
	stepPick  step = iota // the networks to pick from
	stepPress             // one was sent, the press is missing
	stepJoin              // it is being tried, the hotspot is about to go
)

// hotspot is one session's.
type hotspot struct {
	sent    chan proto.WiFi // a network the page sent
	touched chan struct{}   // a phone did something: the session is not idle

	mu      sync.Mutex
	name    string
	nets    []wifi.Network
	server  *softap.Server
	at      step
	failed  string // the network that could not be joined, for the page to say
	visited bool
	gone    bool // closed for good
}

// newHotspot listens around while it still can, and opens the hotspot. Nil where there is none, and
// where it did not open: the session goes on with Bluetooth alone.
func newHotspot(ctx context.Context, device string) *hotspot {
	if !hasHotspot {
		return nil
	}
	h := &hotspot{sent: make(chan proto.WiFi, 1), touched: make(chan struct{}, 1), name: hotspotName(device)}
	nets, err := wifi.Scan(ctx)
	if err != nil {
		slog.Warn("improv: listening for networks before the hotspot failed", "err", err)
	}
	h.nets = nets
	if !h.open(ctx) {
		return nil
	}
	return h
}

// hotspotName is the hotspot's name: at most 32 bytes on the air.
func hotspotName(device string) string {
	n := strings.TrimSpace("Setup " + device)
	for len(n) > 32 {
		_, size := utf8.DecodeLastRuneInString(n)
		n = n[:len(n)-size]
	}
	return n
}

func (h *hotspot) open(ctx context.Context) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gone || h.server != nil {
		return h.server != nil
	}
	if err := wifi.OpenHotspot(ctx, h.name, hotspotCIDR); err != nil {
		slog.Warn("improv: the setup hotspot did not open", "err", err)
		return false
	}
	hotspotDoor(true)
	s, err := softap.Serve(wifi.Interface(), net.ParseIP(hotspotIP), h.page(), h.touch)
	if err != nil {
		slog.Warn("improv: nothing to serve on the setup hotspot", "err", err)
		hotspotDoor(false)
		wifi.CloseHotspot(ctx, hotspotCIDR)
		return false
	}
	h.server, h.at = s, stepPick
	slog.Info("improv: the setup hotspot is open", "ssid", h.name)
	return true
}

// down takes the hotspot off the air; open puts it back. It reports whether it was there.
func (h *hotspot) down() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	s := h.server
	h.server = nil
	h.mu.Unlock()
	if s == nil {
		return false
	}
	s.Close() // not under the lock: a page being written takes it
	wifi.CloseHotspot(context.Background(), hotspotCIDR)
	hotspotDoor(false)
	slog.Info("improv: the setup hotspot is closed")
	return true
}

// close is down for good.
func (h *hotspot) close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.gone = true
	h.mu.Unlock()
	h.down()
}

// asks is the networks the page sends, and touches its signs of life: never anything without a hotspot.
func (h *hotspot) asks() <-chan proto.WiFi {
	if h == nil {
		return nil
	}
	return h.sent
}

func (h *hotspot) touches() <-chan struct{} {
	if h == nil {
		return nil
	}
	return h.touched
}

func (h *hotspot) touch() {
	h.mu.Lock()
	h.visited = true
	h.mu.Unlock()
	select {
	case h.touched <- struct{}{}:
	default:
	}
}

// show is what the page shows from now on.
func (h *hotspot) show(at step) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.at = at
	if at != stepPick {
		h.failed = ""
	}
	h.mu.Unlock()
}

// leave gives the phone's page time to say what comes next, then takes the hotspot down for a join.
func (h *hotspot) leave(ctx context.Context) {
	if h == nil {
		return
	}
	h.mu.Lock()
	up, visited := h.server != nil, h.visited
	h.mu.Unlock()
	if up && visited {
		select {
		case <-ctx.Done():
		case <-time.After(hotspotLinger):
		}
	}
	h.down()
}

// back opens the hotspot again after a join that failed.
func (h *hotspot) back(ctx context.Context, ssid string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.failed = ssid
	h.mu.Unlock()
	h.open(ctx)
}

// lonely takes the hotspot down when no phone came and the device knows a network it could be finding.
func (h *hotspot) lonely() {
	if h == nil {
		return
	}
	h.mu.Lock()
	visited := h.visited
	h.mu.Unlock()
	if !visited && len(wifi.Saved()) > 0 && h.down() {
		slog.Info("improv: no phone came to the hotspot, looking for the networks this device knows")
	}
}

// scanned is the scan for a phone on Bluetooth: an access point cannot listen around, so while the
// hotspot is up it is what was heard before it opened.
func (h *hotspot) scanned(ctx context.Context) ([]wifi.Network, error) {
	if h != nil {
		h.mu.Lock()
		up, nets := h.server != nil, h.nets
		h.mu.Unlock()
		if up {
			return nets, nil
		}
	}
	return wifi.Scan(ctx)
}

// iptables runs one iptables command; a variable, for tests.
var iptables = func(tool string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, tool, append([]string{"-w"}, args...)...).Run()
}

// hotspotRules are the firewall's while the hotspot is up, in the order they stand: anyone in range can
// be on it, so it gets its address, its names and the page, and nothing else the device serves.
func hotspotRules(tool string) [][]string {
	in := []string{"-i", wifi.Interface()}
	drop := append(in[:2:2], "-j", "DROP")
	if tool != "iptables-legacy" {
		return [][]string{drop}
	}
	let := func(proto, port string) []string {
		return append(in[:2:2], "-p", proto, "--dport", port, "-j", "ACCEPT")
	}
	return [][]string{let("udp", "67"), let("udp", "53"), let("tcp", "80"), drop}
}

// hotspotDoor puts the hotspot's rules before all others, or takes them out: every copy, so one left by
// a daemon that died goes too.
func hotspotDoor(open bool) {
	for _, tool := range []string{"iptables-legacy", "ip6tables-legacy"} {
		rules := hotspotRules(tool)
		for _, r := range rules {
			for range 4 {
				if iptables(tool, append([]string{"-D", "INPUT"}, r...)...) != nil {
					break
				}
			}
		}
		if !open {
			continue
		}
		for i := len(rules) - 1; i >= 0; i-- {
			if err := iptables(tool, append([]string{"-I", "INPUT", "1"}, rules[i]...)...); err != nil {
				slog.Warn("improv: a firewall rule for the setup hotspot failed", "tool", tool, "err", err)
			}
		}
	}
}

// endLeftover closes a hotspot an earlier daemon opened and could not close.
func endLeftover(ctx context.Context) {
	if !hasHotspot {
		return
	}
	hotspotDoor(false)
	if wifi.Available() && wifi.HotspotOpen(ctx) {
		slog.Info("improv: closing a hotspot left open")
		wifi.CloseHotspot(ctx, hotspotCIDR)
	}
}
