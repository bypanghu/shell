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
)

type hostEditorTarget struct {
	index  int
	opener *core.Ref
}

func (w *workspace) hostEditorDialog(cx *core.Scope, target *hostEditorTarget, done func(hostEditResult)) core.Node {
	index := target.index
	original := config.Profile{Port: 22, Color: "#69B6AD"}
	title := "新建 SSH 连接"
	if index >= 0 {
		original = w.settings.Profiles[index]
		title = "编辑 SSH 连接"
	}
	var origin *core.Point
	if bounds, ok := target.opener.Bounds(); ok {
		origin = &core.Point{X: bounds.Origin.X + bounds.Size.Width/2, Y: bounds.Origin.Y + bounds.Size.Height/2}
	}
	return zoomDialog{TestID: "host-editor-dialog", Label: title, Width: 620, Height: core.Pt(554), Origin: origin,
		// Only an explicit cancel or Escape should discard the draft.
		OnClose: func() { done(hostCanceled) },
		Children: []core.Node{core.Func(func(form *core.Scope) core.Node {
			return w.hostEditorForm(form, index, title, original, done)
		})},
	}
}

func (w *workspace) hostEditorForm(cx *core.Scope, i int, title string, original config.Profile, done func(hostEditResult)) core.Node {
	messages := newMessageCenter(cx)
	report := func(s string) { messages.failure("host-editor-message", s) }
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

	runTest := func(origin *core.Point) {
		if diagnostic.GetUntracked().open {
			return
		}
		diagnostic.origin = origin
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
		var cleanupFailed bool
		if original.CredentialID != "" && original.CredentialID != p.CredentialID && auth.Available {
			cleanupFailed = auth.DeletePassword(original) != nil
		}
		if cleanupFailed {
			w.messages.warning("host-save-message", "已保存连接。"+cleanupError)
		} else {
			w.messages.success("host-save-message", "已保存连接")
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
	hostField := func(name, placeholder string, value *string, autofocus bool) core.Node {
		return core.View{Style: core.Style{Gap: 5}, Children: []core.Node{text(name),
			hostInputStyle(cx, core.Input{Label: name, TestID: name, Placeholder: placeholder, DefaultValue: *value, AutoFocus: autofocus,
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
	fields := core.View{Style: core.Style{Padding: core.All(20), Gap: 16}, Children: []core.Node{
		hostEditorSection(cx, "标识", hostRow(
			core.View{Style: fill, Children: []core.Node{hostField("连接名称", "例如：开发服务器", &label, true)}},
			colorField(cx, "标签颜色", color))),
		hostEditorSection(cx, "连接", hostRow(
			hostSelect(cx, "协议", protocol, []base.SelectItem{{Value: config.ProtocolSSH, Title: "SSH"}}, invalidateTest),
			core.View{Style: fill, Children: []core.Node{hostField("主机或 IP 地址", "域名或 IP 地址", &host, false)}},
			core.View{Style: core.Style{Width: core.Pt(70)}, Children: []core.Node{hostField("端口", "22", &port, false)}})),
		hostEditorSection(cx, "登录", hostRow(
			core.View{Style: fill, Children: []core.Node{hostField("用户名（可留空）", "默认 SSH 用户", &user, false)}},
			hostSelect(cx, "认证方式", method, []base.SelectItem{
				{Value: config.AuthInteractive, Title: authLabel(config.AuthInteractive)},
				{Value: config.AuthKey, Title: authLabel(config.AuthKey)},
				{Value: config.AuthPassword, Title: authLabel(config.AuthPassword), Disabled: !auth.Available},
				{Value: config.AuthConfigPassword, Title: authLabel(config.AuthConfigPassword)},
			}, forgetDraft)),
			core.Dynamic(func(*core.Scope) core.Node {
				switch method.Get() {
				case config.AuthKey:
					return identityField(cx, identity, func(v string) {
						identity.Set(v)
						invalidateTest()
					}, report, inputKey)
				case config.AuthPassword:
					return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
						text("SSH 密码"),
						hostPasswordInput(cx, "SSH 密码", passwordPlaceholder, password.Get, func(v string) {
							password.Set(v)
							invalidateTest()
						}, inputKey),
					}}
				case config.AuthConfigPassword:
					return core.View{TestID: "encrypted-password-fields", Style: core.Style{Gap: 8}, Children: []core.Node{
						text("SSH 密码"),
						hostPasswordInput(cx, "SSH 密码", passwordPlaceholder, password.Get, func(v string) {
							password.Set(v)
							invalidateTest()
						}, inputKey),
					}}
				default:
					return core.View{}
				}
			})),
		hostEditorSection(cx, "验证", hostRow(testHostButton(cx, testing, runTest), core.Text{ContentFunc: func() string {
			if tested.Get() {
				return "连接测试通过，可以保存。"
			}
			return "保存前请先测试连接。"
		}, StyleFunc: paint(cx, mutedStyle)})),
	}}
	return core.View{Style: fill, Children: []core.Node{
		hostEditorHeader(cx, title),
		core.Scroll{Style: fill, Children: []core.Node{fields}},
		core.View{Style: core.Style{Padding: core.Symmetric(12, 24), Gap: 8}, StyleFunc: paint(cx, func(p palette) core.Style {
			return core.Style{Borders: core.Edges{Top: 1}, BorderColor: p.border}
		}), Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				core.Show{When: func() bool { return i >= 0 }, Then: func(sc *core.Scope) core.Node { return w.deleteHostButton(sc, original, report, done) }},
				spacer(),
				button("取消", cancel),
				saveHostButton(cx, func() bool { return !tested.Get() || testing() }, save),
			}},
		}},
		diagnostic.node(), messages.node(),
	}}
}

var errPortInt = portIntError{}

type portIntError struct{}

func (portIntError) Error() string { return "端口必须是整数" }

func testHostButton(cx *core.Scope, testing func() bool, press func(*core.Point)) core.Node {
	var trigger core.Ref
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
		Ref:       &trigger,
		OnPress: func(e core.PressEvent) {
			if !e.Keyboard {
				press(&e.PagePosition)
				return
			}
			if b, ok := trigger.Bounds(); ok {
				press(&core.Point{X: b.Origin.X + b.Size.Width/2, Y: b.Origin.Y + b.Size.Height/2})
			} else {
				press(nil)
			}
		},
		Style: core.Style{
			Padding: core.Symmetric(7, 14), MinHeight: core.Pt(34), JustifyContent: core.JustifyCenter,
		},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{
				Background:   p.control,
				Hover:        &core.Style{Background: p.selected},
				Active:       &core.Style{Background: activeFill(cx)},
				FocusVisible: focusRing(p),
				Disabled:     &core.Style{Opacity: core.Alpha(0.5)},
			}
		}),
		Children: []core.Node{
			core.Text{
				ContentFunc: label,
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
			Disabled: &core.Style{Opacity: core.Alpha(.55)},
		},
		StyleFunc: primaryControlStyle(cx),
		Children: []core.Node{
			core.Text{Content: label, Style: core.Style{FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.accentInk} })},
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
		text("私钥路径"), hostRow(hostInput(cx, "私钥路径", identity.Get, onChange, inputKey), button("选取文件…", pick)),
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
	in.Style = core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(36), Padding: core.Symmetric(7, 10)}
	in.StyleFunc = paint(cx, func(p palette) core.Style {
		return core.Style{Background: p.surface, Color: p.ink, CornerRadius: cx.Theme().Radius,
			BorderWidth: 1, BorderColor: p.border, FocusVisible: focusRing(p)}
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
		text(label),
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
				return core.Style{Background: p.control, Active: &core.Style{Background: activeFill(cx)}, Hover: &core.Style{Background: p.selected}, FocusVisible: focusRing(p)}
			}),
			Trigger:        hostRow(core.Text{ContentFunc: selected, Style: core.Style{FlexGrow: 1}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}, hint("⌄")),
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
				return text(item.Title)
			},
		},
	}}
}
