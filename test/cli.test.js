import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { stripVTControlCharacters } from 'node:util';
import { Client } from '@modelcontextprotocol/client';
import { StdioClientTransport } from '@modelcontextprotocol/client/stdio';
import stringWidth from 'string-width';
import { serviceIds, services } from '../dist/core/common.js';
import { renderHome } from '../dist/tui/index.js';

const entry = fileURLToPath(new URL('../dist/index.js', import.meta.url));
const home = join(tmpdir(), `sjtu-mcp-cli-${randomUUID()}`);
const env = { SJTU_MCP_HOME: home };
function cli(...args) {
  return spawnSync(process.execPath, [entry, ...args], {
    encoding: 'utf8',
    timeout: 10000,
    env: { ...process.env, ...env },
  });
}

test('CLI supports Chinese and English searches and rejects unsupported commands', () => {
  for (const query of ['作业', ' CaNvAs ', 'Ｃａｎｖａｓ 作业']) {
    const result = cli('search', query);
    assert.equal(result.status, 0);
    assert.equal(result.stdout.trim(), 'Canvas 在线教学平台  https://oc.sjtu.edu.cn/');
  }
  const invalid = cli('unsupported');
  assert.equal(invalid.status, 1);
  assert.equal(invalid.stdout, '');
});

test('help, config and JSON output work from a fresh account without browser or keychain access', () => {
  const version = cli('--version').stdout.trim();
  const config = JSON.parse(cli('config').stdout);
  assert.deepEqual(config, {
    mcpServers: { sjtu: { command: 'npx', args: ['-y', `sjtu-mcp@${version}`] } },
  });
  assert.deepEqual(JSON.parse(cli('config', '--local').stdout).mcpServers.sjtu, {
    command: process.execPath,
    args: [entry],
  });
  const help = cli('--help').stdout;
  for (const command of ['search', 'login', 'logout', 'timetable', 'doctor', 'status', 'config'])
    assert.match(help, new RegExp(command));
  const result = cli('status', '--json');
  assert.equal(result.status, 0);
  assert.equal(JSON.parse(result.stdout).state, 'signed_out');
  assert.equal(JSON.parse(cli('search', '--json').stdout).services.length, 11);
  const timetable = cli('timetable', '--today', '--json');
  assert.equal(timetable.status, 1);
  assert.equal(JSON.parse(timetable.stdout).error.code, 'signed_out');
  assert.match(JSON.parse(timetable.stdout).error.message, /login/);
  assert.equal(cli('logout').status, 0);
  assert.equal(existsSync(home), false);
});

test('invalid commands never initiate a login, reveal inputs, or silently change the requested query', () => {
  for (const args of [
    ['login', '--browser', 'unknown'],
    ['login', 'secret-marker'],
    ['login', '--password', 'secret-marker'],
    ['timetable', '--semester', '2026-2028-1'],
    ['timetable', '--date', '2026-02-30'],
    ['timetable', '--today', '--week', '2'],
    ['timetable', '--week', '1', '--week', '2'],
    ['timetable', '--week', '1e1'],
    ['logout', '--today'],
    ['search', '--week', '2'],
    ['login', 'canvas', 'secret-marker'],
    ['login', 'mail', '--password', 'secret-marker'],
    ['login', 'jcourse', '--browser', 'chrome'],
    ['login', '--stdin'],
    ['logout', 'canvas', '--revoke'],
    ['mail', 'search', '--limit', '51'],
    ['mail', 'search', '--since', '2026-12-31', '--before', '2026-12-31'],
    ['mail', 'search', '--folder', 'INBOX\nother'],
    ['mail', 'download', '--id', '1-0123456789abcdef', '--part', '../../x'],
    ['mail', 'download', '--id', '1-0123456789abcdef', '--part', '1.2', '--path', 'secret-marker'],
    ['canvas', 'assignments', '--course', '1e2'],
    ['jcourse', 'courses', '--query', 'abc', '--teacher', '23'],
    ['shuiyuan', 'topic', '--topic', '10', '--page', '1', '--page', '2'],
  ]) {
    const result = cli(...args, '--json');
    assert.equal(result.status, 1);
    assert.equal(JSON.parse(result.stdout).error.code, 'usage');
    assert.doesNotMatch(result.stdout + result.stderr, /secret-marker/);
  }
  assert.equal(existsSync(home), false);
});

test('CLI service discovery does not require any account or change the home directory', () => {
  for (const [id, action] of [
    ['mail', 'search'],
    ['jcourse', 'courses'],
    ['canvas', 'courses'],
    ['shuiyuan', 'topics'],
  ]) {
    const help = cli(id, '--help');
    assert.equal(help.status, 0);
    assert.ok(help.stdout.includes(`${id} ${action}`));
    const denied = cli(id, action, '--json');
    assert.equal(denied.status, 1);
    const { error } = JSON.parse(denied.stdout);
    assert.equal(error.code, 'signed_out');
    assert.ok(error.message.includes(`node dist/index.js login ${id}`));
    assert.equal(JSON.parse(cli('login', id, '--json').stdout).error.code, 'terminal');
    assert.equal(JSON.parse(cli('status', id, '--json').stdout).state, 'signed_out');
  }
  assert.equal(existsSync(home), false);
});

test('the terminal overview shows every state and fits small terminals without relying on color', () => {
  const states = new Map([
    ['teaching', { state: 'connected' }],
    ['canvas', { state: 'signed_out' }],
    ['jcourse', { state: 'expired' }],
    ['shuiyuan', { state: 'unavailable', message: '暂时无法验证' }],
  ]);
  const view = { selected: 'canvas', states, notice: '' };
  const frame = renderHome(view, 80, 24, 8);
  const plain = renderHome(view, 80, 24, 1);
  assert.notEqual(frame, plain);
  assert.equal(stripVTControlCharacters(frame), plain);
  for (const text of [
    '▄█████',
    '1/5 已连接',
    '❯ Canvas',
    '导入到 Agent',
    '退出程序',
    '未登录',
    '需重登',
    '未验证',
    '检查中',
    '╭─',
    '╰─',
    '↑↓ 移动',
    'Enter 确认',
    'Esc 退出',
    ...Object.values(services),
  ])
    assert.ok(plain.includes(text), text);
  assert.doesNotMatch(plain, /L 登录|Q 退出|R 刷新/);
  const menu = renderHome({ ...view, action: 'login' }, 80, 24, 1);
  assert.match(menu, /▾ Canvas.*❯ 登录 Canvas.*查看命令示例.*返回服务列表/s);
  assert.match(renderHome(view, 40, 15, 1), /SJTU-MCP/);
  assert.match(renderHome(view, 22, 6, 1), /请放大窗口\n❯ 退出程序 {2}Enter/);
  for (const columns of [26, 32, 34, 38, 48, 64, 65, 67, 68, 80, 120]) {
    for (const selected of serviceIds) {
      for (const action of [undefined, 'login', 'commands', 'back', 'examples']) {
        for (const rows of [8, 11, 20]) {
          const lines = renderHome({ ...view, selected, action }, columns, rows, 8).split('\n');
          assert.ok(lines.length <= rows);
          assert.equal(lines.filter((line) => line.includes('❯')).length, 1);
          for (const line of lines) assert.ok(stringWidth(line) < columns, line);
        }
      }
    }
  }
});

test('login instructions stay visible without clipping controls at different terminal sizes', () => {
  for (const selected of serviceIds) {
    for (const [columns, rows] of [
      [26, 8],
      [32, 10],
      [40, 13],
      [48, 16],
      [65, 20],
      [80, 24],
      [100, 35],
    ]) {
      const view = { selected, states: new Map(), notice: '' };
      const guides = [
        { stage: 'start' },
        { stage: 'input', step: 1, message: '授权页面显示的密文' },
        { stage: 'checking' },
        { stage: 'error', step: 2, message: '服务暂时无法连接，请检查网络，稍后再试。' },
        { stage: 'done' },
      ];
      const headings = [];
      for (const guide of guides) {
        const lines = renderHome(
          { ...view, guide: { ...guide, cursor: 0 } },
          columns,
          rows,
          8,
        ).split('\n');
        assert.ok(lines.length <= rows, lines.join('\n'));
        for (const line of lines) assert.ok(stringWidth(line) < columns, line);
        headings.push(lines.findIndex((line) => line.includes('连接')));
        if (guide.stage === 'input') assert.match(lines.join('\n'), /Esc 取消/);
        if (guide.stage === 'start') assert.match(lines.join('\n'), /返回服务菜单/);
        if (guide.stage === 'error') assert.match(lines.join('\n'), /❯ 重新尝试/);
      }
      assert.equal(new Set(headings).size, 1);
    }
  }
});

test('no arguments on a terminal navigate the home page and restore the cursor on exit', () => {
  const terminal = `
    process.stdin.isTTY = process.stdout.isTTY = true;
    process.stdin.setRawMode = (raw) => { process.stdin.isRaw = raw };
    process.stdin.isRaw = false;
    process.on('exit', () => { if (process.stdin.isRaw) process.exitCode = 1 });
  `;
  for (const quit of ['\r', '\x1b', '\x03']) {
    const result = spawnSync(
      process.execPath,
      ['--import', `data:text/javascript,${encodeURIComponent(terminal)}`, entry],
      {
        encoding: 'utf8',
        timeout: 5000,
        env: { ...process.env, ...env, TERM: 'xterm-256color', NO_COLOR: '1' },
        input: `\x1b[B\r\x1b[B\r\r\x1b[B\r\x1b[A\x1b[A${quit}`,
      },
    );
    assert.equal(result.status, 0, result.stderr);
    const text = stripVTControlCharacters(result.stdout);
    assert.match(
      text,
      /❯ Canvas.*❯ 查看命令示例.*canvas courses.*❯ 返回服务菜单.*❯ 返回服务列表.*❯ Canvas.*❯ 退出程序/s,
    );
    assert.ok(result.stdout.endsWith('\x1b[?25h\x1b[?1049l'));
    assert.equal(existsSync(home), false);
  }
});

test(
  'stdio discovers all services and stays signed out until a separate local login',
  {
    timeout: 15000,
  },
  async () => {
    const client = new Client({ name: 'sjtu-mcp-test', version: '1.0.0' });
    try {
      await client.connect(
        new StdioClientTransport({ command: process.execPath, args: [entry], env }),
      );
      const { tools } = await client.listTools();
      const name = 'search_sjtu_services';
      const expected = {
        canvas: [
          ['list_canvas_courses', {}],
          ['list_canvas_assignments', { course: 1 }],
          ['list_canvas_announcements', { course: 1 }],
          ['list_canvas_files', { course: 1 }],
        ],
        jcourse: [
          ['search_jcourse_courses', {}],
          ['get_jcourse_course', { course: 1 }],
          ['list_jcourse_reviews', { course: 1 }],
          ['search_jcourse_teachers', {}],
        ],
        shuiyuan: [
          ['list_shuiyuan_categories', {}],
          ['list_shuiyuan_topics', {}],
          ['search_shuiyuan_topics', { query: '课程' }],
          ['read_shuiyuan_topic', { topic: 1 }],
        ],
        mail: [
          ['list_sjtu_mail_folders', {}],
          ['search_sjtu_mail', {}],
          ['read_sjtu_mail', { id: '1-0123456789abcdef' }],
          ['download_sjtu_mail_attachment', { id: '1-0123456789abcdef', part: '2' }],
        ],
      };
      assert.equal(tools.length, 18);
      for (const [service, entries] of Object.entries(expected)) {
        for (const [name, args] of entries) {
          const registered = tools.find((t) => t.name === name);
          assert.equal(registered.annotations.readOnlyHint, !name.startsWith('download_'));
          assert.equal(registered.annotations.destructiveHint, false);
          assert.equal(registered.inputSchema.additionalProperties, false);
          assert.doesNotMatch(
            JSON.stringify(registered.inputSchema.properties),
            /"(?:key|token|password|url|path)"\s*:/,
          );
          const result = await client.callTool({ name, arguments: args });
          assert.equal(result.isError, true);
          assert.equal(result.structuredContent, undefined);
          assert.ok(result.content[0].text.includes(`login ${service}`));
        }
      }
      assert.equal(tools[0].annotations.readOnlyHint, true);
      assert.equal(tools[1].annotations.readOnlyHint, true);
      assert.equal(tools[1].annotations.openWorldHint, true);
      const result = await client.callTool({ name: 'get_sjtu_timetable', arguments: {} });
      assert.equal(result.isError, true);
      assert.match(result.content[0].text, /login/);
      assert.equal(result.structuredContent, undefined);
      assert.equal(existsSync(home), false);
      const all = await client.callTool({ name, arguments: {} });
      const { services } = all.structuredContent;
      assert.equal(new Set(services.map((service) => service.url)).size, 11);
      for (const { url } of services)
        assert.match(url, /^https:\/\/(?:[a-z.]+\.sjtu\.edu\.cn|course\.sjtu\.plus)\/$/);
      const mail = await client.callTool({ name, arguments: { query: '邮箱' } });
      assert.deepEqual(mail.structuredContent.services, [
        { name: '交大邮箱', url: 'https://mail.sjtu.edu.cn/' },
      ]);
      const empty = await client.callTool({ name, arguments: { query: 'no-such-service' } });
      assert.deepEqual(empty.structuredContent.services, []);
    } finally {
      await client.close();
    }
  },
);
