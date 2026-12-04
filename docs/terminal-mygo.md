# MyGo 原生终端

终端使用 `github.com/egoist/mygo/plugins/terminal`（MyGo `v0.6.5-0.20261025230045-be164835449b`），由 libghostty-vt 解析屏幕并在 MyGo UI 中原生绘制。`mygo build` / `mygo dev` 从插件清单自动打包原生库；`go run` / `go test` 首次运行时会下载到缓存，也可通过 `MYGO_GHOSTTY_VT` 指向对应版本的原生库。终端控件不可用时会显示启动错误，不回退到 WebView。

| 功能 | 实现 | 回归测试 |
| --- | --- | --- |
| 本地登录 Shell | `internal/localshell/launch.go` 的 `Options`，默认委托 MyGo 的登录 Shell，显式选择仍校验 `/etc/shells`；`internal/workspace/sessions_mygo.go` 的 `openLocal` / `openLocalShell` 创建会话 | `internal/localshell/localshell_test.go` 验证发现、默认配置、无效路径、登录标志和 macOS `tcsh` 真实启动 |
| SSH 和会话生命周期 | `sessions_mygo.go` 的 `openProfileCommand` 启动 OpenSSH，`verifyProfile` 以原配置端点交互核对指纹，`openSSHConn` 将受信任的 `auth.Conn` 读写和调整尺寸交给插件。进程退出保留输出，关闭标签或窗口时释放连接和原生资源 | `internal/workspace/tab_clipboard_test.go` 的 `TestMyGoTabActionsAndSessionLifecycle` 以双向连接模拟远端断开，验证退出、保留选中状态和清理 |
| 标签 | `internal/workspace/tabs.go` 绘制当前会话、可横向滚动的标签和溢出菜单；`tab_actions.go` 实现关闭当前、其他、左侧和右侧；`session_source.go` 复制原地址，且复制会话时按原端点、认证方式和标签重新匹配已保存配置，不保存认证材料；指纹验证通过主机连接的权限流程 | `TestMyGoTabActionsAndSessionLifecycle` 通过 MyGo 事件驱动菜单操作，并检查已变更端点不可重复连接 |
| 终端显示与输入 | `terminal.go` 的 `terminalPage` 挂载 MyGo `terminal.View`；`applyTerminalPreferences` 更新字体、主题、光标和剪贴板，不重新创建会话。原生控件处理选择、右键、键盘、括号粘贴和 IME preedit / caret；程序不能直接读写系统剪贴板，用户粘贴不受影响。`terminal_resize.go` 的 `terminalViewport` 等待尺寸稳定 80 ms，再由插件更新网格和 PTY；`terminal_gutter.go` 的 `drawTerminalGutter` 根据已绘制网格绘制不参与选择的行号 | `internal/workspace/terminal_test.go` 的 `TestMyGoTerminalSelectionPasteAndIME` 和 `TestMyGoTerminalThemeResizeAndScrolledCursor` 实际驱动控件、检查发往连接的字节、组合文本和光标坐标，以及滚动与尺寸变化 |
| ShellTools | `internal/workspace/shell_tools.go` 的 `ShellContent` 读取原生屏幕和历史，`ActiveLine` 读取实际光标行（不是滚动视口末行）；`shell_input.go` 的 `RequestCommandInput` 通过原生确认框询问，在用户确认后重新校验当前会话，只粘贴单行可打印文本，不发送回车 | `shell_tools_test.go` 检查软换行、滚动历史、备用屏幕及活动会话切换；`shell_input_test.go` 的 `TestShellInput` 检查非法字符、拒绝、过期和退出会话，以及有确认的括号粘贴 |

`internal/terminalread/active_line.go` 集中适配当前插件尚未公开的光标行、行号绘制数据以及右键和默认光标的实时设置。适配检查私有字段的类型，按插件锁读取或写入；不依赖字段偏移。升级 MyGo 时应优先替换为公开 API，并运行上述测试。可用 `go test ./internal/workspace ./internal/localshell` 运行回归。IME 测试使用 MyGo 的 headless 原生事件协议；系统输入法候选窗仍建议在 macOS 做一次手动验证。
