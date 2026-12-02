package workspace

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLocalNetworkHost(t *testing.T) {
	for host, want := range map[string]bool{"192.168.1.2": true, "172.16.1.3": true, "169.254.1.8": true, "fd00::1": true, "fe80::1%en0": true, "::ffff:10.0.0.1": true, "nas.LOCAL.": true, "nas": true, "router.home.arpa": true, "127.0.0.1": false, "::1": false, "localhost": false, "example.com": false, "8.8.8.8": false, "172.32.0.1": false} {
		if got := localNetworkHost(host); got != want {
			t.Errorf("localNetworkHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestLocalNetworkPermissionGate(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("simulates OS privacy decisions without changing system settings")
	}
	for _, tc := range []struct {
		host    string
		answer  core.PermissionStatus
		connect bool
	}{{"nas.local", core.PermissionDenied, false}, {"10.0.0.1", core.PermissionGranted, true}, {"10.0.0.1", core.PermissionUnknown, false}, {"8.8.8.8", core.PermissionDenied, true}} {
		var cx *core.Scope
		var state profileConnect
		var w workspace
		app := nsgotest.Start(t, func(scope *core.Scope) core.Node {
			cx = scope
			state = *newProfileConnect(cx)
			w.messages = newMessageCenter(cx)
			return core.View{Children: []core.Node{w.messages.node()}}
		})
		app.PermissionAnswers[core.PermissionLocalNetwork] = tc.answer
		calls := 0
		app.Post(func() { w.withHostPermission(cx, &state, 0, tc.host, func() { calls++ }) })
		app.Settle()
		if (calls == 1) != tc.connect || state.pending.GetUntracked() != -1 {
			t.Fatalf("%s/%v: calls=%d pending=%d", tc.host, tc.answer, calls, state.pending.GetUntracked())
		}
		if !tc.connect {
			app.Find("id:" + connectMessage)
			if tc.answer == core.PermissionDenied {
				app.Find("text:本地网络访问已关闭。请在 macOS「系统设置 → 隐私与安全性 → 本地网络」中允许本应用，然后重试。")
			}
		} else if app.Exists("id:" + connectMessage) {
			t.Fatal("permission warning shown for allowed connection")
		}
	}
}
