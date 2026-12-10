//go:build !dot && !spot

package display

import (
	"log/slog"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/buttons"
)

// A tablet's home key and back key (hardware/buttons' Home and Back, the Galaxy Tab E's), as a tablet's
// would be: home goes between the clock and the dashboard, back goes one step back towards the clock. A
// hold of the home key is the assistant's (feature/voice), and the app switch key does nothing of its
// own: both reach Home Assistant as events (feature/buttons), the app switch to be given a meaning there.
// No Echo has these keys and none reports them.

// listenNavKeys has the home and back keys move between the clock and the dashboard. In build.
func (d *Display) listenNavKeys() {
	buttons.Get().Events.Listen(func(e buttons.Event) {
		if e.Kind != buttons.Tap || buttons.Claimed(e) {
			return
		}
		switch e.Name {
		case buttons.Home:
			d.homeKey()
		case buttons.Back:
			d.backKey()
		}
	})
}

// dashUp is whether the dashboard is the page, asked for or standing in for the clock.
func (d *Display) dashUp() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dash || d.dashShowing
}

// homeKey puts the dashboard up from the clock, and takes it down again to the clock. With the
// Dashboard setting Off there is nothing to put up, and the key only lights the screen as a touch would.
func (d *Display) homeKey() {
	d.touchedNow()
	if d.dashUp() {
		slog.Info("screen: the home key, back to the clock")
		d.closeDashboard()
		return
	}
	if !d.openDashboard() {
		slog.Info("screen: the home key, but the dashboard is off")
		d.wake()
	}
}

// backKey goes one step back: from a view Home Assistant opened (dashboard_show_view) to the
// dashboard of the Dashboard setting, from that to the clock. On the clock it only lights the screen.
func (d *Display) backKey() {
	d.touchedNow()
	if !d.dashUp() {
		d.wake()
		return
	}
	f := dashboard.Get()
	if f.Secondary() || f.ActivePath() != "" && f.ActivePath() != savedPath() {
		slog.Info("screen: the back key, back to the dashboard")
		d.openDashboard()
		return
	}
	slog.Info("screen: the back key, back to the clock")
	d.closeDashboard()
}

// touchedNow counts a key as a touch: somebody is at the screen, so it brightens from a dim and the
// idle clock does not come back at once.
func (d *Display) touchedNow() {
	d.mu.Lock()
	d.touchedAt = time.Now()
	d.mu.Unlock()
}

// savedPath is the dashboard path of the Dashboard setting, which ActivePath gives when no view Home
// Assistant opened is up.
func savedPath() string { return config.Get().Dashboard.Path }
