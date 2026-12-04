//go:build !darwin

package workspace

import (
	"context"
	"errors"
	"image"
)

func captureScreenshotRegion(context.Context, func(func())) (*image.RGBA, error) {
	return nil, errors.New("区域截图仅支持 macOS")
}
