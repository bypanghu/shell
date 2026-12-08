# 主窗口顶栏

主窗口保留 macOS 的红黄绿窗口按钮：红色关闭按钮[隐藏主窗口而不退出](macos-integration.md#关闭窗口与退出应用)，最小化、缩放和全屏沿用系统行为。MyGo 的 `TitleBarHidden` 允许工具栏与这些按钮处于同一行；`Context.TitleBar()` 让布局在全屏和普通窗口中都为系统控件留出正确空间。

- 「终端 / 主机」共用一个中性滑块，切换时平滑移动。进入设置后不选中任何一段；切页不关闭会话。
- 顶栏的加号和齿轮都是无常驻边框的图标按钮：加号新建本地会话，齿轮或 `⌘,` 打开设置。悬停提示和辅助功能标签保留操作名称。
- 会话栏只在终端页显示。最左侧的「+」固定在滚动区域外，浅色和深色主题下均为白底深色图标：菜单首项 `Local Terminal` 新建本地终端，下方按保存顺序列出 SSH 主机的标签和地址，点击即可连接。没有保存主机时仅显示本地终端。当前 Shell 标签在浅色模式下为白底、深色模式下为抬亮的灰底，不随强调色变化。右击标签可操作会话。
- 后台会话收到新的终端输出（含标题/响铃/通知或屏幕内容变化）时，标签右侧显示呼吸闪烁的蓝色圆点，切换回该标签查看后自动清除；系统开启「减少动态效果」时保持常亮蓝点。
- 相机菜单提供区域和主显示器[截图](screenshots.md)。只有按钮之间的空白区域标记为 `DragWindow()`，可拖动或双击标题栏，不会拦截按钮点击。

## 实现与验证

`internal/workspace/tabs.go` 的 `sessionStrip` 将会话栏当前色板传给 `sessionAddMenu`。固定加号的背景取 `Panel`，图标、悬停和按下状态随「窗口外观」同步变化。原生菜单复用 `sessions_mygo.go` 的 `openLocal` 和 `profile_connect.go` 的 `startSavedProfile`。`internal/workspace/tab_clipboard_test.go` 的 `TestMyGoTabActionsAndSessionLifecycle` 检查本地终端排在首项，且下方展示已保存主机而不是已打开的标签。

`internal/workspace/workspace.go` 的 `OpenWindow` 设置原生窗口，`header.go` 的 `header` / `headerAction` 排列原生图标按钮，`header_navigation.go` 的 `headerNavigation` 根据文字宽度绘制同一个弹簧滑块，`tabs.go` 的 `sessionTab`、`activityDotAlpha` 与 `activityDotColor` 分别处理选中语义、标签底色与输出提示蓝点，`internal/terminalread/output.go` 的 `WatchRedraw` 与 `ScreenDigest` 监听后台终端重绘并校验内容变化，`sessions_mygo.go` 的 `syncSessionOutputs` / `captureDigest` / `clearOutput` 管理会话未读输出状态，`layout.go` 的 `layout` 装配页面、标签和提示。`internal/workspace/workspace_test.go` 的 `TestWorkspaceNavigation` 使用 MyGo 的 `ui.NewTester` 点击顶栏并验证页面切换。窗口控制、标题栏拖动和全屏请在 `go tool mygo dev` 中手动检查。
