package config

import "fmt"

const (
	MinScreenshotScalePercent = 10
	MaxScreenshotScalePercent = 100
	MaxScreenshotCornerRadius = 256
)

// ScreenshotOutput affects only the PNG produced by copy and save. Radius is
// measured in pixels of the final (scaled) image.
type ScreenshotOutput struct {
	ScalePercent int `json:"scale_percent"`
	CornerRadius int `json:"corner_radius"`
}

func DefaultScreenshotOutput() ScreenshotOutput {
	return ScreenshotOutput{ScalePercent: MaxScreenshotScalePercent}
}

func (s ScreenshotOutput) Validate() error {
	if s.ScalePercent < MinScreenshotScalePercent || s.ScalePercent > MaxScreenshotScalePercent {
		return fmt.Errorf("截图输出比例须为 %d%%–%d%%", MinScreenshotScalePercent, MaxScreenshotScalePercent)
	}
	if s.CornerRadius < 0 || s.CornerRadius > MaxScreenshotCornerRadius {
		return fmt.Errorf("截图圆角半径须为 0–%d 像素", MaxScreenshotCornerRadius)
	}
	return nil
}
