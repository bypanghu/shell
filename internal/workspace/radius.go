package workspace

import (
	"strconv"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func radiusPicker(cx *core.Scope, d draftSettings) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter, MinHeight: core.Pt(32)}, Children: []core.Node{
		text("界面圆角", 14),
		ui.Slider{TestID: "corner-radius", Label: "界面圆角", Min: 0, Max: config.MaxCornerRadius, Step: 1, Style: core.Style{FlexGrow: 1}, Value: func() float64 { return float64(d.Get().radius) }, OnChange: func(n float64) { d.edit(func(v *preferences) { v.radius = int(n) }) }},
		core.Text{ContentFunc: func() string { return strconv.Itoa(d.Get().radius) + " pt" }, Style: core.Style{Width: core.Pt(38), TextAlign: core.TextAlignRight}, StyleFunc: paint(cx, mutedStyle)},
	}}
}
