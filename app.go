// Command shell runs the native Cyros terminal workspace.
package main

import (
	"cyros.com/shell/internal/workspace"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func Root(cx *core.Scope) core.Node {
	if desktop.IsAvailable(cx) {
		// Keep the system window frame and its resize/fullscreen behavior,
		// but draw the entire title bar and its controls in the workspace.
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, workspace.WindowChromeHeight)
		desktop.SetWindowControls(cx, desktop.WindowControls{Hidden: true})
	}
	return workspace.Root(cx)
}

func application(cx *core.Scope) { nsgo.SetMainView(cx, Root) }
func main() {
	nsgo.Run(application, nsgo.WindowSize(1200, 760), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 720, MinHeight: 440}))
}
