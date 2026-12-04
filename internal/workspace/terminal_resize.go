package workspace

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const terminalResizeDelay = 80 * time.Millisecond

type viewportSize struct{ w, h float32 }

type terminalViewport struct {
	size, pending viewportSize
	changed       time.Time
}

func (v *terminalViewport) fixed(c *ui.Context) viewportSize {
	if v.pending != (viewportSize{}) {
		if left := v.changed.Add(terminalResizeDelay).Sub(c.Now()); left <= 0 {
			v.size, v.pending = v.pending, viewportSize{}
		} else {
			c.After(left)
		}
	}
	return v.size
}

// Keep the previous PTY grid during a live resize, clipping it to the new
// viewport. Let the plugin resize both Ghostty and the PTY on the next settled
// layout instead of trying to synchronize sizes from two independent layers.
func (v *terminalViewport) observe(size viewportSize, now time.Time, invalidate func()) {
	if size.w <= 0 || size.h <= 0 {
		return
	}
	if v.size == (viewportSize{}) {
		v.size = size
		invalidate()
		return
	}
	if size == v.size {
		v.pending = viewportSize{}
	} else if size != v.pending {
		v.pending, v.changed = size, now
		invalidate()
	}
}
