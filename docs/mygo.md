# MyGo 原生界面

主窗口的 `WindowOptions.Content` 直接接 `ui.View(w.layout)`；应用没有 HTML 入口、JavaScript 桥接或 WebView。`github.com/egoist/mygo/ui` 是 MyGo 自绘的原生组件库，不等同于每个按钮都是 AppKit 控件。窗口、系统交通灯和文件面板仍由平台提供。终端页使用同一个原生视图树中的 MyGo Ghostty VT 插件，不嵌入其他终端应用。

## 实现与验证

| 入口 | 职责 |
| --- | --- |
| `app.go` · `main`；`internal/workspace/workspace.go` · `OpenWindow`、`close` | 驱动 MyGo 主循环；创建窗口并打开本地 Shell；关闭窗口时释放会话、快捷键和解锁密钥。 |
| `internal/workspace/workspace.go` · `loadWorkspace`、`saveSettings`、`show` | 沿用原有配置目录、JSON 格式、钥匙串标识与加密密钥派生路径。读失败时禁止写回。切换页不重建会话。 |
| `internal/workspace/header.go` · `header`；`layout.go` · `layout` | 用 `ui.Row`、`ui.Column`、`ui.Button` 等组件绘制[主窗口](window-header.md)，显示当前页、对话框和消息。 |
| `internal/workspace/workspace_test.go` · `TestWorkspaceNavigation`、`TestWorkspaceKeepsConfigAcrossMigration` | 用 `ui.NewTester` 切换主机、设置、终端并新建会话，验证会话保留、配置兼容和损坏文件保护。 |
| `app_test.go` · `TestMacBundleIdentity`；`mygo.json` | 检查 macOS 应用身份、系统最低版本及本地网络用途说明。工作流还检查 `.app` 确实内置了 `libghostty-vt.dylib`。 |

开发用 `go tool mygo dev`，回归测试用 `go test ./...`，生成 Apple Silicon 应用用 `go tool mygo build -platform darwin/arm64 -skip-dmg`。签名和公证见[发布安装包](release.md)。终端、主机、设置及截图的交互分别见[终端](terminal-mygo.md)、[主机](hosts.md)、[主题](theme.md)和[截图](screenshots.md)。
