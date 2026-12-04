// Package terminalread isolates adapters for features not exposed by the pinned
// MyGo terminal plugin. Keep its private implementation details out of the UI.
package terminalread

import (
	"errors"
	"reflect"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
)

var errUnavailable = errors.New("terminal unavailable or closed")
var errUnsupported = errors.New("unsupported MyGo terminal layout")

// MyGo's VT type is internal, but its row and scroll methods have public
// signatures. Use the same mutex as the terminal's reader, paint and Close.
func withEmulator(t *terminal.Terminal, fn func(outer, vt reflect.Value) error) error {
	if t == nil {
		return errUnavailable
	}
	outer := reflect.ValueOf(t).Elem()
	mu, vt := outer.FieldByName("mu"), outer.FieldByName("term")
	if !mu.IsValid() || mu.Type() != reflect.TypeFor[sync.Mutex]() || vt.Kind() != reflect.Pointer || !mu.CanAddr() || !vt.CanAddr() {
		return errUnsupported
	}
	lock := (*sync.Mutex)(mu.Addr().UnsafePointer())
	lock.Lock()
	defer lock.Unlock()
	if vt.IsNil() {
		return errUnavailable
	}
	return fn(outer, reflect.NewAt(vt.Type(), vt.Addr().UnsafePointer()).Elem())
}

type rowReader interface {
	Cursor() (int, int)
	AtBottom() bool
	ScrollToBottom()
	ScrollToRow(int)
	RowText(int) ([]rune, []int)
}

// ActiveLine returns the physical row under the cursor, even when the viewport
// is scrolled away from it. RowText uses viewport coordinates, so for a
// scrolled viewport read from the live screen under lock and restore the view
// before the renderer can observe any change.
func ActiveLine(t *terminal.Terminal) (text string, err error) {
	err = withEmulator(t, func(_, vt reflect.Value) error {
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
		_, row := v.Cursor()
		runes, _ := v.RowText(row)
		text = strings.TrimRight(string(runes), " ")
		return nil
	})
	return
}

func scrollbar(vt reflect.Value) (offset, rows int, ok bool) {
	get := vt.MethodByName("Scrollbar")
	if !get.IsValid() || get.Type().NumIn() != 0 || get.Type().NumOut() != 1 || get.Type().Out(0).Kind() != reflect.Struct {
		return 0, 0, false
	}
	sb := get.Call(nil)[0]
	x, n := sb.FieldByName("Offset"), sb.FieldByName("Len")
	if x.Kind() != reflect.Uint64 || n.Kind() != reflect.Uint64 {
		return 0, 0, false
	}
	return int(x.Uint()), int(n.Uint()), true
}

// Grid is the physical viewport after the plugin has painted it. The geometry
// comes from the main-thread view; call this only from the UI paint callback.
type Grid struct {
	First, Rows int     // First is one-based within retained rows
	Top, Height float32 // padding before the first row and its cell height in DIPs
}

func PaintedGrid(t *terminal.Terminal) (Grid, bool) {
	if t == nil {
		return Grid{}, false
	}
	v := reflect.ValueOf(t).Elem().FieldByName("v")
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return Grid{}, false
	}
	v = v.Elem()
	rows := v.FieldByName("rows")
	sb, cells, top, scale := v.FieldByName("scrollbar"), v.FieldByName("cellH"), v.FieldByName("oy"), v.FieldByName("scale")
	if sb.Kind() != reflect.Struct || cells.Kind() != reflect.Int || top.Kind() != reflect.Int || scale.Kind() != reflect.Float32 || rows.Kind() != reflect.Int {
		return Grid{}, false
	}
	offset := sb.FieldByName("Offset")
	if offset.Kind() != reflect.Uint64 || scale.Float() <= 0 || cells.Int() <= 0 {
		return Grid{}, false
	}
	return Grid{First: int(offset.Uint()) + 1, Rows: int(rows.Int()), Top: float32(float64(top.Int()) / scale.Float()), Height: float32(float64(cells.Int()) / scale.Float())}, true
}

// SetRightClick updates the native click action without recreating the view
// or replacing its selection/input handling. MyGo reads Options.RightClick
// under mu and has no setter for it in the pinned version.
func SetRightClick(t *terminal.Terminal, action terminal.RightClickAction) error {
	return withEmulator(t, func(outer, _ reflect.Value) error {
		opts := outer.FieldByName("opts")
		if opts.Kind() != reflect.Struct {
			return errUnsupported
		}
		field := opts.FieldByName("RightClick")
		if !field.IsValid() || field.Type() != reflect.TypeFor[terminal.RightClickAction]() || !field.CanAddr() {
			return errUnsupported
		}
		*(*terminal.RightClickAction)(field.Addr().UnsafePointer()) = action
		return nil
	})
}

// SetDefaultCursor changes both the reset default and the current cursor. The
// public options only configure this at construction. The VT enum differs
// from the plugin enum (bar=0, block=1, underline=2), so map it explicitly.
func SetDefaultCursor(t *terminal.Terminal, style terminal.CursorStyle, blink bool) error {
	shape, dec := int64(1), byte('1')
	switch style {
	case terminal.CursorBar:
		shape, dec = 0, '5'
	case terminal.CursorUnderline:
		shape, dec = 2, '3'
	}
	if !blink {
		dec++
	}
	err := withEmulator(t, func(_, vt reflect.Value) error {
		set := vt.MethodByName("SetDefaultCursor")
		if !set.IsValid() || set.Type().NumIn() != 2 || set.Type().In(0).Kind() != reflect.Int32 || set.Type().In(1).Kind() != reflect.Bool {
			return errUnsupported
		}
		s := reflect.New(set.Type().In(0)).Elem()
		s.SetInt(shape)
		set.Call([]reflect.Value{s, reflect.ValueOf(blink)})
		return nil
	})
	// DECSCUSR is fed only to the emulator, never forwarded to the PTY.
	if err == nil {
		t.Feed([]byte{'\x1b', '[', dec, ' ', 'q'})
	}
	return err
}
