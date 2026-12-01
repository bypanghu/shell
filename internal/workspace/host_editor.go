package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

type hostEditorTarget struct {
	index  int
	opener *core.Ref
}

func (w *workspace) hostEditorDialog(cx *core.Scope, index int, done func(hostEditResult)) core.Node {
	original := config.Profile{Port: 22, Color: "#69B6AD"}
	title := "新建主机"
	if index >= 0 {
		original = w.settings.Profiles[index]
		title = "编辑主机"
	}
	return base.Dialog{
		DefaultOpen: true, Label: title, TestID: "host-editor-dialog", Animation: core.ModalNone,
		NoCloseOnBackdropPress: true,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				done(hostCanceled)
			}
		},
		LayerStyle:    core.Style{PaddingEnv: core.EnvAll(core.EnvSafeArea)},
		BackdropStyle: core.Style{Background: core.RGBA(0, .35)},
		PopupStyle:    core.Style{Width: core.Pt(540), MaxWidth: core.Pct(94)},
		PopupStyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Background: p.surface, CornerRadius: cx.Theme().Radius,
				MaxHeight: core.Pt(max(0, cx.Env().Window().Height-40))}
		}),
		Children: []core.Node{core.Func(func(form *core.Scope) core.Node {
			return w.hostEditorForm(form, index, title, original, done)
		})},
	}
}

func (w *workspace) hostEditorForm(cx *core.Scope, i int, title string, original config.Profile, done func(hostEditResult)) core.Node {
	message := core.NewSignal(cx, "")
	report := func(s string) { message.Set(s) }
	label, host, user := original.Label, original.Host, original.User
	port := strconv.Itoa(original.Port)
	color := core.NewSignal(cx, original.Color)
	identity := core.NewSignal(cx, original.IdentityPath)
	protocol := core.NewSignal(cx, config.ProtocolSSH)
	method := core.NewSignal(cx, original.AuthMethod())
	keychainPassword := newHostSecret(cx)
	encrypted := newEncryptedPasswordDraft(cx)
	forgetDraft := func() {
		keychainPassword.reset()
		encrypted.reset()
		report("")
	}

	endpoint := func() (config.Profile, error) {
		n, err := strconv.Atoi(strings.TrimSpace(port))
		return config.Profile{Host: strings.TrimSpace(host), User: strings.TrimSpace(user), Port: n}, err
	}
	changeEndpoint := func(field *string, value string) {
		before, _ := endpoint()
		*field = value
		after, _ := endpoint()
		if !after.SameEndpoint(before) {
			encrypted.reset()
		}
		encrypted.sameEndpoint.Set(after.SameEndpoint(original))
	}

	save := func() {
		p, err := endpoint()
		if err != nil {
			report("端口必须是整数")
			return
		}
		p.Label, p.Color = strings.TrimSpace(label), color.GetUntracked()
		p.Protocol, p.Auth = protocol.GetUntracked(), method.GetUntracked()
		if p.Auth == config.AuthKey {
			p.IdentityPath = identity.GetUntracked()
		}
		var newPassword bool
		if p.Auth == config.AuthPassword {
			if !auth.Available {
				report(auth.ErrUnavailable.Error())
				return
			}
			if len(keychainPassword.value) > 0 {
				newPassword = true
				p.CredentialID = auth.NewCredentialID()
			} else if original.AuthMethod() == config.AuthPassword && p.SameEndpoint(original) {
				p.CredentialID = original.CredentialID
			} else {
				report("请为此主机、端口和用户名输入 SSH 密码")
				return
			}
		}
		if w.loadErr != nil {
			// Report the load failure without handling either saved credential.
			report(w.saveSettings(w.settings).Error())
			return
		}
		if p.Auth == config.AuthConfigPassword {
			p.EncryptedPassword, err = encrypted.seal(p, original)
			if err != nil {
				report(err.Error())
				return
			}
		}
		s := w.settings
		s.Profiles = slices.Clone(s.Profiles)
		if i < 0 {
			s.Profiles = append(s.Profiles, p)
		} else {
			s.Profiles[i] = p
		}
		if err := s.Validate(); err != nil {
			report(err.Error())
			return
		}
		if newPassword {
			if err := auth.StorePassword(p, keychainPassword.value); err != nil {
				report(err.Error())
				return
			}
		}
		const cleanupError = "未能删除不再使用的钥匙串记录，请在钥匙串访问中手动清理。"
		if err := w.saveSettings(s); err != nil {
			msg := err.Error()
			if newPassword && auth.DeletePassword(p) != nil {
				msg += "\n" + cleanupError
			}
			report(msg)
			return
		}
		forgetDraft()
		w.notice.Set("")
		if original.CredentialID != "" && original.CredentialID != p.CredentialID && auth.Available {
			if err := auth.DeletePassword(original); err != nil {
				w.notice.Set(cleanupError)
			}
		}
		done(hostSaved)
	}

	// AppKit normally reserves Escape for its focused text editor; only the
	// focused input should forward it. Popup Escape remains handled by NSGo.
	cancel := func() {
		forgetDraft()
		done(hostCanceled)
	}
	inputKey := func(key string) {
		if strings.EqualFold(key, "escape") {
			cancel()
		}
	}
	cx.OnKeyWith("mod+enter", core.KeyOptions{When: core.KeyAlways}, save)
	hostField := func(name string, value *string, autofocus bool) core.Node {
		return core.View{Style: core.Style{Gap: 5}, Children: []core.Node{text(name, 13),
			hostInputStyle(cx, core.Input{Label: name, TestID: name, DefaultValue: *value, AutoFocus: autofocus,
				OnChange: func(v string) {
					if value == &label {
						*value = v
					} else {
						changeEndpoint(value, v)
					}
				}, OnKeyPress: inputKey}),
		}}
	}
	fields := core.View{Style: core.Style{Padding: core.Edges{Top: 2, Right: 24, Bottom: 4, Left: 24}, Gap: 12}, Children: []core.Node{
		hostField("连接名称", &label, true),
		hostRow(core.View{Style: fill, Children: []core.Node{hostField("主机或 IP 地址", &host, false)}}, core.View{Style: core.Style{Width: core.Pt(88)}, Children: []core.Node{hostField("端口", &port, false)}}),
		hostField("用户名（可留空）", &user, false),
		hostRow(hostSelect(cx, "协议", protocol, []base.SelectItem{{Value: config.ProtocolSSH, Title: "SSH"}}, nil), colorField(cx, "标签颜色", color)),
		hostSelect(cx, "认证方式", method, []base.SelectItem{
			{Value: config.AuthInteractive, Title: authLabel(config.AuthInteractive)},
			{Value: config.AuthKey, Title: authLabel(config.AuthKey)},
			{Value: config.AuthPassword, Title: authLabel(config.AuthPassword), Disabled: !auth.Available},
			{Value: config.AuthConfigPassword, Title: authLabel(config.AuthConfigPassword), Disabled: !auth.SecurePromptAvailable()},
		}, forgetDraft),
		core.Dynamic(func(*core.Scope) core.Node {
			switch method.Get() {
			case config.AuthKey:
				return identityField(cx, identity, report, inputKey)
			case config.AuthPassword:
				description := "需要用户名。密码只保存到 macOS 钥匙串；请先在交互式 SSH 中确认服务器指纹。"
				if !auth.Available {
					description = "此设备无法使用 macOS 钥匙串，请选择其他认证方式。"
				} else if original.CredentialID != "" {
					description = "留空保留现有密码；更改主机、端口或用户名后须重新输入。"
				}
				return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
					text("SSH 密码", 13),
					keychainPassword.control("输入 SSH 密码…", auth.PromptPassword, report),
					hint(description),
				}}
			case config.AuthConfigPassword:
				return encrypted.fields(original, report)
			default:
				return hint("使用系统 OpenSSH；密码、密钥口令和二次验证在终端中输入。")
			}
		}),
	}}
	return core.View{Style: core.Style{FlexShrink: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Edges{Top: 18, Right: 24, Bottom: 12, Left: 24}}, Children: []core.Node{hostHeading(cx, title)}},
		core.Scroll{Style: core.Style{FlexShrink: 1, MinHeight: core.Pt(0)}, Children: []core.Node{fields}},
		core.View{Style: core.Style{Padding: core.Symmetric(12, 24), Gap: 8}, Children: []core.Node{
			core.Show{When: func() bool { return message.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "host-editor-message", Role: core.RoleStatus, LiveRegion: core.LiveRegionAssertive, ContentFunc: message.Get,
					Style: core.Style{FontSize: 13, Padding: core.All(8)}, StyleFunc: paint(cx, func(p palette) core.Style {
						return core.Style{Color: p.ink, Background: p.control, CornerRadius: cx.Theme().Radius}
					})}
			}},
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				core.Show{When: func() bool { return i >= 0 }, Then: func(sc *core.Scope) core.Node { return w.deleteHostButton(sc, original, report, done) }},
				spacer(), button("取消", cancel), w.primaryButton("保存主机", save),
			}},
		}},
	}}
}

func identityField(cx *core.Scope, identity *core.Signal[string], report, inputKey func(string)) core.Node {
	pick := func() {
		var start string
		if home, err := os.UserHomeDir(); err == nil {
			start = filepath.Join(home, ".ssh")
		}
		cx.PickFiles(core.PickFilesOptions{Title: "选取 OpenSSH 私钥", Start: start}, func(files []core.File, err error) {
			if err != nil {
				report("无法打开私钥文件选择器")
				return
			}
			if len(files) == 0 {
				return
			}
			if !filepath.IsAbs(files[0].Path) {
				report("无法读取私钥文件的本地路径")
				return
			}
			identity.Set(files[0].Path)
			report("")
		})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		text("私钥路径", 13), hostRow(hostInput(cx, "私钥路径", identity.Get, identity.Set, inputKey), button("选取文件…", pick)),
		hint("请选择本机私钥，或输入绝对路径。密钥口令只在终端中输入。"),
	}}
}

func authLabel(method string) string {
	switch method {
	case config.AuthKey:
		return "SSH 密钥"
	case config.AuthPassword:
		return "钥匙串密码"
	case config.AuthConfigPassword:
		return "密码（加密配置文件）"
	default:
		return "交互式"
	}
}

func hostRow(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: children}
}

func hostInput(cx *core.Scope, label string, value func() string, change, inputKey func(string)) core.Node {
	return hostInputStyle(cx, core.Input{Label: label, TestID: label, Value: value, OnChange: change, OnKeyPress: inputKey})
}

func hostInputStyle(cx *core.Scope, in core.Input) core.Node {
	in.NoAutoCorrect, in.AutoComplete = true, core.AutoCompleteOff
	in.Style = core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(36), FontSize: 14, Padding: core.Symmetric(7, 10)}
	in.StyleFunc = paint(cx, func(p palette) core.Style {
		return core.Style{Background: p.control, Color: p.ink, CornerRadius: cx.Theme().Radius,
			FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccent}}
	})
	return in
}

func hostSelect(cx *core.Scope, label string, value *core.Signal[string], items []base.SelectItem, onChange func()) core.Node {
	selected := func() string {
		for _, item := range items {
			if item.Value == value.Get() {
				return item.Title
			}
		}
		return ""
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		text(label, 13),
		base.Select{
			Label: label, TestID: label, Items: func() []base.SelectItem { return items }, Value: func() *string {
				v := value.Get()
				return &v
			}, OnChange: func(next *string) {
				if next != nil {
					if onChange != nil {
						onChange()
					}
					value.Set(*next)
				}
			},
			Style: core.Style{Padding: core.Symmetric(8, 12), MinWidth: core.Pt(110)},
			StyleFunc: roundedPaint(cx, func(p palette) core.Style {
				return core.Style{Background: p.control, Active: &core.Style{Background: activeFill(cx)}, Hover: &core.Style{Background: p.selected}, FocusVisible: &core.Style{OutlineWidth: 2, OutlineColor: appAccent}}
			}),
			Trigger:        hostRow(core.Text{ContentFunc: selected, Style: core.Style{FlexGrow: 1, FontSize: 14}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}, hint("⌄")),
			PopupStyle:     core.Style{Padding: core.All(4)},
			PopupStyleFunc: roundedPaint(cx, func(p palette) core.Style { return core.Style{Background: p.control} }),
			ItemStyle:      core.Style{Padding: core.Symmetric(8, 12)},
			ItemStyleFunc: roundedPaint(cx, func(p palette) core.Style {
				return core.Style{Hover: &core.Style{Background: p.selected}, Focus: &core.Style{Background: p.selected}, Selected: &core.Style{Background: activeFill(cx)}}
			}),
			RenderItem: func(item base.SelectEntry) core.Node {
				if item.Disabled {
					return hint(item.Title + "（仅限 macOS）")
				}
				return text(item.Title, 14)
			},
		},
	}}
}
