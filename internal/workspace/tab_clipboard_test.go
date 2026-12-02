package workspace

import (
	"slices"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTabCopiesOriginalHost(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses the headless clipboard")
	}
	p := config.Profile{Label: "demo", Host: "2001:db8::5", User: "tester", Port: 2222}
	s := &session{name: p.Label, source: sshSource(p, false)}
	p.Host = "other.invalid" // A saved profile may change while the tab is running.
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w := &workspace{cx: cx, settings: config.Settings{Profiles: []config.Profile{p}}, notice: core.NewSignal(cx, "")}
		w.sessions = core.NewSignalFunc(cx, []*session{s}, slices.Equal[[]*session])
		return core.Group{w.tabContextMenu(cx, s, core.Text{Content: "demo"}, core.NewSignal(cx, (*session)(nil))), core.Text{ContentFunc: w.notice.Get}}
	})
	app.RightClick("text:demo")
	app.Press("role:menuitem 复制 IP")
	if app.Clipboard != "2001:db8::5" {
		t.Fatalf("copied %q, want only the original IPv6 address", app.Clipboard)
	}
	app.RightClick("text:demo")
	app.Press("role:menuitem 复制一个")
	app.Find("text:原 SSH 配置已删除或更改，请从主机列表重新连接。")
}
