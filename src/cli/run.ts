import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';
import {
  Failure,
  name,
  run,
  serverCommand,
  serviceIds,
  services,
  version,
} from '../core/common.js';
import { formatServices, search } from '../services/directory.js';
import { helpText, numberFlag, parseCliArgs } from './parse.js';

async function runService(args: string[]) {
  const { queries } = await import('../mcp/server.js');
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

export async function runCli(args: string[]) {
  if (!args.length) {
    if (process.stdin.isTTY && process.stdout.isTTY) {
      const { home } = await import('../tui/index.js');
      return home();
    }
    const { serve } = await import('../mcp/server.js');
    serve();
    return;
  }
  if (serviceIds.some((id) => id !== 'teaching' && id === args[0])) return runService(args);
  const { command, rest, values, browser, service } = parseCliArgs(args);
  const print = (data: unknown, text: string) =>
    console.log(values.json ? JSON.stringify(data) : text);
  if (values.help || command === 'help') return print({ help: helpText }, helpText);
  if (values.version) return print({ name, version }, version);
  switch (command) {
    case 'install': {
      if (values.json || !process.stdin.isTTY || !process.stdout.isTTY) throw new Failure('usage');
      const { home } = await import('../tui/index.js');
      return home({ install: true });
    }
    case 'search': {
      const found = search(rest.join(' '));
      return print({ services: found }, formatServices(found));
    }
    case 'config': {
      const entry = fileURLToPath(new URL('../index.js', import.meta.url));
      const config = {
        mcpServers: {
          sjtu: values.local ? { command: process.execPath, args: [entry] } : serverCommand,
        },
      };
      return print(config, JSON.stringify(config, null, 2));
    }
    case 'doctor': {
      const { doctor } = await import('../core/browser.js');
      const data = await doctor(browser);
      if (!data.ok) process.exitCode = 1;
      return print(
        data,
        data.checks.map((c) => `${c.ok ? '[通过]' : '[失败]'} ${c.label}  ${c.message}`).join('\n'),
      );
    }
    case 'login': {
      if (!values.json && !values.stdin && process.stdin.isTTY && process.stdout.isTTY) {
        const { home } = await import('../tui/index.js');
        return home({ login: service ?? 'teaching', browser });
      }
      if (service && service !== 'teaching') {
        const { loginService } = await import('../core/accounts.js');
        await loginService(service, !!values.stdin);
        return print(
          { state: 'connected', service },
          `已连接${services[service]}。运行 ${run} ${service} --help 查看命令。`,
        );
      }
      const { login } = await import('../core/browser.js');
      if (!values.json) console.error('正在检查本机环境。只在学校页面输入凭据。');
      await login(browser, (step) => console.error(step));
      return print({ state: 'connected' }, `已连接教学信息服务网。\n试试 ${run} timetable --today`);
    }
    case 'status': {
      const { status } = await import('../core/accounts.js');
      const { data, text } = await status(service);
      return print(data, text);
    }
    case 'logout': {
      const { logout } = await import('../core/session.js');
      if (values.revoke) {
        const { revokeAndLogout } = await import('../core/accounts.js');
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
      const { timetableInput, fetchTimetable, formatTimetable } = await import(
        '../services/timetable.js'
      );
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
      const { withSession } = await import('../core/session.js');
      const data = await withSession((jar) => fetchTimetable(jar, parsed.data));
      return print(data, formatTimetable(data));
    }
    default:
      throw new Failure('usage');
  }
}
