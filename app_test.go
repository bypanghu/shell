package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"testing"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestFollowSystem(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless system appearance simulation")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.StartApp(t, application, nsgotest.Environment(env), nsgotest.Size(1200, 760))
	bg := func() core.Color { return app.Find("id:workspace").Style.Background }
	before := bg()
	if before != core.RGB(0xF5F7F9) || app.Find("id:session-strip").Style.Background != before {
		t.Fatal("light workspace and header must share the fixed neutral color")
	}
	env.Dark = true
	app.SetEnvironment(env)
	if bg() == before {
		t.Fatal("system appearance did not update the workspace")
	}
	env.Dark = false
	app.SetEnvironment(env)
	if bg() != before {
		t.Fatal("did not restore light appearance")
	}
}

func TestWorkspace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 760))
	app.Find("role:tab 1 · 本地 Shell")
	app.Screenshot("workspace.png")
	if app.Find("id:sidebar").Frame.Size.Width >= 60 {
		t.Fatal("sidebar must start and remain collapsed")
	}
	assertHostDialog := func(label string) {
		t.Helper()
		dialog := app.Find("id:host-editor-dialog")
		if dialog.Props.Role != core.RoleDialog || dialog.Props.Label != label {
			t.Fatalf("expected a named host dialog %q, got %q with role %v", label, dialog.Props.Label, dialog.Props.Role)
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
	assertHostDialog("新建主机")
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
	assertHostDialog("新建主机") // Escape dismisses the color picker first.
	app.Press("role:button 保存主机")
	app.Find("text:请输入有效的连接名称")
	assertHostDialog("新建主机")
	app.Type("id:连接名称", "测试主机")
	app.Type("id:主机或 IP 地址", "localhost")
	app.Press("role:button 保存主机")
	if app.Exists("id:host-editor-dialog") {
		t.Fatal("saving a valid host should close the dialog")
	}
	app.Find("id:host-card-0")
	app.Find("text:测试主机")
	app.Find("text:localhost:22")
	app.Find("role:button 连接 测试主机")
	app.Screenshot("host-cards.png")
	app.Press("role:button 编辑主机 测试主机")
	assertHostDialog("编辑主机")
	app.Type("id:用户名（可留空）", "discarded")
	app.Key("escape")
	if app.Exists("id:host-editor-dialog") || app.Exists("text:discarded@localhost:22") {
		t.Fatal("Escape should discard an unsaved edit and close the dialog")
	}
	app.Press("id:edit-host-0")
	app.Type("id:用户名（可留空）", "discarded")
	app.Press("role:button 取消")
	if app.Exists("id:host-editor-dialog") || app.Exists("text:discarded@localhost:22") {
		t.Fatal("Cancel should discard an unsaved edit and close the dialog")
	}
	app.Press("id:edit-host-0")
	app.Type("id:用户名（可留空）", "saved")
	app.Press("role:button 保存主机")
	app.Find("text:saved@localhost:22")
	app.Press("id:shell-home")
	app.Press("role:button 设置")
	prefs := app.Surface("title:设置")
	prefs.Find("role:button 检查更新")
	prefs.Press("id:theme-picker")
	prefs.Press("text:深色")
	prefs.Press("role:button 取消保存")
	prefs.Find("text:跟随系统")
	prefs.Press("id:theme-picker")
	prefs.Press("text:深色")
	prefs.Press("role:button 保存并应用")
	prefs.Find("role:button 保存")
	prefs.Screenshot("settings-dark.png")
	prefs.Press("id:theme-picker")
	prefs.Press("text:浅色")
	prefs.Press("id:font-picker")
	prefs.Press("role:option Menlo")
	prefs.Press("role:button 保存并应用")
	prefs.Screenshot("settings-light.png")
	app.Find("role:button 关闭会话 1 · 本地 Shell")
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
	app.Press("id:session-close-2") // Closing a background tab leaves the active tab alone.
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
	app.Press("role:button 打开本地 Shell")
	assertSelected("id:session-tab-7")
}
