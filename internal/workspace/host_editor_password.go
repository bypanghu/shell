package workspace

import (
	"errors"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	encryptedPasswordRequired = "请输入 SSH 密码"
	encryptedEndpointChanged  = "主机、端口或用户名已更改，请重新输入 SSH 密码"
)

func hostPasswordInput(cx *core.Scope, label, placeholder string, value func() string, onChange, onKeyPress func(string)) core.Node {
	return hostInputStyle(cx, core.Input{
		Label:       label,
		TestID:      label,
		Placeholder: placeholder,
		Masked:      true,
		Value:       value,
		OnChange:    onChange,
		OnKeyPress:  onKeyPress,
	})
}

func sealEncryptedPassword(edited, original config.Profile, password string, unlockKey []byte) (*config.EncryptedPassword, error) {
	saved := original.AuthMethod() == config.AuthConfigPassword && original.EncryptedPassword != nil
	sameEndpoint := edited.SameEndpoint(original)
	if saved && sameEndpoint && len(password) == 0 {
		return original.EncryptedPassword, nil
	}
	if len(password) == 0 {
		if saved && !sameEndpoint {
			return nil, errors.New(encryptedEndpointChanged)
		}
		return nil, errors.New(encryptedPasswordRequired)
	}
	return config.EncryptPassword(edited, []byte(password), unlockKey)
}
