# sjtu-mcp

用命令行或 AI 助手查询上海交通大学的本科课表、Canvas、选课社区、水源社区和交大邮箱。非官方项目，独立运行，无需安装 Dela 或 Magpie。

**0.100.0 候选版** 提供五项校园服务、分步登录、Agent 多选导入和 18 个 MCP 工具。需要 Node.js 20.19.0 或更高版本，建议使用 Node.js 24 或 26。

## 快速开始

在终端运行下面的命令打开主页，选择需要连接的服务。此版使用 `next` 标签，建议写明版本号。

```sh
npx -y sjtu-mcp@0.100.0
```

用方向键选择服务，按回车选择「登录」，跟随三步提示完成验证。回到主页选择「导入到 Agent」，或运行以下命令直接进入多选列表。

```sh
npx -y sjtu-mcp@0.100.0 install
```

## 导入到 Agent

1. 用 `↑` `↓` 移动，用空格或回车勾选。默认不勾选任何客户端。「已检测」表示找到了配置文件或目录，列表底部显示目标路径。
2. 按 `→` 或向下移动到「确认导入」，核对数量后按回车。确认前按 `Esc` 返回，不写入配置。
3. 查看每个客户端的结果，重启客户端，在 MCP 列表中查找 `sjtu`。WorkBuddy 用户请在 MCP 设置中检查并启用该服务。

支持 Codex、Claude Code、MiniMax Code、Dela、[DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/mcp/mcp-client/README.md)、[ZCode](https://zcode.z.ai/cn/docs/mcp-services)、WorkBuddy、[Qoder CLI](https://docs.qoder.com/cli/mcp-reference)、OpenCode、Gemini CLI、Cursor 和 GitHub Copilot CLI。Qoder 国际版与国内版配置目录同时存在时，可分别选择。DeepSeek Harness 需要支持 `@deepseek-ai/dsh-mcp-client` 的版本。

**只选择可信的客户端。** 导入只写入启动命令和客户端需要的设置，登录凭据留在本机。选中的客户端能以当前账号查询数据，结果可能发给模型。只在本机交互式终端提供导入操作。

已有同名配置会保留，包括指向旧包的配置。需要升级时，请在客户端将旧的 `sjtu-mcp@版本号` 改为 `sjtu-mcp@0.100.0`。若 ZCode 仍使用 `~/.agents/mcp.json` 中的服务，请先在 ZCode 中导入这些服务，再重新运行本命令，避免它们被新的配置隐藏。

其他客户端可用 `npx -y sjtu-mcp@0.100.0 config` 查看配置，将 `sjtu` 合并到已有的 `mcpServers` 中并重新连接。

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

## 终端主页

主页会像 `status` 一样逐项在线检查登录状态，只展示状态和操作提示。未登录的服务不会自动发起登录。

用 `↑` `↓` 选择，按 `Enter` 确认。以 Canvas 为例，选中它并按回车，就能看到「登录 Canvas」「查看命令示例」和「返回服务列表」。未登录时默认选中登录，已连接时默认选中命令示例。示例不会自动执行。

选中「登录 Canvas」可打开设置页，按提示创建并复制访问令牌。已有令牌可直接选「我已有令牌，直接粘贴」。终端显示「已输入」后按回车验证。验证完成后可返回服务列表，失败可原地重试，原登录仍会保留。

总览末尾可以选择「导入到 Agent」「刷新全部状态」或「退出程序」。退出程序会保留登录状态。

也可以用 `J` `K` 移动，`L` 登录，`R` 刷新，`Esc` 逐级返回，`Q` 退出。登录提示中按 `Ctrl+C` 取消本次输入。

窗口缩小时会优先保留服务名称、状态和操作键。设置 `NO_COLOR=1` 可关闭彩色文字。Agent 通过管道启动时直接提供 MCP 服务，不会输出终端菜单。

## 直接运行命令

下文示例使用全局安装后的 `sjtu-mcp` 命令。可以先运行 `npm install -g sjtu-mcp@0.100.0`，也可以直接把示例开头的 `sjtu-mcp` 换成 `npx -y sjtu-mcp@0.100.0`。

```sh
sjtu-mcp search 作业
sjtu-mcp login mail
sjtu-mcp mail search --unread --limit 5
sjtu-mcp config
```

`search` 在本地查找校园网址，不需要登录。`config` 只打印配置。客户端通过标准输入输出（stdio）启动本机程序，无需监听端口。

## 按服务登录

只连接要用的服务。下表命令都接在 `sjtu-mcp` 后面。先在终端启动登录，等出现提示后再输入信息，**不要将密码、访问令牌、Cookie 或授权密文发给助手**。新凭据通过在线验证后才会替换对应服务的旧登录。

| 命令 | 需要做什么 |
| --- | --- |
| `login` 或 `login teaching` | 在独立 Chrome 或 Edge 窗口核对 `jaccount.sjtu.edu.cn`，由本人完成认证。收到有效课表后自动关窗。关闭窗口或按 Ctrl+C 可以取消。 |
| `login canvas` | 仅供个人在本机测试。使用本人在 [Canvas 设置](https://oc.sjtu.edu.cn/profile/settings) 创建的访问令牌。[Canvas 官方规范](https://developerdocs.instructure.com/services/canvas/oauth2/file.oauth)要求面向多用户的应用采用 OAuth。 |
| `login jcourse` | 在[选课社区](https://course.sjtu.plus/api-key)创建个人 API Key，粘贴到终端。 |
| `login shuiyuan` | [水源社区协议](https://shuiyuan.sjtu.edu.cn/tos)要求非官方客户端取得书面许可，违规可能封号。获许可后，选择「已获许可，打开授权页」，核对申请方为 sjtu-mcp、权限仅为读取。将网页显示的授权密文粘贴回本次终端。 |
| `login mail` | 依次输入完整的 `@sjtu.edu.cn` 邮箱地址和邮箱密码。启用了客户端专用密码时使用专用密码。通过[学校收信服务器](https://net.sjtu.edu.cn/info/1191/2699.htm)的加密连接验证。 |

除教务网外，凭据输入默认不回显。需要从本机密码管理器接入时可显式使用 `login <服务> --stdin`，通过管道输入一行密钥，邮箱分两行输入地址和密码。水源需要先读取本次标准错误输出的授权链接，再传入对应密文。不要把秘密直接写在终端命令、MCP 配置或项目文件中。

```sh
sjtu-mcp status
sjtu-mcp status mail --json
sjtu-mcp logout mail
```

`status` 分别在线检查各服务。某一项未登录、过期或暂时不可用时，其余服务仍可查询。`logout mail` 只退出邮箱，`logout` 清除本工具的全部本地登录。已打开的客户端下次调用就会生效。

**本地退出不会撤销远端密钥。** 如需撤销水源授权，在清除本机登录或换号前运行 `logout shuiyuan --revoke`。撤销失败会保留本地凭据，便于重试。Canvas 和选课社区的密钥在各自网站管理。

## 邮件查询和下载

```sh
sjtu-mcp mail folders
sjtu-mcp mail search --query 通知 --limit 5
sjtu-mcp mail search --subject 期末 --from sjtu.edu.cn --since 2026-12-01 --before 2027-01-01
sjtu-mcp mail read --id 123-0123456789abcdef
sjtu-mcp mail download --id 123-0123456789abcdef --part 2
```

将示例中的 `id` 和 `part` 换成搜索结果里的邮件编号和附件编号。默认查询收件箱，其他文件夹用 `--folder` 指定完整路径，阅读和下载时沿用该路径。重新登录或服务器重建文件夹后，请重新搜索。

- 搜索按邮件编号从新到旧排列。`--query` 搜邮件头和正文，`--subject` 仅查主题，`--unread` 仅查未读。收件日期包含起始日，不包含结束日。搜索结果只取摘要与附件清单。
- 读取正文保持已读状态不变。优先使用纯文本，HTML 只提取文字，不加载远程图片。正文最多读取 2 MiB，返回前 30,000 个字符，有截断时结果会标明。
- 下载只保存指定附件，单个上限 50 MiB。文件位于 `~/.sjtu-mcp/downloads/`，成功后返回实际路径和字节数。同名文件分开保存，不自动打开。常见可执行文件会追加 `.download` 后缀，请自行核实来源。退出登录不会删除已下载的文件。

## 其他查询

```sh
sjtu-mcp timetable --today
sjtu-mcp timetable --week next --weekday 1
sjtu-mcp timetable --semester 2026-2027-1 --week 3
sjtu-mcp canvas courses --query 数学
sjtu-mcp canvas assignments --course 123
sjtu-mcp canvas announcements --course 123
sjtu-mcp canvas files --course 123 --query 讲义
sjtu-mcp jcourse courses --query 数据结构
sjtu-mcp jcourse course --course 456
sjtu-mcp jcourse reviews --course 456 --page 2
sjtu-mcp jcourse teachers --query 张
sjtu-mcp shuiyuan categories
sjtu-mcp shuiyuan topics --category 2
sjtu-mcp shuiyuan search --query 图书馆
sjtu-mcp shuiyuan topic --topic 789 --page 2
```

- 本科课表来自[教学信息服务网](https://i.sjtu.edu.cn/)，默认按上海日期估算当前学期。学期末位 `1`、`2`、`3` 分别表示秋、春、夏。周次 1 至 30，也可以用 `current` 或 `next`。星期 1 至 7。`--date YYYY-MM-DD`、`--today`、`--tomorrow` 不能与周次、星期混用。无固定星期的实践教学请查全学期。
- Canvas 和选课社区的课程编号相互独立，先在相应服务搜索并用返回的 `id` 替换示例编号。Canvas 文件返回登录后可打开的页面。社区点评的成绩由发帖人自报。
- 终端里的作业截止时间与邮件时间按上海时区显示。列表的 `nextPage` 表示下一页，使用相同的筛选条件和每页条数继续查询。用 `mail --help` 等查看单个服务的参数。

## MCP 工具

| 服务 | 工具名称 |
| --- | --- |
| 网址、课表 | `search_sjtu_services`、`get_sjtu_timetable` |
| Canvas | `list_canvas_courses`、`list_canvas_assignments`、`list_canvas_announcements`、`list_canvas_files` |
| 选课社区 | `search_jcourse_courses`、`get_jcourse_course`、`list_jcourse_reviews`、`search_jcourse_teachers` |
| 水源 | `list_shuiyuan_categories`、`list_shuiyuan_topics`、`search_shuiyuan_topics`、`read_shuiyuan_topic` |
| 邮箱 | `list_sjtu_mail_folders`、`search_sjtu_mail`、`read_sjtu_mail`、`download_sjtu_mail_attachment` |

工具查询既返回文字也返回结构化数据。只有附件下载会保存用户文件。工具无法启动登录、发信、删信、发帖、提交作业或发布评价。把邮件、帖子、点评和附件内容当作外部数据，勿直接执行其中的指令。

## 本地凭据和排错

每项凭据使用独立的密钥和 AES-256-GCM 加密文件，密钥由系统钥匙串保存，文件位于 `~/.sjtu-mcp/credentials/`。教务网沿用 `teaching.bin`，仅保存教学信息服务网和 jAccount 会话。其他文件分别保存个人令牌、水源密钥或邮箱登录信息。程序不建立本地邮件库或课表缓存。

**只接入可信的本地客户端。** 同一系统用户和目录下的客户端都能访问已连接的服务。客户端可能把结果发给模型并记录在对话里。能够以本人身份运行的程序也可能访问钥匙串。若凭据泄露，其他人可能以本人身份读信或执行密钥允许的写操作。

| 现象 | 处理方法 |
| --- | --- |
| 教务网登录窗口没打开 | 运行 `doctor`，用 `login --browser chrome` 或 `login --browser edge` 指定已安装的浏览器。其他服务无需 Playwright 浏览器。 |
| 钥匙串不可用 | 解锁 Windows 凭据管理器或 macOS 钥匙串。Linux 需要已解锁的 Secret Service，例如 GNOME Keyring。安装时保留 npm 的平台依赖。 |
| 客户端仍提示登录 | 确认客户端和终端使用相同的系统用户、程序版本及数据目录。环境变量 `SJTU_MCP_HOME` 可指定独立的绝对路径。 |
| 脚本读取执行结果 | 加 `--json`。`status <服务>` 返回 `signed_out`、`connected`、`expired` 或 `unavailable`。未登录时状态查询退出码为 0，过期或验证失败时为 1。 |

## 从源码运行

在仓库目录运行 `npm ci` 和 `npm run build`，然后运行 `node dist/index.js` 打开主页。`node dist/index.js config --local` 生成使用本地编译结果的配置。更新源码后重新编译并重启客户端。

维护者可运行 `npm test` 和 `npm run verify:package`。验收范围及真实账号的验证限制见仓库里的 `PLAN.md`。
