# SSH 主机

主机页按行显示已保存的连接。左侧用标签色、名称和 `用户@主机:端口` 识别目标，右侧显示认证方式以及「连接」「编辑」。工具栏保留新建、导入和导出；尚无主机时，可直接添加第一台主机或导入 JSON。

## 新建与编辑

两个入口共用居中缩放弹窗，从触发按钮的位置展开。表单参考 `image1.png` 的左侧分组标签和固定底栏，依次填写标识、连接、登录，再测试连接。切换认证方式会显示相应的密钥或密码字段；窗口较矮时表单可滚动，取消、保存始终位于底栏。编辑已有连接时，删除入口位于左下角，仍需二次确认。

测试通过后才能保存；修改连接地址、端口或登录凭据后需重新测试，修改名称或颜色不需要。点击遮罩不丢弃草稿，取消或 Esc 放弃修改。颜色选择器、诊断窗口先于编辑器关闭。返回列表时恢复触发按钮焦点，若该按钮已不存在则聚焦「新建主机」。

连接诊断弹窗通过消息提示显示表单校验错误和测试结果。测试中可点「取消测试」；校验失败或测试结束后，点「返回编辑」继续修改当前草稿。

## 实现与验证

| 文件 / 函数 | 职责 |
| --- | --- |
| `internal/workspace/profiles.go` · `profiles` | 工具栏、列表数据、打开编辑器及恢复焦点。 |
| `internal/workspace/profile_list.go` · `profileRow`、`hostListEmpty` | 主机行、连接与编辑操作、首次使用入口。 |
| `internal/workspace/host_editor.go` · `hostEditorDialog`、`hostEditorForm` | 新建 / 编辑共用表单、认证字段、测试和保存。 |
| `internal/workspace/host_editor_layout.go` · `hostEditorHeader`、`hostEditorSection` | 标题和分组布局。 |
| `internal/workspace/zoom_dialog.go` · `zoomDialog.Render` | 居中模态层、遮罩、缩放动效和尺寸约束。 |
| `internal/workspace/host_test_dialog.go` · `hostTestDialog.node`；`internal/workspace/host_delete.go` · `deleteHostButton` | 嵌套的测试结果与删除确认。 |
| `app_test.go` · `TestWorkspace` | 验证新建和编辑弹窗居中、认证切换、颜色选择器、测试后保存、列表刷新及取消修改。 |

运行 `go test ./...`。在 macOS 上运行 `go tool nsgo test -target macos -run '^TestWorkspace$'` 可同时生成 `host-editor.png` 与 `host-cards.png` 原生截图。
