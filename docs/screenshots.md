# 截图与快捷键（macOS）

点击主窗口顶栏的相机，选择「全屏截图（主显示器）」或「区域截图」。两种模式共用冻结的屏幕画面：全屏直接选中整个主显示器，无需再次点击或框选；区域截图在 30% 不透明度的黑色蒙层上拖动，选区内保留原色。选区确定后在原位置标注，不缩放、不另开编辑窗口。取景时 Esc 取消，不生成图片。截图与编辑都不打断终端会话。

首次使用才请求屏幕录制权限。若被拒绝，请在「系统设置 → 隐私与安全性 → 屏幕与系统音频录制」（旧版本称「屏幕录制」）中允许 Shell，按系统提示退出并重新打开。截图不录音、不上传。两种模式均在内存中处理，只有主动保存才写入图片文件。

## 全局快捷键

Shell 运行时，可在其他应用中按 **⌃⌘3** 截主显示器，或按 **⌃⌘4** 选择区域（⌃ 为 Control，⌘ 为 Command）。不替换 macOS 默认的 ⇧⌘3 / ⇧⌘4。

在「设置 → 截图」中点击对应快捷键，按下新组合键，点击「保存并应用」后立即生效。Esc 退出录制，⌫ 或「停用」清除单个绑定，不影响顶栏入口。录制期间暂停两个截图热键；录制框失焦或离开页面时恢复原有快捷键。系统报告注册失败时，可在此页查看状态并更换组合；macOS 不一定报告与其他应用之间的所有冲突。

## 输出设置

在「设置 → 截图 → PNG 输出」可调整压缩比例和圆角。**图片压缩比例（宽高）**为宽、高相对裁切后尺寸的百分比（10–100%）：例如 1600 × 1000 的截图设为 50%，输出为 800 × 500；不是把 PNG 文件字节数固定减半。**圆角半径**按缩放后的像素计算（0–256 px），四角之外透明，半径不会超过短边的一半。默认为 100% 和 0 px。点击「保存并应用」后，复制与保存使用同一设置，编辑画布仍保留原始像素。

## 编辑与输出

- **查看像素 / 复制 HEX（H）**：截图画布默认使用十字光标。鼠标在截图上移动时，光标旁实时显示当前像素的色样、`#RRGGBB` 和坐标（以该显示器左上角为 `(0, 0)`，单位为原生像素）。按 H 复制色号文本，不结束截图。编辑时可读取已经画好的标注颜色，蒙层和选框不参与取色。输入文字时 H 仍为普通字符。
- **工具栏**：无窗口信息栏，采用单行悬浮图标工具栏，居中悬浮在截图下方（贴近屏幕底部时悬浮在底部边缘）。悬停时不显示横向滚动条；屏幕较窄时仍可横向滚动到两端的按钮。Tab 可临时隐藏或恢复工具栏，方便编辑被遮挡的位置。
- **裁切**：编辑器中使用与桌面取景相同的黑色蒙层。沿任意方向拖动，原色部分就是要保留的区域，松手裁切，可连续裁切。裁切、模糊、遮盖及未选中可着色标注的选择工具不显示色号选项。
- **画笔、直线、箭头、方框**：选颜色，再从三条不同粗细的线条图标中选择笔宽，在图上拖动。**文字**：选颜色和字号，点击图上位置，输入单行文字并确认。
- **选择（V）**：点击标注选中，拖动移动，按 Delete 或退格键删除。双击已有文字可重新编辑，不需要删掉重画。
- **设置标注色号**：仅在使用可着色工具或选中可着色标注时显示颜色点与色号按钮；点击色号方块打开原生选色器，可直接输入十六进制色号，也可点击「从图取色」并点选截图像素。「应用色号」设置后续绘制颜色；若已选中可着色标注，也会修改该标注。取消不改色。文字输入时 H 仍然输入文字。
- **模糊**：选择强度，框选需模糊的区域，包含已绘制的标注。模糊不保证内容无法辨认；分享前建议用不透明黑色的 **遮盖** 覆盖敏感内容并检查结果。
- **撤销 / 重做**：⌘Z / ⇧⌘Z，裁切、模糊和遮盖也可以撤销。撤销后开始新编辑会清除原重做分支。
- **置顶到桌面**：点击图钉（或按 P），把当前选区（含已经完成的标注）原位贴到 macOS 桌面。贴图是独立、无边框的置顶窗口，可拖动；不会自动保存或改写剪贴板。滚动鼠标滚轮或在触控板上捏合，围绕指针等比缩放贴图（原始尺寸的 25%–400%）。鼠标移入贴图后，左上角显示 macOS 风格的红色关闭按钮，指向按钮时显示叉号；较大的贴图右上角还有不透明度滑块（20%–100%）。移开后只保留图片。贴图太小放不下控件时，仍可右键调整不透明度或关闭。贴图取得焦点时按 Esc 或 ⌘W 只关闭这一张。
- **完成与退出**：点击「保存 PNG」或「复制图片」，成功后立即关闭编辑浮层；取消保存或导出失败时保留截图和标注。按 **Enter** 等同于点击「复制图片」；**⌘C / ⌘S** 复制或保存 PNG 后仍可继续编辑；按 **Esc** 取消正在绘制的标注或直接关闭编辑浮层。

「添加文字」对话框从图片中的点击处放大，复用 MyGo 的模态层与实时背景模糊，开启系统「减少动态效果」时直接显示，可点外部或按 Esc 取消。PNG 保存使用系统原生面板，默认打开当前用户的「下载」文件夹，可更改文件名或选择其他位置。

## 实现与验证

| 文件 | 函数与职责 |
| --- | --- |
| `internal/workspace/header.go`、`screenshot.go` | `header`、`screenshotMenu`、`takeScreenshot`、`closeScreenshots`：MyGo 原生菜单收起后发起截图，防止重复取景；关闭工作区时取消排队和进行中的截图，移除活动选区面板。 |
| `internal/workspace/screenshot_permission_darwin.go` | `requestScreenshotPermission`：MyGo 的 `CapturePage` 只截取应用内容，网页权限也不涵盖桌面。由 macOS CoreGraphics 请求系统权限，区域与全屏模式共用授权。 |
| `internal/workspace/screenshot_region_capture_darwin.go`、`screenshot_region_picker_darwin.go`、`screenshot_region_geometry.go` | `snapshotRegionDisplays`、`regionPicker.present`、`regionShadeRects`、`composeRegion`：先按显示器 ID 获取静态画面，再用 AppKit 面板显示灰色蒙层。最终从原始画面而非面板裁取选区；跨屏按选区所及屏幕的最高倍率合成，屏幕间空隙透明。 |
| `internal/workspace/screenshot_region_test.go`、`screenshot_region_darwin_test.go` | `TestScreenshotRegionShade`、`TestScreenshotRegionCompose`：用模拟显示器和合成像素检查选区外的蒙层、多屏排列和输出方向；`TestScreenshotRegionSnapshotCallback` 验证截图同步返回不会卡住，取消后迟到的图像会被释放。 |
| `internal/config/config.go`、`shortcut.go` | `Defaults`、`Settings.Validate`、`ScreenshotShortcuts.Validate`：旧配置沿用默认组合；`screenshots.region` 和 `screenshots.display` 保存两种模式的组合键，空串表示已停用。 |
| `internal/workspace/screenshot_preferences.go`、`shortcuts.go` | `screenshotPreferences`、`bindScreenshots`、`stopScreenshotShortcutRecording`、`hotKeyStatus`：录制、校验反馈与 MyGo `GlobalShortcut` 的注册、暂停、恢复、释放及系统冲突反馈。 |
| `internal/workspace/screenshot_editor.go`、`screenshot_icons.go`、`zoom_dialog.go` | `shotEditor.shortcuts`、`toolbar`、`needsColor`、`needsWeight`、`toolbarWidth`、`pointer`、`textDialog`、`zoomDialog`、`step`、`close`：编辑快捷键（含 `Enter` 复制并关闭、`Esc` 直接关闭）、单行悬浮工具栏、按工具控制色号显隐、手势与撤销重做。 |
| `internal/workspace/screenshot_overlay_editor.go` | `mountScreenshotOverlayEditor`、`overlayView`、`viewport`、`floatingControls`：在取景覆盖层上原位显示截图和无滚动条的工具栏，各屏幕共用一个文档；裁切后也不改变物理位置。 |
| `internal/workspace/screenshot_region_pixel_darwin.go`、`screenshot_pixel.go` | `updatePixel`、`copyPixel`、`compositedPixel`、`drawPixelHUD`、`copyHoveredHEX`：取景读取冻结屏幕，编辑读取已合成的像素；H 只写入纯文本色号。 |
| `internal/workspace/screenshot_pin.go`、`screenshot_pin_test.go` | `pinScreenshot` 在选区位置创建独立的 MyGo 面板；`screenshotPin.view`、`pinCloseButton` 实现悬停控件、拖动和关闭；`screenshotPin.zoom` 根据指针位置调整窗口大小与位置。`TestScreenshotPinnedImage` 覆盖贴图缩放、关闭和透明度交互。`screenshot_render.go` 的 `pinToScreen`、`pinRaster` 负责提交已标注的裁切图；`screenshot_overlay_editor_test.go` 的 `TestScreenshotPinInPlace` 验证跨屏坐标、图钉 / P、标注像素及不触发 PNG 导出。 |
| `internal/workspace/screenshot_region_pixel_darwin_test.go`、`screenshot_pixel_test.go` | `TestScreenshotRegionPixelHUD`、`TestScreenshotHoverCopiesCompositedHEX`、`TestScreenshotPixelDisplayMapping`：验证屏幕坐标、跨屏取色和剪贴板，不读取真实桌面。 |
| `internal/workspace/screenshot_drawing.go`、`screenshot_crop.go` | `fitShot`、`shotViewport.pixel`、`drawLayers`、`drawCropMask`：原图与预览坐标映射、分层绘制及仅在预览中显示的裁切蒙层。 |
| `internal/workspace/screenshot_history.go`、`screenshot_objects.go`、`screenshot_blur.go` | `commit`、`remove`、`selectionPointer`、`hitAnnotation`、`showRevision`、`updateBlurs`：保留标注顺序和对象 ID，按命中顺序选择，移动、删除和重新编辑后更新相关模糊区域；撤销和重做恢复相应版本。 |
| `internal/workspace/screenshot_color.go` | `pickColor`、`colorDialog`、`sampleColorPointer`：原生 `ui.ColorPicker` 与 HEX 字段，从不含选框或蒙层的合成图取色，确认后才应用到标注。 |
| `internal/config/screenshot_output.go`、`internal/workspace/screenshot_preferences.go`、`screenshot_output.go`、`screenshot_render.go` | `ScreenshotOutput.Validate`、`screenshotOutputPreferences`、`prepareScreenshotPNG`、`roundScreenshotCorners`、`export`、`exportAndClose`、`deliverPNG`：保存输出选项，合成后统一缩放、应用透明圆角，再写入剪贴板或用户选择的文件；`exportAndClose` 仅在写入成功后关闭浮层。 |
| `internal/workspace/screenshot_objects_test.go`、`screenshot_color_test.go` | `TestScreenshotAnnotationEditing`、`TestScreenshotBlurRecomposesAfterAnnotationEdits`、`TestScreenshotMaskAndColorPicker`：选择、拖动、文字再编辑、撤销、模糊重算、蒙层像素以及取色确认与取消。 |
| `internal/config/screenshot_output_test.go`、`internal/workspace/screenshot_output_test.go` | `TestScreenshotOutputPersistence`、`TestScreenshotOutputPNG`、`TestScreenshotOutputPixels`：默认值、配置往返、裁切后缩放、圆角透明度，以及复制与保存得到相同 PNG。 |
| `internal/config/shortcut_test.go`、`internal/workspace/shortcuts_test.go` | `TestScreenshotShortcutsPersistence`、`TestScreenshotHotKeysReregisterWithoutRestart`、`TestScreenshotShortcutSettings`：持久化、立即重绑、占用、校验、录制取消及停用。 |
| `internal/workspace/screenshot_editor_test.go` | `TestScreenshotMenu` 验证两种菜单选择、菜单关闭后的延迟调用、模拟拒绝权限及工作区关闭时的取消；`TestScreenshotEditor` 用 MyGo `ui.Tester` 操作控件，验证反向裁切、撤销重做、遮盖、模糊、三档笔宽按钮、箭头、中文文字和导出像素，并检查保存或复制按钮仅在成功时关闭编辑浮层。 |

运行 `go test ./internal/config ./internal/workspace -run Screenshot`。测试不读取真实桌面，不覆盖系统剪贴板；真实授权、后台触发、选区取消、多显示器取景以及系统保存面板需在打包应用中手动验证。
