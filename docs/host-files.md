# SSH 主机文件管理器

登录 SSH 主机后，点击终端顶栏的 **文件管理**，或右击 SSH 会话标签选择同名菜单。主机列表中，有可用会话的主机也会显示「文件」。文件操作使用该标签已经验证的 SSH 连接，不重新读取凭据，不影响终端输入。Local Shell 和指纹验证专用会话没有这个入口；远端需要启用 SFTP 子系统。

## 使用

- **浏览**：初次打开位于 SFTP 登录目录（不一定等于终端当前的 `pwd`）。目录排在文件前，可进入子目录、返回上级或刷新。
- **查看与编辑**：打开普通文件即可查看文本。编辑器支持不超过 1 MiB 的 UTF-8 文本，不接受含 NUL 的二进制内容；其他普通文件可直接下载。保存时比对打开时的内容，并通过服务器的 `posix-rename@openssh.com` 扩展替换完整文件。若发现远端修改或服务器不支持安全替换，会保留草稿并提示原因，而不截断原文件。更换页面或退出编辑时，未保存的更改需要确认放弃。
- **上传与下载**：使用系统文件选择器单选文件。上传目标是当前目录，遇到同名文件会停止，不覆盖；下载选择本地保存位置。进度按已写入字节计算，而不是按时间估算。只有写入完成才发布目标文件。离开文件管理器会中止在途操作，但不关闭终端；若中途断线，远端可能留下 `.cyros-*.part` 临时文件。
- **删除**：确认目标后永久删除，不进废纸篓。只删除文件、链接本身或空目录，不递归清空目录。不会通过列表里的符号链接打开或编辑其目标。

## 实现与验证

| 代码 | 职责 |
| --- | --- |
| `internal/workspace/header.go`、`tab_actions.go`、`profile_list.go` | 顶栏、会话菜单和已连接主机行入口。 |
| `internal/workspace/host_monitor_transport.go` · `setupSSHChannels`；`internal/auth/files.go` · `Conn.OpenFiles`；`internal/hostfiles/openssh.go` · `OpenMux` | 密码会话打开独立 SSH 子系统通道；交互式及私钥会话连接该标签专有的 OpenSSH 控制套接字，不回退到新的 SSH 登录。 |
| `internal/hostfiles/client.go`、`text.go`、`transfer.go` | `List`、`ReadText`、`SaveText`、`Upload`、`Download`、`Delete`，文本类型和大小检查、临时文件和进度。 |
| `internal/workspace/host_files.go`、`host_files_transfer.go` | `openHostFiles`、`hostFileTask` 管理生命周期、异步结果和草稿；`pickHostUpload`、`pickHostDownload`、`confirmRemoveHostFile` 处理文件选择与删除确认。 |
| `internal/workspace/host_files_view.go` · `hostFilesView`；`host_files_editor.go` · `hostFileEditorPage` | MyGo 原生目录列表、文本编辑器、字节进度和确认交互；编辑时保留原有换行格式。 |
| `internal/hostfiles/client_test.go` · `TestSFTPWorkflow` | 本机临时目录和 SFTP 协议测试：目录排序、文件名、读写、冲突、取消、进度、链接与非递归删除。 |
| `internal/auth/files_test.go` · `TestSFTPUsesShellConnection`、`TestSFTPOpenSSHControlSocket` | 在已验证的 SSH 测试连接上传和读取文件，取消文件通道后继续使用同一终端；通过真实系统 OpenSSH 控制套接字列出目录。 |
| `internal/workspace/host_files_test.go` · `TestHostFileBrowserLifecycle` | MyGo 无窗口测试验证目录呈现、删除确认、未保存的编辑和离页时的会话生命周期。 |

运行 `go test ./...`。系统打开 / 另存为面板和真实服务器的 SFTP 配置需在桌面应用中联调。可用一个临时目录上传多块数据的文件，再下载比对；最后取消一次删除、确认一次删除，检查目录和原终端的状态。
