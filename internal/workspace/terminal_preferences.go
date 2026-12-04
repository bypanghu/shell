package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

func terminalPreferences(c *ui.Context, d *preferences, shells []string) {
	toggle := func(label string, value *bool) {
		ui.Row(c).MinHeight(32).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, label)
			ui.Switch(c.Key(label), value).Label(label)
		})
	}
	prefGroup(c, "本地 Shell", func() {
		options := make([]preferenceOption, 1, len(shells)+1)
		options[0] = preferenceOption{"", "跟随系统"}
		for _, path := range shells {
			options = append(options, preferenceOption{path, path})
		}
		preferenceSelect(c, "本地 Shell", &d.localShell, options)
		preferenceHint(c, "保存后用于新建的本地会话，不影响已打开的会话。")
	})
	prefGroup(c, "剪贴板", func() {
		toggle("选中即复制", &d.copyOnSelect)
		toggle("右键粘贴", &d.rightClickPaste)
	})
	prefGroup(c, "终端显示", func() {
		toggle("显示行号", &d.lineNumbers)
		toggle("光标闪烁", &d.cursorBlink)
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "光标样式")
			preferenceSelect(c, "光标样式", &d.cursorStyle, []preferenceOption{
				{config.CursorBlock, "方块"}, {config.CursorBar, "竖线"}, {config.CursorUnderline, "下划线"},
			})
		})
	})
}
