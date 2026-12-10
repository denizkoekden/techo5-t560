//go:build !dot && !spot && !panel

package touch

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// The Galaxy Tab E's panel is the Show 8's size and arrangement, so it takes the Show 8's values.
func TestTheGalaxyTabETakesTheShow8sValues(t *testing.T) {
	defer func(b string) { layout.Board = b }(layout.Board)
	layout.Board = "gtelwifi"
	if got := onBoard("show5", "show8", "skylight"); got != "show8" {
		t.Errorf("onBoard on the Galaxy Tab E: %q, want show8", got)
	}
}
