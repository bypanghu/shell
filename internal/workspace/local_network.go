package workspace

import (
	"context"
	"net/netip"
	"strings"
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

type localNetworkStatus uint8

const (
	localNetworkUnknown localNetworkStatus = iota
	localNetworkAllowed
	localNetworkDenied
)

var requestLocalNetwork = probeLocalNetwork

func localNetworkNotice(s localNetworkStatus) string {
	switch s {
	case localNetworkAllowed:
		return ""
	case localNetworkDenied:
		return "本地网络访问已关闭。请在 macOS「系统设置 → 隐私与安全性 → 本地网络」中允许本应用，然后重试。"
	default:
		return "未取得本地网络权限，请检查系统权限后重试。"
	}
}

func hostPermission(ctx context.Context, host string) localNetworkStatus {
	if !localNetworkHost(host) {
		return localNetworkAllowed
	}
	return requestLocalNetwork(ctx)
}
