# shell

这是一个 shell 的 app，采用 MyGo 开发，使用 github.com/egoist/mygo/ui 原生组件，不使用 WebView

MyGo 文档随固定版本的 Go 模块提供：查看 `go list -m -f '{{.Dir}}' github.com/egoist/mygo` 输出目录中的 `docs/ui/` 和 `docs/plugins/terminal.md`。

## 功能:

1：高性能的shell处理，支持自定义字体，自定义字体大小，选择复制，右键粘贴等等通用 shell 功能
2：macos 默认打开Local Shell
3：支持配置 ssh 客户端，支持保存，编辑，导入，导出，支持自定义颜色，label 等等

## 需求：

- 文件需要按照模块解耦，不要将所有功能都杂糅在一个文件里面
- 不要每个功能就创建一个 test，大型需求才需要创建测试脚本小型 UI 改动等不需要创建测试函数


## 文档

界面交互参考 [主题规范](docs/theme.md)；主窗口布局见 [自定义顶栏](docs/window-header.md)。
每次完成一个功能后。需要在 docs 中维护一份功能文档，标明实现代码，函数，已经测试函数在什么地方