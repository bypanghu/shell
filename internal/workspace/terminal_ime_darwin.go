//go:build darwin && !ios

package workspace

import (
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
)

var imeRefreshPending atomic.Bool

// A terminal moves its focused field instead of moving a selection inside
// the field. Tell AppKit not to reuse the previous character coordinates.
func refreshTerminalIME() {
	app := objc.GetClass("NSApplication")
	if app == 0 || imeRefreshPending.Swap(true) {
		return
	}
	op := objc.NewBlock(func(_ objc.Block) {
		imeRefreshPending.Store(false)
		window := objc.ID(app).Send(objc.RegisterName("sharedApplication")).Send(objc.RegisterName("keyWindow"))
		editor := window.Send(objc.RegisterName("firstResponder"))
		inputContext := objc.RegisterName("inputContext")
		if editor != 0 && objc.Send[bool](editor, objc.RegisterName("respondsToSelector:"), inputContext) {
			editor.Send(inputContext).Send(objc.RegisterName("invalidateCharacterCoordinates"))
		}
	})
	queue := objc.ID(objc.GetClass("NSOperationQueue")).Send(objc.RegisterName("mainQueue"))
	queue.Send(objc.RegisterName("addOperationWithBlock:"), op)
	op.Release()
}
