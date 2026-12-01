// Command shell runs the native Cyros terminal workspace.
package main

import (
	"cyros.com/shell/internal/workspace"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func Root(cx *core.Scope) core.Node { return workspace.Root(cx) }
func application(cx *core.Scope)    { nsgo.SetMainView(cx, Root) }
func main() {
	nsgo.Run(application, nsgo.WindowSize(1200, 760), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 720, MinHeight: 440}))
}
