package workspace

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func testWindowChrome(cx *core.Scope) core.Node {
	desktop.SetTitleBar(cx, desktop.TitleBarHidden, WindowChromeHeight)
	desktop.SetWindowControls(cx, desktop.WindowControls{Hidden: true})
	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Height: core.Pt(WindowChromeHeight), AlignItems: core.AlignCenter},
			Children: []core.Node{windowControls(cx), windowDragArea(cx)}},
	}}
}

func TestWindowChromeActions(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless window command recording")
	}
	for _, tc := range []struct {
		name             string
		os               core.OS
		plain, alternate nsgotest.WindowAction
	}{
		{"macOS", core.OSMacOS, nsgotest.WindowToggleFullScreen, nsgotest.WindowToggleMaximize},
		{"Windows", core.OSWindows, nsgotest.WindowToggleMaximize, nsgotest.WindowToggleFullScreen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := nsgotest.Start(t, testWindowChrome, nsgotest.Size(720, 440), nsgotest.Environment(core.Environment{OS: tc.os, Idiom: core.IdiomDesktop}))
			if drag := app.Find("id:window-drag-area"); drag.Props.WindowDrag != core.WindowDragOn || drag.WindowFrame().Size.Width < 500 || drag.WindowFrame().Size.Height != WindowChromeHeight {
				t.Fatalf("expected an unobstructed title-bar drag region, got %+v", drag.WindowFrame())
			}
			for _, id := range []string{"window-close", "window-minimize", "window-resize"} {
				v := app.Find("id:" + id)
				if v.Props.Role != core.RoleButton || v.Props.Label == "" || v.Props.WindowDrag != core.WindowDragOff || v.Props.NoFocus {
					t.Errorf("%s should be a labelled, focusable button outside the drag region", id)
				}
			}
			app.Press("id:window-minimize")
			app.Press("id:window-resize")
			app.PressWith("id:window-resize", core.Modifiers{Alt: true})
			app.SetEnvironment(core.Environment{OS: tc.os, Idiom: core.IdiomDesktop, FullScreen: true})
			if got := app.Find("id:window-resize").Props.Label; got != "退出全屏" {
				t.Fatalf("fullscreen resize label = %q", got)
			}
			app.Press("id:window-resize")
			app.Press("id:window-close")
			var actions []nsgotest.WindowAction
			for _, request := range app.Window {
				actions = append(actions, request.Action)
			}
			want := []nsgotest.WindowAction{
				nsgotest.WindowSetTitleBar, nsgotest.WindowSetControls, nsgotest.WindowMinimize,
				tc.plain, tc.alternate, nsgotest.WindowToggleFullScreen, nsgotest.WindowClose,
			}
			if !slices.Equal(actions, want) {
				t.Fatalf("window actions = %v, want %v", actions, want)
			}
		})
	}
}

func TestWindowChromeNativeMac(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("requires a native macOS window")
	}
	var cx *core.Scope
	app := nsgotest.Start(t, func(scope *core.Scope) core.Node {
		cx = scope
		return testWindowChrome(scope)
	}, nsgotest.Size(760, 480))
	surface := app.Surface("index:0")
	app.Screenshot("window-chrome-native.png")
	app.Press("id:window-minimize")
	app.WaitUntil(3*time.Second, func() bool { return !surface.WindowState().Visible })
	app.Post(func() { desktop.OrderFront(cx) })
	app.WaitUntil(3*time.Second, func() bool { return surface.WindowState().Visible })
	// AppKit's window-server dragging does not take synthetic NSEvents.
	// Verify the native zoom/restore changes the frame, not just a Go signal.
	before := surface.WindowState().Frame
	frameChanged := func() bool {
		frame := surface.WindowState().Frame
		return frame.Width != before.Width || frame.Height != before.Height
	}
	app.PressWith("id:window-resize", core.Modifiers{Alt: true})
	app.WaitUntil(3*time.Second, frameChanged)
	app.PressWith("id:window-resize", core.Modifiers{Alt: true})
	app.WaitUntil(3*time.Second, func() bool { return !frameChanged() })
	app.Press("id:window-resize")
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:window-resize").Props.Label == "退出全屏" })
	app.Press("id:window-resize")
	app.WaitUntil(5*time.Second, func() bool { return app.Find("id:window-resize").Props.Label == "进入全屏" })
}

func TestWindowChromeNativeMacClose(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("requires a native macOS window")
	}
	app := nsgotest.Start(t, testWindowChrome, nsgotest.Size(760, 480))
	app.Press("id:window-close")
	app.WaitUntil(3*time.Second, func() bool { return len(app.Surfaces()) == 0 })
}
