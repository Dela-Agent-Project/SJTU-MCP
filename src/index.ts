#!/usr/bin/env node
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';
import {
  Failure,
  name,
  run,
  type Service,
  safeFailure,
  serverCommand,
  serviceIds,
  services,
  version,
} from './common.js';
import { formatServices, search } from './directory.js';

const help = `sjtu-mcp ${version}  上海交通大学校园服务 · 非官方

  sjtu-mcp           打开校园服务总览，可多选 Agent 导入 MCP
  install            在终端选择要导入 MCP 的 Agent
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

function options(args: string[]) {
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

async function runService(args: string[]) {
  const { queries } = await import('./server.js');
  const [service, action, ...flags] = args;
  const tools = queries.filter((tool) => tool.command.startsWith(`${service} `));
  const tool = tools.find((t) => t.command === `${service} ${action}`);
  if (!action || args.includes('--help') || args.includes('-h')) {
    const help = tools
      .map((t) => {
        const required = t.inputSchema.toJSONSchema().required ?? [];
        const params = Object.keys(t.inputSchema.shape).map((key) => {
          const flag = `--${key}${key === 'unread' ? '' : ' <值>'}`;
          return required.includes(key) ? flag : `[${flag}]`;
        });
        return `  ${t.command} ${params.join(' ')}\n    ${t.description}`;
      })
      .join('\n');
    const text = `${run} login ${service}  连接服务\n${help}\n  --json  输出结构化数据`;
    return console.log(args.includes('--json') ? JSON.stringify({ help: text }) : text);
  }
  if (!tool) throw new Failure('usage');
  const input: Record<string, unknown> = {};
  let json = false;
  try {
    const options: Record<string, { type: 'boolean' | 'string' }> = { json: { type: 'boolean' } };
    for (const field of Object.keys(tool.inputSchema.shape))
      options[field] = { type: field === 'unread' ? 'boolean' : 'string' };
    const { values, tokens } = parseArgs({ args: flags, options, tokens: true });
    if (tokens.length !== Object.keys(values).length) throw new Failure('usage');
    json = values.json === true;
    for (const [key, value] of Object.entries(values)) {
      if (key === 'json') continue;
      if (['page', 'limit', 'course', 'teacher', 'category', 'topic'].includes(key)) {
        if (typeof value !== 'string' || !/^\d+$/.test(value)) throw new Failure('usage');
        input[key] = Number(value);
      } else input[key] = value;
    }
  } catch {
    throw new Failure('usage');
  }
  const cancel = new AbortController();
  const stop = () => cancel.abort();
  process.once('SIGINT', stop);
  process.once('SIGTERM', stop);
  try {
    const { data, text } = await tool.run(input, cancel.signal);
    console.log(json ? JSON.stringify(data) : text);
  } finally {
    process.off('SIGINT', stop);
    process.off('SIGTERM', stop);
  }
}

function numberFlag(value?: string) {
  if (value === undefined) return;
  if (!/^\d{1,2}$/.test(value)) throw new Failure('usage');
  return Number(value);
}

async function main(args: string[]) {
  if (!args.length) {
    if (process.stdin.isTTY && process.stdout.isTTY) {
      const { home } = await import('./home.js');
      return home();
    }
    const { serve } = await import('./server.js');
    serve();
    return;
  }
  if (serviceIds.some((id) => id !== 'teaching' && id === args[0])) return runService(args);
  const { command, rest, values, browser, service } = options(args);
  const print = (data: unknown, text: string) =>
    console.log(values.json ? JSON.stringify(data) : text);
  if (values.help || command === 'help') return print({ help }, help);
  if (values.version) return print({ name, version }, version);
  switch (command) {
    case 'install': {
      if (values.json || !process.stdin.isTTY || !process.stdout.isTTY) throw new Failure('usage');
      const { home } = await import('./home.js');
      return home({ install: true });
    }
    case 'search': {
      const services = search(rest.join(' '));
      return print({ services }, formatServices(services));
    }
    case 'config': {
      const config = {
        mcpServers: {
          sjtu: values.local
            ? { command: process.execPath, args: [fileURLToPath(import.meta.url)] }
            : serverCommand,
        },
      };
      return print(config, JSON.stringify(config, null, 2));
    }
    case 'doctor': {
      const { doctor } = await import('./browser.js');
      const data = await doctor(browser);
      if (!data.ok) process.exitCode = 1;
      return print(
        data,
        data.checks.map((c) => `${c.ok ? '[通过]' : '[失败]'} ${c.label}  ${c.message}`).join('\n'),
      );
    }
    case 'login': {
      if (!values.json && !values.stdin && process.stdin.isTTY && process.stdout.isTTY) {
        const { home } = await import('./home.js');
        return home({ login: service ?? 'teaching', browser });
      }
      if (service && service !== 'teaching') {
        const { loginService } = await import('./accounts.js');
        await loginService(service, !!values.stdin);
        return print(
          { state: 'connected', service },
          `已连接${services[service]}。运行 ${run} ${service} --help 查看命令。`,
        );
      }
      const { login } = await import('./browser.js');
      if (!values.json) console.error('正在检查本机环境。只在学校页面输入凭据。');
      await login(browser, (step) => console.error(step));
      return print({ state: 'connected' }, `已连接教学信息服务网。\n试试 ${run} timetable --today`);
    }
    case 'status': {
      const { status } = await import('./accounts.js');
      const { data, text } = await status(service);
      return print(data, text);
    }
    case 'logout': {
      const { logout } = await import('./session.js');
      if (values.revoke) {
        const { revokeAndLogout } = await import('./accounts.js');
        await revokeAndLogout();
      } else await logout(service);
      return print(
        { state: 'signed_out' },
        values.revoke
          ? '已撤销水源授权并清除本机登录状态。'
          : `已清除${service ? services[service] : '全部服务'}的本机登录状态。学校和其他应用的会话保持不变。`,
      );
    }
    case 'timetable': {
      const { timetableInput, fetchTimetable, formatTimetable } = await import('./timetable.js');
      const parsed = timetableInput.safeParse({
        semester: values.semester,
        week:
          values.week === 'current' || values.week === 'next'
            ? values.week
            : numberFlag(values.week),
        weekday: numberFlag(values.weekday),
        date: values.today ? 'today' : values.tomorrow ? 'tomorrow' : values.date,
      });
      if (!parsed.success) throw new Failure('usage');
      const { withSession } = await import('./session.js');
      const data = await withSession((jar) => fetchTimetable(jar, parsed.data));
      return print(data, formatTimetable(data));
    }
    default:
      throw new Failure('usage');
  }
}

const args = process.argv.slice(2);
try {
  await main(args);
} catch (error) {
  const { code, message } = safeFailure(error);
  process.exitCode = 1;
  if (args.includes('--json')) console.log(JSON.stringify({ error: { code, message } }));
  else console.error(message);
}
