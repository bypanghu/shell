package workspace

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/fonts"
	"cyros.com/shell/internal/localshell"
	"github.com/egoist/mygo/ui"
)

const (
	settingsGeneral = iota
	settingsTerminal
	settingsScreenshot
)

// The draft includes only editable preferences. Applying it to the latest
// settings must not overwrite SSH profile edits made since the page opened.
type preferences struct {
	appearance, accent, font, size, localShell              string
	copyOnSelect, rightClickPaste, lineNumbers, cursorBlink bool
	openAtLogin, showMenuBarIcon                            bool
	cursorStyle                                             string
	screenshots                                             config.ScreenshotShortcuts
	screenshotOutput                                        config.ScreenshotOutput
}

type settingsState struct {
	section          int
	saved            preferences
	draft            preferences
	fonts            []string
	shells           []string
	fontError        bool
	update           updateState
	loginUnavailable bool
}

func preferencesFrom(s config.Settings) preferences {
	return preferences{
		appearance: s.Appearance, accent: s.Accent, font: s.Font, size: strconv.Itoa(s.Size), localShell: s.LocalShell,
		showMenuBarIcon: s.ShowMenuBarIcon,
		copyOnSelect:    s.CopyOnSelect, rightClickPaste: s.RightClickPaste, lineNumbers: s.LineNumbers,
		cursorBlink: s.CursorBlink, cursorStyle: s.CursorStyle, screenshots: s.Screenshots, screenshotOutput: s.ScreenshotOutput,
	}
}

func (v preferences) applyTo(s config.Settings) (config.Settings, error) {
	n, err := strconv.Atoi(strings.TrimSpace(v.size))
	if err != nil || n < 8 || n > 72 {
		return s, errors.New("字号必须是 8–72 之间的整数")
	}
	shortcuts := config.ScreenshotShortcuts{
		Region: config.NormalizeShortcut(v.screenshots.Region), Display: config.NormalizeShortcut(v.screenshots.Display),
	}
	if err := shortcuts.Validate(); err != nil {
		return s, err
	}
	if err := v.screenshotOutput.Validate(); err != nil {
		return s, err
	}
	s.Appearance, s.Accent, s.Font, s.Size = v.appearance, v.accent, v.font, n
	s.LocalShell = v.localShell
	s.ShowMenuBarIcon = v.showMenuBarIcon
	s.CopyOnSelect, s.RightClickPaste, s.LineNumbers = v.copyOnSelect, v.rightClickPaste, v.lineNumbers
	s.CursorBlink, s.CursorStyle = v.cursorBlink, v.cursorStyle
	s.Screenshots = shortcuts
	s.ScreenshotOutput = v.screenshotOutput
	return s, nil
}

func (w *workspace) beginSettings() {
	families, err := fonts.Families()
	w.prefs = settingsState{fonts: families, shells: localshell.Available(), fontError: err != nil}
	w.resetPreferences()
}

func (w *workspace) resetPreferences() {
	w.prefs.saved = preferencesFrom(w.settings)
	w.prefs.draft = w.prefs.saved
	w.prefs.readLoginPreference()
}

func (w *workspace) endSettings() {
	w.prefs.update.reset()
	w.stopScreenshotShortcutRecording()
	w.prefs = settingsState{}
}

func (w *workspace) applySettingsDraft() {
	old := w.settings
	s, err := w.prefs.draft.applyTo(old)
	if err != nil {
		w.notify(err.Error())
		return
	}
	if err := w.saveSettings(s); err != nil {
		w.notify("无法保存设置。" + err.Error())
		return
	}
	if old.Appearance != s.Appearance {
		w.applyTheme()
	}
	w.applyTerminalPreferences()
	if old.Screenshots != s.Screenshots {
		w.stopScreenshotShortcutRecording()
		w.bindScreenshots()
	}
	systemErr := errors.Join(w.applyMenuBarIcon(), w.prefs.applyLoginPreference())
	w.resetPreferences()
	if systemErr != nil {
		w.notify("设置已保存。" + systemErr.Error())
	} else {
		w.notify("已保存并应用设置")
	}
	w.refresh()
}

func (w *workspace) settingsPage(c *ui.Context) {
	p := &w.prefs
	colors := referencePalette(c.Theme().Dark)
	ui.Column(c.Key("settings")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Padding(20, 24, 12).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Text(c, "设置").FontSize(c.Theme().Rem(1.5)).FontWeight(600).Role(ui.RoleHeading)
			previous := p.section
			preferenceSections(c, &p.section, colors)
			if previous != p.section {
				if previous == settingsGeneral {
					p.update.reset()
				} else if previous == settingsScreenshot {
					w.stopScreenshotShortcutRecording()
				}
			}
		})
		ui.Scroll(c.Key(p.section)).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(4, 24, 24).Gap(12).Children(func() {
				switch p.section {
				case settingsTerminal:
					terminalPreferences(c, &p.draft, p.shells)
				case settingsScreenshot:
					w.screenshotPreferences(c, p.draft.screenshots, func(shortcuts config.ScreenshotShortcuts) {
						p.draft.screenshots = shortcuts
						c.Invalidate()
					})
					screenshotOutputPreferences(c, &p.draft.screenshotOutput)
				default:
					w.generalPreferences(c)
				}
			})
		})
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Padding(12, 24).
			Background(parseColor(colors.Panel)).BorderWidth(1, 0, 0, 0).BorderColor(c.Theme().Border).Children(func() {
			dirty := p.draft != p.saved
			if ui.Button(c, "还原更改").Disabled(!dirty).Clicked() {
				w.stopScreenshotShortcutRecording()
				w.resetPreferences()
				c.Invalidate()
			}
			if ui.PrimaryButton(c, "保存并应用").Disabled(!dirty).Clicked() {
				w.applySettingsDraft()
			}
		})
	})
}

func preferenceSections(c *ui.Context, section *int, colors config.Palette) {
	const gap, inset, height = 2, 3, 28
	names := [...]string{"通用", "终端行为", "截图"}
	tabs := ui.TabsBase(c, section, len(names))
	track := tabs.List.Label("设置分类").Height(height + 2*inset).Padding(inset).Gap(gap).Radius(trackCornerRadius).
		Background(parseColor(colors.SegTrack))
	var widths [len(names)]float32
	for i, name := range names {
		width, _ := c.MeasureText(0, ui.Span{Text: name})
		widths[i] = width + 28
	}
	track.Children(func() {
		for i, name := range names {
			tab := tabs.Tab(i).Label(name).Width(widths[i]).Height(height).AlignItems(ui.Center).Justify(ui.Center).Radius(appCornerRadius)
			if i != *section {
				applyControlFeedback(tab, c.Theme(), false)
			}
			tab.Children(func() { ui.Text(c, name).TextColor(parseColor(colors.Text)).SingleLine() })
		}
	})
	track.Changed()
	x := float32(inset)
	for _, width := range widths[:*section] {
		x += width + gap
	}
	x = track.Spring("thumb-x", x)
	width := track.Spring("thumb-width", widths[*section])
	thumb, border := parseColor(colors.SegThumb), parseColor(colors.Border)
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		rect := ui.Rect{X: r.X + x, Y: r.Y + inset, W: width, H: height}
		p.Fill(rect, thumb, appCornerRadius)
		p.Stroke(rect, border, appCornerRadius, 1)
	})
}

func prefGroup(c *ui.Context, title string, children func()) {
	ui.Column(c).FillWidth().Padding(16).Gap(12).Radius(panelCornerRadius).
		Background(panelSurface(c)).Border(1, c.Theme().Border).Children(func() {
		ui.Text(c, title).FontWeight(600).Role(ui.RoleHeading)
		children()
	})
}

func preferenceSwitch(c *ui.Context, label string, value *bool) ui.Element {
	var control ui.Element
	ui.Row(c).FillWidth().MinHeight(32).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, label)
		control = ui.Switch(c.Key(label), value).Label(label)
	})
	return control
}

func preferenceHint(c *ui.Context, text string) {
	ui.Text(c, text).TextColor(parseColor(referencePalette(c.Theme().Dark).ControlText))
}

func (w *workspace) generalPreferences(c *ui.Context) {
	p := &w.prefs
	d := &p.draft
	w.systemPreferences(c)
	prefGroup(c, "窗口外观", func() {
		preferenceSelect(c, "窗口外观", &d.appearance, []preferenceOption{
			{config.AppearanceSystem, "跟随系统"}, {config.AppearanceLight, "浅色"}, {config.AppearanceDark, "深色"},
		})
		accentPreferences(c, &d.accent)
	})
	prefGroup(c, "终端字体", func() {
		preferenceHint(c, "字体和字号仅应用于终端内容，不影响应用界面。")
		ui.Text(c, "字体名称")
		ui.Combobox(c.Key("font-picker"), &d.font, p.fonts).FillWidth().Label("字体名称").Disabled(p.fontError)
		if p.fontError {
			preferenceHint(c, "无法读取系统字体；将保留当前字体。")
		} else if !slices.Contains(p.fonts, d.font) {
			preferenceHint(c, "当前字体不可用；请选择已安装的字体。")
		}
		ui.Text(c, "字号（pt）")
		ui.TextInput(c.Key("font-size"), &d.size).Label("字号（pt）").MinHeight(32)
	})
	w.updatePreferences(c)
}

type preferenceOption struct{ value, label string }

func preferenceSelect(c *ui.Context, label string, value *string, options []preferenceOption) {
	t := c.Theme()
	sel := ui.SelectBase(c.Key(label), value)
	caption := *value + "（不可用）"
	for _, option := range options {
		if option.value == *value {
			caption = option.label
			break
		}
	}
	sel.Trigger.Label(label).MinHeight(32).Padding(5, 12).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Background(controlFill(sel.Trigger, t)).Radius(appCornerRadius).Border(1, t.Border).Children(func() {
		ui.Text(c, caption).SingleLine()
		selectArrow(c, t.TextMuted)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(4).Radius(trackCornerRadius).Background(panelSurface(c)).Border(1, t.Border)
		for _, option := range options {
			item := sel.Item(option.value).Padding(6, 10).Radius(appCornerRadius)
			if item.Highlighted() {
				item.Background(t.Accent).TextColor(t.AccentText)
			} else if option.value == *value {
				item.Background(t.Surface)
			}
			item.Children(func() { ui.Text(c, option.label).SingleLine() })
		}
	})
}

func selectArrow(c *ui.Context, color ui.Color) {
	ui.Box(c).Width(10).Height(10).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		var arrow ui.Path
		arrow.MoveTo(r.X+1, r.Y+3).LineTo(r.X+5, r.Y+7).LineTo(r.X+9, r.Y+3)
		p.StrokePath(&arrow, 1.5, color)
	})
}
