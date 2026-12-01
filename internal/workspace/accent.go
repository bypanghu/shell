package workspace

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

var (
	appAccent        = parseColor(darkColors.Gold)
	appAccentHover   = parseColor(darkColors.GoldHover)
	appAccentPressed = parseColor(darkColors.GoldPressed)
	appAccentInk     = parseColor(darkColors.ActiveInk)
)

func parseColor(hex string) core.Color {
	n, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 24)
	return core.RGB(uint32(n))
}

func colorField(cx *core.Scope, label string, value *core.Signal[string]) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{text(label, 14), ui.ColorWell{Label: label, TestID: "color-" + label, Picker: ui.ColorPicker{NoAlpha: true, TestID: "picker-" + label}, Value: func() core.Color { return parseColor(value.Get()) }, OnChange: func(c core.Color) { value.Set(fmt.Sprintf("#%06X", uint32(c)>>8)) }}}}
}

func tint(c, to core.Color, amount uint32) core.Color {
	var result uint32
	for _, shift := range []uint{24, 16, 8} {
		v := (uint32(c)>>shift&255)*(100-amount) + (uint32(to)>>shift&255)*amount
		result |= (v / 100) << shift
	}
	return core.Color(result | 255)
}

// A settings window has its own theme scope; native appearance is app-wide.
func (w *workspace) bindAccent(cx *core.Scope) {
	cx.SetTheme(referenceTheme())
}

func (w *workspace) primaryButton(label string, do func()) core.Node {
	return w.accentButton(label, true, nil, do)
}

func (w *workspace) accentButton(label string, showText bool, icon func() *core.SVG, do func()) core.Node {
	var children []core.Node
	if icon != nil {
		children = append(children, ui.Icon(icon, 16, func() core.Color { return appAccentInk }))
	}
	if showText {
		children = append(children, core.Text{Content: label, Style: core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold, Color: appAccentInk}})
	}
	return base.Button{
		Label: label, OnPress: func(core.PressEvent) { do() },
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Gap: 6, Padding: core.Symmetric(8, 14), MinHeight: core.Pt(34),
			CornerRadius: appCornerRadius, Background: appAccent,
			Hover:        &core.Style{Background: appAccentHover},
			Active:       &core.Style{Background: appAccentPressed},
			FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: 1, OutlineColor: appAccent},
		},
		Children: children,
	}
}
