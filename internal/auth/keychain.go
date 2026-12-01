// Package auth provides local SSH password storage access and verified SSH sessions.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"strconv"

	"cyros.com/shell/internal/config"
)

const maxPasswordBytes = config.MaxSSHPasswordBytes

var (
	errPasswordLength          = errors.New("请输入 1–4096 字节的 SSH 密码")
	errSecurePromptUnavailable = errors.New("无法打开安全输入窗口")
	ErrUnavailable             = errors.New("无法使用 macOS 钥匙串")
	ErrMissing                 = errors.New("钥匙串中没有此连接的密码，请在编辑页重新保存")
)

// NewCredentialID is independent of user-controlled connection fields. A new
// password gets a new item, so a settings write can fail without replacing the
// old working password.
func NewCredentialID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

// account binds the random locator to the exact SSH destination and username.
// Changing a profile's endpoint or reusing its locator cannot redirect its
// password to another endpoint.
func account(p config.Profile) string {
	endpoint := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	h := sha256.Sum256([]byte(p.CredentialID + "\x00" + p.User + "\x00" + endpoint))
	return hex.EncodeToString(h[:])
}
