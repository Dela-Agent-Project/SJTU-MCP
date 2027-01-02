<div align="center">

<img src="internal/gui/icon.png" width="96" height="96" alt="SJTU-MCP" />

# SJTU-MCP

**上海交通大学校园服务本地 MCP Server 与命令行工具（非官方）**

[官网](https://sjtumcp.changyo.me) · [图文教程](https://sjtumcp.changyo.me/guide/) · [下载发行版](https://github.com/Dela-Agent-Project/SJTU-MCP/releases) · [能力清单](docs/capabilities.md) · [命令行速查](docs/cli.md) · [贡献指南](CONTRIBUTING.md)

</div>

---

## 为什么是 SJTU-MCP

- **桌面、命令行与 MCP 三合一**：单一 Go 可执行文件同时提供图形控制台、CLI 和 stdio MCP Server，Agent 按需启动进程，无需桌面窗口常驻。
- **本机直连、凭据加密隔离**：凭据按服务使用系统钥匙串密钥独立加密保存，直连学校接口，不经第三方中转，客户端配置与工具返回值均不含凭据。
- **按需启用、范围可控**：支持通过 `--services` 或桌面勾选按服务导入，只给 AI 最小必要的工具权限，内置离线工具搜索。
- **开箱接入 10+ 款 Agent**：自动探测配置路径并无损合并写入 Codex、Claude Code、Cursor、Dela、Gemini CLI、OpenCode、Trae 等客户端。

---

## 能力总览

完整工具列表、身份差异、参数说明与限制详见 [能力清单与工具目录](docs/capabilities.md)，也可在[官网能力清单](https://sjtumcp.changyo.me/tools/)在线搜索。

### 账号服务

| 服务 | 标识 | 覆盖范围 |
| --- | --- | --- |
| 教务系统 | `teaching` | 本科生/研究生课表与考试、教师授课课表、空档与日历导出；本科生成绩、GPA、修业进度与开课信息 |
| Canvas | `canvas` | 课程大纲、待办、截止时间、缺交与测验、作业要求与评语、评分、录播机位/字幕导出与总结、公告、讨论与站内信只读、单文件与整课课件下载 |
| 选课社区 | `jcourse` | 课程与教师搜索、教师详情、社区公告、热度榜、分学期评分趋势、点评检索及个人清单与积分 |
| 水源社区 | `shuiyuan` | 分类与标签、主题搜索与阅读、本人书签与未读通知（需先取得社区书面许可） |
| 第二课堂 | `activity` | 活动类型、可报名与热门活动、本人报名状态 |
| 传承交大 | `share` | 课程与往年资料检索、评价回复、积分与记录、资料兑换与下载 |
| 交大问卷 | `wj` | 草稿预览与创建、问卷发布、回收数与选择题统计（实验性） |
| 交大邮箱 | `mail` | 文件夹、条件计数、搜索、只读查信与附件下载 |
| 交大云盘 | `pan` | 个人目录浏览、文件信息查询、按需下载、新建目录与分块上传（可选覆盖） |

### 公开服务（无需登录）

| 分类 | 服务标识 | 覆盖范围 |
| --- | --- | --- |
| 教学与资讯 | `jwc`、`curriculum`、`graduate`、`templates`、`lectures`、`notices`、`news` | 上课时间、校历与调课、教务处/研究生院通知与表格、公开培养计划、模板、讲座与新闻汇总 |
| 就业与实习 | `career` | 宣讲会、空中宣讲会、双选会、招聘与实习岗位检索 |
| 学习空间 | `library`、`study` | 图书馆开放时间、通告、在馆人数、电子数据库与自习教室 |
| 餐饮、运动与出行 | `dining`、`logistics`、`sports`、`bus`、`gates`、`map` | 食堂与就餐指数、后勤通知、体育场馆、校园巴士与班车、校门通行与校园地图 |
| 软件与网络 | `software`、`mirrors`、`hpc`、`it` | 正版软件、SJTUG 开源镜像、交我算手册与网络信息中心指南 |
| 学生社区与网址 | `guides`、`directory` | 课程笔记索引、SJTU Wiki / 生存手册目录及校园网址本地搜索 |

工具不提供选课、提交作业、发帖、发信或删信操作。

---

## 快速上手

首次使用可参考[官网图文教程](https://sjtumcp.changyo.me/guide/)。

1. 从[官网](https://sjtumcp.changyo.me)或 [GitHub Releases](https://github.com/Dela-Agent-Project/SJTU-MCP/releases) 下载程序。Windows 推荐双击 `-setup.exe` 安装包并点「一键安装」（如需自选目录，先点「更改安装位置」）；macOS 推荐双击 `.dmg` 安装镜像并将 `SJTU-MCP.app` 拖入「应用程序」文件夹后打开；Linux 在解压目录运行 `./sjtu-mcp`。
2. 在桌面端「校园服务」中展开需要的服务，按提示完成登录。
3. 在「接入 Agent」中选择工具范围，勾选客户端并点击「写入配置」，重启客户端即可使用（WorkBuddy 还需在 MCP 设置中手动启用 `sjtu`）。

安装后，桌面、命令行与 Agent 共用同一本机副本（Windows 默认 `%LOCALAPPDATA%\Programs\SJTU-MCP`，macOS/Linux 默认 `~/.sjtu-mcp/bin/` 并写入用户 PATH）。关闭桌面窗口不影响命令行和 Agent 使用。桌面端默认在后台静默检查并验证签名的正式版更新，仅运行命令行或 MCP 不会触发联网更新；可在「设置 → 通用 → 关于与更新」中关闭。

### 通过 npx 启动

已安装 Node.js 的用户也可直接运行（npm 包内含多平台 Go 二进制，首次下载较大）：

```sh
npx -y sjtu-mcp@latest gui          # 打开桌面端并安装本地命令
npx -y sjtu-mcp@latest --version    # 查看当前版本
npx -y sjtu-mcp@latest mcp          # 供 Agent 启动 MCP 服务
```

### 通过 Homebrew 安装（macOS / Linux）

已安装 [Homebrew](https://brew.sh/) 的用户可直接安装：

```sh
brew install dela-agent-project/tap/sjtu-mcp
```

### 支持的 Agent 与按需配置

支持 Codex、Claude Code、MiniMax Code、Dela、DeepSeek Harness、ZCode、WorkBuddy、Qoder（含 Qoder CN）、Trae CN、Trae、OpenCode、Gemini CLI、Antigravity、Cursor 和 GitHub Copilot CLI。手动接入其他客户端可运行 `sjtu-mcp config` 获取 JSON 配置。

[Antigravity](https://antigravity.google/docs/mcp/) 桌面端、IDE 和 CLI 共用 `~/.gemini/config/mcp_config.json`。在「接入 Agent」中勾选 Antigravity 并写入配置即可。已安装 Antigravity CLI 时，可运行 `agy mcp list` 确认 `sjtu` 已启用。

```sh
sjtu-mcp tools                                # 查看服务标识与工具数量
sjtu-mcp tools --query "Canvas 截止"          # 离线检索工具名
sjtu-mcp config --services public             # 生成仅含公开服务的配置
sjtu-mcp config --services jwc,dining,bus     # 按需组合指定服务
```

更多 `--services` 组合示例见[按服务配置 Agent](docs/capabilities.md#按服务配置-agent)。

> **Trae 提示**：Trae CN 与 Trae 国际版可分别勾选；[部分版本会限制工具数量](https://forum.trae.cn/t/topic/65)，建议先点「自选」缩小范围。另外 [Trae 启动命令不能含空格](https://docs.trae.cn/ide_add-mcp-servers)，若安装路径含空格请手动将 `command` 改为 `sjtu-mcp` 并保留 `args`。

---

## 隐私与安全要点

- 凭据使用系统钥匙串按服务独立加密保存在 `~/.sjtu-mcp/credentials/`；不缓存课表、成绩或邮件正文。
- 培养方案、邮件附件、课件、字幕、传承交大资料、交大云盘文件与 `.ics` 日历均按需明文保存到本机（默认 `~/.sjtu-mcp/downloads/`），不自动打开或解压。
- AI 可用已授权账号查询个人数据，并可能将其发送给模型服务商；启用 `wj`、`share` 或 `pan` 时可直接创建/发布问卷、消耗积分兑换资料，或在云盘新建目录与上传文件（可选覆盖），请**仅接入可信客户端**。
- 使用非官方客户端接入水源社区前，请先阅读[水源社区协议](https://shuiyuan.sjtu.edu.cn/tos)并取得书面许可；Canvas 个人令牌仅限本人本机使用。

完整边界与文件大小限制见[隐私与安全边界](docs/capabilities.md#隐私与安全边界)。

---

## 文档与参与贡献

| 文档 | 说明 |
| --- | --- |
| [能力清单与工具目录](docs/capabilities.md) | 全部账号服务与公开服务说明、身份差异、按服务配置与隐私边界 |
| [命令行速查](docs/cli.md) | CLI 常用命令示例与参数说明 |
| [架构与实现思路](docs/architecture.md) | 分层边界、安全隔离、登录/加密与核心机制 |
| [贡献指南](CONTRIBUTING.md) | 本地开发环境、资源生成、CI 自检与 PR 规范 |
