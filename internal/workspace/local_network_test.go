package workspace

import (
	"strings"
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
			state.pending = core.NewSignal(cx, -1)
			w.notice = core.NewSignal(cx, "")
			return core.View{}
		})
		app.PermissionAnswers[core.PermissionLocalNetwork] = tc.answer
		calls := 0
		app.Post(func() { w.withHostPermission(cx, &state, 0, tc.host, func() { calls++ }) })
		app.Settle()
		if (calls == 1) != tc.connect || state.pending.GetUntracked() != -1 {
			t.Fatalf("%s/%v: calls=%d pending=%d", tc.host, tc.answer, calls, state.pending.GetUntracked())
		}
		if !tc.connect && w.notice.GetUntracked() == "" {
			t.Fatal("missing permission notice")
		}
		if !tc.connect && tc.answer == core.PermissionDenied && !strings.Contains(w.notice.GetUntracked(), "系统设置") {
			t.Fatal("missing recovery instructions")
		}
	}
}
