//go:build darwin && !ios

package auth

import (
	"fmt"
	"sync"
	"unsafe"

	"cyros.com/shell/internal/config"
	"github.com/ebitengine/purego"
)

const Available = true

const service = "dev.cyros.shell.ssh-password"
const itemNotFound = -25300

var keychain = sync.OnceValue(func() *keychainAPI {
	const flags = purego.RTLD_NOW | purego.RTLD_LOCAL
	sec, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", flags)
	if err != nil {
		return nil
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", flags)
	if err != nil {
		purego.Dlclose(sec)
		return nil
	}
	api := new(keychainAPI)
	for _, binding := range []struct {
		handle uintptr
		name   string
		fn     any
	}{
		{sec, "SecKeychainAddGenericPassword", &api.add},
		{sec, "SecKeychainFindGenericPassword", &api.find},
		{sec, "SecKeychainItemFreeContent", &api.free},
		{sec, "SecKeychainItemDelete", &api.remove},
		{cf, "CFRelease", &api.release},
	} {
		sym, err := purego.Dlsym(binding.handle, binding.name)
		if err != nil {
			purego.Dlclose(cf)
			purego.Dlclose(sec)
			return nil
		}
		purego.RegisterFunc(binding.fn, sym)
	}
	return api
})

type keychainAPI struct {
	add     func(uintptr, uint32, string, uint32, string, uint32, *byte, *uintptr) int32
	find    func(uintptr, uint32, string, uint32, string, *uint32, *unsafe.Pointer, *uintptr) int32
	free    func(uintptr, unsafe.Pointer) int32
	remove  func(uintptr) int32
	release func(uintptr)
}

// StorePassword inserts an item without updating or replacing existing items.
// Password bytes are passed directly to Security.framework, not a subprocess.
func StorePassword(p config.Profile, password []byte) error {
	if len(password) == 0 || len(password) > maxPasswordBytes {
		return errPasswordLength
	}
	api := keychain()
	if api == nil {
		return ErrUnavailable
	}
	name := account(p)
	return keychainError(api.add(0, uint32(len(service)), service, uint32(len(name)), name, uint32(len(password)), &password[0], nil))
}

// ReadPassword returns an owned slice. The caller should clear it when done.
func ReadPassword(p config.Profile) ([]byte, error) {
	api := keychain()
	if api == nil {
		return nil, ErrUnavailable
	}
	var size uint32
	var data unsafe.Pointer
	name := account(p)
	if err := keychainError(api.find(0, uint32(len(service)), service, uint32(len(name)), name, &size, &data, nil)); err != nil {
		return nil, err
	}
	defer api.free(0, data)
	if data == nil || size == 0 || size > 4096 {
		return nil, ErrMissing
	}
	raw := unsafe.Slice((*byte)(data), int(size))
	password := append([]byte(nil), raw...)
	clear(raw)
	return password, nil
}

func DeletePassword(p config.Profile) error {
	api := keychain()
	if api == nil {
		return ErrUnavailable
	}
	var item uintptr
	name := account(p)
	code := api.find(0, uint32(len(service)), service, uint32(len(name)), name, nil, nil, &item)
	if code == itemNotFound {
		return nil
	}
	if err := keychainError(code); err != nil {
		return err
	}
	defer api.release(item)
	code = api.remove(item)
	if code == itemNotFound {
		return nil
	}
	return keychainError(code)
}

func keychainError(code int32) error {
	switch code {
	case 0:
		return nil
	case itemNotFound:
		return ErrMissing
	case -25293, -25308, -128:
		return fmt.Errorf("无法访问钥匙串，请解锁并允许访问（%d）", code)
	default:
		return fmt.Errorf("钥匙串操作失败（%d）", code)
	}
}
