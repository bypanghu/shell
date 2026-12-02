//go:build darwin && !ios

package workspace

import (
	"math"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Query the same screen rectangle as a macOS input method, with marked text
// in the real terminal field editor, before and after a cursor move.
func TestTerminalIMENativeRect(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("requires AppKit")
	}
	prefs := config.Defaults()
	prefs.LineNumbers = true
	app, term, _, _ := startTerminalView(t, prefs)
	type rect struct{ X, Y, W, H float64 }
	type span struct{ Loc, Len uint64 }
	sel := objc.RegisterName
	var previous rect
	for i, pos := range []string{"\x1b[1;1H", "\x1b[8;12H"} {
		term.Feed([]byte(pos))
		app.Settle()
		sink := app.FindMounted("label:Test terminal").Bounds()
		done := make(chan struct{})
		op := objc.NewBlock(func(_ objc.Block) {
			defer close(done)
			nsapp := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
			win := nsapp.Send(sel("keyWindow"))
			if win == 0 {
				win = nsapp.Send(sel("orderedWindows")).Send(sel("firstObject"))
			}
			editor := win.Send(sel("firstResponder"))
			query := sel("firstRectForCharacterRange:actualRange:")
			if editor == 0 || !objc.Send[bool](editor, sel("respondsToSelector:"), query) {
				t.Error("no focused AppKit editor")
				return
			}
			if i == 0 {
				text := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "pinyin")
				editor.Send(sel("setMarkedText:selectedRange:replacementRange:"), text, span{6, 0}, span{math.MaxInt64, 0})
			}
			root := win.Send(sel("contentView"))
			box := objc.Send[rect](root, sel("convertRect:toView:"), rect{float64(sink.Origin.X), float64(sink.Origin.Y), float64(sink.Size.Width), float64(sink.Size.Height)}, objc.ID(0))
			want := objc.Send[rect](win, sel("convertRectToScreen:"), box)
			got := objc.Send[rect](editor, query, span{0, 6}, uintptr(0))
			if got.H <= 0 || math.Abs(got.X-want.X) > 2 || math.Abs(got.Y-want.Y) > 4 {
				t.Errorf("candidate rect %+v, want near %+v", got, want)
			}
			if i != 0 && (got.X <= previous.X || got.Y >= previous.Y) {
				t.Errorf("candidate did not move right and down: %+v -> %+v", previous, got)
			}
			previous = got
		})
		objc.ID(objc.GetClass("NSOperationQueue")).Send(sel("mainQueue")).Send(sel("addOperationWithBlock:"), op)
		op.Release()
		<-done
	}
}
