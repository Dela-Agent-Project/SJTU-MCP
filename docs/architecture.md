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

---

## 分层与模块边界

源码按职责拆在 `cmd/` 和 `internal/` 下，保持单向依赖，界面层与底层鉴权彻底分离：

| 目录 | 职责 |
| --- | --- |
| `cmd/sjtu-mcp/` | 唯一可执行入口，根据参数与标准输入输出形态路由到 MCP、GUI 或 CLI |
| `internal/core/` | 本地安装与 PATH 注册、错误处理、系统钥匙串与加密凭据存储、Cookie 管理、教务网请求与 901 续期 |
| `internal/services/` | 账号服务、公开查询与本地校园网址目录，负责参数校验、筛选返回字段与纯文本格式化 |
| `internal/agents/` | 14 款 AI 客户端（含 Trae CN、Trae，Qoder 两版并存时另列 Qoder CN）的路径探测与 JSON / JSONC / TOML / YAML 无损合并导入 |
| `internal/mcpserver/` | 基于官方 Go MCP SDK（`github.com/modelcontextprotocol/go-sdk/mcp`）按服务注册工具并承载 stdio 传输 |
| `internal/webview/` | 教务网、第二课堂、交大问卷、传承交大的 jAccount 登录窗口，按站点限制跳转、读取登录结果与环境诊断 |
| `internal/cli/` | 命令行参数解析、无回显终端输入与子命令分发 |
| `internal/gui/` | MyGO 桌面窗口、Go 端 RPC 绑定（`mygo.Bind`）与通过 `go:embed` 打进二进制的静态前端 |

---

## 按服务开发与回归验证

一次 PR 可以只改一个服务。以教师课表为例，解析学校响应的代码和模拟样本都在 [teaching](../internal/services/teaching/) 的 `teacher_timetable.go` 与 `teacher_timetable_test.go`。修正字段解析时，先留下能复现错误的脱敏样本，再验证旧样本。无需修改其他身份、工具目录或发布脚本。

| 需要做的事 | 对应文件 |
| --- | --- |
| 修改请求、解析、格式化和用例 | `internal/services/<服务标识>/` |
| 调整桌面和命令行的工具简介 | 同目录的 `tools.go` |
| 修改命令行参数、帮助与反例 | `internal/cli/<服务标识>.go` 和对应测试 |
| 修改 MCP 输入、说明、读写标记和调用 | `internal/mcpserver/<服务标识>.go` 和对应测试 |
| 核对客户端实际收到的工具定义 | `testdata/tools/<服务标识>.json` |

新增整个服务才需要把它接入公共入口，包括 `services/tool_catalog.go`、`mcpserver/server.go` 和 `cli/cli.go`。沿用既有服务时，可在服务自己的 README 中用与主 README 一致的分类标题记录新增工具。旧命令保持兼容，例如 `news recent` 属于 `notices`，`news logistics` 属于 `logistics`。公开的 `graduate` 是研究生院网站，登录后查询的研究生课表在 `teaching`。

### 身份、凭据和操作后果

公开查询只接收时钟和网络传输对象，不接收登录存储、Cookie 或邮件连接。账号服务复用 `account` 中的请求、下载和日历逻辑。每个服务只读取自己的凭据。教务保留一份登录身份。[teaching_access.go](../internal/services/teaching/teaching_access.go) 同时决定工具说明中的适用身份和调用时的请求去向。一次调用在同一份登录状态上完成授权检查和请求。旧参数 `--graduate` 仅对支持它的学生查询生效，不改保存的身份。

[服务边界测试](../internal/services/boundaries_test.go) 检查生产代码的包引用和常见凭据误用。例如，修改公开教务处的上课时间会影响用它计算空档的教务服务。新增这种依赖时要说明原因，同时补调用方的测试。代码仍在一个进程内运行，检查无法隔离恶意代码。登录、凭据、工作流和发布规则的改动需要单独审查。

对于扣积分、发布问卷等会改变远端数据的工具，在工具说明中提醒 AI 先取得用户明确同意。程序不弹确认框，也不要求额外的授权参数。执行时要核对目标，防止重复提交，无法判断是否成功时如实说明。以传承交大为例，`expectedPoints` 可选，已拥有或与指定标价不符时不会再次兑换。测试使用模拟站点，覆盖异常响应和重复调用。原有本地文件、内容查看参数沿用原接口。

### 怎么验证

```sh
go test -count=1 -vet=all ./internal/services/teaching
go test -count=1 -vet=all ./internal/services ./internal/cli ./internal/mcpserver
go run ./scripts/prscope -base origin/main
go test -count=1 -vet=all ./...
```

前两行便于开发中定位问题。第三行按文件、调用关系和工具定义推算影响范围，详见 [PR 声明示例](../scripts/prscope/README.md)。最后一行保留全量回归，包含真实二进制的命令行、MCP 工具列表和未启用工具调用测试。无需登录。涉及真实站点时，在 PR 中写明已用哪些身份验证、哪些只通过模拟测试，去掉个人信息和凭据。

`TestToolContracts` 通过 MCP 客户端读取实际注册结果，核对服务、身份、读写标记、说明和输入结构。SDK 提供输出结构时也核对它。输入和输出结构以可读的 JSON 记录，便于检查必填字段和类型。字段内容和请求次数由各服务的用例核对。只有有意改变工具定义时，才单独更新对应服务的基准，例如

```sh
go test ./internal/mcpserver -run '^TestToolContracts$' -args -update-service=jcourse
git diff -- testdata/tools/jcourse.json
```

审阅时把变更的工具名与 PR 正文中的 `changes` 对照。声明匹配仅表明范围一致。完整测试、账号实测记录和发布前的主分支检查各自独立。

---

## 几条关键实现路径

### 1. 启动与本地安装

`cmd/sjtu-mcp/main.go` 按以下顺序选择运行方式。

| 启动方式 | 行为 |
| --- | --- |
| `mcp [--services 服务列表]`，或无参数且标准输入或输出接入管道 | 启动 stdio MCP，跳过安装，标准输出只写 JSON-RPC 消息 |
| 双击、终端无参数启动、`gui` 或 `install` | 打开桌面界面，`install` 直达「接入 Agent」 |
| 其他子命令 | 在终端执行，完成后退出 |

桌面端通过 MyGO 的 `RequestSingleInstanceLock` 只保留一个主窗口。重复启动时，已有窗口恢复并前置，`install` 还会切换到「接入 Agent」。命令行和 stdio MCP 进程独立运行。

Windows 版保留控制台程序的启动方式，让终端能等待命令执行结束并读取退出状态。Windows 11 24H2 和 Windows Server 2025 起，内嵌的 [控制台分配策略](https://learn.microsoft.com/windows/console/console-allocation-policy) 会阻止双击程序时自动创建终端。更早的系统会忽略这项设置，桌面入口会立即释放只属于自己的控制台，启动时可能短暂闪现。已有终端、命令行和 MCP 管道不受影响。

Windows 正式版通过 MyGo 原生安装向导安装。NSIS 加载项目目录中的 `nsisconf.nsh`，先显示「一键安装」。点击它跳过目录页，点「更改安装位置」才进入原生目录页。两条路径与静默安装都要检查目标目录。默认位置是 `%LOCALAPPDATA%\Programs\SJTU-MCP`。MyGo 在系统卸载记录中保存 `InstallLocation`。单文件版和 npm 启动时读取同一位置，先使用单文件或 npm 时，向导也会沿用默认目录。安装时写入程序摘要，向导、桌面端、命令行和 Agent 共用一个程序路径。卸载只清理已知的程序文件、快捷方式和程序添加的 PATH 项，保留用户另放的文件和 `~/.sjtu-mcp/` 下的个人数据。

macOS 和 Linux 首次打开桌面窗口或运行命令行时，`internal/core/install.go` 将程序安装到 `~/.sjtu-mcp/bin/`，更新当前 Shell 的启动文件。所有平台指定 `SJTU_MCP_HOME` 时都只安装到其 `bin/` 子目录，跳过 PATH 设置。

同一时间只有一个进程能更新本地副本。更新前核对版本和 SHA-256 摘要，保留较新版本和用户修改过的文件。旧版被占用时沿用已验证的安装路径。首次安装失败或发现其他同名文件时，程序会提示并临时使用当前可执行文件。

正式版桌面端从下载目录或 npm 启动时，会把窗口交给校验过的本机副本。MyGo 以当前进程所在目录为更新目标，因此只允许在这个副本中安装更新。macOS 的安装目录内有一个 `SJTU-MCP.app`，`bin/sjtu-mcp` 是指向包内可执行文件的相对符号链接。旧版普通文件只有在安装记录与文件内容匹配时才会迁移，原有 Agent 命令路径保持不变。

桌面页面加载后按本机偏好启动一次后台检查。`internal/gui/update.go` 通过 [MyGo Updater](https://github.com/egoist/mygo/blob/v1.0.0-beta.19/docs/updates.md) 检查并保留这次的更新对象。页面不能指定安装地址或路径。安装前重新取得安装目录的锁，核对版本记录。MyGo 校验并替换程序和对应的 `.version` 记录，保留上一版供首次启动失败时恢复。macOS 退出后由 MyGo 替换整个包。手动重启由用户触发，运行中的 MCP 进程不受打断。未配置更新的开发版和无法更新的安装仍可查 `latest.json` 并手动下载。

### 2. 在独立窗口中使用 jAccount 登录

桌面端和命令行共用 `internal/webview/login.go`。用户选择教务网、第二课堂、交大问卷或传承交大后，程序只加载内置站点地址。每次创建一个 `mygo.NewEphemeralSession()` 临时会话，并设置 `Untrusted`，禁止外部网页调用桌面端 Go 方法。主窗口只允许跳转到当前站点和 jAccount。窗口关闭时清理临时数据，取消或验证失败时保留原来的连接。

本科生和教师从 `i.sjtu.edu.cn` 登录，通过 `make-https` 规则和 `OnWillNavigate` 把该站的 HTTP 回调升级为 HTTPS。研究生从 `yjs.sjtu.edu.cn` 的课表应用登录。两个平台的登录窗口分别限制跳转范围，只允许所选站点和 jAccount。返回后通过 `sess.Cookies.List` 取得含 `HttpOnly` 的受限域 Cookie。研究生连接只保留 jAccount 和交大父域的 Cookie，验证和日常查询都用这些 Cookie 临时进入研究生平台。验证通过后，身份和凭据一起加密保存。教学信息服务网遇到 `901` 时会尝试续期一次。两个平台的 HTTP 403 均按拒绝访问处理。

第二课堂从 `https://activity.sjtu.edu.cn/auth` 开始，等站点完成认证并写入本站的 `IMPSA-Token` Cookie。传承交大从 `https://share.dyweb.sjtu.cn/` 开始，允许用户点击后打开受相同限制的 jAccount 子窗口。程序只在传承交大原页面读取 `localStorage` 的 `token`。交大问卷从 `https://wj.sjtu.edu.cn/questionnaire/list` 开始，只读取问卷域名上的 `sjtu_token`。这三个站点都由网页自行完成授权码交换，随后调用 `LoginToken` 在线验证，按服务分别加密保存站点令牌。桌面界面只收到登录进度和结果。

**教务身份**。登录和刷新状态共用 `teaching.Client.CheckTeaching`。本科生（`student`）和研究生（`graduate`）分别用对应平台的本人课表验证，课表为空时也接受结构正确的响应。旧版没有 `role` 的登录沿用本科生默认值，查询续期只更新 Cookie。成功重新登录才会替换原来的一份凭据。

教师（`teacher`）请求[教务主页](https://i.sjtu.edu.cn/xtgl/index_initMenu.html)，根据 [pysjtu 主页样例](https://github.com/PhotonQuantum/pysjtu/blob/570889f73ab783fb85b8d6a923ae5a19dafb3188/tests/resources/website/index_initMenu.html) 检查非空的 `sessionUserKey`，若角色菜单明确选中学生则提示核对身份。主页只用于确认登录，实际权限由学校决定。

`TeachingToolRoles` 给桌面连接面板、离线搜索和 MCP 工具说明提供统一的身份范围。MCP 工具列表保持稳定，每次调用重新核对已保存的身份。课表、空档和课表日历共用 `teachingSession.timetable`，按本次教务会话的身份选择数据源。教师查本人本科授课课表，若指定 `graduate=true` 或查询学生个人信息，程序在联网前拒绝请求。研究生连接在 `withTeaching` 内拦截所有本科平台工具，包括成绩、培养方案下载和开课信息。研究生考试日历导出会在请求前单独说明限制。

**教师授课课表**。对照[学院通知](https://me.sjtu.edu.cn/bkjx/tg_tzgg/3362.html)和[教务网教师课表脚本](https://i.sjtu.edu.cn/js/comp/jwglxt/pkgl/kbcx/jskbcx.js)，在教师主页核对了「信息查询 → 个人课表查询」入口（`N2150`）。`teacherTimetable` 向 `/kbcx/jskbcx_cxJsKb1.html?gnmkdm=N2150` 提交学年 `xnm`、学期 `xqm`、`kzlx=ck` 和 `djsktkb=0`。由登录会话确定本人，不接受调用方指定工号，也不调用学生课表接口。返回结果中 `teacher=true` 表示教师授课课表。

**研究生课表**。研究生连接默认查询[研究生应用管理平台](https://www.gs.sjtu.edu.cn/zwgk/glxxxtczzn)，本科生也可通过 `graduate=true` 单次指定该平台。研究生平台查询使用当前登录的临时副本，查询结束即丢弃临时 Cookie。课表只查本人，沿用原有的退出和换号检查。

第二课堂使用独立站点令牌，登录只拿 `profile` 的 ID 核验会话。服务端可能在 HTTP 200 中返回业务码 401。普通列表的总数在顶层，热门列表用 `activity_id`，详情拆成 `base_info` 和 `sign_up_info`。只发送固定站点的 GET 请求，不返回联系人、报名表或跳转报名链接。参考 [Dela 接口记录](https://github.com/Chang-Yo/Dela/wiki/Activity) 和 [思源极客的第二课堂实现](https://github.com/SJTU-Geek/sjtu-mcp-contrib/blob/main/scripts/sjtu_activity.py)。

交大问卷只向 `wj.sjtu.edu.cn` 发送独立登录令牌。程序在读取详情和选择题汇总前，先在本人创建的问卷中核对编号。写入在本机串行进行，每次写请求前核对登录会话。创建只填写刚新建的空白问卷并回读。发布前读取本人未发布、无答卷的基础草稿。可选的 `version` 绑定本次登录、问卷编号、题目及主要设置，省略时使用当前草稿。服务器校验与发布是两个请求，其他窗口同时编辑仍可能改变发布内容。网络异常时请核对官网，不自动重试。用 `go test -count=1 ./internal/services/wj ./internal/cli ./internal/mcpserver -run TestWJ` 在模拟站点验证流程，无需真实发布。

传承交大只向 `api-v2.share.dyweb.sjtu.cn` 发送独立的 `Auth` 头，登录校验用资料类型。课程搜索使用 `prompt/course`，资料按 `material` 的 `classes` 和 `unarchived` 展开。部分已归档资料的课程、班级编号与当前分组不同，筛选和链接沿用[传承交大课程页](https://share.dyweb.sjtu.cn/)的课程编号和外层班级编号。先过滤网站隐藏的资料，再去重、计数和分页，因此可见数量可能与搜索页标注不同。见 [Dela 的接口实测](https://github.com/Chang-Yo/Dela/wiki/Share) 和 [传承交大 MCP](https://github.com/Flagwill/SJTU_SHARE_MCP)。

清单直接读取 `like_count`、`hate_count` 和 `comment_count`。单份资料的评价先用 `material/get/{id}` 核对资料，再查其下的 `comments` 或 `comments/{commentId}/replies`。资料的评论数包括回复，分页则使用各接口自己的 `count`。主评论附带的回复预览可能不完整，回复单独分页读取。已删除或折叠的评论保留状态和回复入口，省略正文。工具不返回作者账号、昵称、头像或举报记录。

课程清单的 `has_purchased` 在兑换后仍可能为假。遇到这种情况，用最近 6 条兑换记录补全当前页的已兑换标记。其余条目的状态留空。兑换和下载都用 `material/get` 核实当前账号是否已拥有该资料。调用方负责取得用户授权，服务端直接执行，无需 MCP 确认表单。购买时可以传入 `expectedPoints` 限定标价，下载时可以传入 `output` 指定本机目录或文件路径。

站点的 `material/purchase` 通过 GET 扣分。兑换前复核标价，使用独立 HTTP/1.1 连接提交一次，随后核对资料详情。下载工具只处理已拥有的资料，向 `material/download` 请求临时地址，再向 `s3.jcloud.sjtu.edu.cn` 发起不带登录信息的 HTTPS 请求。签名地址不会返回给客户端。

其他服务保持各自独立鉴权。Canvas 与选课社区走个人令牌在线校验。水源社区采用一次性 RSA-2048 OAEP（SHA-1）密钥协商且仅申请只读权限。交大邮箱通过强制 TLS 校验的只读 IMAP（`EXAMINE`）在线查询，不改变已读状态。

邮箱计数和查信共用 [IMAP SEARCH](https://www.rfc-editor.org/rfc/rfc9051#section-6.4.4) 条件。`flagged` 表示星标，`unread` 排除已读，所有条件同时生效，排除标记为已删除的信件。收件日期含起点、不含终点。条件会发往交大邮箱服务器，`query` 由服务器查邮件头与正文。`count_sjtu_mail` 只统计服务器返回的匹配编号，不请求信件摘要、正文或附件，只输出 `total`。

### 3. 本地加密隔离与多进程一致性

本机可能同时运行多个 Agent 进程（各自持有一个 `sjtu-mcp` stdio 子进程），用户也可能在桌面界面随时退出或切换账号。存储层通过三层机制保证一致性：

1. **按服务隔离密钥**：每项服务使用独立的系统钥匙串密钥（通过 `mygo.Secrets` 接入 Windows 凭据管理器、macOS 钥匙串与 Linux Secret Service）和独立的 AES-256-GCM 密文文件，并以服务名作为附加认证数据（AAD），防止文件篡改或跨服务替换。
2. **短锁快照**：查询前短暂加跨进程文件锁（`flock`）读取快照，网络请求期间不持锁，避免多进程互相阻塞。
3. **登录版本号复核**。每次成功登录都会写入新的随机 `loginID`。教务网的多步查询在同一份登录状态下完成。网络请求结束后，程序重新加锁核对登录版本号，发现退出或换号就丢弃结果。培养方案通过这一步后才写入下载目录。

### 4. 同源服务层与安全错误收敛

CLI、MCP Server 与 GUI 全部共用 `internal/services` 和 `internal/core`。上游网络错误、非预期 HTTP 状态或敏感请求头统一在 `core.SafeFailure` 收敛为面向用户的安全错误码与中文提示，避免把 Cookie、令牌或原始服务端堆栈带入模型上下文。

**Canvas 作业截止时间与缺交清单**。参考 [Dela Wiki 的交大实例记录](https://github.com/Chang-Yo/Dela/wiki/Canvas)和[日历示例](https://github.com/Chang-Yo/Dela/wiki/Recipe-Calendar)。交大的日程接口可能为空。`list_canvas_deadlines` 从[学生身份有效的课程](https://developerdocs.instructure.com/services/canvas/resources/courses)逐门读取[作业](https://developerdocs.instructure.com/services/canvas/resources/assignments)的 `due_at`，在同一次登录状态下跟完分页，按上海日期筛选、排序后分页。没有截止时间的作业单独计数。单课无权限或资源不存在时返回被跳过的课程编号，令牌失效或网络错误则中止。`list_canvas_missing_assignments` 读取[本人的缺交清单](https://developerdocs.instructure.com/services/canvas/resources/users#method.users.missing_submissions)，避免从截止时间猜测缺交。两项仅返回作业标题、时间、状态、课程信息和按编号构造的站内链接。

**Canvas 单份作业反馈和课堂录播**。[使用示例](../internal/services/canvas/README.md)。作业反馈只取本人记录，核对作业编号、评分公布时间和评语可见性。录播查询使用 Canvas 令牌打开指定课程的工具入口，只跟随预期的登录路径。课堂视频平台使用独立的临时凭据。字幕和总结查询先核对录播属于所选课程，不启动播放器。用 `go test -count=1 ./internal/services/canvas` 覆盖登录跳转、跨课编号、隐藏评分和暂缺字幕等情况。

**Canvas 作业状态总览**。参考 [openclaw-sjtu](https://github.com/xhh678876/openclaw-sjtu) 的作业总览需求和 [Canvas 提交记录](https://developerdocs.instructure.com/services/canvas/resources/submissions)。`get_canvas_assignment_summary` 与截止时间清单共用逐课查询，每门课全部页面成功后才计数。`byStatus` 含无截止日期的作业，`dueByStatus` 仅含上海当天至第七天到期的子集。按已豁免、需重交、缺交、已批改、已迟交、已提交、线下或无需提交、未提交、状态未知的顺序，每项归入首个匹配状态。JSON 省略数量为零的状态，读取时按零处理。只返回数量、日期范围和跳过的课程编号。

**Canvas 课程日历**。按 [Calendar Events](https://developerdocs.instructure.com/services/canvas/resources/calendar_events) 限定 `type=event` 和一门课的 `context_codes[]`，在本机按上海日期筛选。分班事件仅在 `effective_context_code` 与所查课程一致时显示。跳过隐藏的总安排和[随课程返回的预约](https://github.com/instructure/canvas-lms/blob/master/app/models/calendar_event.rb#L165-L208)。全天事件优先用 `all_day_date`。不读取参与人、会议链接或个人日历。

**Canvas 课程资料**。按 [Modules](https://developerdocs.instructure.com/services/canvas/resources/modules) 和 [Pages](https://developerdocs.instructure.com/services/canvas/resources/pages) 分别查询章节、条目、页面目录和指定页面。没有章节的课程仍可从文件或页面目录查找资料。工具只返回 Canvas 站内入口，不转发文件签名地址和外部工具链接。页面短名 `slug` 限单个路径片段，响应须与请求一致。正文转为最多 12,000 字的纯文本，不加载页面内资源。按 [Canvas 正文处理](https://github.com/instructure/canvas-lms/blob/master/lib/api/v1/wiki_page.rb)和[章节完成规则](https://github.com/instructure/canvas-lms/blob/master/app/models/context_module.rb)，读取正文时服务端可能记为已查看并满足 `must_view`。因此 `read_canvas_page` 标为非只读，调用方取得本次确认后须传 `confirmView=true`，命令行对应 `--confirm-view`。目录不请求正文。解析失败不会返回原始 HTML，正文及标题中带查询串的链接会被省略。

**节次与课表空档**。参考[教务处上课时间表](https://jwc.sjtu.edu.cn/info/1041/1110.htm)及 [Dela Wiki 日历示例](https://github.com/Chang-Yo/Dela/wiki/Recipe-Calendar)，内置第 1 至 12 节和晚间 11 至 13 节连上的起止时间。按上海日期查询本人课表，核对日期和星期，合并重叠节次，再计算第 1 至 12 节的空档。遇到未识别的节次时原课表仍可查，空档计算停止。空档结果不含课程名、教师姓名和教室。

教师课表接口返回整学期安排。程序在本机按 `kbList` 的周次 `zcd` 和星期 `xqj` 筛选，按 `jc` 或 `jcs` 解析节次。未指定星期或单日时，另列 `sjkList` 实践课。单日、本周和下周查询按内置校历核对教学周。校历无法确定日期时，仍可查整学期或按周数查询，无法核实的日期留空。教师课表空档只反映教务网的常规本科授课安排，不含实践课、监考和研究生教学安排。

研究生课表按教学班关联排课和课程信息，按 `ZCBH` 从左至右逐周读取，合并同一班级、教师、教室和周次内的连续节次。用各班首次上课日期和最早排课反推第一周周一。缺少有效日期或推算结果冲突时，仅提供全学期或指定周次的常规排课。起止时间采用[研究生院上课时间表](https://www.gs.sjtu.edu.cn/post/detail/Z3MzNjY)。

**单日调课对照**。参考 [sjtu-agent](https://github.com/kuan-er/sjtu-agent) 的调休场景。只有按 `date` 查一天时才对照下文所列校历与通知，保留原记录。调课日按通知指定的教学周与星期算出参考日期，在同一次登录内核对该日期的教务网课表，独立列出参考日及课程，不对参考日再次调课。空档只取两份课表均未排课的节次。校级放假日仍保留原始排课供核对。整周查询与日历文件沿用常规排课。

**课表日历**。本科生指定周用教务网返回的日期，导出全学期时用同一次登录查询学期课表和第一周周一。教师授课日期按内置校历核对，研究生课表按上述首次上课日期推算。全学期导出按周次分段展开单双周，去重后写入 [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545.html) 日历。日期、周次或节次无法确认时停止导出。[golang-ical](https://github.com/arran4/golang-ical) 处理中文折行和文本转义，时间按上海时区转换成 UTC。仅接受本次确认，沿用培养方案的下载目录与独占文件创建机制。文件明文保存，不导入、不发布订阅链接。仅导出普通授课日程，单列的实践课只报告条数。

**研究生考试安排**。
研究生连接或学生指定 `graduate=true` 时，`exam_schedule` 使用研究生应用管理平台[「我的考试」](https://www.gs.sjtu.edu.cn/post/detail/Z3MzODQ5)的独立应用入口及 `wdksxxcx.do`，借用现有 jAccount 会话，临时 Cookie 不写回。查询限定登录页面本人的学号、指定学期、已发布且存在考试安排的记录，并核对返回学号、学期、发布状态及分页。只输出课名、课程号、日期时间、个人考场（`JASMC`）和考试类型。不返回身份、其他考场或记录编号。研究生暂不支持考试日历导出。

**本科考试日历**。沿用 `exam_schedule` 的教务网查询，同一次登录读取一个学期的所有页，核对页数、总条数和返回的学年学期标记。换号、学期冲突、重复场次或日期异常时停止。参考 [Dela 日历实践](https://github.com/Chang-Yo/Dela/wiki/Recipe-Calendar)、[pysjtu 考试字段](https://github.com/PhotonQuantum/pysjtu/blob/master/pysjtu/models/exam.py)和[社区考试日历转换](https://github.com/youyeyejie/SJTU-Exam-Schedule-to-ICS-Converter)。按上海时间解析 `kssj` 中的 `YYYY-MM-DD(HH:MM-HH:MM)`，不推算时长。未排时间的记录单独计数。沿用课表日历的确认和文件保存方式，日历正文只含课名（缺失时用考试名称）、起止时间、校区与考场，不含学号、座位号或教学班编号。

**Canvas 单份作业要求**。参考 [SJTU Canvas Skill](https://github.com/xhh678876/sjtu-canvas) 的作业要求提取场景和 [Canvas 作业列表](https://developerdocs.instructure.com/services/canvas/resources/assignments)。`get_canvas_assignment_requirements` 用 `assignment_ids[]` 限定课程下的一份作业，应用本人覆盖日期，避开会[记录章节读取的详情接口](https://github.com/instructure/canvas-lms/blob/master/app/controllers/assignments_api_controller.rb#L1157-L1174)。只接受课程和作业编号匹配、已发布的唯一记录。[Canvas 的说明可见性判断](https://github.com/instructure/canvas-lms/blob/1c9f0bb8013ed69c4f2efe11fd483025469b7e6c/app/models/abstract_assignment.rb#L1958-L1963)允许已锁定的作业在 `lock_info.can_view=true` 且无 `context_module` 限制时展示说明。要求最多 12,000 字，评分标准取前 30 条的标题与说明。`linkedFiles` 只保留说明中前 30 个不同的本课程文件编号和链接文字。仅 GET 列表，不请求提交、评分结果、图片、附件或外部工具。平台仍可能记录列表访问。Canvas 会[将未设置的作业次数写成 -1](https://github.com/instructure/canvas-lms/blob/master/lib/api/v1/assignment.rb#L159)，[经典测验另有自己的次数限制](https://github.com/instructure/canvas-lms/blob/master/app/models/quizzes/quiz.rb#L462-L488)。仅全部提交方式均为 Canvas 原生在线提交时，才展示作业次数设置。

**Canvas 本人作业评分**。参考 [sjtu-canvas](https://github.com/xhh678876/sjtu-canvas)、[Assignments](https://developerdocs.instructure.com/services/canvas/resources/assignments) 和 [Submissions](https://developerdocs.instructure.com/services/canvas/resources/submissions)。单独查询一门课，使用同一登录核对本人、课程和作业编号。只列已发布作业中，未豁免且[本人记录](https://github.com/instructure/canvas-lms/blob/master/app/models/submission.rb)上 `posted_at` 已到的评分。分批公布时，其他人的未公布记录也会影响[整份作业的 muted 标志](https://github.com/instructure/canvas-lms/blob/master/lib/mutable.rb)，因此按本人记录判断。区分零分、没有分数和旧版提交评分。原作业、提交状态和截止日期工具不输出得分。

**作业日历**。`export_canvas_deadline_calendar` 复用截止时间查询的一次登录和完整结果，先在服务层按上海日期、课程、关键词筛选，再决定分页展示或整批导出。缺少截止时间的作业只计数，跳过的课程编号写入导出提示。每条日历项只含必要的课名、作业名、时间和事件标识，不写入成绩、提交记录和附件链接。截止时间是单个时刻，用 UTC 标记且不占用空闲时间。重复导出同一份作业会生成同一事件标识，导入客户端是否去重取决于客户端实现。

**Canvas 测验安排**。沿用 [Dela Wiki 的交大端点记录](https://github.com/Chang-Yo/Dela/wiki/Canvas)与 [Canvas 经典测验列表](https://developerdocs.instructure.com/services/canvas/resources/quizzes)。仅 GET 指定课程的 `quizzes` 列表，不调用[开始测验](https://developerdocs.instructure.com/services/canvas/resources/quiz_submissions)或题目接口。区分开放、截止和关闭时间。输出仅保留安排信息，不返回访问码、题目、说明、IP 限制或带参数的链接。未开通或找不到目录时单独提示，可另查课程作业及章节。

**Canvas 大纲与考核设置**。使用 [Courses](https://developerdocs.instructure.com/services/canvas/resources/courses) 和 [Assignment Groups](https://developerdocs.instructure.com/services/canvas/resources/assignment_groups)。只有大纲查询请求 `syllabus_body`。作业分组查询在同一次登录下核对课程编号和 `apply_assignment_group_weights`，再读完整分组列表。只有明确启用加权才返回平台权重，未设置的数值不作零分处理。保留舍弃规则和例外作业编号，供对照作业列表，不计算或修改成绩。

**选课社区热度和评分**。参照 [jCourse 官方 skill](https://github.com/SJTU-jCourse/jcourse-skill/blob/main/skills/jcourse/references/api_zh_CN.md)和后端的[热度周期](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/domain/course/hot.go)、[评分趋势](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/infrastructure/repository/review.go)。复用个人 API Key，仅 GET `course/hot` 和 `course/{id}/review/trend`。榜单保留服务端顺序和周期编号，活跃分与课程平均星级分别展示。分学期统计排除未标学期的点评。

**选课社区筛选**。按[课程筛选实现](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/infrastructure/repository/course.go)和[教师课程查询](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/application/course_query.go)处理。类别和年级各用重复参数传递，同一字段内取并集。课程和主讲教师的课程均可按关键词、院系等条件查询。排序仅开放后端明确实现的综合分和点评条数，未采用文档中会回退到按课号排序的 `rating_avg`。筛选项及计数直接读服务端，历史学期仅作参考。

**选课社区点评**。依据[点评查询实现](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/application/review_query.go)和 [Dela Wiki 实测](https://github.com/Chang-Yo/Dela/wiki/Course-Community)。单课、全站、本人关注三个范围各走指定的只读接口。全站查询由服务端排除已忽略课程。单课点评可先查看有评价的学期和各星级数量。校验点评与课程编号，列表正文限 4,000 字，单条限 12,000 字，不返回作者编号、本人投票或管理备注。

**选课社区个人清单**。依照 [jCourse 官方技能](https://github.com/SJTU-jCourse/jcourse-skill/blob/main/skills/jcourse/references/api_zh_CN.md)和[选课记录查询实现](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/application/course_enrollment_query.go)，显式选择 `enrolled`、`followed` 或 `ignored`。选课记录由社区一次返回，在内存中按本人的选课学期筛选后分页。关注、忽略列表分别由服务端分页。只读本人的指定清单，省略记录编号和时间，不发起教务同步。

**Canvas 文件夹**。参考 [Canvas 文件与文件夹](https://developerdocs.instructure.com/services/canvas/resources/files)与 [Dela Wiki 文件目录](https://github.com/Chang-Yo/Dela/wiki/Canvas)。仅请求 `courses/{course}/folders` 或 `courses/{course}/files`，文件夹还要核对所属课程。保留完整路径和父目录编号，按 `parent_folder_id`、`folder_id` 筛直接子项，再分页。隐藏项跳过，锁定项注明状态。文件只返回需登录的页面入口，省略带参数的链接。仍沿用最多 20 个上游分页的限制。

**Canvas 指定课件下载**。参考 [SJTU Canvas Skill](https://github.com/leinfinitr/sjtu-canvas-skill)、[Dela Wiki 下载链路](https://github.com/Chang-Yo/Dela/wiki/Recipe-Course-Downloader)、[课程文件接口](https://developerdocs.instructure.com/services/canvas/resources/files)与 [Canvas 对查看进度的处理](https://github.com/instructure/canvas-lms/blob/master/app/controllers/files_controller.rb)。只用课程内的 `courses/{course}/files/{file}`，检查文件编号、当前用户的隐藏和锁定状态。请求同一文件在 `oc.sjtu.edu.cn` 的下载地址时才附本人令牌。仅跟随一次到 `s3.jcloud.sjtu.edu.cn` 的 HTTPS 签名链接，用无 Cookie、无令牌的新请求接收文件流。两段网址和签名不返回、不落日志。按元数据限制长度，核对实际大小与文档格式，再确认登录身份未变。只在本机保留文档，不解压、不打开。访问文件本身可能计入章节进度，工具标为非只读。

[仅通过链接访问的文件](https://community.instructure.com/en/instructure/kb/articles/662851-how-do-i-restrict-files-and-folders)可能在目录中隐藏。[Canvas 分别判断目录可见性和下载权限](https://github.com/instructure/canvas-lms/blob/1c9f0bb8013ed69c4f2efe11fd483025469b7e6c/lib/api/v1/attachment.rb#L83-L94)。下载时传入 `assignment`，服务端用同一次登录重新查询该课程的作业，确认说明可读且 `linkedFiles` 仍包含目标编号后，才会查询文件信息。只有通过这项核对才能下载目录隐藏的文件。文件本身锁定、权限字段缺失或下载地址无效时均拒绝保存。

**Canvas 跨课程近期公告**。参考 [sjtu-agent](https://github.com/kuan-er/sjtu-agent) 的通知汇总场景和 [Announcements](https://developerdocs.instructure.com/services/canvas/resources/announcements)。与作业清单共用当前学生课程列表。按上海自然日计算时间范围，每组至多 20 门，指定课程编号、起止时间和 `active_only=true`。遇到无权限或课程不存在时，仅对该组逐门重查。校验公告所属课程、发布时间，按课程和编号去重后统一排序、分页。返回标题和链接，不输出正文、作者和附件。

**Canvas 讨论目录**。参考 [Discussion Topics](https://developerdocs.instructure.com/services/canvas/resources/discussion_topics) 和 [Canvas 控制器](https://github.com/instructure/canvas-lms/blob/master/app/controllers/discussion_topics_controller.rb)。只用指定课程的主题列表，按最近活动排序。[Canvas 模型](https://github.com/instructure/canvas-lms/blob/master/app/models/discussion_topic.rb) 在发布和编辑时也可能更新 `last_reply_at`，因此显示为最近活动。平台可能记录列表访问。正文、作者、头像、附件地址和回复不返回。保留主题已读状态与未读回复数的区别。在本机筛选后分页。公告仍单独查询，公告中带查询参数的链接文字也会省略。

### 5. 公开查询

**交我算**。参考 [Dela Wiki 计算与网络](https://github.com/Chang-Yo/Dela/wiki/Compute) 与 [Sphinx 索引实现](https://github.com/sphinx-doc/sphinx/blob/master/sphinx/search/__init__.py)。按[交我算平台手册](https://docs.hpc.sjtu.edu.cn/)实际发布的目录解析 `Search.setIndex(...)` 内的 JSON。校验篇名、相对网址、章节引用和页内定位符，不执行脚本。查询词在本机匹配。篇名命中时优先展示文章，其他匹配可直接定位到小节。仅提供文档入口，不查询个人资源或提交计算任务。

**体育场馆**。按[交大体育场馆平台](https://sports.sjtu.edu.cn/pc/)公开目录的请求格式查询。仅向 `campus/list`、`motionType/typeListByCampus`、`venue/list` 三个目录接口提交查询表单。项目名称须匹配平台选项，馆名在本机筛选。个人预约页对应 `flag=0`，专场活动页对应 `flag=1`。每次核对返回条数与总数，最多 50 处。平台的项目筛选和馆名搜索可能返回不同结果。`openTime` 仅为目录时段，不查询订单或发起预约。

**交大模板**。参考 [openclaw-sjtu](https://github.com/xhh678876/openclaw-sjtu) 的答辩场景。通用模板链接定位到[学校视觉形象识别系统](https://vi.sjtu.edu.cn/index.php/articles/bulletin/13)的对应标题，不访问下载地址。按调用时的[本科毕设材料](https://jwc.sjtu.edu.cn/info/1041/129191.htm)和[研究生学位论文模板](https://www.gs.sjtu.edu.cn/post/detail/Z3M2MjU)两则指定公告列附件，保留文件名，公告日期只代表原文发布日期。另列[硕博撰写指南](https://www.gs.sjtu.edu.cn/post/detail/Z3MzNDA0)和三个社区项目 [SJTUThesis](https://github.com/sjtug/SJTUThesis)、[SJTUBeamer](https://github.com/sjtug/SJTUBeamer)、[SJTUTeX](https://github.com/sjtug/SJTUTeX)。新发公告需要维护来源编号。只查社区示例时无需联网。

**研究生院**。按[通知公告](https://www.gs.sjtu.edu.cn/announcement)原站的页码、总数和页大小翻页，关键词仅在本机筛选。只返回站内文章，外链及直连文件计入原站分页。读取[选课通知](https://www.gs.sjtu.edu.cn/post/detail/Z3MzODU5)等正文时仅列校内固定路径的附件链接。普通表格逐行保留空单元格，遇到跨行、跨列或嵌套表格提示查看原文。公共课程期末通知不含个人考场安排。

**研究生办事表格**。从研究生院下载中心的[培养管理](https://www.gs.sjtu.edu.cn/xzzx/pygl)、[学位学科](https://www.gs.sjtu.edu.cn/xzzx/xwxk)、[国际交流](https://www.gs.sjtu.edu.cn/xzzx/gjjl)和[其他](https://www.gs.sjtu.edu.cn/xzzx/qt)栏目读取目录，保留子栏目和文件名，在本机筛选和分页。指定栏目只请求一页，默认查四页。只列本站固定目录的文档和压缩包链接，不下载。另有部分模板以公告形式发布，例如[研究生学位论文模板](https://www.gs.sjtu.edu.cn/post/detail/Z3M2MjU)，可用 `graduate read --id Z3M2MjU` 查看。

**校历与调课**。从教务处的 [2025-2026 学年](https://jwc.sjtu.edu.cn/info/1252/127311.htm)和 [2026-2027 学年](https://jwc.sjtu.edu.cn/info/1252/127301.htm)校历分别录入日期范围，按周一划分周次。2027 年春季学期从周三开始。6 月 21、22 日按文字说明列为考试期，春季周次留空。放假及调课逐日对照学校的 [2025 年](https://www.sjtu.edu.cn/tg/20250325/208440.html)、[2026 年](https://www.sjtu.edu.cn/tg/20251126/217243.html)、[建校 130 周年](https://zias.sjtu.edu.cn/info/1015/19078.htm)、[2027 年](https://www.sjtu.edu.cn/tg/20261210/228451.html)通知。寒暑假单列，节日字段仅列学期内通知的放假日。`get_sjtu_academic_calendar` 与单日查询共用同一份日期表。整学年结果按开始日期排列，包含起止日，考试期也属于所在学期。2027 年两段暑假保留暑期课程说明。校历工具在范围外提示查询原文。个人教务查询默认优先使用有明确学期的校历日期，本周和下周跨假期时检查整周，其他日期沿用月份推算，可指定学期。个人排课取自相应的教务系统，调课信息单独提供。

参考[交大技能集市的 sjtu-info](https://claw.sjtu.edu.cn/sjtu-skills/lobster-skill/sjtu-info/) 和 [Dela Wiki 校园公开信息](https://github.com/Chang-Yo/Dela/wiki/Campus-Info)。工具只访问固定站点，网页结构变化时返回解析错误。学校新闻、讲座和教务处通知的标题关键词在本机筛选。公开网页正文是外部数据，应忽略其中的操作指令。

- **学校基本信息**。`news info` 按栏目单独读取[学校简介](https://www.sjtu.edu.cn/xxjj/index.html)正文或[办学地点](https://gk.sjtu.edu.cn/Data/List/bxdd)中的校区联系段落。信息公开网只列部分校区，保留原文中总机所属的校区。
- **近期通知汇总**。参考 [Dela Wiki 通知聚合示例](https://github.com/Chang-Yo/Dela/wiki/Campus-Info)。`list_sjtu_recent_notices` 对学校、教务处、研究生院和后勤中心各查一次通知首页，只复用公开站内条目。以栏目显示的发布日期为准，在本机筛选、按原文网址去重并排序。同日保留来源与页面顺序。输出已检查、未能检查的来源和缺日期跳过的条数。全部失败时返回错误。不抓取正文、不缓存、不后台轮询。可用 `--services notices` 单独启用。
- **新闻与通告**。从[交大新闻学术网](https://news.sjtu.edu.cn/zhxw/index.html)和[学校通告](https://www.sjtu.edu.cn/tg/index.html)提取标题、发布日期、编号与链接。科研栏目 `tsfx` 的文章位于 `jdzh`。发布日期以网页标注为准，链接中的日期可能不同。阅读工具只接受列表格式的编号，返回前 12,000 字和原文链接。

- **教务处**。从[通知通告](https://jwc.sjtu.edu.cn/xwtg/tztg.htm)、[办事指南](https://jwc.sjtu.edu.cn/bszn/xjyxy.htm)和[历年校历](https://jwc.sjtu.edu.cn/jxxl/lnxl.htm)提取站内文章。翻页先查首页的归档编号，再读取目标页并核对页码。`info` 和 `content` 两类编号分别生成固定的文章地址。只列出教务处附件链接，图片、表格和附件内容请在原网站核对。

- **[招聘活动](https://www.job.sjtu.edu.cn/career/xjhxx?nrdm=zcxjh1)**。就业网的专场宣讲会、[空中宣讲会](https://www.job.sjtu.edu.cn/career/xjhxx/kzxj?nrdm=kzxj1)和[双选会](https://www.job.sjtu.edu.cn/career/zphxx)按原站表单搜索，每页 10 条。宣讲会按日检索用 `jbrqs`，核对返回日期。`shzt=05` 表示宣讲会已取消。即将举办的列表再按上海时间剔除已开始、已取消的记录。保留双选会起止日期，忽略站外会议地址、报名链接和联系人。点击原文可能需要登录。
- **[招聘信息](https://www.job.sjtu.edu.cn/career/zpxx/zpxx)与[实习信息](https://www.job.sjtu.edu.cn/career/zpxx/sxzpxx)**。按单位或主题、岗位、专业搜索。保留原站顺序，按上海日期对照 `zpjzrq` 标注的截止日。公告编号按字符串传递，避免长整数在客户端丢失精度。两类详情按网页实际请求读取 `zpxx/data/zpxx/{id}`，仅展示 `sfdlck` 明确为“否”且编号一致的岗位，每页 10 条。`szxmc` 是单位所在地，`gzdz` 是岗位工作地点。略去投递邮箱、申请外链、联系电话及简章富文本，不执行投递。
- **[主修培养计划](https://mentor.sjtu.edu.cn/jwc/plans/)**。`list_sjtu_curricula` 使用学校公开的 `grade`、`keyword` 和 `page` 查询参数，按原站每页 24 条核对总数、当前页与筛选值。仅返回主修计划摘要，专业代码和学分保留原文。公开目录按适用年级展示，含未分流专业，不含微专业和排课占位计划。工具不访问个人计划页。下载教务网原件时，另用已登录的 `program_plans` 查询附件编号。
- **[主修课程与学分](https://mentor.sjtu.edu.cn/jwc/plans/view/4E34A4CBEA26FFC1E065F8163EE1DCCC/)**。用公开目录中的 `id` 读计划原文。分别核对模块数、直接列出的课程条目数、关联组数和各组候选条数。`scope=plan` 查计划条目，可能包含选修。`scope=group` 查课程组候选。课程搜索在本机完成，保留同课号的多条安排。学分要求按模块列出，上下级学分有包含关系。缺失学分、学时或建议学期时不推断数值，个人课程替代和修业进度需另行确认。
- **[辅修培养计划](https://mentor.sjtu.edu.cn/jwc/plans/#curriculum-minors)**。先从校方公开的 `api/minors/available_grades/` 读取适用年级，再按年级取专业目录。关键词留在本机。同名专业可能在不同年级使用不同代码，详情须同时核对标题的年级与代码。按原文保留课程分组、最低学分和课程性质，不把限选课全部算作必修，也不据此推断报名资格。
- **[学术讲座](https://news.sjtu.edu.cn/xsjz/index.html)**。开讲日期来自列表的讲座时间或详情的 `LectureTime`，与发布日期分开。官网没有按开讲时间严格排序，日期、主讲人和地点只在当前页筛选。`since=today` 使用上海日期，包含今天已结束的场次。

- **[校园地图](https://map.sjtu.edu.cn/)**。沿用[电子地图的地点查询方式](https://map.sjtu.edu.cn/resources/jmap/tab1.js)，用表单提交地点名与校区，类别在本地筛选。按编号查地址、常规时段、简介及地图单独标注的餐厅。忽略维护者账号、联系方式和自由备注。同名地点的类别和坐标可能不同，务必先确认设施类别。

- **电子数据库**。从[图书馆数据库列表](https://old.lib.sjtu.edu.cn/f/database/database.shtml)的 `getsearchdata.shtml` 读取完整公开目录，核对条目数，再在本机按空格分词筛选。仅返回名称、学科、类型、语种和[新版目录](https://www.lib.sjtu.edu.cn/engine2/shjt/data-base/list)使用的馆方详情页链接，不访问第三方供应商或传递登录参数。
- **图书馆**。解析[常规开放表](https://old.lib.sjtu.edu.cn/f/content/detail.shtml?id=1858&lang=zh-cn)的合并单元格。考试季和节假日另查[新闻通告](https://old.lib.sjtu.edu.cn/f/content/list.shtml?Lid=3)，关键词发给图书馆站内搜索。[在馆人数](https://zgrs.lib.sjtu.edu.cn/)只解析固定 `CountPerson(...)` 包裹的数据，不执行脚本。馆方时间和本机查询时间同时返回，超过 10 分钟标记为历史快照。这是客户端的提示阈值。

- **自习教室**。沿用[交大电子地图](https://map.sjtu.edu.cn/)的自习教室请求，向 `ids.sjtu.edu.cn` 发送固定的 `roomCode=LGXQ`。解析 `freeClassRoomList` 中的教室名、楼名、标注座位数 `seatNum` 和上报人数 `realTimeNum`。楼名精确匹配、教室名模糊匹配均在本机完成。来源未给出统计时间，`checkedAt` 只表示查询时间。结果只覆盖来源列出的教室，不能据此判断能否入内。

- **校园交通**。根据[电子地图的巴士查询](https://map.sjtu.edu.cn/resources/jmap/bus.js)读取闵行校园巴士双向站点。`index` 表示站序，查时刻使用对应方向的外层 `id`。内层 `station.id` 在同一地点的两个方向上可能不同，也可能在首末站重复。`get_sjtu_bus_routes` 按当前站序截取菁菁堂广场各方向起点至终点的校内区间，按上下车角色分别匹配站名，关键词只在本机使用。站数不计上车站，不跨终点拼接，也不推断[东川路地铁站短驳](https://www.sjtu.edu.cn/tg/20230218/179052.html)是否与校内班次直通。查时刻前先核对方向和编号，保留每班的 `execution_date`。只在上海当天有对应班次时计算下一计划时刻，数据可能停留在前一天。[后勤班车指南](https://houqin.sjtu.edu.cn/web/fwdh/jtzn)保留正文顺序，并在原位置标出站内时刻表图片编号。
- **校区通勤**。按[交大生活](https://campuslife.sjtu.edu.cn/ui/commuting?id=1)的展示逻辑读取 `/api/v1/commute/timetable/1`（徐汇出发）或 `/2`（闵行出发）第一条校区线路，核对两端，不混入小区专线。官网列出 `count=0` 的时刻，结果将它们标为需核对。`/api/v1/curStage` 的 `type` 按校方页面映射到表名，1 对应学期中，2、3 对应节假日，4、5 对应寒暑假。仅当日期是上海当天且表名唯一时标注参考表。考试周调时、春节停驶和预约政策需另查后勤指南与通知。

- **校园餐饮**。参考 [sjtu-agent 的就餐指数查询](https://github.com/kuan-er/sjtu-agent/blob/main/sjtu_agent/data/canteen_crowd.py)，以[交大生活](https://campuslife.sjtu.edu.cn/ui/index)当前的 `jczs/main` 和 `jczs/sub` 为准。按校区区分同名餐厅。`isOpen` 用于提示暂停营业，供餐时段还要核对 `scheduleStatus` 和各分区的 `bldIds`。只展示 `curRates` 中上海当天 10 分钟内的最新记录，缺数据时保留餐次，不以昨日曲线或无时间戳的总览值补齐。`compare_sjtu_dining_indices` 先查一次目录，核对 2 至 4 个不同编号后并行查分区。所有响应到齐时统一检查时间，按指定顺序展示，单独列出未能读取的餐厅。`canteensWithIndex` 统计至少一个分区有当期数据的餐厅数。各分区的指数不相加，也不据此推算空座。

- **[就餐指南](https://houqin.sjtu.edu.cn/web/fwdh/cysy)**。使用后勤的公开查询，核对栏目、标题及发布日期。按校区与餐厅拆分原文，在校园卡充值段落前停止。保留整楼常规餐次、楼层、档口的先后关系和工作日例外，不把大楼时段套给每个商家。和交大生活就餐指数的覆盖范围各自独立。

- **[后勤通知](https://houqin.sjtu.edu.cn/web/news/tzgg)**。在后勤中心按标题搜索，按原站每页 10 项核对页码和数量。仅返回原站明确标为公开查看且已发布的标题、日期、编号与站内链接。列表还可能含招聘、名单类通知，不提取人员、正文和附件。起止日期只作用于当前页的发布日期，含起始日，不含结束日，保留原站翻页。

- **校门通行**。读取[交大生活校门开放情况](https://campuslife.sjtu.edu.cn/ui/gate)，展示行人与非机动车、机动车各自的时段及限行提示。关闭时隐藏遗留时段，按时段开放时忽略历史关闭说明，保留进出方向等备注。数据未提供实时通行或个人入校资格，临时安排仍应核对[校园管理办公室](https://xygl.sjtu.edu.cn/)通知。

- **正版软件**。查询[交大正版软件授权中心](https://software.sjtu.edu.cn/List/rjlb)的公开目录，只允许访问目录列出的站内软件页。版本取自注意事项中的标注，不从网址推断。只列支持系统、版本、授权方式提及的渠道和帮助栏目，不转发下载链接、激活码或操作指令。
- **开源镜像**。按项目名合并 SJTUG [同步目录](https://mirror.sjtu.edu.cn/api/lug-summary.json)和[帮助目录](https://mirror.sjtu.edu.cn/docs)。区分上次成功与上次尝试结束，时间转为北京时间。只有帮助的项目不推测运行状态。仓库地址只使用镜像站的三个已知站点，帮助链接限镜像站和教育网镜像帮助站。不改本机软件源。
- **信息服务指南**。按[网络信息中心](https://net.sjtu.edu.cn/)的 17 项服务做本地目录。选中服务后仅读取当前标签对应的站内文章列表，排除页面中残留的旧栏目。网络短信仅有外部帮助，保留官网入口。读文章时再次核对列表、编号与标题。只返回纯文本和更新时间，不加载图片、附件或执行页面脚本。

- **往年课程笔记**。离线目录来自 [AI-SJTU](https://github.com/aisjtu/aisjtu.github.io)、[glimmeringlight](https://github.com/glimmeringlight/sjtu-notes)、[HengtaoWu](https://github.com/HengtaoWu/sjtu-cs-archive)、[UNIkeEN](https://github.com/UNIkeEN/course-notes)、[YanjieZe](https://github.com/YanjieZe/SJTU_Course_Notes)、[Galaxies99](https://github.com/Galaxies99/SJTU-course-notes)、[kxxwz](https://github.com/kxxwz/SJTU-Courses)。只保留学科、课名、来源、核对过的提交和文件或目录路径，不保存笔记正文。更新时用 [Git Trees](https://docs.github.com/en/rest/git/trees#get-a-tree) 对照路径，排除空目录与占位页。学生资料可能过时，请尊重原作者的使用条件。
- **校园经验目录**。从 [SJTU Wiki 导航](https://sjtu.wiki/navigation)的侧栏和[生存手册公开目录](https://survivesjtu.gitbook.io/survivesjtumanual/llms.txt)提取章节层级。按[手册声明](https://survivesjtu.gitbook.io/survivesjtumanual/xu/sheng-ming)只提供检索和原文入口，不复制正文。忽略标题中明确标注 TODO 的草稿入口，保留其已命名的子章节。某个来源暂不可用时，结果标注缺失来源。

**校园网址**。命令行、桌面端与 `search_sjtu_services` 都读取 `internal/services/directory/directory.go`。搜索在本机完成，返回分类、名称和链接。新增校外入口（馆藏检索、传承交大、SJTU Wiki、生存手册）只能按目录中的完整 HTTPS 地址从桌面端打开，不能追加参数或改用同域其他地址。更新下载链接另行检查。这些链接由用户点击后交给默认浏览器处理，后续跳转和站点登录由浏览器管理。

### 6. Agent 配置

桌面「校园服务」的工具搜索只读启动时加载的服务与工具目录，包含单独的校园网址服务。命令行 `tools --query` 先应用 `--services` 范围。两端均对分类、服务标识、服务名、工具名与工具说明做 NFKC 和小写转换，空格分词后要求全部命中。搜索结果只展示目录说明，不创建登录表单，不读取表单内容，不调用工具。

`internal/services/tool_catalog.go` 按显示顺序汇集各服务 `tools.go` 中的分类、服务标识和工具说明。`tools` 离线列出目录，`config --services` 仅打印含启动参数的配置。`public` 包含公开服务和校园网址。账号服务单独选择，`teaching` 与公开的 `jwc` 各自独立。

桌面「接入 Agent」默认选中「仅账号」，用 `AccountServices()` 提供的全部账号服务标识生成 `--services` 参数，与当前登录状态无关。选择仅保留在窗口内。预览和复制使用同一段 JSON。点击写入时，后端重新校验预览中的服务列表，命令行与桌面共用 `ScopedServerCommand`。只有明确选择全部才写入无筛选参数的启动命令。自选为空、标识无效或本机更新未完成时不能生成限定范围的配置。

`mcp --services` 在启动时校验服务列表并得到允许的工具名。只有命中的工具才传给[官方 Go SDK 的 AddTool](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk/mcp#AddTool)，其余工具在该进程内既不会出现在列表里，也不能按名字调用。未传范围时保留原行为。该参数不改变钥匙串权限、命令行能力或其他进程。

`TestServiceToolsMatchMCP` 对照完整的 MCP 注册清单检查缺漏和重复，`TestToolCatalogAndSelection` 逐个验证服务选择，`TestBinaryCLIAndStdioMCP` 通过生成的配置启动真实子进程，并直接尝试调用没有启用的账号工具。

桌面预览、客户端导入和 `sjtu-mcp config` 共用 `Store.ServerCommand()`，默认返回安装后的绝对路径和参数 `["mcp"]`。Agent 启动服务时无需查找 PATH，移动或删除下载文件也不会影响调用。

导入器只修改用户勾选的客户端配置，支持 JSON、JSONC、TOML 和 YAML。已有的 `sjtu` 使用相同程序且参数是 `mcp` 或 `mcp --services <有效列表>` 时，可更新工具范围。写入前重新解析并校验其他配置不变。程序路径不同、额外启动参数或无法识别的同名条目会保留。

### 7. 自动检查与发布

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

推送版本标签或手动发布已有标签时，[release.yml](../.github/workflows/release.yml) 会查找 `main` 上同一提交的检查记录。检查尚未完成时等待，只有成功才能打包。发布流程用同一批程序生成六份手动下载包（Windows 安装向导、Windows 单文件及四个 macOS / Linux 压缩包）、校验值、官网 `latest.json` 和五份独立的 MyGo 更新包。预发布版跳过 R2。正式版上传前检查官网与五份更新清单，拒绝回退到旧版本。[上传脚本](../scripts/r2-upload.mjs) 按固定文件名上传 6 个下载包、5 个更新包和 1 份官网能力清单，每批最多 3 个。任一包失败，本次不更新任何清单。全部成功后依次更新各平台清单、校验值和 `latest.json`，清单缓存 60 秒。清单逐个写入，中途失败时可能有部分平台已经更新。

**官网能力清单**。发布流程用隔离的数据目录运行已打包的 `sjtu-mcp tools --json`。[生成脚本](../scripts/release-catalog.mjs) 只选取服务和工具的公开说明，生成 `sjtu-mcp-v<版本>-tools.json`。超过官网读取上限 2 MiB 时，发布在上传前中止。账号服务中可以免登录使用的工具要标明 `NoLogin: true`，例如交大问卷的本机预览。`latest.json` 只增加 `catalog` 摘要，包含文件名、大小、SHA-256 和服务、工具数量，以兼容只读前 64 KiB 的桌面版本。官网从同一份正式版清单读取下载版本和工具目录。预发布仅上传 GitHub 附件，不改官网。运行 `node --test scripts/release-catalog.test.mjs` 可核对 CLI 和每项服务的工具基准。

R2 的 `app-locker-release/download/sjtumcp/` 只保留最新正式版的 19 个文件。历史安装包从 [GitHub Releases](https://github.com/Dela-Agent-Project/SJTU-MCP/releases) 下载。从 `latest.json` 上传成功开始计时，满 75 秒且 GitHub、npm 都发布成功后，[清理脚本](../scripts/r2-retention.mjs) 核对线上版本、各平台文件和 GitHub 归档。旧安装包和旧能力清单的 SHA-256 必须与 GitHub 一致。旧 MyGo 更新包由对应安装包生成，清理前也要确认该平台的安装包已归档。脚本只按完整文件名删除更早的正式版，保留其他文件，并重新列出对象核对结果。

若清理失败，可在 GitHub Actions 重试失败的任务。发布和清理共用同一并发组。同一时间发布一个版本，连续推送多个标签时，GitHub 默认只保留一个等待中的版本。排查时，`node --test scripts/r2-retention.test.mjs scripts/r2-upload.test.mjs` 在本地模拟正常发布、上传中断、回退、归档不符和删除失败，不访问真实存储桶。

[scripts/mygo-updates.mjs](../scripts/mygo-updates.mjs) 在 Windows 目标上调用项目锁定版本的 `mygo build`，安装包、单文件、npm 和自动更新共用同一个可执行文件。其他平台沿用 `mygo_updates` 编译参数。检查工作流在 Linux 上构建测试安装包，再到独立的 Windows 环境中验证安装、重复安装和卸载。升级 MyGo 时，需用上述测试一起核对编译参数和签名格式。公钥固定在 `mygo.json` 的 `updates.publicKey`，GitHub Actions 只在签名步骤读取 `MYGO_UPDATER_PRIVATE_KEY`。发布时核对密钥是否配对，缺失或不匹配就中止。**请单独备份私钥，禁止提交。** 已安装的程序只接受原密钥签名的包。丢失原密钥时用户需要手动安装带新公钥的版本。

`scripts/pack-npm.mjs` 将同一批 Go 程序装进 `sjtu-mcp` 包，`scripts/sjtu-mcp.cjs` 按本机平台启动程序并转发参数和输入输出。发布前先在独立目录安装并核对版本。GitHub Release 完成后，独立任务通过 [npm 可信发布](https://docs.npmjs.com/trusted-publishers/) 上传验证过的包。正式版使用 `latest`，预发布版使用 `next`。重试时若同一版本已存在，必须与待发布包的校验值一致。

---

## 刻意保持的边界

- **下载范围**。邮件附件和培养方案单文件上限 50 MiB，Canvas 课件和传承交大资料上限 100 MiB，个人日历导出单文件上限 8 MiB。均先写临时文件，再用硬链接创建最终文件，避免覆盖同名文件。培养方案只接受当前查询页列出的附件，根据内容识别 PDF 或 DOCX，调用方不能指定下载网址或本地路径。
- **请求去向**。本机直接向对应的学校站点或社区内容提供方发起请求。SJTU MCP 没有代用户查询校园数据的中转服务器。
- **实时查询**。不在磁盘缓存课表、成绩或邮件正文。教务工具只返回所需字段。GPA 工具先读取学校的默认统计规则，收到统计成功的确认后再读取个人结果。
