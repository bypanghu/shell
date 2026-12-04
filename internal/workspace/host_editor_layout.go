package workspace

import (
	"os"
	"path/filepath"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (w *workspace) hostEditorForm(c *ui.Context, d *hostEditor) {
	disabled := d.diagnostic != nil || w.profilesUI.fileBusy
	var close func()
	if !disabled {
		close = func() { w.closeHostEditor(d, false) }
	}
	zoomDialog(c, &d.zoom, zoomDialogOptions{title: d.title, width: 620, height: 554, close: close}, func(panel ui.Element) {
		ui.Text(c, d.title).Role(ui.RoleHeading).FontSize(18).FontWeight(600).Padding(16, 24)
		ui.Divider(c)
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Padding(20).Gap(16).Children(func() {
				hostEditorSection(c, "标识", func() {
					name := hostInput(c, "连接名称", "例如：开发服务器", &d.label, nil)
					if d.focus {
						d.focus = false
						name.Focus()
					}
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "标签颜色")
						ui.ColorWell(c, &d.color).Label("标签颜色").Height(32)
					})
				})
				hostEditorSection(c, "连接", func() {
					ui.Column(c).Gap(5).Width(60).Children(func() {
						ui.Text(c, "协议")
						ui.Text(c, "SSH").Height(32).Padding(6, 10).Background(c.Theme().Surface).TextColor(c.Theme().TextMuted).Border(1, c.Theme().Border).Radius(appCornerRadius)
					})
					hostInput(c, "主机或 IP 地址", "域名或 IP 地址", &d.host, d.invalidateTest)
					ui.Column(c).Width(72).Children(func() { hostInput(c, "端口", "22", &d.port, d.invalidateTest) })
				})
				hostEditorSection(c, "登录", func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
						ui.Row(c).Gap(8).Children(func() {
							hostInput(c, "用户名（可留空）", "默认 SSH 用户", &d.user, d.invalidateTest)
							w.hostAuthField(c, d)
						})
						switch d.method {
						case config.AuthKey:
							ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
								hostInput(c, "私钥路径", "选择私钥文件", &d.identity, d.invalidateTest)
								ui.Button(c, "选择文件…").Height(32).Disabled(disabled).OnClick(func() { w.pickHostIdentity(d) })
							})
						case config.AuthPassword, config.AuthConfigPassword:
							placeholder := "输入 SSH 密码"
							if d.original.AuthMethod() == d.method {
								placeholder = "留空保留现有密码"
							}
							ui.Column(c).Gap(5).Children(func() {
								ui.Text(c, "SSH 密码")
								ui.TextInput(c, &d.password).Label("SSH 密码").Placeholder(placeholder).Password().Height(32).OnChange(d.invalidateTest)
							})
						}
					})
				})
				hostEditorSection(c, "验证", func() {
					test := ui.Button(c, "测试连接").Disabled(disabled)
					test.OnClick(func() { w.testHostEditor(d, zoomFromTrigger(test)) })
					note := "保存前请先测试连接。"
					if d.tested {
						note = "连接测试通过，可以保存。"
					}
					ui.Text(c, note).TextColor(c.Theme().TextMuted).AlignSelf(ui.Center)
				})
			})
		})
		ui.Divider(c)
		if d.message != "" {
			ui.Text(c, d.message).Padding(8, 24, 0).TextColor(c.Theme().Danger)
		}
		ui.Row(c).Padding(12, 24).Gap(8).Children(func() {
			if d.index >= 0 {
				ui.Button(c, "删除主机").Disabled(disabled).TextColor(c.Theme().Danger).OnClick(func() { w.confirmHostDelete(d) })
			}
			ui.Spacer(c)
			ui.Button(c, "取消").Disabled(disabled).OnClick(func() { w.closeHostEditor(d, false) })
			ui.PrimaryButton(c, "保存").Disabled(disabled || !d.tested).OnClick(func() { w.saveHostEditor(d) })
		})
		if !disabled {
			panel.OnShortcut(ui.Cmd, ui.KeyEnter, func() { w.saveHostEditor(d) })
			panel.OnShortcut(ui.Ctrl, ui.KeyEnter, func() { w.saveHostEditor(d) })
		}
	})
}

func hostEditorSection(c *ui.Context, name string, content func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, name).Width(60).FontWeight(600)
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).Children(content)
	})
}

func hostInput(c *ui.Context, label, placeholder string, value *string, change func()) ui.Element {
	var field ui.Element
	ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
		ui.Text(c, label)
		field = ui.TextInput(c, value).Label(label).Placeholder(placeholder).Height(32)
		if change != nil {
			field.OnChange(change)
		}
	})
	return field
}

func (w *workspace) hostAuthField(c *ui.Context, d *hostEditor) {
	t := c.Theme()
	methods := []string{config.AuthInteractive, config.AuthKey, config.AuthConfigPassword}
	if auth.Available || d.method == config.AuthPassword {
		methods = []string{config.AuthInteractive, config.AuthKey, config.AuthPassword, config.AuthConfigPassword}
	}
	ui.Column(c).Width(156).Gap(5).Children(func() {
		ui.Text(c, "认证方式")
		parts := ui.SelectBase(c, &d.method)
		parts.Trigger.Height(32).Padding(5, 12).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Background(controlFill(parts.Trigger, t)).Border(1, t.Border).Radius(appCornerRadius).Label("认证方式").OnChange(d.forget).Children(func() {
			ui.Text(c, authLabel(d.method)).SingleLine()
			selectArrow(c, t.TextMuted)
		})
		parts.Popup(func(popup ui.Element) {
			popup.Background(panelSurface(c)).Border(1, t.Border).Radius(trackCornerRadius).Padding(4)
			for _, method := range methods {
				option := parts.Item(method).Padding(6, 10).Radius(appCornerRadius).Label(authLabel(method))
				if option.Highlighted() {
					option.Background(t.Accent).TextColor(t.AccentText)
				} else if method == d.method {
					option.Background(t.Surface)
				}
				option.Children(func() { ui.Text(c, authLabel(method)).SingleLine() })
			}
		})
	})
}

func (w *workspace) pickHostIdentity(d *hostEditor) {
	win := w.win
	path := d.identity
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".ssh")
		}
	}
	w.hostNative(func() func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择 SSH 私钥", DefaultPath: path, ShowHiddenFiles: true})
		return func() {
			if w.profilesUI.editor != d {
				return
			}
			if err != nil {
				d.message = "无法选择私钥文件：" + err.Error()
				return
			}
			if len(paths) > 0 && d.identity != paths[0] {
				d.identity = paths[0]
				d.invalidateTest()
			}
		}
	})
}
