# 登录时启动与菜单栏图标

在「设置 → 通用 → 启动与菜单栏」分别设置两项，点击「保存并应用」后生效。「还原更改」或直接离开设置不会修改登录项或菜单栏。首次启动不会自动注册登录项，也不会默认添加菜单栏图标。

- **登录时自动启动**：登录 macOS 后仅驻留菜单栏，不显示主窗口或 Dock 图标，截图快捷键可用。首次点击图标后显示主窗口和 Dock 图标，并启动 Local Shell。若未开启常驻菜单栏图标，临时图标将在此时移除，不修改偏好。若图标创建失败，保留 Dock 入口。手动启动应用仍直接打开主窗口。每次进入设置时读取系统登录项状态，而不在配置文件中保存另一个开关。请从 `.app` 运行；若 macOS 要求批准，请到「系统设置 → 通用 → 登录项」允许应用，再重新进入应用设置查看状态。
- **在菜单栏显示图标**：保存后添加或移除菜单栏图标。首次打开主窗口后，再点击图标会恢复原窗口和会话。选择保存在本机 `settings.json` 的 `show_menu_bar_icon` 字段中；旧配置未设置时为关闭。退出应用后不保留图标。

## 关闭窗口与退出应用

点击主窗口左上角的红色关闭按钮只隐藏窗口，终端会话和全局截图快捷键仍然可用，不要求开启菜单栏图标。点击 Dock 图标或已启用的菜单栏图标可回到原窗口。要结束会话并释放快捷键，请使用 `⌘Q` 或应用菜单的「退出」。

## 实现

- `internal/workspace/workspace.go`：`OpenWindow` 用 `App.WasOpenedAtLogin()` 判断本次启动来源，登录启动时以 `Hidden` 创建窗口，注册快捷键，暂缓启动终端。
- `internal/workspace/window_lifecycle.go`：`bindWindowLifecycle` 区分普通关窗与应用退出；`restoreWindow` 供 Dock 和菜单栏图标共用，首次从登录后台唤回时恢复 Dock、按偏好保留或移除图标，并调用 `openLocal`。

- `internal/workspace/system_preferences.go`：`systemPreferences` 绘制原生开关；`readLoginPreference` 和 `applyLoginPreference` 使用 MyGo 的 `App.OpenAtLogin`、`App.SetOpenAtLogin`，只在用户保存登录项更改时注册或取消注册，并回读结果。
- `internal/workspace/settings.go`：`beginSettings` 初始化草稿；`applySettingsDraft` 先校验并保存本机设置，再应用更改。系统拒绝登录项更改时保留其他已保存选项，并显示错误。
- `internal/workspace/menubar_darwin.go`：`applyMenuBarIcon` 管理 MyGo 菜单栏图标，点击时恢复已隐藏或最小化的主窗口；`internal/workspace/workspace.go` 的 `OpenWindow` / `close` 管理其启动和释放。

## 验证

`internal/workspace/workspace_test.go` 的 `TestWorkspaceNavigation` 使用 MyGo 无窗口测试器检查开关、草稿、还原以及保存到临时配置的行为；`internal/config/config_test.go` 的 `TestPersistence` 检查菜单栏偏好的保存和读取。自动化测试不注册系统登录项。

关窗回归：关闭菜单栏图标，打开终端，点击红色关闭按钮；在其他应用中触发已配置的截图快捷键，完成截图后点击 Dock 图标，应回到同一终端。最后按 `⌘Q`，确认应用结束且不再响应快捷键。相关快捷键注册测试为 `internal/workspace/shortcuts_test.go` 的 `TestScreenshotHotKeysReregisterWithoutRestart`，不模拟系统关窗或 Dock 点击。

手动验证使用安装在「应用程序」中的 `.app`：开启菜单栏图标后分别隐藏应用（`⌘H`）和最小化窗口，点击图标应恢复同一会话；关闭开关后图标应消失，重启后仍保持所选状态。开启登录时启动后，分别在菜单栏图标开关开启和关闭时注销并重新登录：应仅显示菜单栏图标，主窗口不闪现，截图快捷键可用。点击图标应打开一个 Local Shell、恢复 Dock，图标按偏好保留或移除。退出后手动启动应直接显示主窗口。关闭登录项后再确认不再自动打开。
