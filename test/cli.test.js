import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { Client } from '@modelcontextprotocol/client';
import { StdioClientTransport } from '@modelcontextprotocol/client/stdio';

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
  const help = cli('--help').stdout;
  for (const command of ['search', 'login', 'logout', 'timetable', 'doctor', 'status', 'config'])
    assert.match(help, new RegExp(command));
  const result = cli('status', '--json');
  assert.equal(result.status, 0);
  assert.equal(JSON.parse(result.stdout).state, 'signed_out');
  assert.equal(JSON.parse(cli('search', '--json').stdout).services.length, 10);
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
  ]) {
    const result = cli(...args, '--json');
    assert.equal(result.status, 1);
    assert.equal(JSON.parse(result.stdout).error.code, 'usage');
    assert.doesNotMatch(result.stdout + result.stderr, /secret-marker/);
  }
  assert.equal(existsSync(home), false);
});

test('stdio exposes read-only discovery and stays signed out until interactive login', {
  timeout: 15000,
}, async () => {
  const client = new Client({ name: 'sjtu-mcp-test', version: '1.0.0' });
  try {
    await client.connect(
      new StdioClientTransport({ command: process.execPath, args: [entry], env }),
    );
    const { tools } = await client.listTools();
    const name = 'search_sjtu_services';
    assert.deepEqual(
      tools.map((tool) => tool.name),
      [name, 'get_sjtu_timetable'],
    );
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
    assert.equal(new Set(services.map((service) => service.url)).size, 10);
    for (const { url } of services) assert.match(url, /^https:\/\/[a-z.]+\.sjtu\.edu\.cn\/$/);
    const mail = await client.callTool({ name, arguments: { query: '邮箱' } });
    assert.deepEqual(mail.structuredContent.services, [
      { name: '交大邮箱', url: 'https://mail.sjtu.edu.cn/' },
    ]);
    const empty = await client.callTool({ name, arguments: { query: 'no-such-service' } });
    assert.deepEqual(empty.structuredContent.services, []);
  } finally {
    await client.close();
  }
});
