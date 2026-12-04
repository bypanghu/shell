package workspace

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// MyGo's page permission API is for web content and does not cover macOS
// desktop recording. Ask CoreGraphics for the workspace process's permission.
var loadScreenshotPermission = sync.OnceValues(func() (func() bool, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	preflight, err := purego.Dlsym(lib, "CGPreflightScreenCaptureAccess")
	if err != nil {
		_ = purego.Dlclose(lib)
		return nil, err
	}
	request, err := purego.Dlsym(lib, "CGRequestScreenCaptureAccess")
	if err != nil {
		_ = purego.Dlclose(lib)
		return nil, err
	}
	var check, ask func() bool
	purego.RegisterFunc(&check, preflight)
	purego.RegisterFunc(&ask, request)
	return func() bool { return check() || ask() }, nil
})

func requestScreenshotPermission() error {
	allowed, err := loadScreenshotPermission()
	if err != nil {
		return fmt.Errorf("无法检查屏幕录制权限：%w", err)
	}
	if !allowed() {
		return errors.New("请在「系统设置 → 隐私与安全性 → 屏幕录制」允许 Shell 截图，再重新打开应用。")
	}
	return nil
}
