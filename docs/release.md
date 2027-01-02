# 自动检查与发布

本文是 SJTU-MCP 跨主仓库、[官网（sjtu-mcp-site）](https://github.com/Dela-Agent-Project/sjtu-mcp-site)、R2 与 npm 的检查与发版说明。返回 [架构与实现思路](architecture.md) · [贡献指南](../CONTRIBUTING.md)。

---

## 自动检查

[check.yml](../.github/workflows/check.yml) 按代码进入主分支的阶段分配测试机器。普通分支和 PR 更新时，各自取消过时的运行。手动检查与自动检查分开排队。

| 触发方式 | 检查内容 |
| --- | --- |
| 普通分支推送 | Linux 上运行全部静态检查、Go 包测试、CLI、MCP 和升级回归 |
| PR、合并队列或手动运行 Check SJTU-MCP | Linux、Windows、macOS 完整检查，以及 Windows 安装向导和静默安装。PR 检查与目标分支合并后的代码 |
| 推送到 `main` | 对正式提交运行同样的完整检查。每个提交单独保留结果，供对应版本的标签核对 |

单独验证尚未开 PR 的分支，可在 GitHub Actions 中选择 Check SJTU-MCP → Run workflow，或运行 `gh workflow run check.yml --ref 分支名`。普通分支和手动检查结果均不能用于发布。

- Linux 统一检查 Go 格式、依赖文件、模块完整性和工作流语法。
- Linux、Windows 和 macOS 分别运行 `go test -count=1 -vet=all ./...`。其中 `TestBinaryCLIAndStdioMCP` 会关闭 CGO，编译本机程序并运行命令行和 MCP 测试。
- Windows 还会设置 `SJTU_MCP_LIVE_WEBVIEW=1`，在常规测试之后用真实窗口验证页面加载、导航和缩放。
- 三个平台均用 Node.js 24 运行 `node scripts/test-updates.mjs`。它在临时目录和本机回环地址上测试真实签名升级、拒绝异常包、保留新版与 Agent 路径。Windows 还会用隐藏窗口验证后台自动安装和偏好设置。测试使用一次性密钥。

---

## 发布流程

推送版本标签或手动发布已有标签时，[release.yml](../.github/workflows/release.yml) 会查找 `main` 上同一提交的检查记录。检查尚未完成时等待，只有成功才能打包。发布流程用同一批程序生成六份手动下载包（Windows 安装向导、Windows 单文件及四个 macOS / Linux 压缩包）、校验值、官网 `latest.json` 和五份独立的 MyGo 更新包。

预发布版跳过 R2，仅上传 GitHub 附件，不改官网。正式版上传前检查官网与五份更新清单，拒绝回退到旧版本。[上传脚本](../scripts/r2-upload.mjs) 按固定文件名上传 6 个下载包、5 个更新包和 1 份官网能力清单，每批最多 3 个。任一包失败，本次不更新任何清单。全部成功后依次更新各平台清单、校验值和 `latest.json`，清单缓存 60 秒。清单逐个写入，中途失败时可能有部分平台已经更新。

---

## 官网能力清单同步

发布流程用隔离的数据目录运行已打包的 `sjtu-mcp tools --json`。[生成脚本](../scripts/release-catalog.mjs) 只选取服务和工具的公开说明，生成 `sjtu-mcp-v<版本>-tools.json`。超过官网读取上限 2 MiB 时，发布在上传前中止。账号服务中可以免登录使用的工具要标明 `NoLogin: true`，例如交大问卷的本机预览。

`latest.json` 只增加 `catalog` 摘要，包含文件名、大小、SHA-256 和服务、工具数量，以兼容只读前 64 KiB 的桌面版本。官网 Worker 从同一份正式版清单读取下载版本和工具目录（读取、缓存与回退行为见 [sjtu-mcp-site README](https://github.com/Dela-Agent-Project/sjtu-mcp-site#能力清单如何同步)）。运行 `node --test scripts/release-catalog.test.mjs` 可核对 CLI 和每项服务的工具基准。

---

## R2 保留与清理

R2 的 `app-locker-release/download/sjtumcp/` 只保留最新正式版的 19 个文件。历史安装包从 [GitHub Releases](https://github.com/Dela-Agent-Project/SJTU-MCP/releases) 下载。从 `latest.json` 上传成功开始计时，满 75 秒且 GitHub、npm 都发布成功后，[清理脚本](../scripts/r2-retention.mjs) 核对线上版本、各平台文件和 GitHub 归档。旧安装包和旧能力清单的 SHA-256 必须与 GitHub 一致。旧 MyGo 更新包由对应安装包生成，清理前也要确认该平台的安装包已归档。脚本只按完整文件名删除更早的正式版，保留其他文件，并重新列出对象核对结果。

若清理失败，可在 GitHub Actions 重试失败的任务。发布和清理共用同一并发组。同一时间发布一个版本，连续推送多个标签时，GitHub 默认只保留一个等待中的版本。排查时，`node --test scripts/r2-retention.test.mjs scripts/r2-upload.test.mjs` 在本地模拟正常发布、上传中断、回退、归档不符和删除失败，不访问真实存储桶。

---

## 安装包、更新签名与 npm 发布

[scripts/mygo-updates.mjs](../scripts/mygo-updates.mjs) 在 Windows 目标上先编译命令行入口，再用项目锁定版本的 `mygo build` 把入口嵌入图形程序。安装包、单文件、npm 和自动更新共用同一个可执行文件。其他平台沿用 `mygo_updates` 编译参数。检查工作流在 Linux 上构建测试安装包，再到独立的 Windows 环境中验证图形子系统、命令行退出码、安装、重复安装和卸载。升级 MyGo 时，需用上述测试一起核对编译参数和签名格式。

公钥固定在 `mygo.json` 的 `updates.publicKey`，GitHub Actions 只在签名步骤读取 `MYGO_UPDATER_PRIVATE_KEY`。发布时核对密钥是否配对，缺失或不匹配就中止。**请单独备份私钥，禁止提交。** 已安装的程序只接受原密钥签名的包。丢失原密钥时用户需要手动安装带新公钥的版本。

[scripts/pack-npm.mjs](../scripts/pack-npm.mjs) 将同一批 Go 程序装进 `sjtu-mcp` 包，并在写入包内 `README.md` 时把相对链接和图片重写为对应 `v<版本>` tag 的 GitHub / Raw 绝对 URL。[scripts/sjtu-mcp.cjs](../scripts/sjtu-mcp.cjs) 按本机平台启动程序并转发参数和输入输出。发布前先在独立目录安装并核对版本。GitHub Release 完成后，独立任务通过 [npm 可信发布](https://docs.npmjs.com/trusted-publishers/) 上传验证过的包。正式版使用 `latest`，预发布版使用 `next`。重试时若同一版本已存在，必须与待发布包的校验值一致。

## macOS 签名与公证

首次发布前，由仓库管理员在 **Settings → Environments** 创建 `macos-signing`，限制为分支 `main` 和标签 `v*`。多人协作维护时建议启用人工审批、禁止发起人自审并关闭管理员绕过；若由单人维护者自行推送发版标签，请勿启用禁止自审，以免阻塞自己的发版流程。审批人应核对标签指向已通过 main 检查的提交，审阅工作流与签名脚本。手动发布时选择 main 分支，再输入已有版本标签。普通 PR 检查只使用本机临时签名，不读取发布凭据。

在该环境的 **Environment secrets** 中配置以下五项。不要将证书包、密码和 API 密钥加入源码、工单、聊天或构建产物。

| Secret | 内容 |
| --- | --- |
| `MACOS_CERTIFICATE_P12_BASE64` | 含 Developer ID Application 证书、私钥和中间证书的 PKCS#12 文件，单行 Base64 |
| `MACOS_CERTIFICATE_PASSWORD` | PKCS#12 导出密码 |
| `APPLE_API_KEY_P8_BASE64` | App Store Connect 团队 API 私钥文件的单行 Base64 |
| `APPLE_API_KEY_ID` | 上述团队密钥的 Key ID |
| `APPLE_API_ISSUER_ID` | 团队的 Issuer ID |

凭据保管人可在本机将每项内容通过标准输入传给 `gh secret set 名称 --repo Dela-Agent-Project/SJTU-MCP --env macos-signing`。不要将密值写在命令参数中。仅管理员配置受保护环境后再注入。没有凭据时发布会停止。

1. 检查任务固定标签对应的提交，后续任务按同一 SHA 检出。macOS runner 为 arm64 和 amd64 分别构建应用包。签名步骤将证书导入临时钥匙串，启用 Hardened Runtime 和安全时间戳。退出时删除钥匙串和公证密钥临时文件。
2. 每个应用包单独提交给 Apple。只有返回 Accepted 才装订票据，且 `stapler staple` 会对 Apple CloudKit 票据传播延迟自动重试。打包后重新解压并执行签名、票据和 Gatekeeper 验证。公证失败或超时会输出 submission ID 及 Apple 公证日志（如有），查明原因后重跑。不要改成无签名发布。
3. Ubuntu 发布任务沿用原有文件名。手动下载包包含 `SJTU-MCP.app` 和指向包内程序的 `sjtu-mcp` 链接。npm 直接启动包内程序。MyGo 对已验证的单一应用归档签名，继续使用独立的更新密钥。上传重试优先只重跑失败的任务，避免为同一版本重新生成带时间戳的签名。
4. 本地安装保留整个签名包。版本来自签名覆盖的 `SJTUReleaseVersion`，不会修改 Info.plist 或在已签名包内写入校验文件。旧版单文件和旧应用包仍使用原有版本记录。macOS 上运行 `node scripts/test-updates.mjs` 可验证旧版升级、手动安装、签名与 Agent 命令路径。测试不提交 Apple 公证。

参考 [Apple 公证指南](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution) 和 [GitHub 环境保护](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)。
