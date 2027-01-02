---
name: deslopify
description: 对 SJTU-MCP 的服务包、公共模块、多端入口、测试与发布脚本执行只读简化巡检（survey），或在维护者选定条目后按仓内规范落地实现。适用于“deslopify / 代码去冗余 / 简化巡检 / 再看一轮 / 落地选中的简化项”；不适用于常规新功能开发或纯格式化。
---

# Deslopify

## 巡检（Survey）

对简化请求（包括“再看一轮”“看看哪里能瘦身”）默认执行只读巡检，不修改工作区，也不在仓库中创建报告文件。默认检查最新的上游 `main` 提交（网络可达时先 `git fetch`），或检查调用方指定的目标（例如单个校园服务切片、公共内部模块、前端/构建脚本，或某个 PR 从 merge base 到 head 的 diff）；目标与当前检出分支不同时，直接通过 `git` 读取目标树而不切换分支，并记录精确的短 SHA。开放式巡检默认锚定一个内聚切片——例如一两个校园服务连同其 `tools.go`、`internal/cli/<服务标识>.go`、`internal/mcpserver/<服务标识>.go`、`testdata/tools/<服务标识>.json` 与测试，或一个独立子系统（`internal/core`、`internal/webview`、`internal/agents`、`internal/gui`、`scripts/`）；证据指向别处时，主动跳出上一轮看过的模块。在重提或上报建议前，先核对近期合并、相关未关闭 PR/Issue 及维护者给出的评审结论，避免翻旧账或重复报告已有定论的取舍。

跳出增量提交留下的历史惯性，对照 `AGENTS.md`、`CONTRIBUTING.md` 与 `docs/architecture.md` 从全局审视目标切片。增量改动常遗留拼凑状态、重复校验、防御性胶水或只服务单次调用的过早抽象，只有从整体读才能看清。追求更清晰的心理模型、更直接的控制流和更少的偶然复杂度，并按文件角色理解“更简洁”：`internal/core`、`internal/webview` 与 `internal/services/account` 追求紧凑的安全、凭据、会话与多进程锁不变量；`internal/services/<服务标识>`、`shared` 与 `campuslife` 追求在未知输入边界处一次校验、清晰的解析与纯文本格式化契约，不把单次使用的逻辑提前抽成辅助函数；`cmd/sjtu-mcp`、`internal/cli`、`internal/mcpserver`、`internal/agents` 与 `internal/gui` 追求薄委托、单一状态/目录真相源与最少的跨入口胶水；`*_test.go`、`internal/services/servicetest` 与 `scripts/` 追求高信号、一眼可信的回归断言与直接的夹具设置。只要能消除真实摩擦或揭示更强的不变量，局部内部清理与更深的数据表示、模块边界或对外契约重设计均在范围内。合并重复代码时以共享领域不变量而非表面相似为准；移除或内联任何分支、包装或辅助函数前，必须追问会破坏什么具体契约，并沿真实调用方与可观测测试一路核实；跳过已被 `gofmt` / `go vet` 覆盖的纯样式改动。

可参考的起始透镜（非穷举清单）：

- **服务隔离与共享边界**：对照 `internal/services/boundaries_test.go` 与 `internal/services/client.go`，核对公开服务与账号服务的隔离（公开服务只接收时钟和无 Cookie、无自动重定向的 `shared.Public`，不得触碰 `core.Store` 或凭据）以及显式服务间依赖表。抽取或保留 `shared`、`account`、`campuslife` 中的共用逻辑前，确认各调用方共享的是同一领域不变量（如 `core.SafeFailure` 错误收敛、HTML/分页清理、统一下载与日历导出），避免引入隐式耦合或单次包装层。
- **凭据、多进程会话与安全护栏**：追踪 `internal/core/store.go` 与 `internal/services/account` 中的按服务隔离密钥（`mygo.Secrets` + AES-256-GCM AAD）、`flock` 短锁快照与请求后 `loginID` 复核、教务 `901` 续期与 `internal/services/teaching/teaching_access.go` 的 `student`/`graduate`/`teacher` 单一权限源（含一次性 `--graduate` 覆盖不写回 `CookieJar`）、`internal/webview` 临时 `Untrusted` 会话的跳转白名单，以及下载链路（不跨站带 Cookie/令牌、大小与格式核对、先写临时文件再硬链接防覆盖）。简化这类防御分支、锁边界、错误脱敏或跳转校验前，必须先查对应代码块的 commit/PR 历史，避免把刻意保持的安全护栏误当作样板代码删掉。
- **多入口单一真相源与对外契约**：从调用方视角横向排查 `tool_catalog.go` 与各服务 `tools.go`、`internal/mcpserver` 工具注册（`--services` 裁剪、读写与破坏性标注、`testdata/tools/<服务标识>.json` 契约）、`internal/cli` 参数解析与帮助输出（包括 `--help` 不触发登出或联网）、`internal/agents` 多格式（JSON/JSONC/TOML/YAML）无损合并、`internal/gui`（Go RPC 绑定、更新验签与零构建原生 ES Module 前端）、`cmd/sjtu-mcp` 单二进制路由（及 Windows `.exe`/`.com` 启动策略）和 `docs/capabilities.md`，识别跨入口状态漂移、边界内重复验证或冗余适配胶水。
- **测试信噪比与脚本/打包胶水**：用 `AGENTS.md` 的测试标尺审视 `*_test.go`、`internal/services/servicetest` 与 `scripts/`（`prscope`、`mygo-updates`、`r2-*`、`release-catalog`、`pack-npm` 及 Windows 安装器脚本）：标出断言 `className`/样式/文案或私有实现细节的脆弱测试、墓碑测试（仅断言已删功能继续不存在）、与 `TestToolContracts` / `TestServiceBoundaries` / `TestReadmeMatchesToolCategories` / `TestBinaryCLIAndStdioMCP` 重复的低价值单测，以及与 `.github/workflows/check.yml` / `release.yml` 脱节的过时脚本胶水。
- **文档克制与仓内红线**：遵守 `AGENTS.md` 仅允许人类维护、`README.md` 未经用户许可不得改动的约束；文档只维护顶层设计或必要的清单同步（如 `docs/capabilities.md`），不提出把实现细节写入文档、堆砌解释性注释或顺带翻新无关代码的建议。

在对话开头注明巡检所依据的短 SHA、精确范围以及本轮的侧重点或约束。按收益排序列出值得推进的发现，将直接的内部简化和低价值测试清理，与涉及模块边界、安全模型或 MCP/CLI 对外契约的较大提案分开呈现。每条发现给出：现有代码与调用点、结合该文件角色为何更简洁、建议的简化或重设计方案、对 MCP 契约 / CLI / GUI / 教务身份 / 文档或安全边界的影响，以及用于区分正确改动的观测行为或测试；注明精确文件路径、行号范围、符号名及相关 PR 或 commit。疑似正确性或安全 bug 单独列出，并标明哪些已验证、哪些尚未验证（例如依赖线上校园接口、特定教务身份或非当前平台的行为）。空清单或精简清单同样是有效结果。报告完成后结束本轮巡检。

## 落地选中项（Implement selected findings）

当维护者选定条目准备提 PR 时，将选中条目及其评审约束完整带入实现。默认在一个 PR 中**每个选中项对应一个内聚、可独立审阅的 commit**，不在提交历史中保留试错过程；若维护者要求拆分 PR 则按指示拆分。Commit 信息遵循常规规范，不写入“第一轮”“批次”等无效过程信息。严格遵守 `AGENTS.md` 与 `CONTRIBUTING.md`（不直接编辑 `AGENTS.md`，未经明确许可不改 `README.md`，不触碰工作区中非本次参与的他人改动）。

按改动面执行对应的仓内检查：基础运行 `gofmt -l .`、`go mod tidy -diff`、`go mod verify`、`go test -count=1 -vet=all ./...` 与 `go run ./scripts/prscope -base origin/main`；仅在有意变更 MCP 工具对外定义时运行 `go test ./internal/mcpserver -run '^TestToolContracts$' -args -update-service=<服务标识>` 并逐行核对 `git diff -- testdata/tools/<服务标识>.json`，同步更新 `docs/capabilities.md`；改动前端 JS、发布脚本、更新链路、工作流或本地化文案时，补跑 `CONTRIBUTING.md` 与 `.github/workflows/check.yml` 对应的 `node --check`、`node --test`、`node scripts/test-updates.mjs`、`actionlint` 或 `mygo i18n check -generated`。修复疑似 bug 前，先用最小回归测试复现并验证修复；其余场景仅在存在未覆盖的可观测回归风险时补测试，并清理本轮选中的冗余或过时测试。

PR 正文按 `.github/pull_request_template.md` 保留准确的 `yaml sjtu-scope` 声明（提交前可用 `go run ./scripts/prscope -base origin/main -body <pr.md> -strict` 校验）。涉及线上校园服务行为或教务权限变化时，按实测要求在结果中明确区分已实测身份与未覆盖身份，并彻底移除账号、凭据、个人信息与私密链接。最后返回 PR、commit 列表、影响范围核对与验证结果（注明受限于环境、平台或账号而跳过的检查项）供审阅。
