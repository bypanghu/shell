# 发布安装包

推送到 `main` 且构建成功后，GitHub Release 会列出各平台的安装文件及同名的 `.sha256` 文件，不再用 ZIP 包裹应用。当前工作流按 `mygo.json` 只发布 Apple Silicon 版本：下载 `.dmg` 和 `.dmg.sha256` 到同一目录，运行 `shasum -a 256 -c shell-<版本>-macos-arm64.dmg.sha256`（替换实际版本号），看到 `OK` 后打开 DMG 安装。

## Developer ID 签名与 Apple 公证（可选）

需要有效的 Apple Developer Program 会员资格。GitHub 仓库 **Settings → Environments** 中创建 `macos-release`，把 Deployment branches and tags 限制为分支 `main`，并保护 `main`。以下内容全部放在该环境的 **Environment secrets**，不要提交到 Git、写入日志或放入普通 CI 环境。

| Secret | 值 |
| --- | --- |
| `MACOS_CERTIFICATE_P12_BASE64` | 在「钥匙串访问 → 我的证书」导出 **Developer ID Application** 证书及其私钥为加密 `.p12`（不是 Apple Development 或 Developer ID Installer）。在自己的 Mac 上用 `base64 -i signing.p12 \| pbcopy` 复制后粘贴。 |
| `MACOS_CERTIFICATE_PASSWORD` | 导出 `.p12` 时设置的密码。 |
| `NOTARY_KEY_P8` | 同团队 App Store Connect → 用户和访问 → 集成中生成的团队 API 密钥，赋予可提交公证的 Developer 角色。粘贴下载的 `.p8` 完整内容，保留头尾与换行。 |
| `NSGO_NOTARY_KEY_ID` | 该 API 密钥的 Key ID。 |
| `NSGO_NOTARY_ISSUER` | 团队 API 密钥页面的 Issuer ID（不是 Apple Team ID）。 |

PR 和非 `main` 分支使用 `ci` 环境，仅做 ad hoc 构建验证，不发布。推送到 `main` 后，`.github/scripts/sign-macos.sh` 检查上述五项配置：

- 任一项未设置或为空：脚本提示缺失项并正常退出。工作流改用 ad hoc 签名，跳过公证及其校验，其他检查通过后照常发布。首次打开应用时可能被 macOS 拦截。
- 配置齐全：脚本在临时钥匙串中导入证书，调用 MyGo 签署应用与 DMG、等待 Apple 公证并装订票据，成功后输出 `notarized=true`。`cleanup` 在退出时清理私钥文件和钥匙串。工作流额外运行 `stapler validate` 和 `spctl --assess`。签名、公证或校验失败都会阻止发布。

`release` 任务根据 `build` 的 `notarized` 输出在发布说明中标明公证状态。

## 实现与验证

- `.github/workflows/macos.yml` 的 `build` 任务运行 `go test ./...`，然后用 `go tool mygo build -platform darwin/arm64` 生成 `.app` 和 DMG。它检查包内的 Ghostty VT 动态库、应用签名、版本号、镜像完整性及 SHA-256，再将 `dist/releases/` 中的 DMG 和校验文件交给发布任务。
- 同文件的 `release` 任务下载 `release-*` 构建产物，校验 SHA-256，并把每个文件作为独立附件发布。若新增 Windows 构建，让对应任务上传名为 `release-windows-<架构>` 的产物，内含 `.exe` 和同名 `.exe.sha256`，并将该任务加入 `release.needs`；无需修改发布命令。各平台的文件名应包含平台和架构，避免合并时重名。
- 本功能不涉及 Go 函数，无新增测试函数。打包检查由工作流中的 `codesign`、`PlistBuddy`、`hdiutil verify` 和 `shasum` 执行；上传前由 `sha256sum --check` 再次验证。
