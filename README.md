# Cyros Shell

基于 NSGo 0.4 和 Ghostty VT 的 macOS 终端。启动时在用户主目录打开本地登录 shell；左侧窄栏新建会话，终端上方的标签切换会话。切换到连接列表或设置时，会话继续运行。

## 开发与运行

需要 Go（版本见 `go.mod`）和 nsgo CLI。

```sh
nsgo dev                         # 本机开发模式
nsgo build -skip-installers macos # 按 nsgo.yaml 构建 Apple Silicon 应用
open dist/shell-0.1.1-macos_arm64/shell.app
```

## 发布与检查更新

推送分支或提交 Pull Request 时，GitHub Actions 会运行测试并构建 macOS Apple Silicon 应用。只有推送到 `main` 且构建成功时，才会把包含 `.app` 的 ZIP 和对应的 SHA-256 校验文件发布到 [GitHub Releases](https://github.com/bypanghu/shell/releases)。版本标签形如 `v0.1.42`，末位是工作流运行编号，不必手动打 tag。应用内版本与 Release 使用同一个版本号。默认构建使用 macOS ad hoc 签名，未做 Apple 公证；首次打开时 Gatekeeper 可能会提示。发布使用 GitHub 自动提供的 `GITHUB_TOKEN`，无需配置个人令牌；仓库或组织策略需允许发布任务使用 `contents: write` 权限。

在「设置 → 外观与字体 → 软件更新」点击「检查更新」，即可查询最新的公开正式版。发现新版后点击「打开发布页」手动下载安装。检查只在点击时联网，不发送终端内容、SSH 配置或凭据，也不会自动替换正在运行的应用。

## 使用

- **终端**：拖选后按 `⌘C` 复制，`⌘V` 或右键粘贴。程序请求鼠标捕获时，可按住 Shift 拖选。`⌘+` / `⌘-` 临时缩放，`⌘0` 恢复配置字号。
- **侧栏与标签**：侧栏始终保持收起，只保留操作入口。点击加号新建本地会话；点击加号上方的应用图标返回当前终端。顶部标签栏只在终端页显示。
- **设置**：点击侧栏「设置」或按 `⌘,`。可以选择跟随系统、浅色或深色，自定义主色和界面圆角（0–16 pt，默认 6 pt），搜索本机字体并调整字号（8–72 pt）。修改不会立即写入；「保存并应用」一次生效，「取消保存」恢复上次保存的值。均不会重启现有会话。
- **终端行为**：「设置 → 终端行为」可独立开启选中即复制、右键粘贴、显示行号、光标闪烁。行号按当前保留的缓冲区从 1 开始编号，随输出、滚动和窗口高度更新，不写入 shell 输出；光标可选方块、竖线、下划线。终端程序仍可请求自己的光标样式。
- **终端主题**：「设置 → 终端主题」分别选择浅色、深色外观的配色。两种外观都默认使用 `baby-blue`；应用主色为 `#3B82F6`（500 档）。窗口和会话栏的底色独立于终端配色。可切换顶部的浅色／深色标签，为主题命名，编辑背景、前景、光标、选区及 16 种 ANSI 颜色。自定义主题保存后可在任一外观的主题列表中再次选择。导入主题先在所选外观中预览；满意后点「保存并应用」。导出的是正在预览的配色，不含主机、凭据、字体或其他设置。
- **主机**：主机以卡片展示；点主机标题旁的加号打开新建弹窗，点卡片上的「编辑」修改连接。新建时选择 SSH 协议，在标签色块中选色。交互式认证使用系统 OpenSSH，可使用 `~/.ssh/config` 别名，表单端口优先。SSH 密钥模式使用本机选择的私钥文件，不复制私钥内容。指定密钥与钥匙串密码模式请填写实际主机地址，而非配置文件中的别名。
- **钥匙串密码**：填入用户名并设置密码后，密码保存在 macOS 钥匙串。首次连接先用交互式 SSH 核对主机指纹；指纹未知或变化时，程序不会发送已保存的密码。此模式适用于支持 SSH password 认证的主机；二次验证请用交互式模式。
- **导入 / 导出**：使用系统文件对话框读写版本化 JSON，仅包含连接资料。导入是追加操作；有重名或无效配置时整批拒绝，现有数据不变。
- **配置位置**：`~/Library/Application Support/dev.cyros.shell/settings.json`。若文件损坏，应用仍可打开本地终端，不会用默认值覆盖旧配置。

## 内部 Shell 交互工具

`internal/workspace` 的 `ShellTools` 接口适用于当前选中的本地或 SSH 会话：

- `ActiveLine()` 返回光标所在的屏幕行，不是最后一条输出，也不是 shell 的命令输入缓冲区。长命令折行时只返回光标所在的一行；空行返回 `"", nil`。
- `ShellContent()` 返回终端当前缓冲区的纯文本，包含仍保留的回滚内容，自动折行会合并，不含 ANSI 配色或侧栏行号。它不是永久日志，不能读取已丢弃的历史。

两个读取方法均返回 `(string, error)`；没有选中会话时返回 `ErrNoActiveShell`。

输入命令时，在读取上下文的同一个 UI 回调里保存 `id, err := tools.ActiveSessionID()`。AI 生成命令后，通过 `cx.Post` 回到原工作区，调用 `tools.RequestCommandInput(id, command, done)`。应用会显示会话名称、ID 和完整命令，由用户确认后粘贴到光标处，不清空已有输入，也不发送回车。目标不再是当前终端、已关闭或进程已退出时拒绝输入，不会改投其他标签。只接受最多 4096 字节的可打印单行文本，不接受换行、Tab 或终端控制序列。`done(nil)` 表示输入已排队，不表示命令已执行。工具不记录命令，也不会将内容发送给模型。

NSGo v0.4.0 未公开光标行读取 API。兼容代码集中在 `internal/terminalread`，在模拟器锁内按实际光标位置取行，不滚动视图；升级 NSGo 时应运行 `go test ./internal/workspace -run TestShellTools`。

## 主题 JSON

可以直接导入 [Solarized Dark 示例](examples/solarized-dark.theme.json)，也可以先导出一份内置配色再编辑。文件顶层的 `kind` 固定为 `terminal-theme`，`version` 为 `1`。`theme` 包含名称 `name`、背景 `background`、文字 `foreground`、光标 `cursor`、选区 `selection` 和 16 项 `palette`。所有颜色使用 `#RRGGBB`；调色板先列黑、红、绿、黄、蓝、品红、青、白，再列同序的八种亮色。文件本身不限定深浅外观，由导入时选中的标签决定。

## 验证

```sh
go test ./...
nsgo test -target macos -run TestWorkspace
```

持久化与校验在 `internal/config`，会话、连接表单、外观设置在 `internal/workspace`，入口 `app.go` 只负责启动。
