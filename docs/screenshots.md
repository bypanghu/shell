# 截图与快捷键（macOS）

点击主窗口顶栏的相机，选择「全屏截图（主显示器）」或「区域截图」。全屏直接截取主显示器；区域截图时桌面覆盖一层 10% 不透明度的中性灰，拖出的选区保留原色。松开进入编辑窗口，Esc 取消，不生成图片。截图与编辑都不打断终端会话。

首次使用才请求屏幕录制权限。若被拒绝，请在「系统设置 → 隐私与安全性 → 屏幕与系统音频录制」（旧版本称「屏幕录制」）中允许 Shell，按系统提示退出并重新打开。截图不录音、不上传。未主动保存的截图不会出现在桌面；主显示器全屏截图使用私有临时目录，读入内存后删除。

## 全局快捷键

Shell 运行时，可在其他应用中按 **⌃⌘3** 截主显示器，或按 **⌃⌘4** 选择区域（⌃ 为 Control，⌘ 为 Command）。不替换 macOS 默认的 ⇧⌘3 / ⇧⌘4。

在「设置 → 截图」中点击对应快捷键，按下新组合键，点击「保存并应用」后立即生效。Esc 退出录制，⌫ 或「停用」清除单个绑定，不影响顶栏入口。录制期间暂停两个截图热键；录制框失焦或离开页面时恢复原有快捷键。系统报告注册失败时，可在此页查看状态并更换组合；macOS 不一定报告与其他应用之间的所有冲突。

## 输出设置

在「设置 → 截图 → PNG 输出」可调整压缩比例和圆角。**图片压缩比例（宽高）**为宽、高相对裁切后尺寸的百分比（10–100%）：例如 1600 × 1000 的截图设为 50%，输出为 800 × 500；不是把 PNG 文件字节数固定减半。**圆角半径**按缩放后的像素计算（0–256 px），四角之外透明，半径不会超过短边的一半。默认为 100% 和 0 px。点击「保存并应用」后，复制与保存使用同一设置，编辑画布仍保留原始像素。

## 编辑与输出

- **裁切**：编辑器中使用与桌面取景相同的 10% 灰色蒙层。沿任意方向拖动，原色部分就是要保留的区域；左下角显示选区像素尺寸。松手裁切，可连续裁切。
- **画笔、直线、箭头、方框**：选颜色和粗细，在图上拖动。**文字**：选颜色和字号，点击图上位置，输入单行文字并确认。
- **选择（V）**：点击标注选中，拖动移动，按 Delete 或退格键删除。双击已有文字可重新编辑，不需要删掉重画。
- **色号（H）**：在编辑器内打开原生选色器，可直接输入十六进制色号，也可点击「从图取色」并点选截图像素。「应用色号」设置后续绘制颜色；若已选中可着色标注，也会修改该标注。取消不改色。文字输入时 H 仍然输入文字。
- **模糊**：选择强度，框选需模糊的区域，包含已绘制的标注。模糊不保证内容无法辨认；分享前建议用不透明黑色的 **遮盖** 覆盖敏感内容并检查结果。
- **撤销 / 重做**：⌘Z / ⇧⌘Z，裁切、模糊和遮盖也可以撤销。撤销后开始新编辑会清除原重做分支。
- **复制图片 / 保存 PNG**：⌘C / ⌘S。按当前裁切范围导出 PNG，不随窗口缩放，不包含工具栏、蒙层、选框或可撤销的图层。导出后可继续编辑。Esc 取消正在绘制的标注或关闭窗口；尚未复制或保存的更改会提示确认。

「添加文字」对话框从图片中的点击处放大；「丢弃截图更改」由窗口关闭或 Esc 触发，没有应用内按钮时从窗口中央放大。两者复用 MyGo 的模态层与实时背景模糊，开启系统「减少动态效果」时直接显示。文字对话框可点外部或按 Esc 取消；丢弃确认只响应按钮或 Esc，取消后回到此前的编辑状态。PNG 保存仍使用系统原生面板。

## 实现与验证

| 文件 | 函数与职责 |
| --- | --- |
| `internal/workspace/header.go`、`screenshot.go` | `header`、`screenshotMenu`、`takeScreenshot`、`captureScreenshot`、`closeScreenshots`：MyGo 原生菜单收起后发起截图，防止重复取景，全屏模式后台调用 `screencapture` 并清理临时文件；关闭工作区时取消排队和进行中的截图，移除活动选区面板。 |
| `internal/workspace/screenshot_permission_darwin.go` | `requestScreenshotPermission`：MyGo 的 `CapturePage` 只截取应用内容，网页权限也不涵盖桌面。由 macOS CoreGraphics 请求系统权限，区域与全屏模式共用授权。 |
| `internal/workspace/screenshot_region_capture_darwin.go`、`screenshot_region_picker_darwin.go`、`screenshot_region_geometry.go` | `captureScreenshotRegion`、`selectScreenshotRegion`、`regionShadeRects`、`composeRegion`：先按显示器 ID 获取静态画面，再用 AppKit 面板显示灰色蒙层。最终从原始画面而非面板裁取选区；跨屏按选区所及屏幕的最高倍率合成，屏幕间空隙透明。 |
| `internal/workspace/screenshot_region_test.go`、`screenshot_region_darwin_test.go` | `TestScreenshotRegionShade`、`TestScreenshotRegionCompose`：用模拟显示器和合成像素检查选区外的蒙层、多屏排列和输出方向；`TestScreenshotRegionSnapshotCallback` 验证截图同步返回不会卡住，取消后迟到的图像会被释放。 |
| `internal/config/config.go`、`shortcut.go` | `Defaults`、`Settings.Validate`、`ScreenshotShortcuts.Validate`：旧配置沿用默认组合；`screenshots.region` 和 `screenshots.display` 保存两种模式的组合键，空串表示已停用。 |
| `internal/workspace/screenshot_preferences.go`、`shortcuts.go` | `screenshotPreferences`、`bindScreenshots`、`stopScreenshotShortcutRecording`、`hotKeyStatus`：录制、校验反馈与 MyGo `GlobalShortcut` 的注册、暂停、恢复、释放及系统冲突反馈。 |
| `internal/workspace/screenshot_editor.go`、`screenshot_icons.go`、`zoom_dialog.go` | `openScreenshotEditor`、`shotEditor.view`、`pointer`、`textDialog`、`discardDialog`、`zoomDialog`、`step`、`close`：MyGo 编辑窗口、手势、工具选择、文字输入、共享模态动效、撤销重做和关闭确认。 |
| `internal/workspace/screenshot_drawing.go`、`screenshot_crop.go` | `fitShot`、`shotViewport.pixel`、`drawLayers`、`drawCropMask`：原图与预览坐标映射、分层绘制及仅在预览中显示的裁切蒙层。 |
| `internal/workspace/screenshot_history.go`、`screenshot_objects.go`、`screenshot_blur.go` | `commit`、`remove`、`selectionPointer`、`hitAnnotation`、`showRevision`、`updateBlurs`：保留标注顺序和对象 ID，按命中顺序选择，移动、删除和重新编辑后更新相关模糊区域；撤销和重做恢复相应版本。 |
| `internal/workspace/screenshot_color.go` | `pickColor`、`colorDialog`、`sampleColorPointer`：原生 `ui.ColorPicker` 与 HEX 字段，从不含选框或蒙层的合成图取色，确认后才应用到标注。 |
| `internal/config/screenshot_output.go`、`internal/workspace/screenshot_preferences.go`、`screenshot_output.go`、`screenshot_render.go` | `ScreenshotOutput.Validate`、`screenshotOutputPreferences`、`prepareScreenshotPNG`、`roundScreenshotCorners`、`export`、`deliverPNG`：保存输出选项，合成后统一缩放、应用透明圆角，再写入剪贴板或文件。 |
| `internal/workspace/screenshot_objects_test.go`、`screenshot_color_test.go` | `TestScreenshotAnnotationEditing`、`TestScreenshotBlurRecomposesAfterAnnotationEdits`、`TestScreenshotMaskAndColorPicker`：选择、拖动、文字再编辑、撤销、模糊重算、蒙层像素以及取色确认与取消。 |
| `internal/config/screenshot_output_test.go`、`internal/workspace/screenshot_output_test.go` | `TestScreenshotOutputPersistence`、`TestScreenshotOutputPNG`、`TestScreenshotOutputPixels`：默认值、配置往返、裁切后缩放、圆角透明度，以及复制与保存得到相同 PNG。 |
| `internal/config/shortcut_test.go`、`internal/workspace/shortcuts_test.go` | `TestScreenshotShortcutsPersistence`、`TestScreenshotHotKeysReregisterWithoutRestart`、`TestScreenshotShortcutSettings`：持久化、立即重绑、占用、校验、录制取消及停用。 |
| `internal/workspace/screenshot_editor_test.go` | `TestScreenshotMenu` 验证两种菜单选择、菜单关闭后的延迟调用、模拟拒绝权限及工作区关闭时的取消；`TestScreenshotEditor` 用 MyGo `ui.Tester` 操作控件，验证反向裁切、撤销重做、遮盖、模糊、箭头、中文文字、关闭确认和导出像素。 |

运行 `go test ./internal/config ./internal/workspace -run Screenshot`。测试不读取真实桌面，不覆盖系统剪贴板；真实授权、后台触发、选区取消、多显示器取景以及系统保存面板需在打包应用中手动验证。
