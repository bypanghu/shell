# SSH 主机

「SSH 主机」页按行显示已保存的连接。左侧是标签色、名称和 `用户@主机:端口`，右侧是认证方式以及「连接」「编辑」。工具栏保留新建、导入和导出；空列表可直接添加第一台主机或从 JSON 导入。文件选择、导出位置和删除确认使用系统原生对话框；JSON 备份不含本地密码、钥匙串标识或私钥路径，导入后需重新配置认证。

## 新建与编辑

两个入口共用一个 MyGo 居中编辑器，依次填写标识、连接和登录信息。编辑器和测试诊断分别从触发按钮的中心放大到窗口中央。背景实时模糊，前景文字和控件保持清晰。系统开启「减少动态效果」时直接显示对话框，仍保留背景模糊；系统原生面板不使用此动效。认证方式包括交互式 SSH、私钥文件、macOS 钥匙串密码和配置加密密码；私钥可手动填写或通过系统对话框选择，密码栏遮蔽输入。窗口较矮时表单可滚动，取消和保存留在底栏。点击遮罩不会丢弃草稿；按 Esc 优先关闭选择器或测试窗口，再关闭编辑器。回到列表时焦点返回触发按钮；若该按钮已消失，则返回「新建主机」。

必须先测试再保存。修改地址、端口、用户名、认证方式或凭据后需重测；修改名称或标签色无需重测。诊断分别显示 TCP 与 SSH 两个阶段，交互式认证只识别 SSH 服务，不声称凭据已验证。测试可取消；关闭编辑器、切换页面或关闭窗口也会取消未完成的工作。

## 连接与信任

交互式 SSH 和私钥连接在终端打开系统 SSH；钥匙串和配置加密密码连接仍然先核对 `known_hosts`，验证通过后才读取密码。未知指纹会提供「使用交互式 SSH 验证指纹」入口；不自动加入信任，已变更的主机指纹也不会被自动替换。macOS 15 及以上的应用包对显式局域网目标先请求系统本地网络权限，失败时显示检查权限的提示。

## 实现与验证

以下 Go 文件均位于 `internal/workspace/`：

| 文件 / 函数 | 职责 |
| --- | --- |
| `profiles.go` · `profilesPage`、`leaveProfiles`、`importProfiles`、`exportProfiles` | 主机页、页面生命周期和 JSON 导入导出。 |
| `profile_list.go` · `profileRow`、`hostListEmpty` | 连接概况、操作按钮、无法验证指纹时的入口和焦点恢复。 |
| `profile_connect.go` · `connectSavedProfile`、`startSavedProfile` | 调用系统 SSH 或已验证的密码连接；取消打开中的连接。 |
| `host_editor.go` · `beginHostEditor`、`hostOverlay`、`saveHostEditor` | 打开草稿、调用模态界面及保存配置。 |
| `host_editor_layout.go` · `hostEditorForm`；`zoom_dialog.go` · `zoomDialog` | MyGo 表单、认证和颜色选择、模态层及动效。 |
| `host_test_dialog.go` · `testHostEditor`、`hostTestView` | 校验、可取消的分阶段连接测试和诊断。 |
| `host_delete.go` · `confirmHostDelete`、`deleteHost`；`host_editor_password.go` · `sealEncryptedPassword` | 原生删除确认、钥匙串清理和绑定到连接端点的密码加密。 |
| `local_network.go` · `hostPermission`；`local_network_darwin.go` · `probeLocalNetwork` | 分类局域网目标；通过系统 DNS-SD 确认 macOS 本地网络权限。 |
| `host_mygo_test.go` · `TestMyGoHostEditor`；`local_network_test.go` · `TestLocalNetworkHost`、`TestLocalNetworkPermissionGate` | MyGo 无窗口交互回归、局域网地址判断和权限结果分支。 |

运行 `go test ./internal/workspace -run 'TestMyGoHostEditor|TestLocalNetwork'`。SSH 协议和认证阶段另由 `internal/auth/connection_probe_test.go` 与 `internal/auth/ssh_test.go` 验证；系统文件对话框、钥匙串授权和本地网络权限提示需用 macOS 应用包手动验证。
