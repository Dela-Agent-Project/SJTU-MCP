import assert from 'node:assert/strict';
import { publicEncrypt } from 'node:crypto';
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { PassThrough, Readable } from 'node:stream';
import { test } from 'node:test';
import { stripVTControlCharacters } from 'node:util';
import keyring from '@napi-rs/keyring';
import { ImapFlow } from 'imapflow';
import { revokeAndLogout, status } from '../dist/core/accounts.js';
import { safeFailure } from '../dist/core/common.js';
import { logout, saveCredential, withCredential } from '../dist/core/session.js';
import { queries } from '../dist/mcp/server.js';
import { shuiyuanAuthorization } from '../dist/services/shuiyuan.js';
import { home as showHome } from '../dist/tui/index.js';
import { fileBytes, mockImap, webResponse } from '../scripts/mock-services.js';

mockImap(ImapFlow);
const login = { address: 'user@sjtu.edu.cn', password: 'fixture-private-password' };
const water = { key: 'fixture-private-water', clientId: 'test-client' };
const run = (command, args = {}, signal) =>
  queries.find((q) => q.command === command).run(args, signal);
function setup(t) {
  const home = mkdtempSync(join(tmpdir(), 'sjtu-mcp-services-'));
  const previous = process.env.SJTU_MCP_HOME;
  process.env.SJTU_MCP_HOME = home;
  const keys = new Map();
  function Entry(service) {
    return {
      async setSecret(key) {
        keys.set(service, Buffer.from(key));
      },
      async getSecret() {
        return keys.get(service) ?? null;
      },
      async deleteCredential() {
        return keys.delete(service);
      },
    };
  }
  t.mock.method(keyring, 'AsyncEntry', Entry);
  const fetch = t.mock.method(globalThis, 'fetch', webResponse);
  t.after(() => {
    if (previous === undefined) delete process.env.SJTU_MCP_HOME;
    else process.env.SJTU_MCP_HOME = previous;
    rmSync(home, { recursive: true, force: true });
  });
  return { home, keys, fetch };
}

function terminal(t) {
  const input = Object.assign(new PassThrough(), {
    isTTY: true,
    isRaw: false,
    setRawMode(raw) {
      this.isRaw = raw;
    },
  });
  const output = Object.assign(new PassThrough(), {
    columns: 80,
    rows: 24,
    getColorDepth: () => 8,
  });
  t.mock.getter(process, 'stdin', () => input);
  t.mock.getter(process, 'stdout', () => output);
  let transcript = '';
  let rawOutput = '';
  const steps = [];
  output.on('data', (chunk) => {
    rawOutput += chunk.toString();
    const text = stripVTControlCharacters(chunk.toString());
    transcript += text;
    if (steps[0]?.[0].test(text)) {
      const [, keys] = steps.shift();
      setImmediate(() => input.write(keys));
    }
  });
  return { input, output, steps, text: () => transcript, raw: () => rawOutput };
}

test(
  'home hands input to the selected login, refreshes status, and never echoes secrets',
  {
    timeout: 8000,
  },
  async (t) => {
    const { fetch } = setup(t);
    const { input, output, steps, text, raw } = terminal(t);
    steps.push(
      [/❯ 教学信息服务网.*未登录/, '\x1b[B\r'],
      [/❯ 登录 Canvas/, '\r'],
      [/❯ 打开 Canvas 设置页/, '\x1b[B\r'],
      [/Canvas 访问令牌.*(等待粘贴|在此粘贴)/, 'fixture-private-canvas'],
      [/Canvas 访问令牌.*已输入/, '\r'],
      [/✓ Canvas 已连接.*❯ 返回服务列表/s, '\r'],
      [/❯ Canvas.*已连接/, '\r'],
      [/❯ 查看命令示例/, '\r'],
      [/canvas courses/, '\r'],
      [/❯ 查看命令示例/, '\x1b[A\r'],
      [/❯ 打开 Canvas 设置页/, '\x1b[B\r'],
      [/Canvas 访问令牌.*(等待粘贴|在此粘贴)/, '\x03'],
      [/❯ 重新登录 Canvas.*已取消登录/s, '\x1b[A\r'],
      [/❯ Canvas.*已连接/, '\x1b[B'.repeat(5)],
      [/❯ 刷新全部状态/, '\r'],
      [/❯ 刷新全部状态/, '\x1b[B'],
      [/❯ 退出程序/, '\r'],
    );
    await showHome();
    const transcript = text();
    const rawOutput = raw();
    assert.deepEqual(steps, []);
    assert.equal(input.isRaw, false);
    assert.equal(input.listenerCount('keypress'), 0);
    assert.equal(output.listenerCount('resize'), 0);
    assert.doesNotMatch(transcript, /fixture-private-/);
    assert.match(transcript, /允许融入使用的外部软件.*创建新的访问许可证/s);
    assert.match(transcript, /第 1\/3 步.*第 2\/3 步.*第 3\/3 步.*✓ Canvas 已连接/s);
    if (process.env.TERM !== 'dumb') {
      assert.equal(rawOutput.split('\x1b[?1049h').length, 2);
      assert.equal(rawOutput.split('\x1b[?1049l').length, 2);
    }
    assert.equal(fetch.mock.callCount(), 2);

    steps.push(
      [/❯ 教学信息服务网.*未登录.*Canvas.*已连接.*刷新全部状态/s, 'qlrj\x1b[B\x1b[C'],
      [/❯ 查看命令示例/, '\x1b[A\r'],
      [/❯ 打开 Canvas 设置页/, '\x1b[B\r'],
      [/Canvas 访问令牌.*(等待粘贴|在此粘贴)/, '\x1b'],
      [/❯ 重新登录 Canvas.*已取消登录/s, '\x1b'],
      [/❯ Canvas.*已连接/, `${'\x1b[B'.repeat(5)}\r`],
      [/已连接.*❯ 刷新全部状态/s, '\x1b'],
    );
    await showHome();
    assert.deepEqual(steps, []);
    assert.equal(fetch.mock.callCount(), 4);
  },
);

test(
  'direct login guides recover from invalid keys and separate the mail address and password',
  {
    timeout: 8000,
  },
  async (t) => {
    const { fetch } = setup(t);
    const { steps, text, input } = terminal(t);
    steps.push(
      [/新建 API Key.*我已有 API Key/s, '\x1b[B\r'],
      [/选课社区 API Key.*(等待粘贴|在此粘贴)/, 'fixture-private-invalid\r'],
      [/凭据无效或已过期.*❯ 重新尝试/s, '\r'],
      [/❯ 打开选课社区密钥页/, '\x1b[B\r'],
      [/选课社区 API Key.*(等待粘贴|在此粘贴)/, 'fixture-private-jcourse\r'],
      [/✓ 选课社区 已连接.*❯ 完成/s, '\r'],
    );
    await showHome({ login: 'jcourse' });
    assert.deepEqual(steps, []);
    assert.equal(fetch.mock.callCount(), 2);
    steps.push(
      [/❯ 开始输入邮箱地址/, '\r'],
      [/交大邮箱地址.*等待输入/, `${login.address}\r`],
      [/第 2\/3 步.*邮箱密码.*等待输入/s, `${login.password}\r`],
      [/✓ 交大邮箱 已连接.*❯ 完成/s, '\r'],
    );
    await showHome({ login: 'mail' });
    assert.deepEqual(steps, []);
    assert.equal(input.listenerCount('keypress'), 0);
    assert.equal(fetch.mock.callCount(), 2);
    assert.doesNotMatch(text(), /user@sjtu\.edu\.cn|fixture-private-/);
  },
);

test('mail searches by UID, reads only the body, and never caches messages or changes flags', async (t) => {
  const { home } = setup(t);
  await saveCredential('mail', login);
  const download = t.mock.method(ImapFlow.prototype, 'download');
  const search = t.mock.method(ImapFlow.prototype, 'search');
  assert.equal((await run('mail folders')).data.items.length, 1);
  const args = {
    query: '来自老师',
    subject: '通知',
    from: 'teacher',
    unread: true,
    since: '2026-12-01',
    before: '2027-01-01',
    limit: 1,
  };
  const first = await run('mail search', args);
  assert.deepEqual(search.mock.calls[0].arguments, [
    {
      deleted: false,
      seen: false,
      text: args.query,
      subject: args.subject,
      from: args.from,
      since: args.since,
      before: args.before,
    },
    { uid: true },
  ]);
  const message = first.data.items[0];
  assert.equal(first.data.nextPage, 2);
  assert.equal(message.subject, '通知 35');
  assert.equal((await run('mail search', { ...args, page: 2 })).data.items[0].subject, '通知 11');
  assert.equal((await run('mail search', { subject: '无记录' })).data.total, 0);
  assert.equal(download.mock.callCount(), 0);
  assert.equal(message.attachments.length, 2);
  assert.deepEqual(
    message.attachments.map((a) => a.name),
    ['测试报告.pdf', 'hello.cmd'],
  );
  const read = await run('mail read', { id: message.id });
  assert.equal(read.data.body, '正文 & 内容');
  assert.equal(read.data.unread, true);
  assert.equal(download.mock.callCount(), 1);
  assert.equal(download.mock.calls[0].arguments[1], '1');
  assert.deepEqual(readdirSync(home), ['credentials']);
  assert.deepEqual(readdirSync(join(home, 'credentials')), ['mail.bin']);
});

test('a redirected download directory and oversize stream cannot publish an attachment', async (t) => {
  const { home } = setup(t);
  await saveCredential('mail', login);
  const { id } = (await run('mail search')).data.items[0];
  const dest = join(home, 'downloads');
  const elsewhere = join(home, 'other');
  mkdirSync(elsewhere);
  symlinkSync(elsewhere, dest, process.platform === 'win32' ? 'junction' : 'dir');
  await assert.rejects(run('mail download', { id, part: '2' }), { code: 'download' });
  assert.deepEqual(readdirSync(elsewhere), []);
  rmSync(dest);
  const block = Buffer.alloc(1024 * 1024);
  t.mock.method(ImapFlow.prototype, 'download', async (_uid, _part, options) => {
    assert.equal(options.maxBytes, 50 * 1024 * 1024 + 1);
    return { content: Readable.from([...Array(50).fill(block), Buffer.of(1)]) };
  });
  await assert.rejects(run('mail download', { id, part: '2' }), { code: 'too_large' });
  assert.deepEqual(readdirSync(dest), []);
});

test('text body is preferred to HTML and mail truncation is explicit', async (t) => {
  setup(t);
  await saveCredential('mail', login);
  const { id } = (await run('mail search')).data.items[0];
  t.mock.method(ImapFlow.prototype, 'fetchOne', async (uid) => ({
    uid: Number(uid),
    bodyStructure: {
      type: 'multipart/alternative',
      childNodes: [
        { part: '1', type: 'text/html' },
        { part: '2', type: 'text/plain' },
      ],
    },
  }));
  const download = t.mock.method(ImapFlow.prototype, 'download', async () => ({
    content: Readable.from([Buffer.alloc(30001, 97)]),
  }));
  const result = await run('mail read', { id });
  assert.equal(download.mock.calls[0].arguments[1], '2');
  assert.equal(result.data.body.length, 30000);
  assert.equal(result.data.truncated, true);
});

test('a stale message id cannot fetch another folder, mailbox generation or login', async (t) => {
  setup(t);
  await saveCredential('mail', login);
  const { id } = (await run('mail search')).data.items[0];
  const fetch = t.mock.method(ImapFlow.prototype, 'fetchOne');
  await assert.rejects(run('mail read', { id, folder: 'Other' }), { code: 'mail_id' });
  const open = t.mock.method(ImapFlow.prototype, 'mailboxOpen');
  open.mock.mockImplementationOnce(async () => ({ uidValidity: 102n, readOnly: true }));
  await assert.rejects(run('mail download', { id, part: '2' }), { code: 'mail_id' });
  open.mock.mockImplementationOnce(async () => ({ uidValidity: 101n, readOnly: false }));
  await assert.rejects(run('mail read', { id }), { code: 'response' });
  await saveCredential('mail', { ...login, address: 'new@sjtu.edu.cn' });
  await assert.rejects(run('mail read', { id }), { code: 'mail_id' });
  assert.equal(fetch.mock.callCount(), 0);
});

test('attachments require listed parts and stay inside downloads with unique names and exact bytes', async (t) => {
  const { home } = setup(t);
  await saveCredential('mail', login);
  const { id } = (await run('mail search')).data.items[0];
  await assert.rejects(run('mail download', { id, part: '1' }), { code: 'attachment' });
  await assert.rejects(run('mail download', { id, part: '2', path: '../untrusted.pdf' }), {
    code: 'usage',
  });
  assert.deepEqual(readdirSync(home), ['credentials']);
  const a = (await run('mail download', { id, part: '2' })).data;
  const b = (await run('mail download', { id, part: '2' })).data;
  const c = (await run('mail download', { id, part: '3' })).data;
  assert.notEqual(a.path, b.path);
  assert.equal(realpathSync.native(dirname(a.path)), realpathSync.native(join(home, 'downloads')));
  assert.match(a.path, /-测试报告\.pdf$/);
  assert.match(c.path, /-hello\.cmd\.download$/);
  for (const item of [a, b, c]) {
    assert.deepEqual(readFileSync(item.path), fileBytes);
    assert.equal(item.bytes, fileBytes.length);
  }
  assert.equal(readdirSync(join(home, 'downloads')).length, 3);
});

test('transfer errors, cancellation, or concurrent logout do not publish a partial attachment', async (t) => {
  const { home } = setup(t);
  await saveCredential('mail', login);
  const { id } = (await run('mail search')).data.items[0];
  const input = { id, part: '2' };
  const download = t.mock.method(ImapFlow.prototype, 'download');
  const empty = () => assert.deepEqual(readdirSync(join(home, 'downloads')), []);
  download.mock.mockImplementationOnce(async () => ({
    content: Readable.from(
      (async function* () {
        yield fileBytes;
        throw new Error('fixture-private-transfer');
      })(),
    ),
  }));
  await assert.rejects(run('mail download', input), { code: 'download' });
  empty();
  const cancel = new AbortController();
  download.mock.mockImplementationOnce(async () => ({
    content: Readable.from(
      (async function* () {
        yield fileBytes;
        cancel.abort();
      })(),
    ),
  }));
  await assert.rejects(run('mail download', input, cancel.signal), { code: 'interrupted' });
  empty();
  download.mock.mockImplementationOnce(async () => ({
    content: Readable.from(
      (async function* () {
        yield fileBytes;
        await logout('mail');
        yield fileBytes;
      })(),
    ),
  }));
  await assert.rejects(run('mail download', input), { code: 'signed_out' });
  empty();
});

test('service keys are isolated, cannot be swapped, and a stale query cannot follow a new login', async (t) => {
  const { home, keys } = setup(t);
  await saveCredential('canvas', 'fixture-private-canvas');
  await saveCredential('jcourse', 'fixture-private-jcourse');
  await saveCredential('mail', login);
  assert.equal(keys.size, 3);
  const path = (name) => join(home, 'credentials', `${name}.bin`);
  for (const service of ['canvas', 'mail', 'jcourse'])
    assert.ok(!readFileSync(path(service)).includes('fixture-private-'));
  const bytes = readFileSync(path('canvas'));
  writeFileSync(path('canvas'), readFileSync(path('jcourse')));
  await assert.rejects(run('canvas courses'), { code: 'unreadable' });
  writeFileSync(path('canvas'), bytes);
  await assert.rejects(
    withCredential('canvas', async () => {
      await saveCredential('canvas', 'new-private-canvas');
      return 'private result';
    }),
    { code: 'changed' },
  );
  await logout('canvas');
  assert.equal(keys.size, 2);
  assert.ok((await run('jcourse courses')).data.items.length);
  await assert.rejects(
    withCredential('mail', async () => {
      await logout();
      return 'private result';
    }),
    { code: 'signed_out' },
  );
  assert.equal(keys.size, 0);
  assert.deepEqual(readdirSync(join(home, 'credentials')), []);
});

test('Canvas follows same-resource links and only exposes projected metadata', async (t) => {
  const { fetch } = setup(t);
  await saveCredential('canvas', 'fixture-private-canvas');
  assert.equal((await run('canvas courses', { query: '操作' })).data.items[0].id, 3);
  assert.equal(fetch.mock.callCount(), 2);
  const file = await run('canvas files', { course: 8 });
  const assignment = await run('canvas assignments', { course: 8 });
  assert.doesNotMatch(JSON.stringify([file, assignment]), /fixture-private-|verifier|<script/);
  assert.equal(assignment.data.items[1].status, '线下或无需提交');
  await assert.rejects(run('canvas files', { course: 999 }), { code: 'denied' });
  assert.equal((await status('canvas')).data.state, 'connected');
  for (const link of [
    'https://example.org/',
    'https://oc.sjtu.edu.cn/api/v1/users',
    'https://user@oc.sjtu.edu.cn/api/v1/courses',
    'http://oc.sjtu.edu.cn/api/v1/courses',
  ]) {
    fetch.mock.mockImplementationOnce(() =>
      Response.json([], { headers: { link: `<${link}>; rel="next"` } }),
    );
    const count = fetch.mock.callCount();
    await assert.rejects(run('canvas courses'), { code: 'response' });
    assert.equal(fetch.mock.callCount(), count + 1);
  }
});

test('HTTP failures remain distinguishable and never expose upstream bodies or credentials', async (t) => {
  const { fetch } = setup(t);
  await saveCredential('jcourse', 'fixture-private-jcourse');
  for (const [status, code] of [
    [302, 'network'],
    [401, 'expired'],
    [403, 'denied'],
    [429, 'rate_limit'],
    [500, 'network'],
    [200, 'response'],
  ]) {
    fetch.mock.mockImplementationOnce(() => new Response('fixture-private-marker', { status }));
    await assert.rejects(
      run('jcourse courses'),
      (error) => safeFailure(error).code === code && !error.message.includes('fixture-private'),
    );
  }
  fetch.mock.mockImplementationOnce(() => Response.json({ items: [] }));
  await assert.rejects(run('jcourse courses'), { code: 'response' });
  const count = fetch.mock.callCount();
  await assert.rejects(run('jcourse courses', {}, AbortSignal.abort()), { code: 'interrupted' });
  assert.equal(fetch.mock.callCount(), count);
  const data = await run('jcourse courses', { query: '数学&x=17', limit: 1, page: 2 });
  const url = fetch.mock.calls.at(-1).arguments[0];
  assert.equal(url.searchParams.get('q'), '数学&x=17');
  assert.equal(url.searchParams.has('x'), false);
  assert.equal(data.data.nextPage, 3);
  assert.equal(data.data.items[0].distribution, undefined);
});

test('Shuiyuan accepts only the current read-only authorization and keeps its key if revocation fails', async (t) => {
  const { fetch } = setup(t);
  const auth = shuiyuanAuthorization();
  const params = auth.url.searchParams;
  assert.equal(params.get('scopes'), 'read');
  assert.equal(params.get('padding'), 'oaep');
  const encrypt = (nonce) =>
    publicEncrypt(
      params.get('public_key'),
      Buffer.from(JSON.stringify({ nonce, key: water.key })),
    ).toString('base64');
  assert.throws(() => auth.decode(encrypt('wrong')), { code: 'authorization' });
  assert.throws(() => auth.decode('invalid'), { code: 'authorization' });
  const value = auth.decode(encrypt(params.get('nonce')));
  assert.equal(value.clientId, params.get('client_id'));
  await saveCredential('shuiyuan', value);
  const result = await run('shuiyuan topic', { topic: 5, limit: 1, page: 2 });
  assert.equal(result.data.items[0].number, 3);
  const found = await run('shuiyuan search', { query: '校历' });
  assert.equal(found.data.items[0].excerpt, '正文 & 内容');
  fetch.mock.mockImplementationOnce(() => new Response(null, { status: 500 }));
  await assert.rejects(revokeAndLogout(), { code: 'revoke' });
  assert.equal((await status('shuiyuan')).data.state, 'connected');
  await revokeAndLogout();
  assert.equal((await status('shuiyuan')).data.state, 'signed_out');
});
