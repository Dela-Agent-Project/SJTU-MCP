# 架构与实现思路

本文只讲 `sjtu-mcp` 背后的设计思想和几条核心实现路径，不展开逐行代码细节。

---

## 核心思想：凭据托管与单二进制收敛

给 AI 助手接入校园服务，常见做法是让每个 Agent 各自维护脚本和登录态。这样做有三个麻烦：登录要重复做、账号密码或 Cookie 散落在不同配置里、环境依赖（Node、Python、Playwright 浏览器）经常把不熟悉终端的同学挡在门外。

`sjtu-mcp` 的思路很直接：**用单个纯 Go 原生二进制统一托管校园账号鉴权与会话维护，对外同时提供桌面图形界面、命令行工具和标准的 stdio MCP Server。**

```text
┌───────────────────┐          stdio          ┌──────────────────┐         HTTPS / IMAP         ┌──────────────┐
│  Codex / Claude   │ ◄─────────────────────► │                  │ ◄──────────────────────────► │  交大校园服务  │
│  Cursor / Dela …  │    JSON-RPC 工具调用      │     sjtu-mcp     │          实时在线查询          │  (5 项独立)   │
└───────────────────┘                         └────────┬─────────┘                              └──────────────┘
                                                       │
                                            加密读写 + 跨进程文件锁
                                                       ▼
                                          ┌────────────────────────┐
                                          │  系统钥匙串 + 本地密文   │
                                          │  ~/.sjtu-mcp/          │
                                          └────────────────────────┘
```

Agent 只需要知道怎么拉起本机的 `sjtu-mcp mcp`，永远碰不到原始凭据；你在桌面界面或命令行登录一次，本机所有信任的 Agent 立刻共享这份连接状态，退出登录时也会在下次调用立即生效。

---

## 分层与模块边界

源码按职责拆在 `cmd/` 和 `internal/` 下，保持单向依赖，界面层与底层鉴权彻底分离：

| 目录 | 职责 |
| --- | --- |
| `cmd/sjtu-mcp/` | 唯一可执行入口，根据参数与标准输入输出形态路由到 MCP、GUI 或 CLI |
| `internal/core/` | 错误码与脱敏、系统钥匙串（`mygo.Secrets`）+ AES-256-GCM 凭据存储、RFC 6265 Cookie Jar、教务网请求与 901 续期 |
| `internal/services/` | 五项校园服务适配层与本地 11 项校园网址目录；负责入参校验、数据投影与纯文本格式化 |
| `internal/agents/` | 12 款主流 AI 客户端（含 Qoder CN）的路径探测与 JSON / JSONC / TOML / YAML 无损合并导入 |
| `internal/mcpserver/` | 基于官方 Go MCP SDK（`github.com/modelcontextprotocol/go-sdk/mcp`）注册 31 个工具并承载 stdio 传输 |
| `internal/webview/` | 基于 MyGO 原生临时 WebView 的教务网登录、HTTPS 升级规则、HttpOnly Cookie 过滤与环境诊断 |
| `internal/cli/` | 命令行参数解析、无回显终端输入与子命令分发 |
| `internal/gui/` | MyGO 桌面窗口、Go 端 RPC 绑定（`mygo.Bind`）与通过 `go:embed` 打进二进制的静态前端 |

---

## 几条关键实现路径

### 1. 单二进制的三形态路由

入口 `cmd/sjtu-mcp/main.go` 按确定顺序决定运行形态：

- 传入 `mcp` 子命令，或无参数启动且检测到 stdin / stdout 是管道（被 Agent 客户端拉起）时，直接运行 stdio MCP Server，stdout 只输出 JSON-RPC 协议帧，不混入任何界面或日志字符。
- 无参数从终端或文件管理器启动，或显式运行 `gui` / `install` 时，启动 MyGO 桌面窗口（`install` 直接定位到「接入 AI 助手」页）。
- 其余参数进入纯 CLI 分发，执行完毕后立即退出，不拉起 GUI 事件循环。

### 2. 原生临时 WebView 完成教务网登录

教学信息服务网没有对个人开放的 OAuth 接口，需要完整走完 jAccount 网页认证并取得包含 `HttpOnly` 在内的受限域 Cookie。过去依赖外部 Playwright / Chrome 既重又脆弱；改成 MyGO 后，登录直接在系统自带的原生 WebView 中完成：

1. 通过 `mygo.NewEphemeralSession()` 创建完全隔离的临时会话，并标记页面为 `Untrusted`，既不读取用户日常浏览器 Cookie，也禁止外部网页接触任何桌面端 Go RPC 绑定。
2. 借助 `mygo.CompileContentRules` 注册 `make-https` 规则，并辅以 `OnWillNavigate` 白名单拦截：只允许停留在 `i.sjtu.edu.cn` 与 `jaccount.sjtu.edu.cn`，且在教务网回调跳转 `http://i.sjtu.edu.cn/...` 时在发出明文请求前强制升级为 HTTPS。
3. 认证成功落回教学信息服务网后，通过原生 `sess.Cookies.List` 提取包含 `HttpOnly` 的受限域会话 Cookie，立刻在线请求课表接口验证有效、加密落盘，并销毁窗口同时调用 `sess.ClearData(SiteDataAll)` 清空临时数据。
4. 日常查询遇教务网 `901` 会话失效时，底层 `TeachingPost` 利用已存的 jAccount Cookie 静默执行一次单点登录续期并重放原请求；续期失败或发生跨域跳转即中止，不陷入循环。

其他四项服务保持各自独立鉴权：Canvas 与选课社区走个人令牌在线校验；水源社区采用一次性 RSA-2048 OAEP（SHA-1）密钥协商且仅申请只读权限；交大邮箱通过强制 TLS 校验的只读 IMAP（`EXAMINE`）在线查询，不改变已读状态。

### 3. 本地加密隔离与多进程一致性

本机可能同时运行多个 Agent 进程（各自持有一个 `sjtu-mcp` stdio 子进程），用户也可能在桌面界面随时退出或切换账号。存储层通过三层机制保证一致性：

1. **按服务隔离密钥**：每项服务使用独立的系统钥匙串密钥（通过 `mygo.Secrets` 接入 Windows 凭据管理器、macOS 钥匙串与 Linux Secret Service）和独立的 AES-256-GCM 密文文件，并以服务名作为附加认证数据（AAD），防止文件篡改或跨服务替换。
2. **短锁快照**：查询前短暂加跨进程文件锁（`flock`）读取快照，网络请求期间不持锁，避免多进程互相阻塞。
3. **登录版本号复核**。每次成功登录都会写入新的随机 `loginID`。教务网的多步查询在同一份登录状态下完成。网络请求结束后，程序重新加锁核对登录版本号，发现退出或换号就丢弃结果。培养方案通过这一步后才写入下载目录。

### 4. 同源服务层与安全错误收敛

CLI、MCP Server 与 GUI 全部共用 `internal/services` 和 `internal/core`。上游网络错误、非预期 HTTP 状态或敏感请求头统一在 `core.SafeFailure` 收敛为面向用户的安全错误码与中文提示，避免把 Cookie、令牌或原始服务端堆栈带入模型上下文。

### 5. 无损增量导入 Agent 配置

12 款客户端的配置格式覆盖 JSON、JSONC、TOML 与 YAML。导入器先做只读路径探测，用户勾选后才按各自格式的 AST / 节点树做局部写入（`hujson` 保留 JSONC 注释，`go-toml/v2` 与 `yaml.v3` 保留原有结构）；遇到已存在的同名 `sjtu` 条目默认跳过不覆盖，且配置文件中只写入本机可执行文件路径与 `["mcp"]` 参数，不写入任何校园凭据。

---

## 刻意保持的边界

- **下载范围**。仅邮件附件和培养方案工具可将业务文件写入下载目录，单文件上限 50 MiB。两者都先写临时文件，再用硬链接创建最终文件，避免覆盖同名文件。培养方案只接受当前查询页列出的附件，根据内容识别 PDF 或 DOCX，调用方不能指定下载网址或本地路径。
- **无远端中转**：所有校园请求均由本机直接发往对应学校站点，不经过第三方服务器。
- **实时查询**。不在磁盘缓存课表、成绩或邮件正文。教务工具只返回所需字段。GPA 工具先读取学校的默认统计规则，收到统计成功的确认后再读取个人结果。
