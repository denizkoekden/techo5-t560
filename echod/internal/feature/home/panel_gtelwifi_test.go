//go:build !dot && !spot && !panel

package home

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// The Galaxy Tab E's panel is 1280x800 as it stands, the Show 8's size.
func TestTheGalaxyTabEPanelIsTheShow8s(t *testing.T) {
	defer func(b string) { layout.Board = b }(layout.Board)
	layout.Board = "gtelwifi"
	if w, h := panelSize(); w != 1280 || h != 800 {
		t.Errorf("panelSize on the Galaxy Tab E: %dx%d, want 1280x800", w, h)
	}
}
