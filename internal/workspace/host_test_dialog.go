package workspace

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strconv"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestConnection is replaceable by headless tests; no SSH server is needed.
var TestConnection = auth.TestConnectionStages

type hostTestDialog struct {
	zoom               dialogZoom
	cancel             context.CancelFunc
	running            bool
	tcp, ssh, detail   string
	tcpState, sshState stepState
}

func (d *hostEditor) closeTest() {
	if test := d.diagnostic; test != nil {
		if test.cancel != nil {
			test.cancel()
		}
		d.diagnostic = nil
	}
}

func (w *workspace) testHostEditor(d *hostEditor, zoom dialogZoom) {
	if w.profilesUI.editor != d || d.diagnostic != nil || w.profilesUI.fileBusy {
		return
	}
	d.invalidateTest()
	test := &hostTestDialog{zoom: zoom, tcp: "未开始", ssh: "未开始"}
	d.diagnostic = test
	p, err := d.buildProfile(false)
	if err != nil {
		test.detail = err.Error()
		return
	}
	var resolve auth.PasswordResolver
	var secret []byte
	switch p.Auth {
	case config.AuthPassword:
		if !auth.Available {
			test.detail = auth.ErrUnavailable.Error()
			return
		}
		if d.password != "" {
			p.CredentialID = auth.NewCredentialID() // validate only; never written to Keychain
			secret = []byte(d.password)
			resolve = draftResolver(secret)
		} else if d.original.AuthMethod() == config.AuthPassword && p.SameEndpoint(d.original) && d.original.CredentialID != "" {
			p.CredentialID = d.original.CredentialID
			resolve = auth.ReadPassword
		} else {
			test.detail = hostPasswordNeeded
			return
		}
	case config.AuthConfigPassword:
		p.EncryptedPassword, err = sealEncryptedPassword(p, d.original, d.password, w.unlockKey)
		if err != nil {
			test.detail = err.Error()
			return
		}
		if d.password != "" {
			secret = []byte(d.password)
			resolve = draftResolver(secret)
		} else {
			secret = bytes.Clone(w.unlockKey)
			resolve = auth.ConfigPasswordResolver(secret)
		}
	}
	if err := p.Validate(); err != nil {
		clear(secret)
		test.detail = err.Error()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	test.cancel, test.running = cancel, true
	test.tcpState, test.tcp = stepRunning, "正在连接 "+net.JoinHostPort(p.Host, strconv.Itoa(p.Port))+"…"
	test.ssh = "等待 TCP 握手"
	check := TestConnection
	hostAsync(ctx, func() func() {
		defer clear(secret)
		if localNetworkHost(p.Host) {
			if msg := localNetworkNotice(requestLocalNetwork(ctx)); msg != "" {
				return func() { test.finish(p, auth.ConnectionTestResult{}, errors.New(msg)) }
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		result, err := check(ctx, p, resolve, func(addr string) {
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					return
				}
				test.tcpState, test.sshState = stepDone, stepRunning
				test.tcp, test.ssh = "已连接 · "+addr, "正在检查…"
				w.refresh()
			})
		})
		return func() {
			test.finish(p, result, err)
			d.tested = err == nil
			w.refresh()
		}
	})
}

func draftResolver(secret []byte) auth.PasswordResolver {
	return func(config.Profile) ([]byte, error) { return bytes.Clone(secret), nil }
}

func (test *hostTestDialog) finish(p config.Profile, result auth.ConnectionTestResult, err error) {
	test.cancel()
	test.running = false
	if result.TCPReachable && test.tcpState != stepDone {
		test.tcpState, test.tcp = stepDone, "已连接"
	}
	switch {
	case err != nil && !result.TCPReachable:
		test.tcpState, test.sshState = stepFailed, stepWaiting
		test.tcp, test.ssh, test.detail = "未连接", "未执行", err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			test.detail = "TCP 连接超时，请检查地址、端口和网络。"
		}
	case err != nil:
		test.sshState, test.ssh, test.detail = stepFailed, "未通过", err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			test.detail = "TCP 已连接，但 SSH 握手或认证超时。"
		} else if errors.Is(err, auth.ErrTestAuthentication) && (p.AuthMethod() == config.AuthPassword || p.AuthMethod() == config.AuthConfigPassword) {
			test.detail = "SSH 密码认证未通过，请检查用户名、密码，以及服务器是否允许密码登录。"
		}
	default:
		test.sshState, test.ssh, test.detail = stepDone, "认证成功", "连接测试成功"
		if !result.CredentialsVerified {
			test.ssh = "已识别 SSH 服务（未验证登录凭据）"
		}
	}
}

func (w *workspace) hostTestView(c *ui.Context, d *hostEditor, test *hostTestDialog) {
	close := func() { d.closeTest(); w.refresh() }
	zoomDialog(c, &test.zoom, zoomDialogOptions{title: "测试主机连接", width: 520, close: close}, func(_ ui.Element) {
		ui.Row(c).Padding(16, 24).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "测试主机连接").Role(ui.RoleHeading).FontSize(18).FontWeight(600)
			ui.Spacer(c)
			ui.Text(c, test.summary()).TextColor(c.Theme().TextMuted)
		})
		ui.Divider(c)
		ui.Column(c).Gap(12).Padding(20, 24).Children(func() {
			testStep(c, "TCP 握手", test.tcp, test.tcpState)
			testStep(c, "SSH 配置与认证", test.ssh, test.sshState)
			if test.detail != "" {
				ui.Text(c, test.detail)
			}
		})
		ui.Divider(c)
		ui.Row(c).Padding(12, 24).Justify(ui.End).Children(func() {
			label := "返回编辑"
			if test.running {
				label = "取消测试"
			}
			ui.Button(c, label).OnClick(close)
		})
	})
}
