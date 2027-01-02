# 贡献指南

感谢参与 SJTU-MCP 的开发与维护。提交改动前，请先阅读 [架构与实现思路](docs/architecture.md) 了解模块边界与设计原则。

---

## 本地开发环境

项目使用纯 Go（`1.27.3` 及以上，见 [go.mod](go.mod)）与 [MyGO](https://github.com/egoist/mygo) 构建，默认无需 CGO、无需 Node.js，也无需安装前端构建链。

开发时可将 `SJTU_MCP_HOME` 设为独立的绝对路径，程序只安装到该目录的 `bin/` 下，跳过 PATH 和 Shell 配置。测试登录时，Agent 也需设置相同的环境变量。

### 目录结构

```text
cmd/sjtu-mcp/       # 单二进制入口（自动区分 stdio MCP / 桌面 GUI / CLI）
internal/
├── core/           # 本地安装、错误处理、凭据存储、教务网请求与 901 续期
├── services/       # 按服务标识分包，公开查询与账号服务分开提供依赖
├── agents/         # 15 款 AI 客户端自动探测与 JSON/JSONC/TOML/YAML 无损合并导入
├── mcpserver/      # 按服务注册 stdio 工具，使用官方 Go MCP SDK
├── webview/        # 教务网、第二课堂、交大问卷和传承交大的独立 jAccount 登录窗口与诊断
├── cli/            # 命令行参数解析、隐式密码输入与非交互子命令分发
└── gui/            # MyGO 桌面窗口、Go RPC 绑定与内嵌静态前端（go:embed）
locales/            # 本地化文案（zh-Hans.json 与生成文件 catalog_gen.go）
testdata/tools/     # MCP 工具契约基准 JSON（TestToolContracts）
docs/               # 架构说明、能力清单、命令行速查、服务实现笔记（services/）与发版手册（release.md）
scripts/            # 打包、发布、更新测试、Windows 安装器与 PR 影响范围脚本
```

### 常用开发命令

```sh
go test -count=1 -vet=all ./...          # 全量回归，含命令行和 stdio 实测
go vet ./...                             # 静态检查
go build -o bin/sjtu-mcp ./cmd/sjtu-mcp  # 编译单个可执行文件（Windows 为 bin/sjtu-mcp.exe）
go run ./cmd/sjtu-mcp                    # 直接启动桌面界面
go run ./cmd/sjtu-mcp doctor             # 直接运行 CLI 子命令
```

---

## 按服务开发与文档同步

一个 PR 尽量只服务于同一个主题，修改单个校园服务时保持改动范围收敛：

| 需要做的事 | 对应位置 |
| --- | --- |
| 修改请求、解析、格式化与单测 | `internal/services/<服务标识>/` |
| 调整桌面与命令行的工具简介 | 同目录的 `tools.go` |
| 修改命令行参数、帮助与反例 | `internal/cli/<服务标识>.go` 与对应测试 |
| 修改 MCP 输入、说明、读写标记与调用 | `internal/mcpserver/<服务标识>.go` 与对应测试 |
| 核对 MCP 工具对外契约 | `testdata/tools/<服务标识>.json` |
| 同步面向用户的服务与工具清单 | [docs/capabilities.md](docs/capabilities.md)（或该服务自己的 `README.md`） |

- `internal/cli` 中的 `TestReadmeMatchesToolCategories` 会校验 [docs/capabilities.md](docs/capabilities.md) 的分类标题下是否收录了全部服务标识和工具名，新增或改名工具时需同步更新。
- 只有有意变更 MCP 工具对外定义时，才更新对应服务的契约基准，并核对 diff：
  ```sh
  go test ./internal/mcpserver -run '^TestToolContracts$' -args -update-service=<服务标识>
  git diff -- testdata/tools/<服务标识>.json
  ```
- 涉及登录、凭据、写入操作、工作流或发布规则的改动需要单独审查；公开服务不得依赖登录态或凭据包（由 `internal/services/boundaries_test.go` 校验）。

更多边界说明见 [docs/architecture.md](docs/architecture.md#安全与依赖边界)；单服务上游接口细节见 [docs/services/account.md](docs/services/account.md) 与 [docs/services/public.md](docs/services/public.md)；发版与 CI 流程见 [docs/release.md](docs/release.md)。

---

## 图标与安装包资源

应用图标以 [internal/gui/web/favicon.svg](internal/gui/web/favicon.svg) 为源文件。修改后运行 `go generate ./internal/gui`（需要 Node.js 和 `npx`），可生成带底桌面图标 `icon`、透明底深色轮子 `wheel-ink`、透明底白色轮子 `wheel-white` 的 SVG 和 PNG。桌面界面的 UI 与服务图标来自 Phosphor Icons（见 [internal/gui/web/src/utils/icons.js](internal/gui/web/src/utils/icons.js)），AI 客户端品牌图标位于 `internal/gui/web/assets/agents/`。

Windows 的 `cmd/sjtu-mcp/icon_windows_amd64.syso` 同时包含图标和 [启动清单](internal/gui/app.manifest)。只修改清单时，运行 `go generate -run go-winres ./internal/gui` 并提交更新后的资源文件。日常编译直接使用仓库中的资源。

Windows 安装包由 [MyGo](https://github.com/egoist/mygo/blob/v1.0.0-beta.19/docs/distribution.md#the-installer) 和 NSIS 生成。[构建脚本](scripts/mygo-updates.mjs) 通过 `NSISCONFDIR` 加载 [首页配置](scripts/windows/nsisconf.nsh)。安装和卸载步骤见 [scripts/windows-installer.nsh](scripts/windows-installer.nsh)。首屏和完成页的背景由 [scripts/windows/artwork.html](scripts/windows/artwork.html) 中的 `header` 和 `aside` 分别渲染成 24 位 BMP，文字标志采用官网同款 [Archivo 700](scripts/windows/OFL.txt)。更改后请同步更新两个位图。

---

## 提交 PR 与本地自检

提交前按 [PR 模板](.github/pull_request_template.md) 填写影响范围、是否涉及登录与验证结果，并在正文中保留一个 `yaml sjtu-scope` 代码块（说明见 [scripts/prscope/README.md](scripts/prscope/README.md)）：

```sh
go run ./scripts/prscope -base origin/main
```

与 CI 工作流 [.github/workflows/check.yml](.github/workflows/check.yml) 对齐的常用检查项：

```sh
gofmt -l .
go mod tidy -diff
go mod verify
go test -count=1 -vet=all ./...
node scripts/test-updates.mjs
```

如果改动了前端 JS、发布脚本或工作流，也请一并运行：

```sh
node --check scripts/pack-npm.mjs scripts/sjtu-mcp.cjs scripts/mygo-updates.mjs scripts/macos-dmg.mjs scripts/homebrew-formula.mjs
node --check internal/gui/web/src/*.js internal/gui/web/src/*/*.js
node --test scripts/r2-retention.test.mjs scripts/r2-upload.test.mjs scripts/release-catalog.test.mjs scripts/homebrew-formula.test.mjs scripts/macos-dmg.test.mjs
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
```

- 改动本地化文案后，使用 `go.mod` 中对应版本的 `mygo` CLI 运行 `mygo i18n check -generated` 确认生成文件一致。
- 每项新功能须用本次 PR 的代码在本地命令行实测；需要登录时使用本人账号，并在 PR 中明确区分已实测身份与未覆盖身份。
- 粘贴命令输出前务必移除账号、凭据、个人信息与私密链接，不要上传原始日志或抓包。
