<div align="center">

# sjtu-mcp

**上海交通大学校园服务本地 MCP Server、桌面控制台与命令行工具（非官方）**

单个原生可执行文件，不依赖 Node.js 或外置浏览器。在本机完成一次登录，就能让 Codex、Claude Code、Cursor、Dela 等 AI 助手直接查课表、看 Canvas 作业、搜选课社区与水源帖子、检索交大邮箱。

[官网与下载](https://sjtumcp.changyo.me) · [GitHub Releases](https://github.com/Dela-Agent-Project/SJTU-MCP/releases)

</div>

---

## 能做什么

`sjtu-mcp` 在本机管理校园账号，向 AI 助手提供 31 个 MCP 工具。工具返回查询结果，不返回密码、Cookie 或访问令牌。同一个可执行文件提供图形界面、命令行和 stdio MCP Server。

| 服务 | 能力概览 | 登录方式 |
| --- | --- | --- |
| **教学信息服务网** | 查询课表、考试、成绩与 GPA、修业进度、培养计划、课程替代、开课信息、教学大纲与进度，下载培养方案 | 独立原生 WebView 窗口完成 jAccount 认证 |
| **Canvas** | 查询课程、作业与提交状态、课程公告、课件链接 | Canvas 个人访问令牌（仅限本人本机使用） |
| **选课社区** | 搜索课程与教师、查看评分分布和同学点评 | 选课社区个人 API Key |
| **水源社区** | 查看分类、最新主题、关键词搜索与分页读帖 | Discourse 只读授权（需先取得社区书面许可） |
| **交大邮箱** | 列出文件夹、搜索邮件、纯文本读正文、下载指定附件 | 交大邮箱地址与密码（TLS 只读 IMAP） |
| **校园网址目录** | 本地搜索 11 个常用交大站点入口 | 无需登录 |

> [!NOTE]
> 连接教务网后，已接入的 AI 助手可以查询本人成绩和排名。工具不提供选课、提交作业、发帖、发信或删信操作。

### 教务网的 14 个 MCP 工具

| 想做的事 | 工具 |
| --- | --- |
| 查课表和考试安排 | `get_sjtu_timetable`、`exam_schedule` |
| 查成绩、分项成绩、GPA 与学积分 | `grades`、`grade_details`、`gpa` |
| 核对修业进度、培养计划和课程替代关系 | `study_progress`、`training_plan`、`course_equivalences` |
| 搜索培养方案，下载原件 | `program_plans`、`download_plan` |
| 查开课信息、搜索和阅读教学大纲、查教学进度 | `offerings`、`syllabi`、`syllabus`、`teaching_progress` |

在「校园服务」中展开「教学信息服务网」就能查看工具说明。可以让助手「查一下 2025-2026 学年第一学期的考试安排」，也可以让它「按学校默认规则查这一学年的 GPA，列出计入统计的课程」。GPA 和排名取自学校返回的统计结果。

---

## 快速上手

从 [官网 sjtumcp.changyo.me](https://sjtumcp.changyo.me) 或 [GitHub Releases](https://github.com/Dela-Agent-Project/SJTU-MCP/releases) 下载对应平台的可执行文件（Windows / macOS / Linux），软件内支持通过 R2 更新源在线检查新版本。

### 1. 打开桌面界面并连接服务

直接双击 `sjtu-mcp`（或在终端运行 `sjtu-mcp` / `sjtu-mcp gui`），即可打开本机桌面控制台：

1. 在顶部「校园服务」按需展开要用的服务行，原地完成登录（未连接的服务不会影响其他服务）。
2. 连接教学信息服务网时，程序会弹出系统原生隔离 WebView（Windows WebView2 / macOS WKWebView / Linux WebKitGTK），不触碰日常浏览器会话，登录验证通过后自动清理临时窗口数据。
3. Canvas、选课社区、水源社区和交大邮箱均提供简洁引导与页面直达按钮。
4. 顶部「设置」页可切换外观模式、强调色、界面缩放（`Ctrl + / − / 0`），查看环境诊断、检查更新与访问官网。

### 2. 一键导入到 AI 助手

在桌面界面切换到「AI 助手」（或直接运行 `sjtu-mcp install`），勾选本机已检测到的客户端并点击「写入配置」，重启客户端即可在 MCP 列表中看到 `sjtu`。

现已内置自动识别与无损合并的 12 款客户端：Codex、Claude Code、MiniMax Code、Dela、DeepSeek Harness、ZCode、WorkBuddy、Qoder（含国内版 Qoder CN）、OpenCode、Gemini CLI、Cursor、GitHub Copilot CLI。

> WorkBuddy 用户导入后需在其 MCP 设置里手动启用 `sjtu`。其他客户端可运行 `sjtu-mcp config` 获取指向当前可执行文件的标准配置，合并到 `mcpServers` 中：

```json
{
  "mcpServers": {
    "sjtu": {
      "command": "/path/to/sjtu-mcp",
      "args": ["mcp"]
    }
  }
}
```

### 3. 直接在对话里使用

重启客户端后，就可以直接问你的 AI 助手：

- “帮我看看明天有哪些课，在哪个教室？”
- “查一下这学期 Canvas 上还有哪些没交的作业。”
- “搜一下交大邮箱里最近一周关于期末的未读邮件。”

---

## 命令行速查

除了桌面界面，所有功能也都可以通过命令行直接调用：

```sh
# 界面、MCP 与环境检查
sjtu-mcp                              # 打开桌面控制台（被管道拉起时自动进入 stdio MCP 模式）
sjtu-mcp gui                          # 显式打开桌面控制台
sjtu-mcp install                      # 直接打开「接入 AI 助手」标签页
sjtu-mcp mcp                          # 显式启动 stdio MCP Server
sjtu-mcp config                       # 打印当前可执行文件的通用 MCP JSON 配置
sjtu-mcp doctor                       # 检查本地目录、系统钥匙串与原生 WebView 状态

# 登录、状态与退出
sjtu-mcp login [服务]                  # 默认教务网，可选 canvas / jcourse / shuiyuan / mail
sjtu-mcp status [服务]                 # 在线检查各服务连接状态（支持 --json）
sjtu-mcp logout [服务]                 # 清除单项或全部本机凭据（水源远端撤销加 --revoke）

# 日常查询
sjtu-mcp search 作业                   # 本地搜索校园网址（无需登录）
sjtu-mcp timetable --today            # 今日课表，也支持 --tomorrow / --week next / --date
sjtu-mcp canvas courses               # Canvas 课程列表
sjtu-mcp jcourse courses --query 数学  # 选课社区搜索
sjtu-mcp shuiyuan search --query 图书馆 # 水源社区搜索
sjtu-mcp mail search --unread         # 搜索未读邮件
```

每个服务都支持 `<服务> --help` 查看完整子命令和参数，例如 `sjtu-mcp mail --help`。查询命令统一支持 `--json` 输出结构化结果；非教务网服务在脚本场景下可通过 `login <服务> --stdin` 从标准输入读入凭据。

---

## 隐私与安全边界

- **凭据只留本机**：每项服务使用独立的系统钥匙串密钥和 AES-256-GCM 密文文件存放在 `~/.sjtu-mcp/credentials/`（可通过 `SJTU_MCP_HOME` 覆写），不写入任何 AI 客户端配置。
- **实时查询**。SJTU-MCP 不缓存课表、成绩或邮件正文。`download_plan` 和 `download_sjtu_mail_attachment` 将培养方案原件或邮件附件保存到 `~/.sjtu-mcp/downloads/`，单文件上限 50 MiB，不覆盖同名文件。
- **只接入可信客户端**。已接入的助手可以使用当前账号查询数据，结果可能发给所选模型的服务商。
- **站点合规说明**：Canvas 个人访问令牌仅限本人本机使用；使用非官方客户端接入水源社区前，请先阅读[水源社区协议](https://shuiyuan.sjtu.edu.cn/tos)并取得书面许可。

---

## 本地开发

项目使用纯 Go 与 [MyGO](https://github.com/egoist/mygo) 构建，默认无需 CGO、无需 Node.js，也无需安装前端构建链。

### 目录结构

```text
cmd/sjtu-mcp/       # 单二进制入口（自动区分 stdio MCP / 桌面 GUI / CLI）
internal/
├── core/           # 公共错误、系统钥匙串 + AES-256-GCM 凭据存储、教务网请求与 901 单点续期
├── services/       # 五项校园服务适配层（教务网、Canvas、选课社区、水源、邮箱）与校园网址目录
├── agents/         # 12 款 AI 客户端自动探测与 JSON/JSONC/TOML/YAML 无损合并导入
├── mcpserver/      # 基于官方 Go MCP SDK 注册的 31 个 stdio 工具
├── webview/        # 原生隔离 WebView 登录（HTTPS 强制升级、HttpOnly Cookie 提取与诊断）
├── cli/            # 命令行参数解析、隐式密码输入与非交互子命令分发
└── gui/            # MyGO 桌面窗口、Go RPC 绑定与内嵌静态前端（go:embed）
```

关于整体设计思路和关键实现路径，见 [架构与实现思路](docs/architecture.md)。

### 常用开发命令

需要 Go `1.27.3` 及以上版本（见 `go.mod`）：

```sh
go test ./...                         # 运行全部单元测试
go vet ./...                          # 静态检查
go build -o bin/sjtu-mcp ./cmd/sjtu-mcp  # 编译单个可执行文件（Windows 为 bin/sjtu-mcp.exe）
go run ./cmd/sjtu-mcp                 # 直接启动桌面界面
go run ./cmd/sjtu-mcp doctor          # 直接运行 CLI 子命令
```
