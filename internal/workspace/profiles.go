package workspace

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"

	"cyros.com/shell/internal/auth"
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

type profileConnect struct {
	pending *core.Signal[int]
	unknown *core.Signal[int]
	cancel  context.CancelFunc
}

func (w *workspace) profiles(cx *core.Scope) core.Node {
	state := profileConnect{pending: core.NewSignal(cx, -1), unknown: core.NewSignal(cx, -1)}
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
	return core.View{Style: fill, TestID: "hosts-page", Children: []core.Node{
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(14, 24), Gap: 10},
			StyleFunc: paint(cx, func(p palette) core.Style {
				return core.Style{Background: p.surface, Borders: core.Edges{Bottom: 1}, BorderColor: p.border}
			}),
			Children: []core.Node{
				hostHeading(cx, "主机"),
				core.Show{When: func() bool { return len(cards.Get()) > 0 }, Then: func(cx *core.Scope) core.Node {
					return core.Text{
						ContentFunc: func() string { return fmt.Sprintf("%d 个连接", len(cards.Get())) },
						Style:       core.Style{FontSize: 12, Padding: core.Symmetric(3, 9), CornerRadius: 999},
						StyleFunc:   paint(cx, func(p palette) core.Style { return core.Style{Color: p.muted, Background: p.control} }),
					}
				}},
				spacer(),
				hostToolbarButton(cx, "导入", lucide.Download, func() { w.importProfiles(cx, func() { cards.Set(entries()) }) }),
				hostToolbarButton(cx, "导出", lucide.Upload, w.exportProfiles),
				w.addHostButton(cx, add, func() { openEditor(-1, add) }),
			},
		},
		core.Scroll{Style: fill, StyleFunc: paint(cx, groundStyle), Children: []core.Node{core.View{
			Class: "py-2",
			Style: core.Style{Gap: 16},
			Children: []core.Node{
				core.Show{When: func() bool { return len(cards.Get()) == 0 }, Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style:     core.Style{MaxWidth: core.Pt(420), AlignSelf: core.AlignCenter, Margin: core.Edges{Top: 40}, Padding: core.All(28), Gap: 14, AlignItems: core.AlignCenter},
						StyleFunc: hostCardSurface(cx),
						Children: []core.Node{
							core.View{
								Style:     core.Style{Width: core.Pt(48), Height: core.Pt(48), CornerRadius: 12, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
								StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Background: p.control} }),
								Children:  []core.Node{ui.Icon(lucide.Server, 22, func() core.Color { return paint(cx, mutedStyle)().Color })},
							},
							core.Text{
								Content:   "尚未保存 SSH 主机",
								Style:     core.Style{FontSize: 16, FontWeight: core.FontWeightSemibold},
								StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} }),
							},
							core.Text{
								Content:   "添加常用 SSH 服务器，支持钥匙串密码、私钥与交互式认证。",
								Style:     core.Style{FontSize: 13, TextAlign: core.TextAlignCenter},
								StyleFunc: paint(cx, mutedStyle),
							},
							core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Margin: core.Edges{Top: 4}}, Children: []core.Node{
								w.primaryButton("添加第一台主机", func() { openEditor(-1, add) }),
								hostToolbarButton(cx, "从 JSON 导入", lucide.Download, func() { w.importProfiles(cx, func() { cards.Set(entries()) }) }),
							}},
						},
					}
				}},
				core.View{TestID: "host-cards", Style: core.Style{
					Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))", Gap: 16,
				}, Children: []core.Node{core.Each(cards.Get, func(item profileEntry) int { return item.index },
					func(card *core.Scope, item func() profileEntry, _ func() int) core.Node {
						return w.profileCard(cx, card, &state, item, openEditor)
					})}},
			},
		}}},
		core.Show{When: func() bool { return target.Get() != nil }, Then: func(dialog *core.Scope) core.Node {
			edit := target.GetUntracked()
			return w.hostEditorDialog(dialog, edit.index, func(saved bool) {
				target.Set(nil)
				if saved {
					if state.unknown.GetUntracked() == edit.index {
						state.unknown.Set(-1)
					}
					cards.Set(entries())
				}
				// The modal must be removed before a node behind it can take focus.
				cx.Post(edit.opener.Focus)
			})
		}},
	}}
}

func (w *workspace) addHostButton(cx *core.Scope, ref *core.Ref, press func()) core.Node {
	const label = "新建主机"
	return base.Button{
		Ref: ref, Label: label, TestID: "add-host", OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(7, 13), MinHeight: core.Pt(34)},
		StyleFunc: func() core.Style {
			return core.Style{CornerRadius: cx.Theme().Radius, Background: appAccent,
				Hover: &core.Style{Background: appAccentHover}, Active: &core.Style{Background: appAccentPressed},
				FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: 1, OutlineColor: appAccent}}
		},
		Children: []core.Node{
			ui.Icon(lucide.Plus, 15, func() core.Color { return appAccentInk }),
			core.Text{Content: label, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, Color: appAccentInk}},
		},
	}
}

func hostToolbarButton(cx *core.Scope, label string, icon func() *core.SVG, press func()) core.Node {
	return base.Button{
		Label: label, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(7, 12), MinHeight: core.Pt(34)},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{
				Background: p.surface, BorderWidth: 1, BorderColor: p.border,
				Hover: &core.Style{Background: p.control}, Active: &core.Style{Background: p.selected},
				FocusVisible: ui.FocusRing(cx, -1),
			}
		}),
		Children: []core.Node{
			ui.Icon(icon, 14, func() core.Color { return paint(cx, mutedStyle)().Color }),
			core.Text{Content: label, Style: core.Style{FontSize: 13}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
		},
	}
}

func hostHeading(cx *core.Scope, label string) core.Node {
	return core.Text{Content: label, Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
		Style:     core.Style{FontSize: 20, FontWeight: core.FontWeightSemibold},
		StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
}

func hostCardSurface(cx *core.Scope) func() core.Style {
	return paint(cx, func(p palette) core.Style {
		shadow := core.RGBA(0, 0.04)
		if cx.Dark() {
			shadow = core.RGBA(0, 0.22)
		}
		return core.Style{
			Background:   p.surface,
			CornerRadius: cx.Theme().Radius,
			BorderWidth:  1,
			BorderColor:  p.border,
			Shadows:      []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: 4, Color: shadow}},
			Hover:        &core.Style{BorderColor: p.selected},
		}
	})
}

func authIcon(method string) func() *core.SVG {
	switch method {
	case config.AuthKey:
		return lucide.KeyRound
	case config.AuthPassword:
		return lucide.Lock
	default:
		return lucide.ShieldCheck
	}
}

func (w *workspace) profileCard(list, cx *core.Scope, state *profileConnect, item func() profileEntry, edit func(int, *core.Ref)) core.Node {
	i := item().index // Profiles are appended or updated in place; the slot is stable.
	id := strconv.Itoa(i)
	address := func() string {
		p := item()
		endpoint := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
		if p.User != "" {
			return p.User + "@" + endpoint
		}
		return endpoint
	}
	isPending := func() bool { return state.pending.Get() == i }
	connectText := func() string {
		if isPending() {
			return "停止连接"
		}
		return "连接"
	}
	editRef := new(core.Ref)
	return core.View{TestID: "host-card-" + id, Style: core.Style{Padding: core.All(16), Gap: 14}, StyleFunc: hostCardSurface(cx), Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.View{
				Style: core.Style{Width: core.Pt(34), Height: core.Pt(34), CornerRadius: 8, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: 0},
				StyleFunc: paint(cx, func(p palette) core.Style {
					amount := uint32(16)
					if cx.Dark() {
						amount = 24
					}
					return core.Style{Background: tint(p.surface, parseColor(item().Color), amount)}
				}),
				Children: []core.Node{ui.Icon(lucide.Terminal, 16, func() core.Color { return parseColor(item().Color) })},
			},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return item().Label }, Role: core.RoleHeader, AccessibilityLevel: func() int { return 2 }, MaxLines: 1,
					Style:     core.Style{FontSize: 15, TextOverflow: core.EllipsizeTail, FontWeight: core.FontWeightSemibold},
					StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
				core.Text{ContentFunc: address, MaxLines: 1,
					Style:     core.Style{FontSize: 12.5, TextOverflow: core.EllipsizeMiddle},
					StyleFunc: paint(cx, mutedStyle)},
			}},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
			core.View{
				Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Padding: core.Symmetric(4, 8), CornerRadius: 6, BorderWidth: 1},
				StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Background: p.ground, BorderColor: p.border} }),
				Children: []core.Node{
					core.Dynamic(func(badge *core.Scope) core.Node {
						return ui.Icon(authIcon(item().AuthMethod()), 12, func() core.Color { return paint(badge, mutedStyle)().Color })
					}),
					core.Text{ContentFunc: func() string { return "SSH · " + authLabel(item().AuthMethod()) }, Style: core.Style{FontSize: 12}, StyleFunc: paint(cx, mutedStyle)},
				},
			},
		}},
		core.View{
			Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 12}},
			StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Borders: core.Edges{Top: 1}, BorderColor: p.border} }),
			Children: []core.Node{
				hostConnectButton(cx, "connect-host-"+id, connectText, func() string { return connectText() + " " + item().Label },
					isPending, func() bool { n := state.pending.Get(); return n >= 0 && n != i }, func() {
						if state.pending.GetUntracked() == i {
							state.cancel()
							return
						}
						w.connectProfile(list, state, i, item().Profile)
					}),
				hostEditButton(cx, editRef, "edit-host-"+id, func() string { return "编辑主机 " + item().Label },
					func() { edit(i, editRef) }),
			},
		},
		core.Show{When: isPending, Then: func(cx *core.Scope) core.Node {
			return core.Text{Role: core.RoleStatus, Content: "正在连接…", Style: core.Style{FontSize: 12.5}, StyleFunc: paint(cx, mutedStyle)}
		}},
		core.Show{When: func() bool { return state.unknown.Get() == i }, Then: func(cx *core.Scope) core.Node {
			label := func() string { return "使用交互式 SSH 验证指纹" }
			return hostCardButton(cx, nil, "verify-host-"+id, label, label, nil, func() { w.verifyProfile(item().Profile) })
		}},
	}}
}

func hostConnectButton(cx *core.Scope, id string, content, label func() string, pending, disabled func() bool, press func()) core.Node {
	return base.Button{
		TestID: id, LabelFunc: label, Disabled: disabled, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{FlexGrow: 1, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.Symmetric(7, 12), MinHeight: core.Pt(32)},
		StyleFunc: paint(cx, func(p palette) core.Style {
			if pending() {
				return core.Style{CornerRadius: cx.Theme().Radius, Background: p.control,
					Hover: &core.Style{Background: p.selected}, Active: &core.Style{Background: activeFill(cx)},
					FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccent},
					Disabled:     &core.Style{Opacity: core.Alpha(.55)}}
			}
			return core.Style{CornerRadius: cx.Theme().Radius, Background: appAccent,
				Hover: &core.Style{Background: appAccentHover}, Active: &core.Style{Background: appAccentPressed},
				FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: 1, OutlineColor: appAccent},
				Disabled:     &core.Style{Opacity: core.Alpha(.55)}}
		}),
		Children: []core.Node{
			core.Show{When: func() bool { return !pending() }, Then: func(*core.Scope) core.Node {
				return ui.Icon(lucide.Play, 13, func() core.Color { return appAccentInk })
			}},
			core.Text{ContentFunc: content, Style: core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold},
				StyleFunc: paint(cx, func(p palette) core.Style {
					if pending() {
						return core.Style{Color: p.ink}
					}
					return core.Style{Color: appAccentInk}
				})},
		},
	}
}

func hostEditButton(cx *core.Scope, ref *core.Ref, id string, label func() string, press func()) core.Node {
	return base.Button{
		Ref: ref, TestID: id, LabelFunc: label, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 5, Padding: core.Symmetric(7, 12), MinHeight: core.Pt(32)},
		StyleFunc: paint(cx, func(p palette) core.Style {
			return core.Style{CornerRadius: cx.Theme().Radius, Background: p.control,
				Hover: &core.Style{Background: p.selected}, Active: &core.Style{Background: activeFill(cx)},
				FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccent}}
		}),
		Children: []core.Node{
			ui.Icon(lucide.Pencil, 13, func() core.Color { return paint(cx, mutedStyle)().Color }),
			core.Text{Content: "编辑", Style: core.Style{FontSize: 13},
				StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
		},
	}
}

func hostCardButton(cx *core.Scope, ref *core.Ref, id string, content, label func() string, disabled func() bool, press func()) core.Node {
	return base.Button{
		Ref: ref, TestID: id, LabelFunc: label, Disabled: disabled, OnPress: func(core.PressEvent) { press() },
		Style: core.Style{AlignSelf: core.AlignStart, Padding: core.Symmetric(7, 11), MinHeight: core.Pt(32), JustifyContent: core.JustifyCenter},
		StyleFunc: paint(cx, func(p palette) core.Style {
			return core.Style{CornerRadius: cx.Theme().Radius, Background: p.control,
				Hover: &core.Style{Background: p.selected}, Active: &core.Style{Background: activeFill(cx)},
				FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccent},
				Disabled:     &core.Style{Opacity: core.Alpha(.55)}}
		}),
		Children: []core.Node{core.Text{ContentFunc: content, Style: core.Style{FontSize: 13},
			StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}},
	}
}

func (w *workspace) connectProfile(cx *core.Scope, state *profileConnect, index int, p config.Profile) {
	if state.pending.GetUntracked() >= 0 {
		return
	}
	if p.AuthMethod() != config.AuthPassword {
		w.openProfileCommand(p)
		return
	}
	w.notice.Set("")
	state.unknown.Set(-1)
	state.pending.Set(index)
	ctx, cancel := context.WithCancel(cx.Context())
	state.cancel = cancel
	go func() {
		conn, err := auth.OpenPassword(ctx, p)
		var release func() bool
		if conn != nil {
			// Close a successful result if its list unmounts before the UI can
			// claim it. An abandoned connection must not reach the workspace.
			release = context.AfterFunc(ctx, func() { _ = conn.Close() })
		}
		cx.Post(func() {
			defer cancel()
			state.pending.Set(-1)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				if errors.Is(err, auth.ErrUnknownHost) {
					state.unknown.Set(index)
				}
				if errors.Is(err, context.DeadlineExceeded) {
					w.notice.Set("连接 SSH 服务器超时")
				} else {
					w.notice.Set(err.Error())
				}
				return
			}
			if release() {
				w.open(p.Label, terminal.Options{Conn: conn})
			}
		})
	}()
}

func (w *workspace) openProfileCommand(p config.Profile) {
	cmd, err := p.Command()
	if err != nil {
		w.notice.Set(err.Error())
		return
	}
	w.open(p.Label, terminal.Options{Command: cmd})
}

func (w *workspace) verifyProfile(p config.Profile) {
	p.Auth, p.CredentialID = config.AuthInteractive, ""
	cmd, err := p.Command()
	if err != nil {
		w.notice.Set(err.Error())
		return
	}
	// Use the actual configured endpoint, not a HostName/ProxyCommand alias.
	// Never change host trust unless the user explicitly confirms the prompt.
	cmd = append([]string{cmd[0], "-F", "/dev/null", "-o", "StrictHostKeyChecking=ask"}, cmd[1:]...)
	w.open(p.Label, terminal.Options{Command: cmd})
}

func (w *workspace) importProfiles(cx *core.Scope, refreshed func()) {
	cx.PickFiles(core.PickFilesOptions{Types: []string{".json"}, Title: "导入 SSH 连接"}, func(fs []core.File, err error) {
		if err != nil {
			w.notice.Set(err.Error())
			return
		}
		if len(fs) == 0 {
			return
		}
		r, err := fs[0].Open()
		if err != nil {
			w.notice.Set(err.Error())
			return
		}
		defer r.Close()
		ps, err := config.Import(r)
		if err != nil {
			w.notice.Set(err.Error())
			return
		}
		s := w.settings
		s.Profiles = append(slices.Clone(s.Profiles), ps...)
		if w.persist(s) {
			refreshed()
			w.notice.Set(fmt.Sprintf("已导入 %d 个连接；请在本机重新配置认证。", len(ps)))
		}
	})
}

func (w *workspace) exportProfiles() {
	b, err := config.Export(w.settings.Profiles)
	if err != nil {
		w.notice.Set(err.Error())
		return
	}
	w.cx.SaveFile(core.SaveOptions{Name: "ssh-profiles.json", MIME: "application/json", Data: b}, func(saved bool, _ string, err error) {
		if err != nil {
			w.notice.Set(err.Error())
		} else if saved {
			w.notice.Set("已导出 SSH 连接；备份不包含本地凭据或私钥路径。")
		}
	})
}
