# Magpie 主题与交互规范

Shell 使用中性灰分隔窗口、面板和控件。**靛蓝表示主要操作和键盘焦点，不表示当前页**：顶栏以抬起的面板色标明当前页面，当前会话标签在浅色轨道上使用白底，在深色轨道上使用抬亮的灰底，两者都保留正文颜色。系统外观与手动选择「浅色／深色」共用同一套色板。

## 原生界面的颜色角色

| 用途（CSS 来源） | 浅色 | 深色 |
| --- | --- | --- |
| 工作区 `--bg` | `#F4F4F6` | `#1A1A1E` |
| 面板、终端画布 `--card` | `#FFFFFF` | `#232327` |
| 次级面板 `--card-2` | `#F9F9FB` | `#1F1F23` |
| 普通控件 `--pill` / 悬停 `--pill-hover` | `#F1F1F4` / `#E9E9EE` | `#2D2D33` / `#36363D` |
| 边界 `--line` | `#E3E3E8` | `#333339` |
| 正文、选中项文字 `--fg` / `--mark` | `#1C1C21` | `#F4F4F6` |
| 次要控件文字 `--ctl-fg` / 辅助说明 `--muted` | `#63636B` / `#85858D` | `#A1A1AA` / `#9C9CA6` |
| 主按钮、焦点环、终端光标 `--accent` | `#4F46E5` | `#A5B4FC` |
| 主按钮文字 `--accent-fg` | `#FFFFFF` | `#14142A` |
| 文本选区 `--sel` | `#ECEBFB` | `#33345A` |
| 分段轨道 / 选中滑块 `--seg-track` / `--seg-thumb` | `#E6E6EB` / `#FFFFFF` | 白色 3.5% 叠在窗口上，再叠白色 15% |
| 成功 / 警告 / 错误 | `#189A58` / `#B45309` / `#D64545` | `#6FD99B` / `#F2B544` / `#F28B82` |

原生色值集中在 `internal/config/theme.go`。分段轨道和滑块使用合成后的不透明色；终端 ANSI 保留红、绿、黄、蓝等标准槽位，应用的消息状态色独立于 ANSI。

## 交互约定

- **焦点与选中分开。** 键盘焦点用宽 2pt、距控件边缘 2pt 的实线外环；不用发光阴影替代。选中的分段在获得焦点时仍保留滑块底色。
- **设置和监控分类使用相同的滑块动效。** 鼠标或方向键可在「通用」「终端行为」「截图」之间切换。`internal/workspace/settings.go` 中的 `preferenceSections` 和监控详情通过 `internal/workspace/segmented_tabs.go` 的 `segmentedTabs` 使用 mygo `ui.TabsBase`，滑块以 `Element.Spring` 移动，并适配标签宽度；在系统开启「减少动态效果」时直接切换。浅色和深色滑块来自 `internal/config/theme.go` 的 `SegThumb`。
- **减少口号和副标题。** 用「编辑 SSH 连接」等任务名作标题。仅在需要说明格式、限制或操作后果时补充文字。界面用系统字体，终端继续使用用户选择的等宽字体。
- **主机表单使用居中弹窗。** [新建和编辑 SSH 主机](hosts.md) 共用 `zoomDialog`；删除需要再次确认。不在列表中展开表单。打开时移入焦点，关闭后还给触发按钮。
- **反馈使用 `message`。** 保存、导入、连接失败等结果使用浮层消息，不挤动终端。错误同时说明原因或下一步，不只用颜色传达状态。
- **动效不打断输入。** 页面使用短淡入淡出，主机弹窗从触发位置展开，按钮提供按压与加载反馈。系统开启「减少动态效果」时保留状态变化，不让终端内容位移或缩放。

## 设置页实现（mygo/ui）

- `internal/workspace/theme.go`：`applyTheme` 在启动和外观保存后设置原生窗口/菜单外观，`themeFrame` 按每帧有效的浅色或深色和已保存的强调色为工作区应用 `referenceTheme`。`appCornerRadius`（6）、`trackCornerRadius`（8）、`panelCornerRadius`（10）、`dialogCornerRadius`（12）与 `panelSurface` 统一所有页面卡片、分段轨道、下拉弹层与弹窗的圆角层级和面板底色。默认主题沿用上述 Magpie 色板。
- `internal/workspace/settings.go`：`beginSettings` 创建仅包含偏好值的草稿，`settingsPage` 显示分类及保存和还原操作；`applySettingsDraft` 校验 8–72 pt 字号与截图组合键、把草稿合并到最新设置（不覆盖 SSH 主机列表），保存成功后才应用。`endSettings` 取消更新检查和快捷键录制，丢弃未保存的草稿。
- 字体搜索与外观选择在 `generalPreferences`；强调色圆形选项在 `internal/workspace/accent_preferences.go` 的 `accentPreferences`。`internal/workspace/terminal_preferences.go` 的 `terminalPreferences` 提供本地 Shell、剪贴板、行号及光标设置。本地 Shell 仅影响新建会话；字体字号仅影响终端内容。截图快捷键录制见 `internal/workspace/screenshot_preferences.go`。
- `internal/workspace/update_preferences.go` 的 `updatePanel` 使用 `mygo.App.Version` 显示当前版本，异步查看 GitHub 正式发布，失败可以重试；有新版本或当前为开发构建时可在默认浏览器打开发布页。不下载或安装更新。

回归测试：`internal/config/theme_test.go` 和 `internal/config/shortcut_test.go` 覆盖色板与截图组合键；`internal/workspace/update_preferences_test.go` 中的 `TestUpdatePanelRetryAndOpenRelease` 用 mygo 无窗口测试器验证检查中状态、失败重试和链接目标，`TestUpdatePanelIgnoresCompletionAfterReset` 验证离开分类后忽略迟到的更新结果。
