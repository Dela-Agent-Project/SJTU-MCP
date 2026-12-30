# sjtu-mcp

用命令行或 AI 助手查上海交通大学的校园网址和本人本科课表。非官方工具，独立运行，无需安装 Dela 或 Magpie。

**0.99.99 是候选版。** 以下命令固定版本。需要 Node.js 20 或更高版本，建议使用仍在维护的 [Node.js 24 或 26](https://nodejs.org/en/about/previous-releases)。查网址只用本地目录。查课表需要联网和系统钥匙串，登录时还需要桌面版 Chrome 或 Edge。

## 第一次使用

只想找校园入口，可以直接搜。支持中英文，省略关键词列出全部 10 个入口。目录参考[学校主页](https://www.sjtu.edu.cn/)、[教务处](https://jwc.sjtu.edu.cn/)和[交大云盘](https://pan.sjtu.edu.cn/)。

```sh
npx -y sjtu-mcp@0.99.99 search 作业
npx -y sjtu-mcp@0.99.99 search library
```

查本人课表时，先在终端运行以下命令。

```sh
npx -y sjtu-mcp@0.99.99 doctor
npx -y sjtu-mcp@0.99.99 login
```

1. `doctor` 检查目录、系统钥匙串和浏览器。三项都通过后运行 `login`。
2. 在独立窗口确认登录页地址为 `https://jaccount.sjtu.edu.cn/` 下的网页，再扫码或输入密码，按学校提示完成验证。**不要把密码、验证码或 Cookie 发给助手。**
3. 工具收到有效课表并保存登录状态后会自动关窗。看到「已连接」后就能查课。关闭窗口或按 Ctrl+C 可以取消，保留之前的登录。

```sh
npx -y sjtu-mcp@0.99.99 timetable --today
npx -y sjtu-mcp@0.99.99 timetable --tomorrow
npx -y sjtu-mcp@0.99.99 timetable --week current
npx -y sjtu-mcp@0.99.99 timetable --week next --weekday 1
```

## 查指定时间的课

| 想查什么 | 接在 `npx -y sjtu-mcp@0.99.99` 后面的参数 |
| --- | --- |
| 本学期全部排课和实践教学 | `timetable` |
| 某个学期 | `timetable --semester 2026-2027-1` |
| 第 3 教学周的周二 | `timetable --week 3 --weekday 2` |
| 指定日期 | `timetable --date 2026-12-31` |
| 所有周三的排课 | `timetable --weekday 3` |
| 让脚本读取结果 | `timetable --week 3 --json` |

- 学期最后一位 `1`、`2`、`3` 分别表示秋、春、夏。默认按上海日期估算，9 月至次年 2 月按秋季，3 至 7 月按春季，8 月按夏季。开学前后或查历史课表时，可用 `--semester` 指定。
- 周次是学校的教学周，范围 1 至 30。星期一到星期日用 1 至 7。日期和相对周次会与教务网返回的校历核对，无法确认时会提示改查学期或周次。日期选项不能和周次、星期同时使用。
- 按星期或单日筛选时只列有固定星期的课程。无固定星期的实践教学请查全学期。数据来自[教学信息服务网](https://i.sjtu.edu.cn/)，仅覆盖本科课表。空结果表示本次查询没有匹配记录。

## 接入 MCP 客户端

登录后运行 `npx -y sjtu-mcp@0.99.99 config`，将输出中的 `sjtu` 项合并到客户端已有的 `mcpServers`。命令只打印配置，不改动已有文件。

```json
{
  "mcpServers": {
    "sjtu": {
      "command": "npx",
      "args": ["-y", "sjtu-mcp@0.99.99"]
    }
  }
}
```

客户端会启动本地进程，通过标准输入输出（stdio）调用工具。手动运行无参数命令时，它会等待客户端请求。没有对外监听的网络端口。

| 只读工具 | 可选参数 | 可以这样问 |
| --- | --- | --- |
| `search_sjtu_services` | `query` | 交大的课程回放在哪里看？ |
| `get_sjtu_timetable` | `semester`、`week`、`weekday`、`date` | 我下周一有哪些课，分别在哪间教室？ |

`week` 接受数字或 `current`、`next`，`date` 接受 `YYYY-MM-DD`、`today`、`tomorrow`。查询结果包含适合阅读的文字和结构化数据。助手不能通过工具启动登录窗口、切换账号或提交教务操作。

## 登录状态和隐私

```sh
npx -y sjtu-mcp@0.99.99 status
npx -y sjtu-mcp@0.99.99 logout
```

- `status` 用实时课表请求验证连接，只显示状态。教务网会话到期时，工具先尝试一次学校单点登录。仍需本人认证时再运行 `login`。网络异常时可稍后重试。
- `login` 使用 [Playwright](https://playwright.dev/docs/browser-contexts) 的独立窗口。程序只从该窗口提取与教务网和 jAccount 有关的 Cookie，即学校用来识别登录状态的凭据。凭据经 AES-256-GCM 加密后保存在 `~/.sjtu-mcp/credentials/teaching.bin`，密钥放在系统钥匙串。工具不保存密码、完整浏览器配置或个人课表缓存。
- **只接入你信任的客户端。** 同一系统用户下的多个客户端共用这次登录。查询会把课表交给调用方，客户端可能把结果发给模型或保留在对话记录里。能以你身份运行的其他本机程序也可能访问钥匙串。请勿共享会话文件或密钥。
- `logout` 清除本工具的本地会话和密钥。已打开的客户端下次查询也需要登录。它不会注销学校网站、退出其他应用或删除已发送到对话里的数据。换号可重新运行 `login`。

## 遇到问题

| 现象 | 处理方法 |
| --- | --- |
| 登录窗口没打开 | 在有图形桌面的电脑运行 `doctor`。用 `login --browser chrome` 或 `login --browser edge` 指定浏览器。 |
| 钥匙串不可用 | 解锁 Windows 凭据管理器或 macOS 钥匙串。Linux 需已解锁的 Secret Service，例如 GNOME Keyring。安装时保留 npm 的平台依赖。 |
| 终端已登录，客户端仍提示登录 | 确认两边使用相同系统用户、版本和数据目录。可用环境变量 `SJTU_MCP_HOME` 指定独立的绝对路径，两边要一致。 |
| 需要脚本判断执行结果 | 加 `--json`。成功退出码为 0，执行失败为 1。`status` 在确认未登录时也返回 0，读 `state` 可区分 `signed_out`、`connected`、`expired` 和 `unavailable`。 |

候选版已用 Windows 和 Ubuntu 的真实浏览器、系统钥匙串及模拟学校响应验收，也核对过真实教务网数据。独立窗口从零完成本人认证及 macOS 真机验收仍待完成。
