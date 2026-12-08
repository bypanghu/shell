package workspace

import (
	"encoding/hex"
	"strconv"
	"strings"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

func hostColor(value string) ui.Color {
	if raw, err := hex.DecodeString(strings.TrimPrefix(value, "#")); err == nil && len(raw) == 3 {
		return ui.RGB(raw[0], raw[1], raw[2])
	}
	return ui.Hex("#69B6AD")
}

func (w *workspace) hostFocus(e ui.Element, key string) {
	if w.profilesUI.returnFocus == key {
		w.profilesUI.returnFocus = ""
		e.Focus()
	}
}

func (w *workspace) addHostButton(c *ui.Context, label, key string) {
	button := ui.PrimaryButton(c, label).Disabled(w.profilesUI.fileBusy)
	button.OnClick(func() { w.beginHostEditor(-1, key, zoomFromTrigger(button)) })
	w.hostFocus(button, key)
}

func (w *workspace) hostListEmpty(c *ui.Context) {
	ui.Divider(c)
	ui.Column(c).AlignItems(ui.Center).Padding(40, 16).Gap(8).Children(func() {
		ui.Text(c, "尚未保存 SSH 主机").FontSize(16).FontWeight(600)
		ui.Text(c, "添加主机地址，或导入已有的 JSON 连接配置。").TextColor(c.Theme().TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			w.addHostButton(c, "添加第一台主机", "empty")
			ui.Button(c, "从 JSON 导入").Disabled(w.profilesUI.fileBusy).OnClick(w.importProfiles)
		})
	})
}

func (w *workspace) profileRow(c *ui.Context, i int, p config.Profile) {
	s := &w.profilesUI
	ui.Divider(c)
	ui.Column(c).Padding(12, 16).Gap(8).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Background(hostColor(p.Color)).Width(4).Height(28).Radius(2).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, p.Label).FontSize(14).FontWeight(600).Role(ui.RoleHeading).SingleLine()
				ui.Text(c, profileAddress(p)).Font("Menlo").SingleLine().TextColor(c.Theme().TextMuted)
			})
			ui.Text(c, authLabel(p.AuthMethod())).Width(125).TextColor(c.Theme().TextMuted)
			pending := s.attempt != nil && s.attempt.index == i
			label := "连接"
			if pending {
				label = "取消连接"
				if s.attempt.permission {
					label = "等待网络权限…"
				}
			}
			ui.Button(c.Key("connect"), label).Label(label + " " + p.Label).Disabled(s.fileBusy || s.attempt != nil && (!pending || s.attempt.permission)).OnClick(func() {
				if pending {
					w.cancelHostAttempt()
					return
				}
				w.startSavedProfile(i, p, false)
			})
			if live := w.fileSessionFor(p); live != nil {
				ui.Button(c.Key("files"), "文件").Label("文件管理 · " + p.Label).Disabled(s.fileBusy || s.attempt != nil).OnClick(func() { w.openHostFiles(live) })
			}
			key := "edit:" + strconv.Itoa(i)
			edit := ui.Button(c.Key("edit"), "编辑").Label("编辑主机 " + p.Label).Disabled(s.fileBusy)
			edit.OnClick(func() { w.beginHostEditor(i, key, zoomFromTrigger(edit)) })
			w.hostFocus(edit, key)
		})
		if s.untrusted != nil && *s.untrusted == p {
			ui.Button(c, "使用交互式 SSH 验证指纹").AlignSelf(ui.Start).Disabled(s.attempt != nil || s.fileBusy).OnClick(func() { w.startSavedProfile(i, p, true) })
		}
	})
}

func authLabel(method string) string {
	switch method {
	case config.AuthKey:
		return "私钥文件"
	case config.AuthPassword:
		return "钥匙串密码"
	case config.AuthConfigPassword:
		return "配置加密密码"
	default:
		return "交互式 SSH"
	}
}
