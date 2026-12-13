package media

import (
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// volumeQuiet is how long the volume has to rest before its level is written.
const volumeQuiet = time.Second

// volumeSave keeps the level off the flash while a knob turns or a volume key is held, and writes it
// once, volumeQuiet after the last step. A write is flushed to the disk and takes half a second on the
// Echo 1st gen's SD card. Run for every step it held up the buttons' reader, and the kernel dropped
// what the volume ring counted meanwhile.
type volumeSave struct {
	mu      sync.Mutex
	timer   *time.Timer
	release func()
}

// hold is called before a step.
func (v *volumeSave) hold() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.release != nil {
		v.timer.Reset(volumeQuiet)
		return
	}
	v.release = config.HoldWrites()
	v.timer = time.AfterFunc(volumeQuiet, v.settle)
}

// settle writes the level, off the buttons' reader.
func (v *volumeSave) settle() {
	v.mu.Lock()
	release := v.release
	v.release = nil
	v.mu.Unlock()
	if release != nil {
		release()
	}
}
