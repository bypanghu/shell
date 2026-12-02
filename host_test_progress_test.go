package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/workspace"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHostConnectionProgressAndCancel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	orig := workspace.TestConnection
	t.Cleanup(func() { workspace.TestConnection = orig })
	cancelled := make(chan struct{})
	workspace.TestConnection = func(ctx context.Context, _ config.Profile, _ auth.PasswordResolver, onTCP func(string)) (auth.ConnectionTestResult, error) {
		onTCP("127.0.0.1:22")
		<-ctx.Done()
		close(cancelled)
		return auth.ConnectionTestResult{TCPReachable: true}, ctx.Err()
	}
	app := nsgotest.StartApp(t, application, nsgotest.Size(1100, 680))
	app.Press("id:hosts")
	app.Press("id:add-host")
	app.Type("id:主机或 IP 地址", "localhost")
	app.Press("id:test-host")
	app.Find("id:host-test-dialog")
	app.WaitFor("text:已连接 · 127.0.0.1:22", 2*time.Second)
	app.Find("text:正在检查…")
	app.Press("role:button 取消测试")
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("dismissing the modal did not cancel the test")
	}
	if app.Exists("id:host-test-dialog") || app.Exists("id:host-editor-message") || !app.Find("id:save-host").Props.Disabled {
		t.Fatal("cancelled test should return to the unverified draft without inline results")
	}
	workspace.TestConnection = func(context.Context, config.Profile, auth.PasswordResolver, func(string)) (auth.ConnectionTestResult, error) {
		return auth.ConnectionTestResult{}, errors.New("目标端口拒绝连接")
	}
	app.Press("id:test-host")
	app.WaitFor("text:目标端口拒绝连接", 2*time.Second)
	app.Find("text:未连接")
	app.Find("text:未执行")
	app.Press("role:button 返回编辑")
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("TCP failure must not allow save")
	}
}
