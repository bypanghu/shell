package workspace

import (
	"context"
	"errors"
	"net"
	"strconv"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// TestConnection is replaceable in UI tests so opening the dialog never needs a remote server.
var TestConnection = auth.TestConnectionStages

type hostTestProgress struct {
	open, running    bool
	tcp, ssh, detail string
}

type hostTestDialog struct {
	*core.Signal[hostTestProgress]
	cx     *core.Scope
	cancel context.CancelFunc
}

func newHostTestDialog(cx *core.Scope) *hostTestDialog {
	d := &hostTestDialog{Signal: core.NewSignal(cx, hostTestProgress{}), cx: cx}
	cx.Cleanup(d.stop)
	return d
}

func (d *hostTestDialog) stop() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}
func (d *hostTestDialog) close() { d.stop(); d.Set(hostTestProgress{}) }
func (d *hostTestDialog) invalid(message string) {
	d.Set(hostTestProgress{open: true, tcp: "未开始", ssh: "未开始", detail: message})
}

func (d *hostTestDialog) start(p config.Profile, resolve auth.PasswordResolver, passed func()) {
	ctx, cancel := context.WithCancel(d.cx.Context())
	d.cancel = cancel
	d.Set(hostTestProgress{open: true, running: true, tcp: "正在连接 " + net.JoinHostPort(p.Host, strconv.Itoa(p.Port)) + "…", ssh: "等待 TCP 握手"})
	test := TestConnection
	onTCP := func(addr string) {
		d.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			v := d.GetUntracked()
			v.tcp = "已连接 · " + addr
			v.ssh = "正在检查…"
			d.Set(v)
		})
	}
	go func() {
		result, err := test(ctx, p, resolve, onTCP)
		d.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			d.stop()
			v := d.GetUntracked()
			v.running = false
			switch {
			case err != nil && !result.TCPReachable:
				v.tcp, v.ssh, v.detail = "未连接", "未执行", err.Error()
				if errors.Is(err, context.DeadlineExceeded) {
					v.detail = "TCP 连接超时，请检查地址、端口和网络。"
				}
			case err != nil:
				v.ssh, v.detail = "未通过", err.Error()
				if errors.Is(err, context.DeadlineExceeded) {
					v.detail = "TCP 已连接，但 SSH 握手或认证超时。"
				} else if errors.Is(err, auth.ErrTestAuthentication) && (p.AuthMethod() == config.AuthPassword || p.AuthMethod() == config.AuthConfigPassword) {
					v.detail = "SSH 密码认证未通过，请检查用户名、密码，以及服务器是否允许密码登录。"
				}
			default:
				v.ssh, v.detail = "认证成功", "连接测试成功"
				if !result.CredentialsVerified {
					v.ssh = "已识别 SSH 服务（未验证登录凭据）"
				}
				passed()
			}
			d.Set(v)
		})
	}()
}

func (d *hostTestDialog) node() core.Node {
	return core.Show{When: func() bool { return d.Get().open }, Then: func(cx *core.Scope) core.Node {
		stage := func(id, title string, status func() string) core.Node {
			return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{text(title, 14), core.Text{TestID: id, Role: core.RoleStatus, LiveRegion: core.LiveRegionPolite, ContentFunc: status, StyleFunc: paint(cx, mutedStyle)}}}
		}
		return base.Dialog{DefaultOpen: true, Label: "测试主机连接", TestID: "host-test-dialog", Animation: core.ModalNone, NoCloseOnBackdropPress: true,
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					d.close()
				}
			},
			BackdropStyle: core.Style{Background: core.RGBA(0, .35)}, PopupStyle: core.Style{Width: core.Pt(440), MaxWidth: core.Pct(92)},
			PopupStyleFunc: roundedPaint(cx, surfaceStyle), Children: []core.Node{
				core.View{Style: core.Style{Padding: core.All(20), Gap: 14}, Children: []core.Node{
					hostHeading(cx, "测试主机连接"), stage("test-tcp-status", "1. TCP 握手", func() string { return d.Get().tcp }),
					stage("test-ssh-status", "2. SSH 配置与认证", func() string { return d.Get().ssh }),
					core.Show{When: func() bool { return d.Get().detail != "" }, Then: func(*core.Scope) core.Node {
						return core.Text{TestID: "host-test-result", Role: core.RoleStatus, LiveRegion: core.LiveRegionPolite, ContentFunc: func() string { return d.Get().detail }, StyleFunc: paint(cx, mutedStyle)}
					}},
					row(spacer(), core.Show{When: func() bool { return d.Get().running }, Then: func(*core.Scope) core.Node { return button("取消测试", d.close) }, Else: func(*core.Scope) core.Node { return button("返回编辑", d.close) }}),
				}},
			},
		}
	}}
}
