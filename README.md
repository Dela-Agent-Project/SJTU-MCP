<div align="center">

# sjtu-mcp

**上海交通大学校园服务本地 MCP Server 与命令行工具（非官方）**

在本机完成一次登录，就能让 Codex、Claude Code、Cursor、Dela 等 AI 助手直接查课表、看 Canvas 作业、搜选课社区与水源帖子、检索交大邮箱。

</div>

---

## 能做什么

`sjtu-mcp` 作为本地 stdio MCP Server 运行：登录凭据全部加密留在你自己的电脑里，AI 助手只通过 18 个结构化工具按需查询，碰不到你的密码、Cookie 或访问令牌。无需安装 Dela 或 Magpie，也可直接作为独立 CLI 使用。

| 服务               | 能力概览                                         | 登录方式                                   |
| ------------------ | ------------------------------------------------ | ------------------------------------------ |
| **教学信息服务网** | 按学期、教学周、星期或上海日期查询本科课表       | 独立 Chrome / Edge 窗口完成 jAccount 认证  |
| **Canvas**         | 查询课程、作业与提交状态、课程公告、课件链接     | Canvas 个人访问令牌（仅限本人本机使用）    |
| **选课社区**       | 搜索课程与教师、查看评分分布和同学点评           | 选课社区个人 API Key                       |
| **水源社区**       | 查看分类、最新主题、关键词搜索与分页读帖         | Discourse 只读授权（需先取得社区书面许可） |
| **交大邮箱**       | 列出文件夹、搜索邮件、纯文本读正文、下载指定附件 | 交大邮箱地址与密码（TLS 只读 IMAP）        |
| **校园网址目录**   | 本地搜索 11 个常用交大站点入口                   | 无需登录                                   |

> [!NOTE]
> 除显式下载邮件附件外，所有工具均为只读，不会替你发信、删信、发帖或提交作业。

---

## 快速上手

需要 **Node.js 20.19.0** 及以上版本（推荐 Node.js 22 / 24）。

### 1. 打开交互式界面并连接服务

在终端运行下面这行命令，就会进入引导式主页：

```sh
npx -y sjtu-mcp@0.100.0
```

全程只需常用键位，不需要记命令行参数或字母快捷键：

- **`↑` / `↓`**：移动光标选择服务或操作
- **`Enter`**（或 `→`）：展开菜单、确认选择
- **`Esc`**（或 `←`）：返回上一级或退出程序

选中需要的校园服务后按 `Enter`，按照三步引导完成登录即可。只用哪项就连接哪项，未连接的服务不会影响其他服务。

### 2. 一键导入到 AI 助手

回到主页选中 **「导入到 Agent」**，或直接运行：

```sh
npx -y sjtu-mcp@0.100.0 install
```

用 `Space` 或 `Enter` 勾选信任的客户端，按 `→` 跳到「确认导入」并回车，重启客户端即可在 MCP 列表中看到 `sjtu`。

现已内置自动识别与无损合并的 12 款客户端：Codex、Claude Code、MiniMax Code、Dela、DeepSeek Harness、ZCode、WorkBuddy、Qoder（含国内版 Qoder CN）、OpenCode、Gemini CLI、Cursor、GitHub Copilot CLI。

> WorkBuddy 用户导入后需在其 MCP 设置里手动启用 `sjtu`。其他客户端可运行 `npx -y sjtu-mcp@0.100.0 config` 获取标准配置，合并到 `mcpServers` 中：

```json
{
  "mcpServers": {
    "sjtu": {
      "command": "npx",
      "args": ["-y", "sjtu-mcp@0.100.0"]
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

如果习惯全局安装，可运行 `npm install -g sjtu-mcp@0.100.0`，之后直接用 `sjtu-mcp`（不安装则将开头的 `sjtu-mcp` 替换为 `npx -y sjtu-mcp@0.100.0`）。

```sh
# 环境检查、登录与状态
sjtu-mcp doctor                       # 检查本地目录、系统钥匙串和浏览器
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

每个服务都支持 `<服务> --help` 查看完整子命令和参数，例如 `sjtu-mcp mail --help`。所有查询命令均支持 `--json` 输出结构化结果；非教务网服务在自动化脚本中可通过 `login <服务> --stdin` 从管道读入凭据。

---

## 隐私与安全边界

- **凭据只留本机**：每项服务的登录凭据使用独立密钥和 AES-256-GCM 加密文件存放在 `~/.sjtu-mcp/credentials/`（可通过 `SJTU_MCP_HOME` 覆写），密钥交由操作系统钥匙串保管。
- **不建本地数据缓存**：课表与邮件均为实时查询，仅在你主动执行附件下载时将文件保存到 `~/.sjtu-mcp/downloads/`（单文件上限 50 MiB，不覆盖同名文件）。
- **只接入可信客户端**：被导入的本地 Agent 会以当前账号权限调用已连接的只读工具，查询结果可能发往所选模型。
- **站点合规说明**：Canvas 个人访问令牌仅限本人本机使用；使用非官方客户端接入水源社区前，请先阅读[水源社区协议](https://shuiyuan.sjtu.edu.cn/tos)并取得书面许可。

---

## 本地开发

### 目录结构

```text
src/
├── index.ts        # 可执行入口
├── core/           # 公共基础设施、系统钥匙串会话存储、浏览器登录、教务网续期与账号状态
├── services/       # 校园服务适配层（课表、Canvas、选课社区、水源、邮箱、网址目录）
├── mcp/            # Stdio MCP Server 与 Agent 客户端配置无损导入
├── cli/            # 命令行参数解析与非交互子命令分发
└── tui/            # 交互式终端界面（主题、引导文案、状态与多视图组件）
```

关于整体设计思路和关键实现路径，见 [架构与实现思路](docs/architecture.md)。

### 常用开发命令

开发环境统一使用 Node 24（见 `.node-version`）与 `pnpm`（仍兼容 Node.js 20.19.0 及以上运行环境与 `npx` 直接调用）：

```sh
pnpm install                          # 安装依赖
pnpm dev                              # 编译并启动本地交互式主页
pnpm format                           # 自动格式化代码
pnpm format:check                     # 检查代码格式
pnpm lint                             # 静态代码检查
pnpm typecheck                        # TypeScript 类型检查
pnpm build                            # 清理并编译生产代码到 dist/
pnpm test                             # 编译并运行全量单元测试
pnpm check                            # 执行格式、Lint、类型检查与单元测试
pnpm verify:package                   # 打包并在隔离目录验证 npm 安装、多客户端 MCP 与凭据隔离
pnpm verify:live                      # 真实账号端到端验收
```

调试本地编译版本：

```sh
pnpm dev                              # 编译并启动本地 TUI 主页
node dist/index.js config --local     # 生成指向本地 dist/index.js 的 MCP 配置
```
