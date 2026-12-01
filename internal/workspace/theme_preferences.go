package workspace

import (
	"slices"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// The editing slot is independent of the app appearance: a dark scheme can be
// inspected in daylight without applying it to running sessions.
func themePreferences(cx *core.Scope, d draftSettings, e *themeEditor, notice *core.Signal[string]) []core.Node {
	active := func() config.TerminalTheme { p := d.Get(); return *p.theme(e.dark.Get()) }
	current := func() config.TerminalTheme { return e.current(d.Get(), e.dark.Get()) }
	edit := func(change func(*config.TerminalTheme)) {
		e.edit(d.GetUntracked(), e.dark.GetUntracked(), change)
	}
	picker := ui.Select[config.TerminalTheme]{Label: "终端配色", TestID: "terminal-theme-picker", Value: active,
		OptionsFunc: func() []ui.Option[config.TerminalTheme] {
			presets, custom := config.ThemePresets(e.dark.Get()), e.library.Get()
			options := make([]ui.Option[config.TerminalTheme], 0, len(presets)+len(custom)+1)
			for _, t := range presets {
				options = append(options, ui.Option[config.TerminalTheme]{Value: t, Label: t.Name, Group: "内置主题"})
			}
			for _, t := range custom {
				if !slices.Contains(presets, t) {
					options = append(options, ui.Option[config.TerminalTheme]{Value: t, Label: t.Name, Group: "自定义主题"})
				}
			}
			if t := active(); !slices.Contains(presets, t) && !slices.Contains(custom, t) {
				options = append(options, ui.Option[config.TerminalTheme]{Value: t, Label: t.Name, Group: "当前主题"})
			}
			return options
		}, OnChange: func(t config.TerminalTheme) {
			cx.Batch(func() {
				if err := e.selectTheme(d, e.dark.GetUntracked(), t); err != nil {
					notice.Set(err.Error())
					return
				}
				notice.Set("")
			})
		}, Style: core.Style{Width: core.Pt(0), MinWidth: core.Pt(0), FlexGrow: 1, FlexShrink: 1}}
	importFile := func() {
		dark := e.dark.GetUntracked()
		cx.PickFiles(core.PickFilesOptions{Types: []string{".json"}, Title: "导入终端主题"}, func(files []core.File, err error) {
			if err != nil {
				notice.Set("无法导入主题：" + err.Error())
				return
			}
			if len(files) == 0 {
				return
			}
			r, err := files[0].Open()
			if err != nil {
				notice.Set("无法打开主题文件：" + err.Error())
				return
			}
			defer r.Close()
			t, err := config.ImportTheme(r)
			if err != nil {
				notice.Set("无法导入主题：" + err.Error())
				return
			}
			cx.Batch(func() {
				if _, err := e.importTheme(d, dark, t); err != nil {
					notice.Set("无法导入主题：" + err.Error())
					return
				}
				notice.Set("")
			})
		})
	}
	exportFile := func() {
		b, err := config.ExportTheme(current())
		if err != nil {
			notice.Set("无法导出主题：" + err.Error())
			return
		}
		name := "shell-light.json"
		if e.dark.GetUntracked() {
			name = "shell-dark.json"
		}
		cx.SaveFile(core.SaveOptions{Name: name, MIME: "application/json", Data: b}, func(ok bool, _ string, err error) {
			if err != nil {
				notice.Set("无法导出主题：" + err.Error())
			} else if ok {
				notice.Set("已导出主题")
			}
		})
	}
	return []core.Node{
		ui.Tabs[bool]{Label: "配置主题", TestID: "theme-slot", Variant: ui.TabsUnderline, Options: []ui.Option[bool]{{Value: false, Label: "浅色主题"}, {Value: true, Label: "深色主题"}}, Value: e.dark.Get, OnChange: e.dark.Set},
		core.Dynamic(func(*core.Scope) core.Node { return themePreview(cx, current(), d.Get()) }),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{picker, button("导入主题…", importFile), button("导出主题…", exportFile)}},
		themeFields(cx, current, edit),
	}
}
