package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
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
	password := core.NewSignal(cx, "")
	tested := core.NewSignal(cx, false)
	diagnostic := newHostTestDialog(cx)
	testing := func() bool { return diagnostic.Get().running }
	invalidateTest := func() {
		diagnostic.close()
		tested.Set(false)
	}

	forgetDraft := func() {
		invalidateTest()
		password.Set("")
		report("")
	}

	buildProfile := func(requireLabel bool) (config.Profile, error) {
		n, err := strconv.Atoi(strings.TrimSpace(port))
		if err != nil {
			return config.Profile{}, errPortInt
		}
		p := config.Profile{
			Label:    strings.TrimSpace(label),
			Host:     strings.TrimSpace(host),
			User:     strings.TrimSpace(user),
			Port:     n,
			Color:    color.GetUntracked(),
			Protocol: protocol.GetUntracked(),
			Auth:     method.GetUntracked(),
		}
		if !requireLabel && p.Label == "" {
			p.Label = "test"
		}
		if p.Auth == config.AuthKey {
			p.IdentityPath = identity.GetUntracked()
		}
		return p, nil
	}

	runTest := func() {
		if diagnostic.GetUntracked().open {
			return
		}
		tested.Set(false)
		report("")
		p, err := buildProfile(false)
		if err != nil {
			diagnostic.invalid(err.Error())
			return
		}
		pw := password.GetUntracked()
		var resolve auth.PasswordResolver
		switch p.Auth {
		case config.AuthPassword:
			if !auth.Available {
				diagnostic.invalid(auth.ErrUnavailable.Error())
				return
			}
			if len(pw) > 0 {
				p.CredentialID = "0123456789abcdef0123456789abcdef"
				resolve = func(config.Profile) ([]byte, error) { return []byte(pw), nil }
			} else if original.AuthMethod() == config.AuthPassword && p.SameEndpoint(original) && original.CredentialID != "" {
				p.CredentialID = original.CredentialID
				resolve = auth.ReadPassword
			} else {
				diagnostic.invalid("请为此主机、端口和用户名输入 SSH 密码")
				return
			}
		case config.AuthConfigPassword:
			if len(pw) > 0 {
				p.EncryptedPassword, err = sealEncryptedPassword(p, original, pw, w.unlockKey)
				if err != nil {
					diagnostic.invalid(err.Error())
					return
				}
				resolve = func(config.Profile) ([]byte, error) { return []byte(pw), nil }
			} else if original.AuthMethod() == config.AuthConfigPassword && p.SameEndpoint(original) && original.EncryptedPassword != nil {
				p.EncryptedPassword = original.EncryptedPassword
				resolve = auth.ConfigPasswordResolver(bytes.Clone(w.unlockKey))
			} else if original.AuthMethod() == config.AuthConfigPassword && original.EncryptedPassword != nil && !p.SameEndpoint(original) {
				diagnostic.invalid(encryptedEndpointChanged)
				return
			} else {
				diagnostic.invalid(encryptedPasswordRequired)
				return
			}
		}
		if err := p.Validate(); err != nil {
			diagnostic.invalid(err.Error())
			return
		}

		diagnostic.start(p, resolve, func() { tested.Set(true) })
	}

	save := func() {
		if diagnostic.GetUntracked().open {
			return
		}
		if !tested.GetUntracked() {
			report("请先测试连接")
			return
		}
		p, err := buildProfile(true)
		if err != nil {
			report(err.Error())
			return
		}
		pw := password.GetUntracked()
		var newPassword bool
		if p.Auth == config.AuthPassword {
			if !auth.Available {
				report(auth.ErrUnavailable.Error())
				return
			}
			if len(pw) > 0 {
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
			p.EncryptedPassword, err = sealEncryptedPassword(p, original, pw, w.unlockKey)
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
			if err := auth.StorePassword(p, []byte(pw)); err != nil {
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
			if diagnostic.GetUntracked().open {
				diagnostic.close()
				return
			}
			cancel()
		}
	}
	cx.OnKeyWith("mod+enter", core.KeyOptions{When: core.KeyAlways}, save)
	hostField := func(name string, value *string, autofocus bool) core.Node {
		return core.View{Style: core.Style{Gap: 5}, Children: []core.Node{text(name, 13),
			hostInputStyle(cx, core.Input{Label: name, TestID: name, DefaultValue: *value, AutoFocus: autofocus,
				OnChange: func(v string) {
					*value = v
					if value != &label {
						invalidateTest()
					}
				}, OnKeyPress: inputKey}),
		}}
	}
	passwordPlaceholder := "输入 SSH 密码"
	if i >= 0 && (original.AuthMethod() == config.AuthPassword || original.AuthMethod() == config.AuthConfigPassword) {
		passwordPlaceholder = "留空保留现有密码"
	}
	fields := core.View{Style: core.Style{Padding: core.Edges{Top: 2, Right: 24, Bottom: 4, Left: 24}, Gap: 12}, Children: []core.Node{
		hostField("连接名称", &label, true),
		hostRow(core.View{Style: fill, Children: []core.Node{hostField("主机或 IP 地址", &host, false)}}, core.View{Style: core.Style{Width: core.Pt(88)}, Children: []core.Node{hostField("端口", &port, false)}}),
		hostField("用户名（可留空）", &user, false),
		hostRow(hostSelect(cx, "协议", protocol, []base.SelectItem{{Value: config.ProtocolSSH, Title: "SSH"}}, invalidateTest), colorField(cx, "标签颜色", color)),
		hostSelect(cx, "认证方式", method, []base.SelectItem{
			{Value: config.AuthInteractive, Title: authLabel(config.AuthInteractive)},
			{Value: config.AuthKey, Title: authLabel(config.AuthKey)},
			{Value: config.AuthPassword, Title: authLabel(config.AuthPassword), Disabled: !auth.Available},
			{Value: config.AuthConfigPassword, Title: authLabel(config.AuthConfigPassword)},
		}, forgetDraft),
		core.Dynamic(func(*core.Scope) core.Node {
			switch method.Get() {
			case config.AuthKey:
				return identityField(cx, identity, func(v string) {
					identity.Set(v)
					invalidateTest()
				}, report, inputKey)
			case config.AuthPassword:
				return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
					text("SSH 密码", 13),
					hostPasswordInput(cx, "SSH 密码", passwordPlaceholder, password.Get, func(v string) {
						password.Set(v)
						invalidateTest()
					}, inputKey),
				}}
			case config.AuthConfigPassword:
				return core.View{TestID: "encrypted-password-fields", Style: core.Style{Gap: 8}, Children: []core.Node{
					text("SSH 密码", 13),
					hostPasswordInput(cx, "SSH 密码", passwordPlaceholder, password.Get, func(v string) {
						password.Set(v)
						invalidateTest()
					}, inputKey),
				}}
			default:
				return core.View{}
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
				spacer(),
				button("取消", cancel),
				testHostButton(cx, testing, runTest),
				saveHostButton(cx, func() bool { return !tested.Get() || testing() }, save),
			}},
		}},
		diagnostic.node(),
	}}
}

var errPortInt = portIntError{}

type portIntError struct{}

func (portIntError) Error() string { return "端口必须是整数" }

func testHostButton(cx *core.Scope, testing func() bool, press func()) core.Node {
	label := func() string {
		if testing() {
			return "测试中…"
		}
		return "测试"
	}
	return base.Button{
		TestID:    "test-host",
		LabelFunc: label,
		Disabled:  testing,
		OnPress:   func(core.PressEvent) { press() },
		Style: core.Style{
			Padding: core.Symmetric(7, 14), MinHeight: core.Pt(34), JustifyContent: core.JustifyCenter,
		},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{
				Background:   p.control,
				Hover:        &core.Style{Background: p.selected},
				Active:       &core.Style{Background: activeFill(cx)},
				FocusVisible: ui.FocusRing(cx, -1),
				Disabled:     &core.Style{Opacity: core.Alpha(0.5)},
			}
		}),
		Children: []core.Node{
			core.Text{
				ContentFunc: label,
				Style:       core.Style{FontSize: 14},
				StyleFunc:   paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} }),
			},
		},
	}
}

func saveHostButton(cx *core.Scope, disabled func() bool, press func()) core.Node {
	const label = "保存主机"
	return base.Button{
		TestID:   "save-host",
		Label:    label,
		Disabled: disabled,
		OnPress:  func(core.PressEvent) { press() },
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Gap: 6, Padding: core.Symmetric(8, 14), MinHeight: core.Pt(34),
			CornerRadius: appCornerRadius, Background: appAccent,
			Hover:        &core.Style{Background: appAccentHover},
			Active:       &core.Style{Background: appAccentPressed},
			FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: 1, OutlineColor: appAccent},
			Disabled:     &core.Style{Opacity: core.Alpha(0.45)},
		},
		Children: []core.Node{
			core.Text{Content: label, Style: core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold, Color: appAccentInk}},
		},
	}
}

func identityField(cx *core.Scope, identity *core.Signal[string], onChange func(string), report, inputKey func(string)) core.Node {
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
			onChange(files[0].Path)
			report("")
		})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		text("私钥路径", 13), hostRow(hostInput(cx, "私钥路径", identity.Get, onChange, inputKey), button("选取文件…", pick)),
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
