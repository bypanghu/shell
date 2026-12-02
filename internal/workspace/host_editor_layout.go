package workspace

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func hostEditorHeader(cx *core.Scope, title string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Padding: core.Symmetric(15, 20), Borders: core.Edges{Bottom: 1}},
		StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{BorderColor: p.border} }),
		Children:  []core.Node{ui.Icon(lucide.Terminal, 18, func() core.Color { return paletteFor(cx).ink }), hostHeading(cx, title)},
	}
}

// A narrow label column keeps related SSH settings aligned on one surface.
func hostEditorSection(cx *core.Scope, name string, fields ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, FlexBasis: core.Pt(0), Padding: core.All(12), Gap: 8, BorderWidth: 0, CornerRadius: 8},
			StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Background: p.editor, BorderColor: p.border} }), Children: fields},
	}}
}
