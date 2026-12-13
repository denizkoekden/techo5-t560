package wifi

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// A hotspot in place of the link: on a device whose Wi-Fi has one interface (the Echo 1st gen's ath6kl),
// the supplicant that joins networks opens an access point instead, and goes back to joining after. The
// network is only in the supplicant's memory, never in Conf, so a reread of Conf is the way back, and
// Join, which does one, works from here too.

// hotspotFreq is channel 11, which every country allows.
const hotspotFreq = 2462

// hotspotUp is how long the access point may take to start.
var hotspotUp = 10 * time.Second

// ip runs the ip tool; a variable for the tests.
var ip = func(ctx context.Context, args ...string) error {
	if out, err := exec.CommandContext(ctx, "ip", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("ip %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// OpenHotspot opens an open network named ssid, with the device at cidr on it, and leaves whatever
// network it was on. CloseHotspot ends it, as does any error here.
func OpenHotspot(ctx context.Context, ssid, cidr string) (err error) {
	if err := checkName(ssid); err != nil {
		return err
	}
	// The DHCP client would take the address away again.
	stopDHCP()
	defer func() {
		if err != nil {
			CloseHotspot(context.Background(), cidr)
		}
	}()
	out, err := cli(ctx, "add_network")
	if err != nil {
		return err
	}
	id := strings.TrimSpace(out)
	if _, err := strconv.Atoi(id); err != nil {
		return fmt.Errorf("wifi: add_network answered %q", id)
	}
	for _, kv := range [][2]string{
		{"ssid", hex.EncodeToString([]byte(ssid))},
		{"mode", "2"},
		{"frequency", strconv.Itoa(hotspotFreq)},
		{"key_mgmt", "NONE"},
	} {
		if _, err := cli(ctx, "set_network", id, kv[0], kv[1]); err != nil {
			return err
		}
	}
	if _, err := cli(ctx, "select_network", id); err != nil {
		return err
	}
	for deadline := time.Now().Add(hotspotUp); !HotspotOpen(ctx); {
		if time.Now().After(deadline) {
			return errors.New("wifi: the access point did not start")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(joinPoll):
		}
	}
	return ip(ctx, "addr", "replace", cidr, "dev", iface())
}

// CloseHotspot goes back to the networks the device knows.
func CloseHotspot(ctx context.Context, cidr string) {
	_ = ip(ctx, "addr", "del", cidr, "dev", iface())
	if _, err := cli(ctx, "reconfigure"); err != nil {
		slog.Warn("wifi: going back from the hotspot failed", "err", err)
	}
	startDHCP()
}

// HotspotOpen is whether the supplicant is an access point now.
func HotspotOpen(ctx context.Context) bool {
	out, err := cli(ctx, "status")
	return err == nil && strings.Contains(out, "mode=AP\n") && strings.Contains(out, "wpa_state=COMPLETED\n")
}
