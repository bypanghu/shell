package workspace

import (
	"bytes"
	"context"
	"errors"
	"net"
	"slices"
	"strconv"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
)

type hostAttempt struct {
	index      int
	permission bool
	cancel     context.CancelFunc
}

func profileAddress(p config.Profile) string {
	endpoint := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	if p.User != "" {
		return p.User + "@" + endpoint
	}
	return endpoint
}

func (w *workspace) cancelHostAttempt() {
	if a := w.profilesUI.attempt; a != nil {
		a.cancel()
		w.profilesUI.attempt = nil
		w.refresh()
	}
}

func (w *workspace) connectSavedProfile(p config.Profile) {
	w.startSavedProfile(slices.Index(w.settings.Profiles, p), p, false)
}

func (w *workspace) startSavedProfile(index int, p config.Profile, verify bool) {
	s := &w.profilesUI
	if w.closed || s.attempt != nil || s.editor != nil {
		return
	}
	if !verify {
		s.untrusted = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &hostAttempt{index: index, permission: localNetworkHost(p.Host), cancel: cancel}
	s.attempt = a
	start := func() {
		a.permission = false
		if verify {
			w.cancelHostAttempt()
			w.verifyProfile(p)
			return
		}
		var resolve auth.PasswordResolver
		var key []byte
		switch p.AuthMethod() {
		case config.AuthPassword:
			resolve = auth.ReadPassword
		case config.AuthConfigPassword:
			key = bytes.Clone(w.unlockKey)
			resolve = auth.ConfigPasswordResolver(key)
		default:
			w.cancelHostAttempt()
			w.openProfileCommand(p)
			return
		}
		w.refresh()
		go func() {
			// The SSH transport calls the resolver only after verifying known_hosts.
			conn, err := auth.OpenPassword(ctx, p, resolve)
			clear(key)
			// Close a result that the UI never gets to adopt (e.g. on shutdown).
			var release func() bool
			if conn != nil {
				release = context.AfterFunc(ctx, func() { _ = conn.Close() })
			}
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					return
				}
				if release != nil && !release() {
					return
				}
				w.cancelHostAttempt()
				switch {
				case errors.Is(err, auth.ErrUnknownHost):
					s.untrusted = &p
					w.notify("SSH 主机尚未受信任，请使用交互式 SSH 核对指纹。")
				case errors.Is(err, context.DeadlineExceeded):
					w.notify("连接 SSH 服务器超时，请检查地址、端口和网络。")
				case errors.Is(err, config.ErrPasswordUnlock):
					w.notify("无法解锁 SSH 密码，请编辑主机并重新输入 SSH 密码。")
				case err != nil:
					w.notify("无法连接 SSH 服务器：" + err.Error())
				case conn != nil:
					w.openSSHConn(p, conn)
				}
			})
		}()
	}
	if !a.permission {
		start()
		return
	}
	w.refresh()
	hostAsync(ctx, func() func() {
		status := hostPermission(ctx, p.Host)
		return func() {
			if msg := localNetworkNotice(status); msg != "" {
				w.cancelHostAttempt()
				w.notify(msg)
				return
			}
			start()
		}
	})
}
