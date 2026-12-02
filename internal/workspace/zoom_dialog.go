package workspace

import (
	"time"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// zoomDialog presents its children as one surface. Origin is in window points;
// without a pointer or trigger it expands in place at the center.
type zoomDialog struct {
	TestID, Label   string
	Origin          *core.Point
	Width           core.Points
	Height          core.Length // optional; scrolling forms reserve space for fixed actions
	CloseOnBackdrop func() bool
	OnClose         func()
	Children        []core.Node
}

func (d zoomDialog) Render(cx *core.Scope) core.Node {
	motion := core.Transition{Duration: 220 * time.Millisecond, Easing: core.EaseOut, Properties: core.TransitionTransform | core.TransitionOpacity}
	start := core.Style{Opacity: core.Alpha(.15), Transform: core.Transform{Scale: .08}}
	if d.Origin != nil {
		window := cx.Env().Window()
		start.Transform.TranslateX = d.Origin.X - window.Width/2
		start.Transform.TranslateY = d.Origin.Y - window.Height/2
	}
	// Keep the backdrop policy live: the same open dialog can go from busy to dismissible.
	backdrop := core.View{TestID: d.TestID + "-backdrop", NoFocus: true, AccessibilityElementsHidden: func() bool { return true },
		Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100),
			Background: core.RGBA(0, .26), BackdropFilters: []core.Filter{core.Blur(6)}},
		OnPress: func(core.PressEvent) {
			if d.CloseOnBackdrop != nil && d.CloseOnBackdrop() {
				d.OnClose()
			}
		}}
	return base.Dialog{DefaultOpen: true, Label: d.Label, TestID: d.TestID, Animation: core.ModalNone,
		NoCloseOnBackdropPress: true, Before: []core.Node{backdrop},
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				d.OnClose()
			}
		},
		StartingStyle: start,
		PopupStyle: core.Style{Width: core.Pt(d.Width), Height: d.Height, MaxWidth: core.Pct(92), MaxHeight: core.Pct(92), FontSize: config.FontSize,
			CornerRadius: 14, BorderWidth: 1, Transition: motion, Shadows: []core.BoxShadow{ui.Shadow(0, 14, 36, -8, ui.Black(.25))}},
		PopupStyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Background: p.surface, BorderColor: p.border} }),
		Children:       d.Children}
}
