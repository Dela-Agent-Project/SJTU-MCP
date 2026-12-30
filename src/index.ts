#!/usr/bin/env node
import { parseArgs } from 'node:util';
import { Failure, name, run, safeFailure, version } from './common.js';
import { formatServices, search } from './directory.js';

const help = `sjtu-mcp ${version}  上海交通大学校园服务 · 非官方

  search [关键词]    搜索校园网址，省略关键词列出全部
  login              在独立浏览器窗口登录 jAccount
  status             在线检查教务网登录状态
  timetable          查询本人本科课表，默认本学期
  logout             清除本工具在本机的登录状态
  doctor             检查浏览器、钥匙串和本地目录
  config             输出 MCP 客户端配置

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

无参数时通过标准输入输出启动 MCP 服务。
仅在学校登录页面认证，请勿将密码或 Cookie 发给助手。`;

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
    if (command === 'login' || command === 'doctor') allowed.push('browser');
    if (command === 'timetable')
      allowed.push('semester', 'week', 'weekday', 'today', 'tomorrow', 'date');
    for (const token of tokens) {
      if (token.kind !== 'option') continue;
      if (!allowed.includes(token.name) || used.has(token.name)) throw new Failure('usage');
      used.add(token.name);
    }
    if (command !== 'search' && rest.length) throw new Failure('usage');
    if ([values.date, values.today, values.tomorrow].filter((v) => v !== undefined).length > 1)
      throw new Failure('usage');
    const { browser } = values;
    if (browser !== undefined && browser !== 'chrome' && browser !== 'edge')
      throw new Failure('usage');
    return { command, rest, values, browser } as const;
  } catch {
    throw new Failure('usage');
  }
}

async function status() {
  const { withSession } = await import('./session.js');
  const { fetchTimetable } = await import('./timetable.js');
  try {
    await withSession((jar) => fetchTimetable(jar, {}));
    return { state: 'connected', message: '已连接，可实时查询本科课表。' };
  } catch (error) {
    const { code, message } = safeFailure(error);
    if (code === 'signed_out') return { state: code, message };
    process.exitCode = 1;
    if (code === 'expired') return { state: code, message };
    return { state: 'unavailable', code, message: `暂时无法验证。${message}` };
  }
}

function numberFlag(value?: string) {
  if (value === undefined) return;
  if (!/^\d{1,2}$/.test(value)) throw new Failure('usage');
  return Number(value);
}

async function main(args: string[]) {
  if (!args.length) {
    const { serve } = await import('./server.js');
    if (process.stdin.isTTY && process.stderr.isTTY)
      console.error(`正在等待 MCP 客户端。按 Ctrl+C 退出，运行 ${run} --help 查看命令。`);
    serve();
    return;
  }
  const { command, rest, values, browser } = options(args);
  const print = (data: unknown, text: string) =>
    console.log(values.json ? JSON.stringify(data) : text);
  if (values.help || command === 'help') return print({ help }, help);
  if (values.version) return print({ name, version }, version);
  switch (command) {
    case 'search': {
      const services = search(rest.join(' '));
      return print({ services }, formatServices(services));
    }
    case 'config': {
      const config = {
        mcpServers: { sjtu: { command: 'npx', args: ['-y', `${name}@${version}`] } },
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
      const { login } = await import('./browser.js');
      if (!values.json) console.error('正在检查本机环境。只在学校页面输入凭据。');
      await login(browser, (step) => console.error(step));
      return print({ state: 'connected' }, `已连接教学信息服务网。\n试试 ${run} timetable --today`);
    }
    case 'status': {
      const data = await status();
      return print(data, `教学信息服务网  ${data.message}`);
    }
    case 'logout': {
      const { logout } = await import('./session.js');
      await logout();
      return print(
        { state: 'signed_out' },
        '已清除 sjtu-mcp 的本机登录状态。学校和其他应用的会话保持不变。',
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
