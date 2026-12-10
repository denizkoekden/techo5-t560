//go:build !dot && !spot && !panel

package buttons

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// On the Galaxy Tab E the home key and the two touch keys are buttons; on any other board of the build
// they are not, so nothing is offered for keys it does not have.
func TestGtelwifiNavKeys(t *testing.T) {
	want := map[uint16]Name{keyHomepage: Home, keyBack: Back, keyAppSelect: AppSwitch}
	for code, name := range want {
		got, ok := codes[code]
		if layout.Gtelwifi() {
			if !ok || got != name {
				t.Errorf("code %d = %q, want %q", code, got, name)
			}
			if !Has(name) {
				t.Errorf("Has(%q) = false on the Galaxy Tab E", name)
			}
			continue
		}
		if ok {
			t.Errorf("code %d is %q on a board that is not the Galaxy Tab E", code, got)
		}
	}
	if repeats(Home) || repeats(Back) || repeats(AppSwitch) {
		t.Error("a navigation key repeats like a volume key")
	}
}
