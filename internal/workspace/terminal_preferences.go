package workspace

import (
	"cyros.com/shell/internal/localshell"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func terminalPreferences(cx *core.Scope, d draftSettings) []core.Node {
	toggle := func(id, label string, field func(*preferences) *bool) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(32)}, Children: []core.Node{
			text(label), spacer(), ui.Switch{Label: label, TestID: id,
				Checked:  func() bool { v := d.Get(); return *field(&v) },
				OnChange: func(on bool) { d.edit(func(v *preferences) { *field(v) = on }) }},
		}}
	}
	options := []ui.Option[string]{{Value: "", Label: "跟随系统"}}
	for _, path := range localshell.Available() {
		options = append(options, ui.Option[string]{Value: path, Label: path})
	}
	return []core.Node{
		prefGroup(cx, sectionHeading(cx, "本地 Shell"), ui.Select[string]{
			Label: "本地 Shell", TestID: "local-shell-picker", Options: options,
			Placeholder: d.GetUntracked().localShell + "（不可用）",
			Value:       func() string { return d.Get().localShell },
			OnChange:    func(path string) { d.edit(func(v *preferences) { v.localShell = path }) },
		}, hint("保存后用于新建的本地会话，不影响已打开的会话。")),
		prefGroup(cx, sectionHeading(cx, "剪贴板"),
			toggle("copy-on-select", "选中即复制", func(v *preferences) *bool { return &v.copyOnSelect }),
			toggle("right-click-paste", "右键粘贴", func(v *preferences) *bool { return &v.rightClickPaste })),
		prefGroup(cx, sectionHeading(cx, "终端显示"),
			toggle("line-numbers", "显示行号", func(v *preferences) *bool { return &v.lineNumbers }),
			toggle("cursor-blink", "光标闪烁", func(v *preferences) *bool { return &v.cursorBlink }),
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
				text("光标样式"), spacer(), ui.Select[string]{Label: "光标样式", TestID: "cursor-style", Style: core.Style{Width: core.Pt(132)}, Options: []ui.Option[string]{{Value: "block", Label: "方块"}, {Value: "bar", Label: "竖线"}, {Value: "underline", Label: "下划线"}}, Value: func() string { return d.Get().cursorStyle }, OnChange: func(style string) { d.edit(func(v *preferences) { v.cursorStyle = style }) }},
			}}),
	}
}
