package media

import (
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// A turn of the knob is written once, after it rests, and the level is there to read all along.
func TestVolumeStepsAreWrittenOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	config.Use(path)
	synctest.Test(t, func(t *testing.T) {
		var v volumeSave
		for step := range 5 {
			v.hold()
			if err := config.Set().Speaker().Volume(step + 1); err != nil {
				t.Fatal(err)
			}
			time.Sleep(volumeQuiet / 2)
		}
		if got := config.Get().Speaker.Volume; got != 5 {
			t.Errorf("volume = %d while turning, want 5", got)
		}
		if _, err := os.Stat(path); err == nil {
			t.Error("a step was written while the knob still turned")
		}
		time.Sleep(volumeQuiet)
		synctest.Wait()
		if _, err := os.Stat(path); err != nil {
			t.Errorf("the level was not written once it rested: %v", err)
		}
	})
}
