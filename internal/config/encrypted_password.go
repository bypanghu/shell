package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"strconv"

	"golang.org/x/crypto/argon2"
)

const (
	MaxSSHPasswordBytes = 4096
	MaxPassphraseBytes  = 4096

	// Version 1 fixes both the encoding and KDF parameters. Never accept
	// caller-supplied work factors from a settings file.
	passwordVersion = 1
	saltBytes       = 16
	nonceBytes      = 12
	tagBytes        = 16
	argonTime       = 3
	argonMemoryKiB  = 64 * 1024
	argonThreads    = 1
)

var (
	errEncryptedPassword = errors.New("配置文件中的加密 SSH 密码缺失、格式无效或版本不受支持")
	errPassphraseLength  = errors.New("请输入 1–4096 字节的加密口令")
	ErrPasswordUnlock    = errors.New("无法解锁 SSH 密码，请检查加密口令；如果连接信息已更改，请重新保存密码")
)

// EncryptedPassword is a local-settings-only envelope. Treat it as immutable;
// replacing a password installs a new envelope with a fresh salt and nonce.
type EncryptedPassword struct {
	Version    int    `json:"version"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

var passwordEncoding = base64.RawStdEncoding.Strict()

func decodePasswordField(s string, min, max int) ([]byte, error) {
	if len(s) < passwordEncoding.EncodedLen(min) || len(s) > passwordEncoding.EncodedLen(max) {
		return nil, errEncryptedPassword
	}
	b, err := passwordEncoding.DecodeString(s)
	// DecodeString also accepts newlines; require the canonical encoding.
	if err != nil || len(b) < min || len(b) > max || passwordEncoding.EncodeToString(b) != s {
		return nil, errEncryptedPassword
	}
	return b, nil
}

func (e *EncryptedPassword) decode() (salt, nonce, ciphertext []byte, err error) {
	if e == nil || e.Version != passwordVersion {
		return nil, nil, nil, errEncryptedPassword
	}
	if salt, err = decodePasswordField(e.Salt, saltBytes, saltBytes); err != nil {
		return nil, nil, nil, err
	}
	if nonce, err = decodePasswordField(e.Nonce, nonceBytes, nonceBytes); err != nil {
		return nil, nil, nil, err
	}
	if ciphertext, err = decodePasswordField(e.Ciphertext, tagBytes+1, tagBytes+MaxSSHPasswordBytes); err != nil {
		return nil, nil, nil, err
	}
	return salt, nonce, ciphertext, nil
}

func (e *EncryptedPassword) validate() error {
	_, _, _, err := e.decode()
	return err
}

func (p Profile) validateConfigPasswordProfile() error {
	if p.AuthMethod() != AuthConfigPassword || p.IdentityPath != "" || p.CredentialID != "" {
		return errors.New("配置文件加密密码不能与其他认证方式混用")
	}
	if p.User == "" {
		return errors.New("使用配置文件加密密码时必须填写用户名")
	}
	return nil
}

func (p Profile) passwordAAD() []byte {
	// The username cannot contain NUL, and JoinHostPort unambiguously
	// encodes the endpoint (including IPv6). Use exactly the dialed values.
	return []byte("cyros.shell/ssh-config-password/v1\x00" + p.User + "\x00" + net.JoinHostPort(p.Host, strconv.Itoa(p.Port)))
}

func passwordAEAD(passphrase, salt []byte) (cipher.AEAD, error) {
	key := argon2.IDKey(passphrase, salt, argonTime, argonMemoryKiB, argonThreads, 32)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// DeriveAppUnlockKey derives a deterministic 32-byte unlock key for the local
// settings file during app initialization so users do not manage a passphrase.
func DeriveAppUnlockKey(configPath string) []byte {
	sum := sha256.Sum256([]byte("cyros.shell/app-unlock-key/v1\x00" + configPath + "\x00" + strconv.Itoa(os.Getuid())))
	return sum[:]
}

// EncryptPassword seals password to p's SSH destination using passphrase.
// The caller owns both input slices and should clear them after this call.
func EncryptPassword(p Profile, password, passphrase []byte) (*EncryptedPassword, error) {
	if err := p.validateConnection(); err != nil {
		return nil, err
	}
	if err := p.validateConfigPasswordProfile(); err != nil {
		return nil, err
	}
	if len(password) == 0 || len(password) > MaxSSHPasswordBytes {
		return nil, errors.New("请输入 1–4096 字节的 SSH 密码")
	}
	if len(passphrase) == 0 || len(passphrase) > MaxPassphraseBytes {
		return nil, errPassphraseLength
	}
	if subtle.ConstantTimeCompare(password, passphrase) == 1 {
		return nil, errors.New("加密口令不能与 SSH 密码相同")
	}
	var salt [saltBytes]byte
	var nonce [nonceBytes]byte
	rand.Read(salt[:])
	rand.Read(nonce[:])
	aead, err := passwordAEAD(passphrase, salt[:])
	if err != nil {
		return nil, err
	}
	return &EncryptedPassword{
		Version:    passwordVersion,
		Salt:       passwordEncoding.EncodeToString(salt[:]),
		Nonce:      passwordEncoding.EncodeToString(nonce[:]),
		Ciphertext: passwordEncoding.EncodeToString(aead.Seal(nil, nonce[:], password, p.passwordAAD())),
	}, nil
}

// DecryptPassword returns an owned password slice on successful authentication
// of the envelope and its bound destination. The caller should clear the slice
// and passphrase when done. SSH callers should resolve only after verification.
func DecryptPassword(p Profile, passphrase []byte) ([]byte, error) {
	if err := p.validateConnection(); err != nil {
		return nil, err
	}
	if err := p.validateConfigPasswordProfile(); err != nil {
		return nil, err
	}
	if len(passphrase) == 0 || len(passphrase) > MaxPassphraseBytes {
		return nil, errPassphraseLength
	}
	salt, nonce, ciphertext, err := p.EncryptedPassword.decode()
	if err != nil {
		return nil, err
	}
	aead, err := passwordAEAD(passphrase, salt)
	if err != nil {
		return nil, err
	}
	password, err := aead.Open(nil, nonce, ciphertext, p.passwordAAD())
	if err != nil {
		return nil, ErrPasswordUnlock
	}
	return password, nil
}
