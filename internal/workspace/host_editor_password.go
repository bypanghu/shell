package workspace

import (
	"context"
	"errors"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

type securePrompt func(func([]byte, error)) error

// postSecret transfers the prompt's owned bytes to the UI scope, or wipes
// them if the scope goes away before that transfer. Keep plaintext outside
// NSGo inputs and signals: its development recordings can capture edits.
func postSecret(cx *core.Scope, prompt securePrompt, done func([]byte, error)) error {
	lifetime := cx.Context()
	return prompt(func(secret []byte, err error) {
		release := context.AfterFunc(lifetime, func() { clear(secret) })
		cx.Post(func() {
			if !release() {
				return
			}
			if lifetime.Err() != nil || err != nil {
				clear(secret)
				secret = nil
			}
			if lifetime.Err() == nil {
				done(secret, err)
			}
		})
	})
}

type hostSecret struct {
	cx         *core.Scope
	value      []byte
	ready      *core.Signal[bool]
	generation uint64
}

func newHostSecret(cx *core.Scope) *hostSecret {
	s := &hostSecret{cx: cx, ready: core.NewSignal(cx, false)}
	cx.Cleanup(func() { clear(s.value); s.value = nil })
	return s
}

func (s *hostSecret) reset() {
	s.generation++
	clear(s.value)
	s.value = nil
	s.ready.Set(false)
}

func (s *hostSecret) control(label string, prompt securePrompt, report func(string)) core.Node {
	return hostRow(button(label, func() {
		generation := s.generation
		err := postSecret(s.cx, prompt, func(secret []byte, err error) {
			if s.generation != generation {
				clear(secret)
				return
			}
			if err != nil {
				report(err.Error())
			} else if secret != nil {
				s.reset()
				s.value = secret
				s.ready.Set(true)
				report("")
			}
		})
		if err != nil {
			report(err.Error())
		}
	}), core.Show{When: s.ready.Get, Then: func(*core.Scope) core.Node { return hint("已输入，尚未保存") }})
}

const (
	encryptedPasswordRequired = "请输入 SSH 密码和单独的解锁口令"
	encryptedEndpointChanged  = "主机、端口或用户名已更改，请为此连接重新输入 SSH 密码和解锁口令"
	encryptedPasswordKeep     = "不输入新凭据将保留已加密的密码；更改主机、端口或用户名后须重新输入。"
)

type encryptedPasswordDraft struct {
	password, passphrase *hostSecret
	sameEndpoint         *core.Signal[bool]
}

func newEncryptedPasswordDraft(cx *core.Scope) *encryptedPasswordDraft {
	return &encryptedPasswordDraft{newHostSecret(cx), newHostSecret(cx), core.NewSignal(cx, true)}
}

func (d *encryptedPasswordDraft) reset() {
	d.password.reset()
	d.passphrase.reset()
}

func (d *encryptedPasswordDraft) seal(edited, original config.Profile) (*config.EncryptedPassword, error) {
	saved := original.AuthMethod() == config.AuthConfigPassword && original.EncryptedPassword != nil
	sameEndpoint := edited.SameEndpoint(original)
	password, passphrase := d.password.value, d.passphrase.value
	if saved && sameEndpoint && len(password) == 0 && len(passphrase) == 0 {
		return original.EncryptedPassword, nil
	}
	if len(password) == 0 || len(passphrase) == 0 {
		if saved && !sameEndpoint {
			return nil, errors.New(encryptedEndpointChanged)
		}
		return nil, errors.New(encryptedPasswordRequired)
	}
	return config.EncryptPassword(edited, password, passphrase)
}

func (d *encryptedPasswordDraft) fields(original config.Profile, report func(string)) core.Node {
	if !auth.SecurePromptAvailable() {
		return hint("此设备无法安全输入密码或解锁口令，请选择其他认证方式。")
	}
	return core.View{TestID: "encrypted-password-fields", Style: core.Style{Gap: 8}, Children: []core.Node{
		d.password.control("输入 SSH 密码…", auth.PromptConfigPassword, report),
		d.passphrase.control("输入解锁口令…", auth.PromptNewPassphrase, report),
		core.Dynamic(func(*core.Scope) core.Node {
			if original.AuthMethod() != config.AuthConfigPassword || original.EncryptedPassword == nil {
				return hint("需要用户名。SSH 密码加密后保存在配置文件中；每次连接须输入单独的解锁口令，口令不会保存。")
			}
			if !d.sameEndpoint.Get() {
				return hint(encryptedEndpointChanged + "。")
			}
			return hint(encryptedPasswordKeep)
		}),
		hint("忘记解锁口令？请重新输入 SSH 密码并设置新口令。"),
	}}
}
