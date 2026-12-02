package main

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/workspace"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestEncryptedSSHHostEditor(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	path := preferencesPath(t)
	unlockKey := config.DeriveAppUnlockKey(path)
	p := config.Profile{Label: "加密 SSH", Host: "fixture.invalid", User: "tester", Port: 22, Color: "#69B6AD", Protocol: config.ProtocolSSH, Auth: config.AuthConfigPassword}
	var err error
	p.EncryptedPassword, err = config.EncryptPassword(p, []byte("fixture-password"), unlockKey)
	if err != nil {
		t.Fatal(err)
	}
	s := config.Defaults()
	s.Profiles = []config.Profile{p}
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}

	origTest := workspace.TestConnection
	var failTest bool
	workspace.TestConnection = func(_ context.Context, prof config.Profile, resolve auth.PasswordResolver, onTCP func(string)) (auth.ConnectionTestResult, error) {
		onTCP("127.0.0.1:22")
		r := auth.ConnectionTestResult{TCPReachable: true, SSHIdentified: true}
		if failTest {
			return r, auth.ErrTestAuthentication
		}
		if resolve != nil {
			pw, err := resolve(prof)
			if err != nil {
				return r, err
			}
			clear(pw)
		}
		r.CredentialsVerified = resolve != nil
		return r, nil
	}
	t.Cleanup(func() { workspace.TestConnection = origTest })

	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 760))
	app.Press("role:button 主机")
	app.Find("text:SSH · 密码（加密配置文件）")
	app.Press("id:edit-host-0")
	app.Find("id:encrypted-password-fields")
	app.Find("id:SSH 密码")
	if app.Exists("role:button 输入解锁口令…") {
		t.Fatal("unlock passphrase button must not be shown")
	}
	if app.Exists("text:忘记解锁口令？请重新输入 SSH 密码并设置新口令。") {
		t.Fatal("slogans must be removed from host editor")
	}
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must start disabled until tested")
	}

	readProfile := func() config.Profile { return loadPreferences(t, path).Profiles[0] }
	app.Clear("id:连接名称")
	app.Type("id:连接名称", "新名称")
	app.Press("id:test-host")
	app.WaitFor("text:连接测试成功", 2*time.Second)
	app.Press("role:button 返回编辑")
	if app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must be enabled after successful test")
	}
	app.Press("id:save-host")
	if got := readProfile(); got.Label != "新名称" || !reflect.DeepEqual(got.EncryptedPassword, p.EncryptedPassword) {
		t.Fatal("a metadata-only edit must preserve the original ciphertext")
	}

	for _, field := range []struct{ id, value string }{
		{"id:主机或 IP 地址", "different.invalid"},
		{"id:端口", "2222"},
		{"id:用户名（可留空）", "different"},
	} {
		app.Press("id:edit-host-0")
		app.Clear(field.id)
		app.Type(field.id, field.value)
		app.Press("id:test-host")
		app.Find("id:host-editor-dialog")
		if msg := app.Find("id:host-test-result").Text; msg != "主机、端口或用户名已更改，请重新输入 SSH 密码" {
			t.Fatalf("expected a re-encryption requirement, got %q", msg)
		}
		app.Press("role:button 返回编辑")
		if !app.Find("id:save-host").Props.Disabled {
			t.Fatal("save-host must remain disabled when test fails")
		}
		if got := readProfile(); !got.SameEndpoint(p) || !reflect.DeepEqual(got.EncryptedPassword, p.EncryptedPassword) {
			t.Fatal("an endpoint change without password must not alter saved settings")
		}
		app.Press("role:button 取消")
	}

	// Test failed connection keeps save disabled, and successful test enables save.
	app.Press("id:add-host")
	app.Press("id:认证方式")
	app.Press("role:option 密码（加密配置文件）")
	app.Type("id:连接名称", "新加密主机")
	app.Type("id:主机或 IP 地址", "another.invalid")
	app.Type("id:用户名（可留空）", "tester")
	app.Press("id:test-host")
	app.Find("text:请输入 SSH 密码")
	app.Press("role:button 返回编辑")
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must remain disabled without SSH password")
	}
	app.Type("id:SSH 密码", "my-secret-pw")
	failTest = true
	app.Press("id:test-host")
	app.WaitFor("text:SSH 密码认证未通过", 2*time.Second)
	app.Find("text:已连接 · 127.0.0.1:22")
	app.Find(`text:"未通过"`)
	app.Press("role:button 返回编辑")
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must remain disabled when connection test fails")
	}
	failTest = false
	app.Press("id:test-host")
	app.WaitFor("text:连接测试成功", 2*time.Second)
	app.Press("role:button 返回编辑")
	if app.Find("id:save-host").Props.Disabled {
		t.Fatal("save-host must be enabled after connection test succeeds")
	}
	// Editing password after test must invalidate test and disable save again.
	app.Type("id:SSH 密码", "2")
	if !app.Find("id:save-host").Props.Disabled {
		t.Fatal("editing SSH password must invalidate test and disable save-host")
	}
	app.Press("id:test-host")
	app.WaitFor("text:连接测试成功", 2*time.Second)
	app.Press("role:button 返回编辑")
	app.Press("id:save-host")
	ps := loadPreferences(t, path).Profiles
	if len(ps) != 2 {
		t.Fatalf("expected 2 profiles after saving, got %d", len(ps))
	}
	gotPW, err := config.DecryptPassword(ps[1], unlockKey)
	if err != nil || !bytes.Equal(gotPW, []byte("my-secret-pw2")) {
		t.Fatalf("saved profile did not decrypt with app unlock key: %v", err)
	}

	app.Press("id:edit-host-0")
	app.Press("id:认证方式")
	app.Press("role:option 交互式")
	app.Press("id:test-host")
	app.WaitFor("text:连接测试成功", 2*time.Second)
	app.Press("role:button 返回编辑")
	app.Press("id:save-host")
	if got := readProfile(); got.AuthMethod() != config.AuthInteractive || got.EncryptedPassword != nil || got.CredentialID != "" {
		t.Fatal("switching auth must drop the saved encrypted credential")
	}
}
