package main

import (
	"context"
	"testing"
	"time"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/workspace"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestAppearanceFollowsSystem(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless system appearance simulation")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.StartApp(t, application, nsgotest.Environment(env), nsgotest.Size(1200, 760))
	bg := func() core.Color { return app.Find("id:workspace").Style.Background }
	before := bg()
	if before != core.RGB(0xF4F4F6) || app.Find("id:session-strip").Style.Background != core.RGB(0xFFFFFF) {
		t.Fatal("workspace and header must start light on a light system")
	}
	env.Dark = true
	app.SetEnvironment(env)
	if bg() != core.RGB(0x1A1A1E) {
		t.Fatal("workspace did not adopt dark system appearance")
	}
	env.Dark = false
	app.SetEnvironment(env)
	if bg() != before {
		t.Fatal("light system appearance changed the workspace")
	}
}

func TestWorkspace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	origTest := workspace.TestConnection
	workspace.TestConnection = func(_ context.Context, _ config.Profile, _ auth.PasswordResolver, onTCP func(string)) (auth.ConnectionTestResult, error) {
		onTCP("127.0.0.1:22")
		return auth.ConnectionTestResult{TCPReachable: true, SSHIdentified: true}, nil
	}
	t.Cleanup(func() { workspace.TestConnection = origTest })
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 760))
	app.Find("role:tab Local Shell")
	app.Screenshot("workspace.png")
	if app.Exists("id:sidebar") || !app.Exists("id:workspace-header") {
		t.Fatal("workspace must use the custom header, without a sidebar")
	}
	assertHostDialog := func(label string) {
		t.Helper()
		app.Advance(300 * time.Millisecond) // Measure the settled surface, not its trigger-sized opening frame.
		dialog := app.Find("id:host-editor-dialog")
		if dialog.Props.Role != core.RoleDialog || dialog.Props.Label != label {
			t.Fatalf("expected a named host dialog %q, got %q with role %v", label, dialog.Props.Label, dialog.Props.Role)
		}
		frame := dialog.WindowFrame()
		window := app.Find("id:workspace").WindowFrame()
		dx := frame.Origin.X - window.Origin.X - (window.Size.Width-frame.Size.Width)/2
		dy := frame.Origin.Y - window.Origin.Y - (window.Size.Height-frame.Size.Height)/2
		if dx < -2 || dx > 2 || dy < -2 || dy > 2 || frame.Size.Height >= window.Size.Height || frame.Size.Width <= 0 {
			t.Fatalf("expected a centered host dialog in %v, got %v", window, frame)
		}
	}
	app.Press("role:button 主机")
	app.Find("role:button 新建主机")
	if nsgotest.Target() == "" {
		app.Focus("id:add-host")
		app.Key("space")
	} else {
		app.Press("id:add-host")
	}
	assertHostDialog("新建 SSH 连接")
	app.Find("id:hosts-page")
	app.Press("id:协议")
	app.Press("role:option SSH")
	app.Press("id:认证方式")
	app.Press("role:option SSH 密钥")
	app.Find("id:私钥路径")
	app.Press("id:认证方式")
	app.Press("role:option 交互式")
	app.Screenshot("host-editor.png")
	app.Press("id:color-标签颜色")
	app.Find("id:picker-标签颜色")
	app.Key("escape")
	assertHostDialog("新建 SSH 连接") // Escape dismisses the color picker first.
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must be disabled before connection test succeeds")
	}
	app.Press("id:test-host")
	app.Find("text:请输入有效的主机名或 IP 地址")
	app.Press("role:button 返回编辑")
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must remain disabled when connection test fails")
	}
	app.Type("id:主机或 IP 地址", "localhost")
	app.Press("id:test-host")
	app.WaitFor("text:连接测试成功", 2*time.Second)
	app.Press("role:button 返回编辑")
	if app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must be enabled after connection test succeeds")
	}
	app.Press("id:save-host")
	app.Find("text:请输入有效的连接名称")
	assertHostDialog("新建 SSH 连接")
	app.Type("id:连接名称", "测试主机")
	app.Press("id:save-host")
	app.WaitForGone("id:host-editor-dialog", 2*time.Second)
	app.Find("text:已保存连接")
	app.Find("id:host-card-0")
	app.Find("text:测试主机")
	app.Find("text:localhost:22")
	app.Find("role:button 连接 测试主机")
	app.Screenshot("host-cards.png")
	app.Press("role:button 编辑主机 测试主机")
	assertHostDialog("编辑 SSH 连接")
	app.Type("id:用户名（可留空）", "discarded")
	app.Key("escape")
	app.WaitForGone("id:host-editor-dialog", 2*time.Second)
	if app.Exists("text:discarded@localhost:22") {
		t.Fatal("Escape should discard an unsaved edit and close the dialog")
	}
	app.Press("id:edit-host-0")
	app.Type("id:用户名（可留空）", "discarded")
	app.Press("role:button 取消")
	app.WaitForGone("id:host-editor-dialog", 2*time.Second)
	if app.Exists("text:discarded@localhost:22") {
		t.Fatal("Cancel should discard an unsaved edit and close the dialog")
	}
	app.Press("id:edit-host-0")
	app.Type("id:用户名（可留空）", "saved")
	app.Press("id:test-host")
	app.WaitFor("text:连接测试成功", 2*time.Second)
	app.Press("role:button 返回编辑")
	app.Press("id:save-host")
	app.Find("text:saved@localhost:22")
	app.Press("id:shell-home")
	app.Press("role:button 设置")
	app.Find("role:button 检查更新")
	if app.Exists("id:session-strip") || len(app.Surfaces()) != 1 {
		t.Fatal("settings must be a page of the main window, without shell tabs")
	}
	app.Screenshot("settings.png")
	app.Press("role:tab 终端行为")
	app.Find("id:local-shell-picker")
	app.Press("role:tab 通用")
	app.Find("id:theme-picker")
	app.Press("id:shell-home") // The session kept running behind the page.
	app.Find("role:button 关闭会话 Local Shell")
	app.Press("id:session-close-1")
	app.Find("text:没有打开的会话")
}

func TestSessionTabs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(720, 440))
	assertSelected := func(id string) {
		t.Helper()
		tab := app.Find(id)
		if !tab.Props.Selected {
			t.Fatalf("expected %s to be selected", id)
		}
		frame, viewport := tab.WindowFrame(), app.Find("id:session-scroll").WindowFrame()
		if frame.Origin.X < viewport.Origin.X || frame.Origin.X+frame.Size.Width > viewport.Origin.X+viewport.Size.Width {
			t.Fatalf("selected tab %s is clipped: tab %v, viewport %v", id, frame, viewport)
		}
	}
	assertSelected("id:session-tab-1")
	for range 5 {
		app.Press("id:new-session")
	}
	assertSelected("id:session-tab-6")
	app.Find("role:button 显示所有会话")
	app.Screenshot("session-tabs-overflow.png")
	app.Press("id:session-overflow")
	app.Press("id:session-menu-1")
	assertSelected("id:session-tab-1")
	if app.Exists("id:session-close-2") {
		t.Fatal("inactive tab has a close button")
	}
	app.RightClick("id:session-tab-2")
	app.Press(`role:menuitem "关闭"`) // Closing a background tab leaves the active tab alone.
	assertSelected("id:session-tab-1")
	app.Press("id:session-close-1")
	assertSelected("id:session-tab-3")
	app.Press("id:session-tab-4")
	assertSelected("id:session-tab-4")
	app.Press("id:hosts")
	if app.Exists("id:session-strip") {
		t.Fatal("hosts page must not show shell tabs")
	}
	app.Press("id:shell-home")
	assertSelected("id:session-tab-4")
	app.Press("id:session-close-4")
	if app.Exists("id:session-overflow") {
		t.Fatal("overflow control should disappear when the remaining tabs fit")
	}
	app.Press("id:session-tab-5")
	assertSelected("id:session-tab-5")
	app.Press("id:session-close-5")
	assertSelected("id:session-tab-6")
	app.Press("id:session-close-6")
	assertSelected("id:session-tab-3")
	app.Press("id:session-close-3")
	app.Find("text:没有打开的会话")
	app.Press("role:button 打开Local Shell")
	assertSelected("id:session-tab-7")
}
