//go:build !darwin

package workspace

import "errors"

func requestScreenshotPermission() error {
	return errors.New("当前系统不支持桌面截图")
}
