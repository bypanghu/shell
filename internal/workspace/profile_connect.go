package workspace

import (
	"context"
	"errors"
	"net"
	"strconv"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

type profileConnect struct {
	pending   *core.Signal[int]
	unknown   *core.Signal[int]
	unlocking *core.Signal[bool]
	cancel    context.CancelFunc
}

func profileAddress(p config.Profile) string {
	endpoint := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	if p.User != "" {
		return p.User + "@" + endpoint
	}
	return endpoint
}

func (w *workspace) connectProfile(cx *core.Scope, state *profileConnect, index int, p config.Profile) {
	if state.pending.GetUntracked() >= 0 {
		return
	}
	method := p.AuthMethod()
	if method != config.AuthPassword && method != config.AuthConfigPassword {
		w.openProfileCommand(p)
		return
	}
	w.notice.Set("")
	state.unknown.Set(-1)
	state.pending.Set(index)
	ctx, cancel := context.WithCancel(cx.Context())
	state.cancel = cancel
	var passphrase []byte
	finish := func(conn *auth.Conn, err error) {
		defer cancel()
		state.unlocking.Set(false)
		state.pending.Set(-1)
		if ctx.Err() != nil {
			if conn != nil {
				_ = conn.Close()
			}
			return
		}
		if err != nil {
			switch {
			case errors.Is(err, auth.ErrUnknownHost):
				state.unknown.Set(index)
				w.notice.Set(err.Error())
			case errors.Is(err, context.DeadlineExceeded):
				w.notice.Set("连接 SSH 服务器超时")
			case errors.Is(err, config.ErrPasswordUnlock):
				w.notice.Set("无法解锁 SSH 密码。请重新连接并核对口令，或编辑主机并重新输入 SSH 密码来设置新口令。")
			default:
				w.notice.Set(err.Error())
			}
			return
		}
		if conn != nil {
			w.open(p.Label, terminal.Options{Conn: conn})
		}
	}
	dial := func(resolve auth.PasswordResolver) {
		go func() {
			// OpenPassword invokes resolve only after verifying the host key.
			conn, err := auth.OpenPassword(ctx, p, resolve)
			clear(passphrase)
			var release func() bool
			if conn != nil {
				// A successful result must not outlive an abandoned UI scope.
				release = context.AfterFunc(ctx, func() { _ = conn.Close() })
			}
			cx.Post(func() {
				if release != nil && !release() {
					conn = nil
				}
				finish(conn, err)
			})
		}()
	}
	if method == config.AuthPassword {
		dial(auth.ReadPassword)
		return
	}
	state.unlocking.Set(true)
	prompt := func(done func([]byte, error)) error {
		return auth.PromptPassphrase(profileAddress(p), done)
	}
	err := postSecret(cx, prompt, func(secret []byte, err error) {
		if ctx.Err() != nil || err != nil || len(secret) == 0 {
			clear(secret)
			finish(nil, err)
			return
		}
		state.unlocking.Set(false)
		passphrase = secret
		dial(auth.ConfigPasswordResolver(passphrase))
	})
	if err != nil {
		finish(nil, err)
	}
}
