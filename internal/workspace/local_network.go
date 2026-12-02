package workspace

import (
	"context"
	"net/netip"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// Recognize explicit LAN targets without doing DNS lookups or interpreting a
// user's SSH config. Loopback doesn't need macOS local network permission.
func localNetworkHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return false
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home.arpa")
}

func localNetworkNotice(s core.PermissionStatus) string {
	if s.Allowed() {
		return ""
	}
	if s == core.PermissionDenied {
		return "本地网络访问已关闭。请在 macOS「系统设置 → 隐私与安全性 → 本地网络」中允许本应用，然后重试。"
	}
	return "未取得本地网络权限，请检查系统权限后重试。"
}

func (w *workspace) withHostPermission(cx *core.Scope, state *profileConnect, index int, host string, connect func()) {
	if state.pending.GetUntracked() >= 0 {
		return
	}
	if !localNetworkHost(host) {
		connect()
		return
	}
	ctx, cancel := context.WithCancel(cx.Context())
	state.cancel = func() {
		cancel()
		state.pending.Set(-1)
		state.unlocking.Set(false)
	}
	w.messages.dismiss(connectMessage)
	state.pending.Set(index)
	state.unlocking.Set(true)
	cx.RequestPermission(core.PermissionLocalNetwork, func(status core.PermissionStatus) {
		defer cancel()
		if ctx.Err() != nil {
			return
		}
		state.pending.Set(-1)
		state.unlocking.Set(false)
		if msg := localNetworkNotice(status); msg != "" {
			w.messages.warning(connectMessage, msg)
			return
		}
		connect()
	})
}
