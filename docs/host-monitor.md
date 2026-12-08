# Linux 服务器状态监控

选中支持监控的 Linux SSH 终端后，Shell 右侧默认显示 60 pt 宽的单列摘要，左右各留 3 pt。CPU、内存、根分区和网络上下行各有独立的圆角背景。点击任意一张卡片或窄列顶部的 **向右箭头** 展开服务器详情的「综合」页，默认宽 340 pt。两种状态都保留 1 pt 分隔线，首次展开只需增加 280 pt。优先固定左边缘向右扩大窗口；右边空间不足时向左平移，尽量保持 Shell 的行列数。整个显示器工作区仍放不下时才借用终端宽度；全屏或最大化时直接在窗口内分栏。拖动分隔线调整两侧宽度，双击恢复默认；右栏宽度在本次运行中保留，范围 300–600 pt，左侧至少保留 400 pt。

- 综合页顶部展示主机名、地址和规格标签，悬停系统标签可查看内核和架构。下方采用两列卡片：CPU 使用率分段条、第一张 NVIDIA 显卡及温度、内存趋势、根分区可用容量与已用占比、网络接收与发送。收发趋势共用近 5 分钟的峰值刻度，卡片分别标注各自的峰值。分区和网卡明细在卡片下方。顶部分类与设置页共用滑块动效，CPU 趋势不显示 Y 轴刻度和水平网格线，仍保留时间和悬停读数。切换分类可查看处理器型号与核心数、显卡、内存趋势和可用容量、磁盘与网络明细。数据较多时右栏独立滚动。
- 点击右上角向左箭头回到窄列；焦点位于面板时也可按 Esc，终端内的 Esc 仍交给 Shell。切换会话、离开终端页或会话退出时自动收起。收起撤销自动扩展，不覆盖用户手动调整的窗口宽度。
- 只在主窗口有焦点、终端页可见且当前 SSH 会话尚未退出时采集。切换标签、进入主机或设置页、隐藏或最小化窗口会取消当前采集；恢复后重新取样。Local Shell 和专门用于核对指纹的会话不参与，识别出非 Linux 的标签不再轮询。
- 首次立即采样，之后每次采样结束等待 5 秒，单次请求超时为 12 秒，不重叠发起。CPU 使用率按相邻两次 `/proc/stat` 计数差计算，首次或重新激活时暂显示 `—`，不会把空值当成 0%。
- 网络读数来自同一轮 SSH 采集中的 `/proc/net/dev`（排除 `lo`，最多显示 32 个接口），按相邻样本的字节差和时间差计算。↓ 表示接收，↑ 表示发送；综合卡片合计已知速率，接口列表逐项展示。首次采样、网卡新增或计数回退时显示 `—`，空闲时显示 `0B/s`。虚拟网卡也可能记录相同流量，接口合计不等于公网带宽。
- 命令在当前登录用户的权限下执行，不需要安装代理或使用 sudo。磁盘显示文件系统容量而非磁盘 I/O 速度；显卡只读取 `nvidia-smi`，不再读取 DRM/sysfs。命令不存在、失败或没有有效记录时，显卡页显示 SVG 空状态「未读取到显卡数据」。超时或 SSH 服务端限制额外通道时显示状态提示，不会终止终端。
- 监控使用独立的非 PTY 通道。密码会话复用原来已验证的 Go SSH 客户端；交互式和私钥会话通过本次终端专属的 OpenSSH 控制套接字复用连接。不会往终端输入命令，不为采样另开登录连接或请求密码，每个会话只在内存中保留最近 5 分钟的趋势，不落盘；暂停或采样失败形成断点，不会跨缺口连线。

## 实现与测试

| 路径 | 入口与职责 |
| --- | --- |
| `internal/hostmonitor/` | `RemoteCommand`、`Parse`、`Tracker.Apply`：Linux 识别、只读采集、输出解析和 CPU、网卡计数差分。 |
| `internal/hostmonitor/command_test.go`、`parse_test.go`、`cpu_test.go` | `TestScriptEndToEnd` 运行 Linux 文件样本，`TestParseString` 验证解析、指标缺失及忽略 DRM 记录，`TestTracker` 验证 CPU 基线和计数回退。 |
| `internal/hostmonitor/network.go`、`network_test.go` | `netBaseline.apply`、`byteRate` 按接口计算收发速率；`TestByteRate`、`TestTrackerNetworks` 验证首次读数、空闲、计数回退和重置。`command_test.go` 的 `TestScriptMissingProcFile` 验证缺失文件不阻断其他指标。 |
| `internal/workspace/host_monitor_transport.go`、`monitor_openssh.go`；`internal/auth/` | `setupSSHChannels` 按会话选择传输；`RunMonitor` 通过现有 SSH 连接创建独立命令通道。 |
| `internal/workspace/host_monitor.go`、`host_monitor_poll.go` | `syncHostMonitor`、`selectHost`、`pollHost`：管理活动会话和周期采样，丢弃前一次选择的迟到结果。 |
| `internal/workspace/host_monitor_rail.go`、`host_monitor_view.go` | `monitorRail` 显示窄列，`monitorRailCard` 为各指标提供独立背景、悬停反馈和整卡展开入口；`gpuRows` 显示显卡信息或 `emptyGPUIcon`。 |
| `internal/workspace/tabs.go`、`host_monitor_panel.go` | `sessionStrip` 和 `hostMonitorDetails` 共用 `workspaceTabRow`，两侧标签栏均为 40 pt，底部 1 pt 边框计入栏高。 |
| `internal/workspace/host_monitor_history.go`、`host_monitor_charts.go` | `record`、`appendPoint` 限制历史长度；`monitorTrend` 绘制 88 pt 高的百分比趋势；综合页根分区与 `monitorDiskBar` 共用 `monitorDiskMeter` 的 9 pt 渐变容量条。 |
| `internal/workspace/host_monitor_spark.go` | `monitorSegments` 绘制蓝绿渐变 CPU 分段条；`monitorSpark` 与详细趋势共用 `drawMonitorLine`，渐变折线下方淡出至透明，线与填充均在采样缺口处断开。 |
| `internal/workspace/layout.go`、`host_monitor_window.go` | `terminalWorkspace` 用 `ui.Split` 组织左右两栏；`openMonitorPanel`、`monitorWindowBounds`、`closeMonitorPanel` 处理窗口扩展和恢复，`updateMonitorFocus` 同步焦点。 |
| `internal/workspace/host_monitor_panel.go`、`host_monitor_summary.go` | `hostMonitorDetails`、`resources` 管理分类和滚动，通过 `segmented_tabs.go` 的 `segmentedTabs` 与设置页共用动效，`monitorSummary`、`monitorDisks`、`monitorNetworks` 显示资源卡片和明细。 |
| `internal/workspace/host_monitor_test.go` | `TestMonitorHistoryAndWindowPlacement` 验证时间窗口、未知读数和多显示器定位； `TestHostMonitorFollowsSelection` 覆盖切换、取消和迟到回调；`TestHostMonitorDetails` 验证综合卡片、网络峰值、默认窄列、CPU 无 Y 轴刻度、展开后终端视口不变、拖动、网卡读数、内存与显卡分类和 Esc 焦点处理。 |

运行 `go test ./internal/hostmonitor ./internal/auth ./internal/workspace`。手动联调可对照远端 `free`、`df` 和驱动工具的读数，再切换到本地标签或设置页，确认返回时 CPU 使用率重新建立基线。
