package workspace

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func parseColor(hex string) core.Color {
	n, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 24)
	return core.RGB(uint32(n))
}

func colorField(cx *core.Scope, label string, value *core.Signal[string]) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{text(label), ui.ColorWell{Label: label, TestID: "color-" + label, Picker: ui.ColorPicker{NoAlpha: true, TestID: "picker-" + label}, Value: func() core.Color { return parseColor(value.Get()) }, OnChange: func(c core.Color) { value.Set(fmt.Sprintf("#%06X", uint32(c)>>8)) }}}}
}

func tint(c, to core.Color, amount uint32) core.Color {
	var result uint32
	for _, shift := range []uint{24, 16, 8} {
		v := (uint32(c)>>shift&255)*(100-amount) + (uint32(to)>>shift&255)*amount
		result |= (v / 100) << shift
	}
	return core.Color(result | 255)
}

// bindAccent themes cx's subtree for the saved accent. Set on the root, the
// theme reaches every page, and setting it again after a save repaints the
// native controls and the custom-painted views that read it.
func (w *workspace) bindAccent(cx *core.Scope) {
	cx.SetTheme(referenceTheme(w.settings.Accent))
}

func (w *workspace) primaryButton(label string, do func()) core.Node {
	// Resolve colors against the window hosting the button, including Preferences.
	return core.Func(func(cx *core.Scope) core.Node {
		return base.Button{
			Label: label, OnPress: func(core.PressEvent) { do() },
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Padding: core.Symmetric(8, 14), MinHeight: core.Pt(34)},
			StyleFunc: primaryControlStyle(cx),
			Children: []core.Node{core.Text{Content: label, Style: core.Style{FontWeight: core.FontWeightSemibold},
				StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.accentInk} })}},
		}
	})
}

func primaryControlStyle(cx *core.Scope) func() core.Style {
	return roundedPaint(cx, func(p palette) core.Style {
		return core.Style{Background: p.accent, Hover: &core.Style{Background: p.accentHover},
			Active: &core.Style{Background: p.accentPressed}, FocusVisible: focusRing(p), Transition: controlMotion(cx)}
	})
}
