//go:build !darwin

package workspace

import (
	"context"
	"errors"
)

func runScreenshotOverlay(context.Context, bool, func(func()), mountShotOverlay) error {
	return errors.New("截图仅支持 macOS")
}
