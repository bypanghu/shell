# 发布安装包

推送到 `main` 且构建成功后，GitHub Release 会列出各平台的安装文件及同名的 `.sha256` 文件，不再用 ZIP 包裹应用。当前 `nsgo.yaml` 只配置了 Apple Silicon：下载 `.dmg` 和 `.dmg.sha256` 到同一目录，运行 `shasum -a 256 -c shell-<版本>-macos-arm64.dmg.sha256`（替换实际版本号），看到 `OK` 后打开 DMG 安装。

## 实现与验证

- `.github/workflows/macos.yml` 的 `build` 任务运行 `go test ./...`，然后用 `go tool nsgo build` 生成 `.app` 和 DMG。它检查应用签名、版本号、镜像完整性及 SHA-256，再将 `dist/releases/` 中的 DMG 和校验文件交给发布任务。
- 同文件的 `release` 任务下载 `release-*` 构建产物，校验 SHA-256，并把每个文件作为独立附件发布。若新增 Windows 构建，让对应任务上传名为 `release-windows-<架构>` 的产物，内含 `.exe` 和同名 `.exe.sha256`，并将该任务加入 `release.needs`；无需修改发布命令。各平台的文件名应包含平台和架构，避免合并时重名。
- 本功能不涉及 Go 函数，无新增测试函数。打包检查由工作流中的 `codesign`、`PlistBuddy`、`hdiutil verify` 和 `shasum` 执行；上传前由 `sha256sum --check` 再次验证。
