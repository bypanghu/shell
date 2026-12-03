package workspace

import (
	"context"
	"errors"
	"net"
	"strconv"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

// TestConnection is replaceable in UI tests so opening the dialog never needs a remote server.
var TestConnection = auth.TestConnectionStages

type hostTestProgress struct {
	open, running, passed bool
	tcp, ssh, detail      string
	tcpState, sshState    stepState
}

type hostTestDialog struct {
	*core.Signal[hostTestProgress]
	cx     *core.Scope
	cancel context.CancelFunc
	origin *core.Point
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
	d.Set(hostTestProgress{open: true, running: true, tcpState: stepRunning, tcp: "正在连接 " + net.JoinHostPort(p.Host, strconv.Itoa(p.Port)) + "…", ssh: "等待 TCP 握手"})
	test := TestConnection
	onTCP := func(addr string) {
		d.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			v := d.GetUntracked()
			v.tcpState, v.sshState = stepDone, stepRunning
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
			if result.TCPReachable && v.tcpState != stepDone {
				v.tcpState, v.tcp = stepDone, "已连接"
			}
			switch {
			case err != nil && !result.TCPReachable:
				v.tcpState, v.sshState = stepFailed, stepWaiting
				v.tcp, v.ssh, v.detail = "未连接", "未执行", err.Error()
				if errors.Is(err, context.DeadlineExceeded) {
					v.detail = "TCP 连接超时，请检查地址、端口和网络。"
				}
			case err != nil:
				v.sshState = stepFailed
				v.ssh, v.detail = "未通过", err.Error()
				if errors.Is(err, context.DeadlineExceeded) {
					v.detail = "TCP 已连接，但 SSH 握手或认证超时。"
				} else if errors.Is(err, auth.ErrTestAuthentication) && (p.AuthMethod() == config.AuthPassword || p.AuthMethod() == config.AuthConfigPassword) {
					v.detail = "SSH 密码认证未通过，请检查用户名、密码，以及服务器是否允许密码登录。"
				}
			default:
				v.sshState, v.passed = stepDone, true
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
		messages := newMessageCenter(cx)
		cx.Effect(func() {
			v := d.Get()
			if v.detail == "" {
				return
			}
			cx.Untrack(func() {
				if v.passed {
					messages.success("host-test-result", v.detail)
				} else {
					messages.failure("host-test-result", v.detail)
				}
			})
		})
		return zoomDialog{Label: "测试主机连接", TestID: "host-test-dialog", Width: 520, Origin: d.origin,
			CloseOnBackdrop: func() bool { return !d.GetUntracked().running }, OnClose: d.close,
			Children: []core.Node{
				core.View{Style: core.Style{Padding: core.All(12), Gap: 12}, Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 20}, Children: []core.Node{
						hostHeading(cx, "测试主机连接"), core.Text{TestID: "host-test-summary", ContentFunc: func() string { return d.Get().summary() }, StyleFunc: paint(cx, mutedStyle)},
					}},
					core.View{Children: []core.Node{
						testStep(cx, 1, "TCP 握手", "test-tcp-status", func() stepState { return d.Get().tcpState }, func() string { return d.Get().tcp }),
						testStep(cx, 2, "SSH 配置与认证", "test-ssh-status", func() stepState { return d.Get().sshState }, func() string { return d.Get().ssh }),
					}},
					row(spacer(), core.Show{When: func() bool { return d.Get().running },
						Then: func(*core.Scope) core.Node { return button("取消测试", d.close) },
						Else: func(*core.Scope) core.Node { return button("返回编辑", d.close) },
					}),
				}},
				messages.node(),
			},
		}
	}}
}
