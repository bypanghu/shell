// Package terminalread provides the cursor-row accessor missing from NSGo v0.4.0.
package terminalread

import (
	"errors"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"reflect"
	"strings"
	"sync"
)

// Keep this adapter isolated until terminal.Terminal exposes the cursor row.
// The emulator type is internal to NSGo; use only its typed read methods.
type emulator interface {
	Cursor() (int, int)
	AltScreen() bool
	ScrollbackRows() int
	ScreenRowText(int) ([]rune, []int)
}

var errUnsupported = errors.New("unsupported NSGo terminal layout: cannot read cursor row")

// ActiveLine returns the physical row under the cursor, not the last row of
// Text() or the row at the bottom of a scrolled viewport.
func ActiveLine(t *terminal.Terminal) (string, error) {
	if t == nil {
		return "", errors.New("terminal unavailable")
	}
	v := reflect.ValueOf(t).Elem()
	mu, vt := v.FieldByName("mu"), v.FieldByName("term")
	if !mu.IsValid() || mu.Type() != reflect.TypeFor[sync.Mutex]() || vt.Kind() != reflect.Pointer || !vt.Type().Implements(reflect.TypeFor[emulator]()) {
		return "", errUnsupported
	}
	// These two fields are private in the pinned NSGo version. Look them up by
	// name and type rather than assuming offsets. Never copy the mutex or read
	// the emulator pointer before locking: Close releases it under this lock.
	lock := (*sync.Mutex)(mu.Addr().UnsafePointer())
	lock.Lock()
	defer lock.Unlock()
	if vt.IsNil() {
		return "", errors.New("terminal closed")
	}
	e := reflect.NewAt(vt.Type(), vt.Addr().UnsafePointer()).Elem().Interface().(emulator)
	_, row := e.Cursor()
	if !e.AltScreen() {
		row += e.ScrollbackRows()
	}
	text, _ := e.ScreenRowText(row)
	return strings.TrimRight(string(text), " "), nil
}
