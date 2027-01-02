# 架构与实现思路

SJTU-MCP 将桌面界面、命令行和 stdio MCP Server 打包成一个 Go 可执行文件。每个 Agent 按需启动自己的 MCP 进程，共用本机登录状态，无需桌面窗口常驻。

```text
┌───────────────────┐          stdio          ┌──────────────────┐         HTTPS / IMAP         ┌──────────────┐
│  Codex / Claude   │ ◄─────────────────────► │                  │ ◄──────────────────────────► │  交大校园服务  │
│  Cursor / Dela …  │    JSON-RPC 工具调用      │     SJTU-MCP     │          实时在线查询          │  账号与公开   │
└───────────────────┘                         └────────┬─────────┘                              └──────────────┘
                                                       │
                                            加密读写 + 跨进程文件锁
                                                       ▼
                                          ┌────────────────────────┐
                                          │  系统钥匙串 + 本地密文   │
                                          │  ~/.sjtu-mcp/          │
                                          └────────────────────────┘
```

账号服务按需解密对应服务的凭据。公开网页查询使用独立的无 Cookie 请求，不跟随重定向，不参与账号状态检查。Agent 收到查询结果，配置中不含登录凭据。

> 本文只阐述顶层架构、模块边界与核心机制。单服务上游接口细节见 [账号服务实现笔记](services/account.md) 和 [公开服务实现笔记](services/public.md)；发版与 CI 流程见 [自动检查与发布](release.md)；开发与验证步骤见 [贡献指南](../CONTRIBUTING.md)。

---

## 分层与模块边界

源码按职责拆在 `cmd/` 和 `internal/` 下，保持单向依赖，界面层与底层鉴权彻底分离：

| 目录 | 职责 |
| --- | --- |
| `cmd/sjtu-mcp/` | 唯一可执行入口，根据参数与标准输入输出形态路由到 MCP、GUI 或 CLI |
| `internal/core/` | 本地安装与 PATH 注册、错误处理、系统钥匙串与加密凭据存储、Cookie 管理、教务网请求与 901 续期 |
| `internal/services/` | 账号服务、公开查询与本地校园网址目录，负责参数校验、筛选返回字段与纯文本格式化 |
| `internal/agents/` | 15 款 AI 客户端（含 Trae CN、Trae，Qoder 两版并存时另列 Qoder CN）的路径探测与 JSON / JSONC / TOML / YAML 无损合并导入 |
| `internal/mcpserver/` | 基于官方 Go MCP SDK（`github.com/modelcontextprotocol/go-sdk/mcp`）按服务注册工具并承载 stdio 传输 |
| `internal/webview/` | 教务网、第二课堂、交大问卷、传承交大的 jAccount 登录窗口，按站点限制跳转、读取登录结果与环境诊断 |
| `internal/cli/` | 命令行参数解析、无回显终端输入与子命令分发 |
| `internal/gui/` | MyGO 桌面窗口、Go 端 RPC 绑定（`mygo.Bind`）与通过 `go:embed` 打进二进制的静态前端 |

---

## 安全与依赖边界

- **公开与账号隔离**：公开查询只接收时钟和网络传输对象，不接收登录存储、Cookie 或邮件连接。账号服务复用 `account` 中的请求、下载和日历逻辑，每个服务只读取自己的凭据。
- **单一身份来源**：教务保留一份登录身份。[teaching_access.go](../internal/services/teaching/teaching_access.go) 同时决定工具说明中的适用身份和调用时的请求去向。一次调用在同一份登录状态上完成授权检查和请求；旧参数 `--graduate` 仅对支持它的学生查询生效，不改保存的身份。
- **静态边界检查**：[boundaries_test.go](../internal/services/boundaries_test.go) 检查生产代码的包引用和常见凭据误用。代码仍在一个进程内运行，检查无法隔离恶意代码；登录、凭据、工作流和发布规则的改动需要单独审查。
- **写入与外部副作用**：对于传承交大扣积分和交大问卷发布，在工具说明中提醒 AI 先取得用户明确同意，程序不弹确认框也不要求额外授权参数。执行时核对目标、防止重复提交，无法判断是否成功时如实说明。Canvas、选课社区及云盘的远端写入单独要求本机确认，按登录版本、目标、正文和文件摘要匹配一次性批准。审批记录使用服务密钥加密，三分钟内有效，下一次申请确认码时清理过期记录。

---

## 关键实现机制

### 1. 启动与本地安装

`cmd/sjtu-mcp/main.go` 按以下顺序选择运行方式：

| 启动方式 | 行为 |
| --- | --- |
| `mcp [--services 服务列表]`，或无参数且标准输入或输出接入管道 | 启动 stdio MCP，跳过安装，标准输出只写 JSON-RPC 消息 |
| 双击、终端无参数启动、`gui` 或 `install` | 打开桌面界面，`install` 直达「接入 Agent」 |
| 其他子命令 | 在终端执行，完成后退出 |

桌面端通过 MyGO 的 `RequestSingleInstanceLock` 只保留一个主窗口。重复启动时，已有窗口恢复并前置，`install` 还会切换到「接入 Agent」。命令行和 stdio MCP 进程独立运行。

Windows 发行版的 `sjtu-mcp.exe` 使用图形子系统，双击时系统不会分配终端。桌面快捷方式与 Agent 直接使用该文件。安装目录中的 `sjtu-mcp.com` 供终端优先调用，负责等待命令结束并返回退出码。正式版经 MyGo NSIS 向导安装到 `%LOCALAPPDATA%\Programs\SJTU-MCP`（支持自选目录），卸载只清理已知程序文件、快捷方式和程序添加的 PATH 项，保留 `~/.sjtu-mcp/` 下的个人数据。

macOS 和 Linux 首次打开桌面窗口或运行命令行时，`internal/core/install.go` 将程序安装到 `~/.sjtu-mcp/bin/`（macOS 内含 `SJTU-MCP.app` 并以相对符号链接暴露 `bin/sjtu-mcp`）。所有平台指定 `SJTU_MCP_HOME` 时都只安装到其 `bin/` 子目录并跳过 PATH 设置。同一时间只有一个进程更新本地副本，更新前核对版本与 SHA-256 摘要。

桌面页面加载后按偏好后台检查正式版，经 [MyGo Updater](https://github.com/egoist/mygo/blob/v1.0.0-beta.19/docs/updates.md) 在本机副本所在目录内完成验签替换，手动重启由用户触发，不打断运行中的 MCP 进程。

### 2. 独立窗口登录与身份隔离

桌面端和命令行共用 `internal/webview/login.go`。每次 jAccount 登录创建一个 `mygo.NewEphemeralSession()` 临时会话，并设置 `Untrusted`，禁止外部网页调用桌面端 Go 方法。主窗口只允许跳转到内置目标站点和 jAccount；窗口关闭时清理临时数据，取消或验证失败时保留原有连接。

各账号服务保持独立鉴权：

- **教务网、第二课堂、交大问卷、传承交大**：经独立 jAccount 窗口完成站点认证，分别按站点提取受限 Cookie 或令牌，经在线验证后独立加密保存。
- **Canvas、选课社区**：个人令牌在线校验。
- **Canvas 和交大云盘扫码登录**。CLI 或桌面端通过 HTTPS 和 WebSocket 获取 jAccount 二维码。组合登录只在当次流程内复用内存中的 Cookie。长期保存的是经校验的 Canvas 个人令牌和云盘用户令牌，云盘访问令牌按需获取。
- **水源社区**：一次性 RSA-2048 OAEP（SHA-1）密钥协商，仅申请只读权限。
- **交大邮箱**：强制 TLS 校验的只读 IMAP（`EXAMINE`），不改变已读状态。

各服务的具体端点、字段与特殊边界见 [账号服务实现笔记](services/account.md)。

### 3. 本地加密隔离与多进程一致性

本机可能同时运行多个 Agent 进程（各自持有一个 `sjtu-mcp` stdio 子进程），用户也可能在桌面界面随时退出或切换账号。存储层通过三层机制保证一致性：

1. **按服务隔离密钥**：每项服务使用独立的系统钥匙串密钥（通过 `mygo.Secrets` 接入 Windows 凭据管理器、macOS 钥匙串与 Linux Secret Service）和独立的 AES-256-GCM 密文文件，并以服务名作为附加认证数据（AAD），防止文件篡改或跨服务替换。
2. **短锁快照**：查询前短暂加跨进程文件锁（`flock`）读取快照，网络请求期间不持锁，避免多进程互相阻塞。
3. **登录版本号复核**：每次成功登录都会写入新的随机 `loginID`。多步查询在同一份登录状态下完成，网络请求结束后重新加锁核对登录版本号，发现退出或换号就丢弃结果。

### 4. 同源服务层与安全错误收敛

CLI、MCP Server 与 GUI 全部共用 `internal/services` 和 `internal/core`。上游网络错误、非预期 HTTP 状态或敏感请求头统一在 `core.SafeFailure` 收敛为面向用户的安全错误码与中文提示，避免把 Cookie、令牌或原始服务端堆栈带入模型上下文。

各服务的上游数据源与解析细则见 [账号服务实现笔记](services/account.md) 与 [公开服务实现笔记](services/public.md)。

### 5. 工具目录、按服务裁剪与 Agent 配置

`internal/services/tool_catalog.go` 按显示顺序汇集各服务 `tools.go` 中的分类、服务标识和工具说明，桌面搜索、命令行 `tools`、官网能力清单与 `config --services` 共用同一份目录。`public` 包含全部公开服务与校园网址；`teaching` 与公开的 `jwc` 各自独立。

桌面预览、客户端导入和 `sjtu-mcp config` 共用 `Store.ServerCommand()` 与 `ScopedServerCommand`，默认指向本机安装副本。`mcp --services` 在启动时校验列表，只将命中的工具注册到[官方 Go SDK 的 AddTool](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk/mcp#AddTool)，其余工具在该进程内既不会列出也无法调用；该参数不改变钥匙串权限或其他进程。

导入器支持 JSON、JSONC、TOML 和 YAML 无损合并，仅在已有 `sjtu` 条目使用相同程序和标准参数时更新工具范围，其余条目原样保留。`TestServiceToolsMatchMCP`、`TestToolCatalogAndSelection` 与 `TestBinaryCLIAndStdioMCP` 负责校验目录一致性与未启用工具拦截。

---

## 刻意保持的边界

- **下载范围**：邮件附件和培养方案单文件上限 50 MiB，Canvas 单份文档和传承交大资料上限 100 MiB，整课批量下载单文件上限 1 GiB，MP4 和云盘文件上限 16 GiB，个人日历导出单文件上限 8 MiB。均先写临时文件，再用硬链接创建最终文件，避免覆盖同名文件。培养方案只接受当前查询页列出的附件，根据内容识别 PDF 或 DOCX，调用方不能指定下载网址或本地路径。
- **请求去向**：本机直接向对应的学校站点或社区内容提供方发起请求。SJTU-MCP 没有代用户查询校园数据的中转服务器。
- **实时查询**：不在磁盘缓存课表、成绩或邮件正文。教务工具只返回所需字段。GPA 工具先读取学校的默认统计规则，收到统计成功的确认后再读取个人结果。

## 代码来源

本次新增的校园服务参考并移植自 [Uniseem/sjtu-canvas-mcp](https://github.com/Uniseem/sjtu-canvas-mcp/tree/7e899ddf69a5677df2d9df1710f9ae3e3ec57604)，保留其 [MIT 许可](licenses/sjtu-canvas-mcp.txt)。
