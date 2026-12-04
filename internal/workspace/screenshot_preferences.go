package workspace

import (
	"fmt"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

// Changes to the recorders only modify the draft. The settings save commits it
// and calls bindScreenshots, leaving the running configuration intact until then.
func (w *workspace) screenshotPreferences(c *ui.Context, draft config.ScreenshotShortcuts, set func(config.ScreenshotShortcuts)) {
	theme := c.Theme()
	prefGroup(c, "截图快捷键", func() {
		ui.Text(c, "快捷键在任何应用中都能触发截图，保存后立即生效，无需重启。").TextColor(theme.TextMuted)
		row := func(id, label, value, saved string, handle screenshotHotKey, assign func(*config.ScreenshotShortcuts, string)) {
			change := func(key string) { next := draft; assign(&next, key); set(next) }
			ui.Row(c).AlignItems(ui.Center).MinHeight(32).Gap(8).Children(func() {
				ui.Text(c, label)
				ui.Spacer(c)
				status, problem := hotKeyStatus(saved, w.shots.hotKeys, handle)
				if value != saved {
					status, problem = "保存后生效", false
				}
				ink := theme.TextMuted
				if problem {
					ink = theme.Danger
				}
				ui.Text(c, status).Key(id + "-status").TextColor(ink)
				b := ui.ButtonBase(c).Key(id).MinWidth(96).Height(32).PaddingX(10).AlignItems(ui.Center).Justify(ui.Center).Radius(appCornerRadius)
				if w.shots.recording == id && !b.Focused() {
					w.stopScreenshotShortcutRecording()
					w.refresh()
				}
				active := w.shots.recording == id
				title := screenshotShortcutLabel(value)
				fill := controlFill(b, theme)
				if active {
					title = "请按下新的快捷键…"
					fill = theme.Surface
					b.Border(1, theme.Focus)
				} else {
					b.Border(1, theme.Border)
				}
				b.Background(fill).Label(label + "快捷键：" + title).Tooltip("按下新的快捷键组合键").Children(func() { ui.Text(c, title) })
				if b.Clicked() {
					b.Focus()
					w.shots.recording = id
					w.bindScreenshots()
					w.refresh()
				}
				b.HandleInput(func(ev ui.InputEvent) bool {
					if w.shots.recording != id || ev.Kind != ui.InputKeyDown {
						return false
					}
					if ev.Repeat {
						return true
					}
					switch ev.Key {
					case ui.KeyEscape:
						w.stopScreenshotShortcutRecording()
					case ui.KeyBackspace, ui.KeyDelete:
						w.stopScreenshotShortcutRecording()
						change("")
					default:
						if chord := screenshotChord(ev); chord != "" {
							w.stopScreenshotShortcutRecording()
							change(chord)
						}
					}
					return true
				})
				ui.Button(c, "停用").Key(id + "-clear").Label("停用" + label + "快捷键").Disabled(value == "").OnClick(func() { w.stopScreenshotShortcutRecording(); change("") })
			})
		}
		row("screenshot-region-key", "区域截图", draft.Region, w.settings.Screenshots.Region, w.shots.hotKeys.region, func(k *config.ScreenshotShortcuts, s string) { k.Region = s })
		row("screenshot-display-key", "全屏截图（主显示器）", draft.Display, w.settings.Screenshots.Display, w.shots.hotKeys.display, func(k *config.ScreenshotShortcuts, s string) { k.Display = s })
		ui.Text(c, "点击快捷键后按下新的组合键，需包含 ⌘、⌃ 或 ⌥；Esc 取消，⌫ 或「停用」关闭该快捷键。").TextColor(theme.TextMuted)
		if err := draft.Validate(); err != nil {
			ui.Text(c, err.Error()).Key("screenshot-shortcut-problem").TextColor(theme.Danger)
		}
	})
}

func screenshotOutputPreferences(c *ui.Context, draft *config.ScreenshotOutput) {
	prefGroup(c, "PNG 输出", func() {
		preferenceHint(c, "复制和保存均使用这些设置，不改变编辑画布。")
		ui.Column(c).Gap(2).Children(func() {
			screenshotOutputSlider(c, "图片压缩比例（宽高）", "%d%%", &draft.ScalePercent, config.MinScreenshotScalePercent, config.MaxScreenshotScalePercent)
			preferenceHint(c, "100% 保留原始尺寸；降低比例会缩小宽高，通常也会减小文件。")
		})
		ui.Column(c).Gap(2).Children(func() {
			screenshotOutputSlider(c, "圆角半径（px）", "%d px", &draft.CornerRadius, 0, config.MaxScreenshotCornerRadius)
			preferenceHint(c, "按输出图像的像素计算。0 为直角；圆角外侧透明。")
		})
	})
}

func screenshotOutputSlider(c *ui.Context, label, format string, value *int, lo, hi int) {
	ui.Row(c).AlignItems(ui.Center).MinHeight(32).Gap(8).Children(func() {
		ui.Text(c, label)
		ui.Spacer(c)
		n := float64(*value)
		if ui.Slider(c.Key(label), &n, float64(lo), float64(hi)).Step(1).Width(144).Label(label).Changed() {
			*value = int(n)
		}
		ui.Column(c).Width(52).AlignItems(ui.End).Children(func() {
			ui.Text(c, fmt.Sprintf(format, *value)).TextColor(c.Theme().TextMuted)
		})
	})
}
