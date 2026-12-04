package terminalread

import (
	"encoding/binary"
	"hash/fnv"
	"reflect"
	"sync/atomic"

	"github.com/egoist/mygo/plugins/terminal"
)

// WatchRedraw wraps the terminal's internal redraw callback so the caller is
// notified whenever the emulator requests a repaint (including background tabs).
// Returns false if the terminal has not yet been attached to a view.
func WatchRedraw(t *terminal.Terminal, onRedraw func()) bool {
	if t == nil || onRedraw == nil {
		return false
	}
	field := reflect.ValueOf(t).Elem().FieldByName("draw")
	if !field.IsValid() || !field.CanAddr() || field.Type() != reflect.TypeFor[atomic.Pointer[func()]]() {
		return false
	}
	ptr := (*atomic.Pointer[func()])(field.Addr().UnsafePointer())
	prev := ptr.Load()
	if prev == nil || *prev == nil {
		return false
	}
	orig := *prev
	wrapped := func() {
		onRedraw()
		orig()
	}
	return ptr.CompareAndSwap(prev, &wrapped)
}

// ScreenDigest returns a fast hash of the terminal's cursor, scrollback range,
// and visible row text so callers can distinguish real output from theme/font redraws.
func ScreenDigest(t *terminal.Terminal) (uint64, bool) {
	if t == nil {
		return 0, false
	}
	_, rows := t.Size()
	var sum uint64
	err := withEmulator(t, func(_, vt reflect.Value) error {
		v, ok := vt.Interface().(rowReader)
		if !ok {
			return errUnsupported
		}
		if !v.AtBottom() {
			offset, _, ok := scrollbar(vt)
			if !ok {
				return errUnsupported
			}
			v.ScrollToBottom()
			defer v.ScrollToRow(offset)
		}
		h := fnv.New64a()
		var buf [8]byte
		writeInt := func(n int) {
			binary.LittleEndian.PutUint64(buf[:], uint64(n))
			_, _ = h.Write(buf[:])
		}
		col, row := v.Cursor()
		writeInt(col)
		writeInt(row)
		if offset, total, ok := scrollbar(vt); ok {
			writeInt(offset)
			writeInt(total)
		}
		for r := range rows {
			runes, _ := v.RowText(r)
			for _, ch := range runes {
				writeInt(int(ch))
			}
			writeInt(-1)
		}
		sum = h.Sum64()
		return nil
	})
	return sum, err == nil
}
