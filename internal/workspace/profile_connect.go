package workspace

import (
	"bytes"
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"time"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
)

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
	a := &hostAttempt{index: index, permission: localNetworkHost(p.Host), cancel: cancel, address: profileAddress(p), started: time.Now()}
	a.record("准备建立 SSH 会话")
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
			conn, err := auth.OpenPasswordWithProgress(ctx, p, resolve, func(message string) {
				mygo.RunOnMain(func() {
					if ctx.Err() == nil && s.attempt == a {
						a.record(message)
						w.refresh()
					}
				})
			})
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
				switch {
				case errors.Is(err, auth.ErrUnknownHost):
					s.untrusted = &p
					w.failHostAttempt(a, "SSH 主机尚未受信任，请使用交互式 SSH 核对指纹。")
				case errors.Is(err, context.DeadlineExceeded):
					w.failHostAttempt(a, "连接 SSH 服务器超时，请检查地址、端口和网络。")
				case errors.Is(err, config.ErrPasswordUnlock):
					w.failHostAttempt(a, "无法解锁 SSH 密码，请编辑主机并重新输入 SSH 密码。")
				case err != nil:
					w.failHostAttempt(a, "无法连接 SSH 服务器："+err.Error())
				case conn != nil:
					w.cancelHostAttempt()
					w.openSSHConn(p, conn)
				}
			})
		}()
	}
	if !a.permission {
		start()
		return
	}
	a.record("正在检查本地网络访问权限…")
	w.refresh()
	hostAsync(ctx, func() func() {
		status := hostPermission(ctx, p.Host)
		return func() {
			if msg := localNetworkNotice(status); msg != "" {
				w.failHostAttempt(a, msg)
				return
			}
			a.record("本地网络权限检查完成")
			start()
		}
	})
}
