package workspace

import (
	"fmt"
	"slices"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type profileEntry struct {
	index int
	config.Profile
}

func (w *workspace) profiles(cx *core.Scope) core.Node {
	state := newProfileConnect(cx)
	entries := func() []profileEntry {
		items := make([]profileEntry, len(w.settings.Profiles))
		for i, p := range w.settings.Profiles {
			items[i] = profileEntry{index: i, Profile: p}
		}
		return items
	}
	cards := core.NewSignalFunc(cx, entries(), slices.Equal[[]profileEntry])
	target := core.NewSignal(cx, (*hostEditorTarget)(nil))
	openEditor := func(index int, opener *core.Ref) {
		if target.GetUntracked() != nil {
			return
		}
		// The editor previously left this page, canceling any pending SSH attempt.
		// Keep that behavior so a connection cannot whisk the user out of a draft.
		if state.pending.GetUntracked() >= 0 {
			state.cancel()
		}
		target.Set(&hostEditorTarget{index: index, opener: opener})
	}
	add := new(core.Ref)
	emptyAdd := new(core.Ref)
	importing := core.NewSignal(cx, false)
	exporting := core.NewSignal(cx, false)
	startImport := func() { w.importProfiles(cx, importing, func() { cards.Set(entries()) }) }
	return core.View{Style: fill, TestID: "hosts-page", Children: []core.Node{
		core.View{
			Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(20, 24), Gap: 8},
			StyleFunc: paint(cx, groundStyle),
			Children: []core.Node{
				core.Text{Content: "SSH 主机", Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
					Style: core.Style{FontSize: 20, FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
				spacer(),
				hostToolbarButton(cx, "导入", "正在导入…", lucide.Download, importing.Get, startImport),
				hostToolbarButton(cx, "导出", "正在导出…", lucide.Upload, exporting.Get, func() { w.exportProfiles(cx, exporting) }),
				w.addHostButton(cx, add, func() { openEditor(-1, add) }),
			},
		},
		core.Scroll{Style: fill, StyleFunc: paint(cx, groundStyle), Children: []core.Node{
			core.View{Style: core.Style{Margin: core.Edges{Left: 24, Right: 24, Bottom: 24}, BorderWidth: 1, CornerRadius: 10},
				StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Background: p.surface, BorderColor: p.border} }),
				Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(12, 16), Gap: 8}, Children: []core.Node{
						ui.Icon(lucide.Server, 15, func() core.Color { return paletteFor(cx).controlText }),
						text("已保存的主机"), spacer(),
						core.Text{ContentFunc: func() string { return fmt.Sprintf("%d 台", len(cards.Get())) }, StyleFunc: paint(cx, mutedStyle)},
					}},
					core.Show{When: func() bool { return len(cards.Get()) == 0 }, Then: func(cx *core.Scope) core.Node {
						return hostListEmpty(cx, emptyAdd, func() { openEditor(-1, emptyAdd) }, importing.Get, startImport)
					}},
					core.View{TestID: "host-cards", Children: []core.Node{core.Each(cards.Get, func(item profileEntry) int { return item.index },
						func(row *core.Scope, item func() profileEntry, _ func() int) core.Node {
							return w.profileRow(cx, row, state, item, openEditor)
						})}},
				}},
		}},
		core.Show{When: func() bool { return target.Get() != nil }, Then: func(dialog *core.Scope) core.Node {
			edit := target.GetUntracked()
			return w.hostEditorDialog(dialog, edit, func(result hostEditResult) {
				target.Set(nil)
				if result != hostCanceled {
					if result == hostDeleted || state.unknown.GetUntracked() == edit.index {
						state.unknown.Set(-1)
					}
					cards.Set(entries())
				}
				// The modal must be removed before a node behind it can take focus.
				if result == hostDeleted || result == hostSaved && edit.opener == emptyAdd {
					cx.Post(add.Focus)
				} else {
					cx.Post(edit.opener.Focus)
				}
			})
		}},
	}}
}

func (w *workspace) addHostButton(cx *core.Scope, ref *core.Ref, press func()) core.Node {
	const label = "新建主机"
	return base.Button{
		Ref: ref, Label: label, TestID: "add-host", OnPress: func(core.PressEvent) { press() },
		Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(7, 13), MinHeight: core.Pt(34)},
		StyleFunc: primaryControlStyle(cx),
		Children: []core.Node{
			ui.Icon(lucide.Plus, 15, func() core.Color { return paletteFor(cx).accentInk }),
			core.Text{Content: label, Style: core.Style{FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.accentInk} })},
		},
	}
}

func hostToolbarButton(cx *core.Scope, label, loading string, icon func() *core.SVG, busy func() bool, press func()) core.Node {
	content := func() string {
		if busy() {
			return loading
		}
		return label
	}
	return base.Button{
		LabelFunc: content, Disabled: busy, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(7, 12), MinHeight: core.Pt(34)},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{
				Background: p.surface, BorderWidth: 1, BorderColor: p.border,
				Hover: &core.Style{Background: p.control}, Active: &core.Style{Background: p.selected},
				FocusVisible: focusRing(p), Disabled: &core.Style{Opacity: core.Alpha(.65)},
			}
		}),
		Children: []core.Node{
			ui.Icon(icon, 14, func() core.Color { return paint(cx, mutedStyle)().Color }),
			core.Text{ContentFunc: content, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
		},
	}
}

func hostHeading(cx *core.Scope, label string) core.Node {
	return core.Text{Content: label, Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
		Style:     core.Style{FontWeight: core.FontWeightSemibold},
		StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
}

func (w *workspace) openProfileCommand(p config.Profile) {
	cmd, err := p.Command()
	if err != nil {
		w.messages.failure("host-connect-message", "无法打开 SSH 会话，请检查主机设置。"+err.Error())
		return
	}
	if w.open(p.Label, terminal.Options{Command: cmd}, sshSource(p, false)) {
		// The interactive process is running; authentication happens in it.
		w.messages.success(connectMessage, "已启动 SSH 会话「"+p.Label+"」")
	}
}

func (w *workspace) verifyProfile(p config.Profile) {
	source := sshSource(p, true)
	p.Auth, p.CredentialID, p.EncryptedPassword = config.AuthInteractive, "", nil
	cmd, err := p.Command()
	if err != nil {
		w.messages.failure("host-connect-message", "无法打开 SSH 会话，请检查主机设置。"+err.Error())
		return
	}
	// Use the actual configured endpoint, not a HostName/ProxyCommand alias.
	// Never change host trust unless the user explicitly confirms the prompt.
	cmd = append([]string{cmd[0], "-F", "/dev/null", "-o", "StrictHostKeyChecking=ask"}, cmd[1:]...)
	w.open(p.Label, terminal.Options{Command: cmd}, source)
}

func (w *workspace) importProfiles(cx *core.Scope, busy *core.Signal[bool], refreshed func()) {
	if busy.GetUntracked() {
		return
	}
	const id = "host-import-message"
	w.messages.dismiss(id)
	busy.Set(true)
	cx.PickFiles(core.PickFilesOptions{Types: []string{".json"}, Title: "导入 SSH 连接"}, func(fs []core.File, err error) {
		defer busy.Set(false)
		if err != nil {
			w.messages.failure(id, "无法打开文件选择器，请重试。"+err.Error())
			return
		}
		if len(fs) == 0 {
			return
		}
		r, err := fs[0].Open()
		if err != nil {
			w.messages.failure(id, "无法读取导入文件，请检查文件权限。"+err.Error())
			return
		}
		defer r.Close()
		ps, err := config.Import(r)
		if err != nil {
			w.messages.failure(id, "导入失败，请检查 JSON 文件格式。"+err.Error())
			return
		}
		s := w.settings
		s.Profiles = append(slices.Clone(s.Profiles), ps...)
		if err := w.saveSettings(s); err != nil {
			w.messages.failure(id, "无法保存导入的连接。"+err.Error())
			return
		}
		refreshed()
		w.messages.success(id, fmt.Sprintf("已导入 %d 个连接；请在本机重新配置认证。", len(ps)))
	})
}

func (w *workspace) exportProfiles(cx *core.Scope, busy *core.Signal[bool]) {
	if busy.GetUntracked() {
		return
	}
	const id = "host-export-message"
	w.messages.dismiss(id)
	b, err := config.Export(w.settings.Profiles)
	if err != nil {
		w.messages.failure(id, "无法导出连接。"+err.Error())
		return
	}
	busy.Set(true)
	cx.SaveFile(core.SaveOptions{Name: "ssh-profiles.json", MIME: "application/json", Data: b}, func(saved bool, _ string, err error) {
		busy.Set(false)
		if err != nil {
			w.messages.failure(id, "导出失败，请检查保存位置的权限后重试。"+err.Error())
		} else if saved {
			w.messages.success(id, "已导出 SSH 连接；备份不包含本地凭据或私钥路径。")
		}
	})
}
