package workspace

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTerminalIMERefreshOnFocusedLayout(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("checks engine layout notifications")
	}
	var moves, focuses, refreshes int
	var x *core.Signal[core.Points]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		x = core.NewSignal(cx, core.Points(5))
		return core.View{Children: []core.Node{terminalIMEInput(core.Input{
			TestID: "sink", Ref: &core.Ref{},
			StyleFunc: func() core.Style {
				return core.Style{Position: core.Absolute, Left: core.Pt(x.Get()), Width: core.Pt(1), Height: core.Pt(18)}
			},
			OnFocus: func() { focuses++ }, OnLayout: func(core.Bounds) { moves++ },
		}, func() { refreshes++ }), core.Input{TestID: "other"}}}
	})
	app.Focus("id:sink")
	if focuses == 0 || refreshes == 0 {
		t.Fatal("focus did not notify both the terminal and IME")
	}
	before, layouts := refreshes, moves
	app.Post(func() { x.Set(20) })
	app.Settle()
	if refreshes == before || moves == layouts {
		t.Fatal("moving the focused input did not refresh candidate coordinates")
	}
	app.Focus("id:other")
	before = refreshes
	app.Post(func() { x.Set(40) })
	app.Settle()
	if refreshes != before {
		t.Fatal("inactive terminal refreshed another field's input context")
	}
}
