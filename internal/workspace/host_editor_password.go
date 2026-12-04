package workspace

import (
	"errors"

	"cyros.com/shell/internal/config"
)

const (
	encryptedPasswordRequired = "请输入 SSH 密码"
	encryptedEndpointChanged  = "主机、端口或用户名已更改，请重新输入 SSH 密码"
)

const hostPasswordNeeded = "请为此主机、端口和用户名输入 SSH 密码"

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
