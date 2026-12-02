package workspace

import (
	"strconv"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func hostListDivider(cx *core.Scope) func() core.Style {
	return paint(cx, func(p palette) core.Style { return core.Style{Borders: core.Edges{Top: 1}, BorderColor: p.border} })
}

func hostListEmpty(cx *core.Scope, ref *core.Ref, add func(), importing func() bool, importJSON func()) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.Symmetric(40, 16), Gap: 8}, StyleFunc: hostListDivider(cx), Children: []core.Node{
		core.Text{Content: "尚未保存 SSH 主机", Style: core.Style{FontSize: 16, FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
		hint("添加主机地址，或导入已有的 JSON 连接配置。"),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Margin: core.Edges{Top: 8}}, Children: []core.Node{
			ui.Button{Text: "添加第一台主机", Ref: ref, OnPress: add},
			hostToolbarButton(cx, "从 JSON 导入", "正在导入…", lucide.Download, importing, importJSON),
		}},
	}}
}

func authIcon(method string) func() *core.SVG {
	switch method {
	case config.AuthKey:
		return lucide.KeyRound
	case config.AuthPassword, config.AuthConfigPassword:
		return lucide.Lock
	default:
		return lucide.ShieldCheck
	}
}

func (w *workspace) profileRow(list, cx *core.Scope, state *profileConnect, item func() profileEntry, edit func(int, *core.Ref)) core.Node {
	i := item().index
	id := strconv.Itoa(i)
	pending := func() bool { return state.pending.Get() == i }
	connectText := func() string {
		if pending() {
			if state.unlocking.Get() {
				return "等待网络权限…"
			}
			return "取消连接"
		}
		return "连接"
	}
	connect := func() {
		if state.pending.GetUntracked() == i {
			state.cancel()
			return
		}
		p := item().Profile
		w.withHostPermission(list, state, i, p.Host, func() { w.connectProfile(list, state, i, p) })
	}
	editRef := new(core.Ref)
	return core.View{TestID: "host-card-" + id, Style: core.Style{Padding: core.Symmetric(12, 16), Gap: 8}, StyleFunc: hostListDivider(cx), Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(4), Height: core.Pt(28), CornerRadius: 2, FlexShrink: 0}, StyleFunc: func() core.Style { return core.Style{Background: parseColor(item().Color)} }},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return item().Label }, Role: core.RoleHeader, AccessibilityLevel: func() int { return 2 }, MaxLines: 1,
					Style: core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold, TextOverflow: core.EllipsizeTail}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
				core.Text{ContentFunc: func() string { return profileAddress(item().Profile) }, MaxLines: 1, Style: core.Style{FontFamily: "Menlo", TextOverflow: core.EllipsizeMiddle}, StyleFunc: paint(cx, mutedStyle)},
			}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Width: core.Pt(148), Gap: 6}, Children: []core.Node{
				core.Dynamic(func(scope *core.Scope) core.Node {
					return ui.Icon(authIcon(item().AuthMethod()), 14, func() core.Color { return paletteFor(scope).controlText })
				}),
				core.Text{ContentFunc: func() string { return authLabel(item().AuthMethod()) }, StyleFunc: paint(cx, mutedStyle)},
			}},
			hostRowAction(cx, nil, "connect-host-"+id, connectText, func() string { return connectText() + " " + item().Label }, lucide.Terminal,
				func() bool { n := state.pending.Get(); return n >= 0 && (n != i || state.unlocking.Get()) }, connect),
			hostRowAction(cx, editRef, "edit-host-"+id, func() string { return "编辑" }, func() string { return "编辑主机 " + item().Label }, lucide.Pencil, nil, func() { edit(i, editRef) }),
		}},
		core.Show{When: func() bool { return state.unknown.Get() == i }, Then: func(cx *core.Scope) core.Node {
			label := func() string { return "使用交互式 SSH 验证指纹" }
			return hostRowAction(cx, nil, "verify-host-"+id, label, label, lucide.ShieldCheck, nil, func() {
				p := item().Profile
				w.withHostPermission(list, state, i, p.Host, func() { w.verifyProfile(p) })
			})
		}},
	}}
}

func hostRowAction(cx *core.Scope, ref *core.Ref, id string, caption, label func() string, icon func() *core.SVG, disabled func() bool, press func()) core.Node {
	return base.Button{Ref: ref, TestID: id, LabelFunc: label, Disabled: disabled, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Direction: core.Row, AlignSelf: core.AlignCenter, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.Symmetric(5, 10), MinHeight: core.Pt(30), Gap: 5},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Background: p.control, Hover: &core.Style{Background: p.controlHover}, Active: &core.Style{Background: p.selected}, FocusVisible: focusRing(p), Disabled: &core.Style{Opacity: core.Alpha(.55)}}
		}),
		Children: []core.Node{ui.Icon(icon, 13, func() core.Color { return paletteFor(cx).controlText }), core.Text{ContentFunc: caption, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}},
	}
}
