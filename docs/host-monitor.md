# Linux 服务器状态监控

连接已保存的 Linux SSH 主机并选中其终端标签后，底部状态栏显示 CPU 和内存使用率，能读取到时还会显示根分区和 GPU 使用情况。点击 **服务器详情** 查看主机系统、运行时间、CPU 型号和逻辑核心数、已用 / 总内存、各挂载点的磁盘占用，以及能读取到的显卡型号、使用率、显存和温度。详情在打开时持续更新，按 Esc 或点击「关闭」返回终端。

- 只在主窗口有焦点、终端页可见且当前 SSH 会话尚未退出时采集。切换标签、进入主机或设置页、隐藏或最小化窗口会取消当前采集；恢复后重新取样。Local Shell 和专门用于核对指纹的会话不参与，识别出非 Linux 的标签不再轮询。
- 首次立即采样，之后每次采样结束等待 5 秒，单次请求超时为 12 秒，不重叠发起。CPU 使用率按相邻两次 `/proc/stat` 计数差计算，首次或重新激活时暂显示 `—`，不会把空值当成 0%。
- 命令在当前登录用户的权限下执行，不需要安装代理或使用 sudo。磁盘显示文件系统容量而非磁盘 I/O 速度；GPU 指标取决于远端驱动暴露的数据，缺失时不补零。超时或 SSH 服务端限制额外通道时显示状态提示，不会终止终端。
- 监控使用独立的非 PTY 通道。密码会话复用原来已验证的 Go SSH 客户端；交互式和私钥会话通过本次终端专属的 OpenSSH 控制套接字复用连接。不会往终端输入命令，不为采样另开登录连接或请求密码，不保存采样历史。

## 实现与测试

| 路径 | 入口与职责 |
| --- | --- |
| `internal/hostmonitor/` | `RemoteCommand`、`Parse`、`Tracker.Apply`：Linux 识别、只读采集、输出解析和 CPU 差分。 |
| `internal/hostmonitor/command_test.go`、`parse_test.go`、`cpu_test.go` | `TestScriptEndToEnd` 运行 Linux 文件样本，`TestParseString` 验证解析与指标缺失，`TestTracker` 验证 CPU 基线和计数回退。 |
| `internal/workspace/host_monitor_transport.go`、`monitor_openssh.go`；`internal/auth/` | `setupHostMonitor` 按会话选择传输；`RunMonitor` 通过现有 SSH 连接创建独立命令通道。 |
| `internal/workspace/host_monitor.go`、`host_monitor_poll.go` | `syncHostMonitor`、`selectHost`、`pollHost`：管理活动会话和周期采样，丢弃前一次选择的迟到结果。 |
| `internal/workspace/host_monitor_view.go` | `hostMonitorBar`、`hostMonitorDetails`：原生状态栏与可滚动的实时详情。 |
| `internal/workspace/host_monitor_test.go` | `TestHostMonitorFollowsSelection` 覆盖切换、取消和迟到回调；`TestHostMonitorDetails` 验证详情入口、数据、无显卡状态和 Esc 关闭。 |

运行 `go test ./internal/hostmonitor ./internal/auth ./internal/workspace`。手动联调可对照远端 `free`、`df` 和驱动工具的读数，再切换到本地标签或设置页，确认返回时 CPU 使用率重新建立基线。
