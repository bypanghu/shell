package workspace

import (
	"context"
	"testing"
)

func TestLocalNetworkHost(t *testing.T) {
	for host, want := range map[string]bool{"192.168.1.2": true, "172.16.1.3": true, "169.254.1.8": true, "fd00::1": true, "fe80::1%en0": true, "::ffff:10.0.0.1": true, "nas.LOCAL.": true, "nas": true, "router.home.arpa": true, "127.0.0.1": false, "::1": false, "localhost": false, "example.com": false, "8.8.8.8": false, "172.32.0.1": false} {
		if got := localNetworkHost(host); got != want {
			t.Errorf("localNetworkHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestLocalNetworkPermissionGate(t *testing.T) {
	old := requestLocalNetwork
	t.Cleanup(func() { requestLocalNetwork = old })
	for _, tc := range []struct {
		host   string
		answer localNetworkStatus
		allow  bool
		probe  bool
	}{{"nas.local", localNetworkDenied, false, true}, {"10.0.0.1", localNetworkAllowed, true, true}, {"10.0.0.1", localNetworkUnknown, false, true}, {"8.8.8.8", localNetworkDenied, true, false}} {
		called := false
		requestLocalNetwork = func(context.Context) localNetworkStatus { called = true; return tc.answer }
		status := hostPermission(context.Background(), tc.host)
		if (localNetworkNotice(status) == "") != tc.allow || called != tc.probe {
			t.Errorf("%s/%v: permission = %v, probed = %v", tc.host, tc.answer, status, called)
		}
	}
}
