# 截图与快捷键（macOS）

点击主窗口顶栏的相机，选择「全屏截图（主显示器）」或「区域截图」。全屏直接截取主显示器，不拼接多个屏幕；区域模式使用 macOS 的选区光标，拖动取景，Esc 取消。完成后在独立窗口编辑，终端会话继续运行。

首次使用才请求屏幕录制权限。若被拒绝，请在「系统设置 → 隐私与安全性 → 屏幕与系统音频录制」（旧版本称「屏幕录制」）中允许 Shell，按系统提示退出并重新打开。截图不录音、不上传。系统截图先写入当前用户的私有临时目录，读入内存后删除；未主动保存的截图不会出现在桌面。使用区域截图时，松开快捷键再拖动；macOS 的 Control 修饰键可能直接将选区送到剪贴板。

## 全局快捷键

Shell 运行时，可在其他应用中按 **⌃⌘3** 截主显示器，或按 **⌃⌘4** 选择区域（⌃ 为 Control，⌘ 为 Command）。不替换 macOS 默认的 ⇧⌘3 / ⇧⌘4。

在「设置 → 截图」中点击对应快捷键，按下新组合键，点击「保存并应用」后立即生效。Esc 退出录制，⌫ 或「停用」清除单个绑定，不影响顶栏入口。录制期间暂停两个截图热键；录制框失焦或离开页面时恢复原有快捷键。系统报告注册失败时，可在此页查看状态并更换组合；macOS 不一定报告与其他应用之间的所有冲突。

## 编辑与输出

- **裁切**：拖动框选保留的部分，松手即裁切，可连续裁切。左下角显示像素尺寸，拖动方向不限。
- **画笔、直线、箭头、方框**：选颜色和粗细，在图上拖动。**文字**：选颜色和字号，点击图上位置，输入单行文字，按回车或点击「添加」。
- **模糊**：选择强度，框选需模糊的区域，包含已绘制的标注。模糊不保证内容无法辨认；分享前建议用不透明黑色的 **遮盖** 覆盖敏感内容并检查结果。
- **撤销 / 重做**：⌘Z / ⇧⌘Z，裁切、模糊和遮盖也可以撤销。撤销后开始新编辑会清除原重做分支。
- **复制图片 / 保存 PNG**：⌘C / ⌘S。按当前裁切范围导出原始像素，不随窗口缩放，不包含工具栏、选框或可撤销的图层。导出后可继续编辑。Esc 取消正在绘制的标注或关闭窗口；尚未复制或保存的更改会提示确认。

「添加文字」对话框从图片中的点击处放大；「丢弃截图更改」由窗口关闭或 Esc 触发，没有应用内按钮时从窗口中央放大。两者复用 MyGo 的模态层与实时背景模糊，开启系统「减少动态效果」时直接显示。文字对话框可点外部或按 Esc 取消；丢弃确认只响应按钮或 Esc，取消后回到此前的编辑状态。PNG 保存仍使用系统原生面板。

## 实现与验证

| 文件 | 函数与职责 |
| --- | --- |
| `internal/workspace/header.go`、`screenshot.go` | `header`、`screenshotMenu`、`takeScreenshot`、`captureScreenshot`、`closeScreenshots`：MyGo 原生菜单收起后发起截图，防止重复取景，后台调用系统 `screencapture` 并清理临时文件；关闭工作区时取消排队和进行中的截图。 |
| `internal/workspace/screenshot_permission_darwin.go` | `requestScreenshotPermission`：MyGo 的 `CapturePage` 只截取应用内容，网页权限也不涵盖桌面。由 macOS CoreGraphics 请求系统权限，继续使用系统选区工具。 |
| `internal/config/config.go`、`shortcut.go` | `Defaults`、`Settings.Validate`、`ScreenshotShortcuts.Validate`：旧配置沿用默认组合；`screenshots.region` 和 `screenshots.display` 保存两种模式的组合键，空串表示已停用。 |
| `internal/workspace/screenshot_preferences.go`、`shortcuts.go` | `screenshotPreferences`、`bindScreenshots`、`stopScreenshotShortcutRecording`、`hotKeyStatus`：录制、校验反馈与 MyGo `GlobalShortcut` 的注册、暂停、恢复、释放及系统冲突反馈。 |
| `internal/workspace/screenshot_editor.go`、`screenshot_icons.go`、`zoom_dialog.go` | `openScreenshotEditor`、`shotEditor.view`、`pointer`、`textDialog`、`discardDialog`、`zoomDialog`、`step`、`close`：MyGo 编辑窗口、手势、工具选择、文字输入、共享模态动效、撤销重做和关闭确认。 |
| `internal/workspace/screenshot_drawing.go` | `fitShot`、`shotViewport.pixel`、`shotDocument.bounds`、`commit`、`draw`、`shotEdit.draw`：原图像素坐标与预览坐标映射、编辑历史和共享 MyGo `Painter` 绘图指令。 |
| `internal/workspace/screenshot_render.go` | `shotDocument.render`、`shotEditor.blur`、`blurShot`、`shotEditor.export`、`deliverPNG`：MyGo 离屏分块渲染、选区模糊、PNG 编码、系统剪贴板和保存面板。 |
| `internal/config/shortcut_test.go`、`internal/workspace/shortcuts_test.go` | `TestScreenshotShortcutsPersistence`、`TestScreenshotHotKeysReregisterWithoutRestart`、`TestScreenshotShortcutSettings`：持久化、立即重绑、占用、校验、录制取消及停用。 |
| `internal/workspace/screenshot_editor_test.go` | `TestScreenshotMenu` 验证两种菜单选择、菜单关闭后的延迟调用、模拟拒绝权限及工作区关闭时的取消；`TestScreenshotEditor` 用 MyGo `ui.Tester` 操作控件，验证反向裁切、撤销重做、遮盖、模糊、箭头、中文文字、关闭确认和导出像素。 |

运行 `go test ./internal/config ./internal/workspace -run Screenshot`。测试不读取真实桌面，不覆盖系统剪贴板；真实授权、后台触发、选区取消、多显示器取景以及系统保存面板需在打包应用中手动验证。
