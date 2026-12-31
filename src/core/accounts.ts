import { createInterface, type Key } from 'node:readline';
import { Writable } from 'node:stream';
import { checkCanvas } from '../services/canvas.js';
import { checkJcourse } from '../services/jcourse.js';
import { checkMail } from '../services/mail.js';
import { checkShuiyuan, revokeShuiyuan, shuiyuanAuthorization } from '../services/shuiyuan.js';
import { fetchTimetable } from '../services/timetable.js';
import {
  type ExtraService,
  Failure,
  type Service,
  safeFailure,
  serviceIds,
  services,
} from './common.js';
import {
  checkDirectory,
  checkKeychain,
  credentials,
  logout,
  saveCredential,
  withCredential,
  withSession,
} from './session.js';

const prompts = {
  canvas: '仅供本人在本机使用。打开 https://oc.sjtu.edu.cn/profile/settings 获取自己的访问令牌。',
  jcourse: '请在 https://course.sjtu.plus/api-key 创建个人 API Key。',
  mail: '连接 mail.sjtu.edu.cn 的加密收信服务。若学校要求专用密码，请使用邮件客户端专用密码。',
  shuiyuan:
    '水源要求非官方客户端取得社区书面许可。请阅读 https://shuiyuan.sjtu.edu.cn/tos ，仅在已获许可时打开下方链接，核对 sjtu-mcp 只申请读取权限。',
};

type LoginGuide = {
  challenge?: ReturnType<typeof shuiyuanAuthorization>;
  input: (label: string, filled: boolean, last: boolean) => void;
  checking: () => void;
};

// 终端回显写入丢弃流，向导只接收输入框是否为空。
async function hidden(label: string, onChange?: (filled: boolean) => void) {
  const output = new Writable({
    write(_chunk, _encoding, done) {
      done();
    },
  });
  const rl = createInterface({ input: process.stdin, output, terminal: true, historySize: 0 });
  let filled = false;
  const changed = (_text: string, key: Key) => {
    if (key.name === 'escape') return rl.close();
    if (key.name === 'return' || key.name === 'enter' || filled === !!rl.line) return;
    filled = !!rl.line;
    onChange?.(filled);
  };
  try {
    return await new Promise<string>((resolve, reject) => {
      const stop = () => reject(new Failure('cancelled'));
      rl.once('SIGINT', stop);
      rl.once('close', stop);
      rl.once('line', resolve);
      if (onChange) {
        process.stdin.on('keypress', changed);
        onChange(false);
      } else process.stderr.write(`${label}（输入不显示）  `);
    });
  } finally {
    process.stdin.off('keypress', changed);
    rl.close();
    output.end();
    if (!onChange) process.stderr.write('\n');
  }
}

async function readLines(expected: number) {
  const chunks: Buffer[] = [];
  let bytes = 0;
  for await (const chunk of process.stdin) {
    bytes += chunk.length;
    if (bytes > 16384) throw new Failure('invalid_credential');
    chunks.push(chunk);
  }
  const lines = Buffer.concat(chunks)
    .toString('utf8')
    .replace(/\r?\n$/, '')
    .split(/\r?\n/);
  if (lines.length !== expected) throw new Failure('invalid_credential');
  return lines;
}

export async function loginService(service: ExtraService, stdin: boolean, guide?: LoginGuide) {
  if (Boolean(process.stdin.isTTY) === stdin) throw new Failure('terminal');
  checkDirectory();
  await checkKeychain();
  if (!guide && (!stdin || service === 'shuiyuan')) process.stderr.write(`${prompts[service]}\n`);
  const challenge =
    service === 'shuiyuan' ? (guide?.challenge ?? shuiyuanAuthorization()) : undefined;
  if (challenge && !guide) {
    process.stderr.write('如需撤销远端授权，请在本机退出或换号前运行 logout shuiyuan --revoke。\n');
    process.stderr.write(`${challenge.url.href}\n`);
  }
  const lines = stdin ? await readLines(service === 'mail' ? 2 : 1) : undefined;
  const get = async (label: string, last = true) => {
    const value = lines
      ? (lines.shift() ?? '')
      : await hidden(label, guide && ((filled) => guide.input(label, filled, last)));
    if (last) guide?.checking();
    return value;
  };
  try {
    if (service === 'mail') {
      const address = await get('交大邮箱地址', false);
      const password = await get('邮箱密码');
      const value = credentials.mail.safeParse({ address, password });
      if (!value.success) throw new Failure('mail_credential');
      await checkMail(value.data);
      await saveCredential('mail', value.data);
    } else if (service === 'shuiyuan' && challenge) {
      const value = challenge.decode(await get('授权页面显示的密文'));
      await checkShuiyuan(value);
      await saveCredential('shuiyuan', value);
    } else if (service === 'jcourse' || service === 'canvas') {
      const value = credentials[service].safeParse(
        await get(service === 'canvas' ? 'Canvas 访问令牌' : '选课社区 API Key'),
      );
      if (!value.success) throw new Failure('invalid_credential');
      if (service === 'canvas') await checkCanvas(value.data);
      else await checkJcourse(value.data);
      await saveCredential(service, value.data);
    }
  } catch (error) {
    if (error instanceof Failure && error.code === 'expired') throw new Failure('expired', service);
    throw error;
  }
}

export async function revokeAndLogout() {
  const id = await withCredential('shuiyuan', async (value, id) => {
    await revokeShuiyuan(value);
    return id;
  });
  await logout('shuiyuan', id);
}

export async function checkService(service: Service, signal?: AbortSignal) {
  try {
    switch (service) {
      case 'teaching':
        await withSession((jar) => fetchTimetable(jar, {}, signal));
        break;
      case 'canvas':
        await withCredential('canvas', (value) => checkCanvas(value, signal));
        break;
      case 'jcourse':
        await withCredential('jcourse', (value) => checkJcourse(value, signal));
        break;
      case 'shuiyuan':
        await withCredential('shuiyuan', (value) => checkShuiyuan(value, signal));
        break;
      case 'mail':
        await withCredential('mail', (value) => checkMail(value, signal));
        break;
    }
    return { state: 'connected', message: '已连接' } as const;
  } catch (error) {
    const { code, message } = safeFailure(error);
    if (code === 'signed_out' || code === 'expired') return { state: code, message } as const;
    return { state: 'unavailable', code, message: `暂时无法验证。${message}` } as const;
  }
}

export async function status(service?: Service) {
  const list = service ? [service] : serviceIds;
  const results = await Promise.all(list.map(async (id) => ({ id, ...(await checkService(id)) })));
  const text = results
    .map(({ id, message }) => {
      const label = services[id];
      const detail = message.startsWith(`${label} `) ? message.slice(label.length + 1) : message;
      return `${label}  ${detail}`;
    })
    .join('\n');
  const states = results.map((item) => item.state);
  if (states.includes('expired') || states.includes('unavailable')) process.exitCode = 1;
  const state = states.includes('connected')
    ? 'connected'
    : states.includes('unavailable')
      ? 'unavailable'
      : states.includes('expired')
        ? 'expired'
        : 'signed_out';
  return { data: service ? results[0] : { state, services: results }, text };
}
