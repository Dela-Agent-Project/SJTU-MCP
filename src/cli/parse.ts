import { parseArgs } from 'node:util';
import { Failure, run, type Service, serviceIds, version } from '../core/common.js';

export const helpText = `sjtu-mcp ${version}  上海交通大学校园服务 · 非官方

  sjtu-mcp           打开交互式总览，连接服务或导入到 Agent
  install            在终端多选并导入 MCP 到本地 Agent
  search [关键词]    搜索校园网址，省略关键词列出全部
  login [服务]        默认登录教务网，也可单独连接其他服务
  status [服务]       在线检查指定服务或全部服务
  timetable          查询本人本科课表，默认本学期
  canvas             查课程、作业、公告和文件
  jcourse            查课程、点评和教师
  shuiyuan           查看分类、主题、楼层和搜索
  mail               在线查询邮件、阅读和下载附件
  logout [服务]       清除指定服务的本机凭据，省略时退出全部
  doctor             检查浏览器、钥匙串和本地目录
  config [--local]   输出 MCP 配置，--local 使用当前可执行文件

服务名   teaching / canvas / jcourse / shuiyuan / mail
  ${run} login canvas
  ${run} canvas courses --query 数学
  ${run} jcourse courses --query 数据结构
  ${run} shuiyuan search --query 图书馆
  ${run} mail search --unread --limit 5
  ${run} mail --help     查看某个服务的命令
  login <服务> --stdin     从管道读入凭据（教务网除外）
  logout shuiyuan --revoke 同时撤销水源的远端授权

查课示例
  ${run} timetable --today
  ${run} timetable --week next
  ${run} timetable --date 2026-12-31
  ${run} timetable --week 3 --weekday 2
  ${run} timetable --semester 2026-2027-1

  --semester 学期    最后一位 1 秋、2 春、3 夏
  --week 教学周      1 到 30、current 本周或 next 下周
  --weekday 星期     1 到 7，周一到周日
  --date 日期        YYYY-MM-DD，按上海时间
  --today / --tomorrow  今天或明天
  日期不能与周次、星期同时使用。

  --browser chrome|edge  供 login 和 doctor 指定浏览器
  --json                 向脚本输出 JSON
  -h, --help             查看用法
  -v, --version          查看版本

无参数时，交互式终端打开总览，管道连接启动 MCP 服务。
请仅在学校页面或本机登录提示中输入凭据，勿将密码、密钥或 Cookie 发给助手。`;

export function parseCliArgs(args: string[]) {
  try {
    const result = parseArgs({
      args,
      allowPositionals: true,
      tokens: true,
      options: {
        help: { type: 'boolean', short: 'h' },
        version: { type: 'boolean', short: 'v' },
        json: { type: 'boolean' },
        browser: { type: 'string' },
        stdin: { type: 'boolean' },
        revoke: { type: 'boolean' },
        local: { type: 'boolean' },
        semester: { type: 'string' },
        week: { type: 'string' },
        weekday: { type: 'string' },
        date: { type: 'string' },
        today: { type: 'boolean' },
        tomorrow: { type: 'boolean' },
      },
    });
    const {
      positionals: [command, ...rest],
      values,
      tokens,
    } = result;
    const used = new Set<string>();
    const allowed = ['json', 'help', 'version'];
    let service: Service | undefined;
    if (command === 'login' || command === 'status' || command === 'logout') {
      if (rest.length > 1) throw new Failure('usage');
      if (rest.length) {
        service = serviceIds.find((id) => id === rest[0]);
        if (!service) throw new Failure('usage');
      }
      if (command === 'login')
        allowed.push(service && service !== 'teaching' ? 'stdin' : 'browser');
      if (command === 'logout' && service === 'shuiyuan') allowed.push('revoke');
    } else if (command !== 'search' && rest.length) throw new Failure('usage');
    if (command === 'doctor') allowed.push('browser');
    if (command === 'config') allowed.push('local');
    if (command === 'timetable')
      allowed.push('semester', 'week', 'weekday', 'today', 'tomorrow', 'date');
    for (const token of tokens) {
      if (token.kind !== 'option') continue;
      if (!allowed.includes(token.name) || used.has(token.name)) throw new Failure('usage');
      used.add(token.name);
    }
    if ([values.date, values.today, values.tomorrow].filter((v) => v !== undefined).length > 1)
      throw new Failure('usage');
    const { browser } = values;
    if (browser !== undefined && browser !== 'chrome' && browser !== 'edge')
      throw new Failure('usage');
    return { command, rest, values, browser, service } as const;
  } catch {
    throw new Failure('usage');
  }
}

export function numberFlag(value?: string) {
  if (value === undefined) return;
  if (!/^\d{1,2}$/.test(value)) throw new Failure('usage');
  return Number(value);
}
