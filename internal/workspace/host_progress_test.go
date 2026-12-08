package workspace

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestOpenSSHProgress(t *testing.T) {
	prefs := defaultTerminalSettings()
	s, _ := testTerminal(t, terminalPreferencesOf(prefs))
	s.showSSHProgress = true
	w := &workspace{settings: prefs, sessions: []*session{s}, active: s}
	app := ui.NewTester(w.terminalPage, 640, 400)
	s.term.Feed([]byte("debug1: Connection established.\r\nPassword: "))
	app.Frame()
	if _, ok := app.Find("SSH 连接进行中"); !ok {
		t.Fatal("TCP connection or password prompt should not dismiss SSH progress")
	}
	s.term.Feed([]byte("\r\ndebug1: Entering interactive session.\r\n"))
	app.Frame()
	if s.showSSHProgress {
		t.Fatal("OpenSSH session startup did not dismiss progress")
	}
}

func TestSSHConnectionProgress(t *testing.T) {
	var w workspace
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &hostAttempt{cancel: cancel, started: time.Now(), address: "user@example.test:22"}
	w.profilesUI.attempt = a
	a.record("正在连接 TCP")
	app := ui.NewTester(func(c *ui.Context) {
		if current := w.profilesUI.attempt; current != nil {
			w.hostProgressView(c, current)
		}
	}, 720, 520)
	app.Advance(time.Second)
	for _, text := range []string{"连接进行中", a.address, a.lines[0], "取消连接"} {
		if _, ok := app.Find(text); !ok {
			t.Fatalf("missing progress detail %q", text)
		}
	}
	w.failHostAttempt(a, "无法连接到 SSH 服务器")
	app.Frame()
	if _, ok := app.Find("连接进行中"); ok {
		t.Fatal("spinner still present after failure")
	}
	for _, line := range a.lines {
		if _, ok := app.Find(line); !ok {
			t.Fatalf("missing retained detail %q", line)
		}
	}
	if err := app.Click("关闭"); err != nil || w.profilesUI.attempt != nil {
		t.Fatalf("failed to dismiss connection details: %v", err)
	}
	if ctx.Err() == nil {
		t.Fatal("connection attempt not released")
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	w.profilesUI.attempt = &hostAttempt{started: time.Now(), cancel: cancel}
	app.Frame()
	app.Advance(time.Second)
	if err := app.Click("取消连接"); err != nil || w.profilesUI.attempt != nil || ctx.Err() == nil {
		t.Fatalf("cancel did not stop the current connection: %v", err)
	}
}
