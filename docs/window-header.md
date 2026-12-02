# 主窗口顶栏

主窗口使用自绘顶栏，没有左侧导航。布局参考为 [image.png](../image.png)：窗口控制与导航在同一行，终端或主机列表占用下方整块工作区。独立设置窗口不受主窗口外壳变化影响。

- **终端 / 主机**：切换工作区，不关闭后台会话。当前页面用面板色和细边框表示；键盘焦点另用外环表示。
- **加号 / 设置**：在两个页面都可新建本地会话或打开设置。终端页另有会话标签，保留关闭、右键菜单和溢出列表。
- **窗口操作**：顶栏左端是窗口按钮；导航与右侧工具按钮之间留出可拖动区域，点击操作按钮不应拖动窗口。

## 实现与验证

| 模块 | 职责 |
| --- | --- |
| `app.go` | 配置主窗口外壳。 |
| `internal/workspace/window_chrome.go` · `windowControls`、`windowDragArea` | 绘制窗口按钮，仅让顶栏空白区域响应系统拖动。macOS 上绿色按钮切换全屏，按住 Option 点击则缩放。 |
| `internal/workspace/header.go` · `header` | 组织页面导航、窗口操作和右侧按钮。 |
| `internal/workspace/layout.go` · `layout` | 让顶栏常驻，将会话栏和工作区排在其下方。 |
| `internal/workspace/tabs.go` · `sessionStrip`、`sessionTab` | 标签按名称自适应，含关闭按钮最多 160pt；超长名称在末尾显示省略号，悬停可看全名。标签间留 8pt 空白，不绘制整组底板；静止时仅当前会话有底色，键盘焦点另用外环。 |
| `internal/workspace/tabs.go` · `sessionOverflow`；`internal/workspace/tab_actions.go` · `tabContextMenu` | 标签放不下时显示「显示所有会话」。溢出菜单与右键菜单使用 nsgo 的同款菜单面板、菜单项及默认开合反馈。 |
| `app_test.go` · `TestAppearanceFollowsSystem`、`TestSessionTabs` | 检查外观切换、活动标签滚动可见、溢出菜单选择及关闭后台会话。 |
| `app_test.go` · `TestWorkspace`、`TestSessionTabs` | 检查主机页、设置入口、返回终端和会话操作。 |
