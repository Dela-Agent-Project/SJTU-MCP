import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { Client } from '@modelcontextprotocol/client';
import { getDefaultEnvironment, StdioClientTransport } from '@modelcontextprotocol/client/stdio';

const live = process.argv.includes('--live');
const manifest = JSON.parse(readFileSync('package.json', 'utf8'));
const dir = mkdtempSync(join(tmpdir(), 'sjtu-mcp-pack-'));
const home = join(dir, 'isolated');
const entry = join(dir, 'node_modules', 'sjtu-mcp', 'dist', 'index.js');
const preload = ['--import', new URL('./mock-campus.js', import.meta.url).href];
const env = { ...getDefaultEnvironment(), SJTU_MCP_HOME: home };
for (const key of [
  'DISPLAY',
  'WAYLAND_DISPLAY',
  'DBUS_SESSION_BUS_ADDRESS',
  'XDG_RUNTIME_DIR',
  'LANG',
])
  if (process.env[key]) env[key] = process.env[key];
const clients = new Set();
const failures = [];
const privateText = /fixture-private-|Bearer |Set-Cookie:|ticket=|npm_[A-Za-z0-9]{30,}/i;

function npm(cwd, ...args) {
  const result = spawnSync(process.execPath, [process.env.npm_execpath, ...args], {
    encoding: 'utf8',
    cwd,
    timeout: 180000,
  });
  if (result.status !== 0) {
    console.error(result.stderr);
    throw new Error(`npm ${args[0]} failed`);
  }
  return result.stdout.trim();
}

function install() {
  const [pack] = JSON.parse(npm(process.cwd(), 'pack', '--json'));
  const allowed = [
    'README.md',
    'package.json',
    ...readdirSync('src')
      .filter((f) => f.endsWith('.ts'))
      .map((f) => `dist/${f.slice(0, -3)}.js`),
  ];
  assert.deepEqual(pack.files.map((f) => f.path).sort(), allowed.sort());
  assert.equal(pack.version, manifest.version);
  writeFileSync(join(dir, 'package.json'), '{"private":true}');
  npm(dir, 'install', resolve(pack.filename));
  for (const file of allowed) {
    const source = readFileSync(join(dir, 'node_modules', 'sjtu-mcp', file), 'utf8');
    assert.ok(!privateText.test(source), `sensitive text in ${file}`);
  }
  assert.equal(npm(dir, 'exec', '--offline', '--', 'sjtu-mcp', '--version'), manifest.version);
  console.log(`PASS  ${pack.filename} · ${allowed.length} files · clean install · npx`);
  console.log(pack.integrity);
}

function cli(args, expected = 0, scenario) {
  const interactive = live && args[0] === 'login';
  const argv = [...(scenario ? preload : []), entry, ...args, ...(interactive ? [] : ['--json'])];
  const result = spawnSync(process.execPath, argv, {
    cwd: dir,
    env: scenario ? { ...env, FIXTURE: scenario } : env,
    encoding: 'utf8',
    timeout: interactive ? 340000 : 60000,
    stdio: interactive ? 'inherit' : 'pipe',
    maxBuffer: 8 * 1024 * 1024,
  });
  assert.equal(result.status, expected, `unexpected exit for ${args[0]} (${scenario ?? 'native'})`);
  if (interactive) return;
  assert.ok(!privateText.test(result.stdout + result.stderr), 'sensitive text in CLI output');
  return JSON.parse(result.stdout);
}

async function connect(useConfig = false) {
  const client = new Client({ name: 'sjtu-package-check', version: manifest.version });
  clients.add(client);
  const options = useConfig
    ? cli(['config']).mcpServers.sjtu
    : {
        command: process.execPath,
        args: live ? [entry] : [...preload, entry],
      };
  const transport = new StdioClientTransport({
    ...options,
    cwd: dir,
    stderr: 'pipe',
    env: useConfig
      ? { ...env, npm_config_offline: 'true' }
      : live
        ? env
        : { ...env, FIXTURE: 'persisted' },
  });
  transport.stderr.on('data', (chunk) => {
    if (privateText.test(chunk.toString())) failures.push('sensitive stderr');
  });
  client.onerror = () => failures.push('invalid protocol message');
  await client.connect(transport);
  assert.equal(client.getServerVersion().version, manifest.version);
  const { tools } = await client.listTools();
  assert.deepEqual(
    tools.map((tool) => tool.name),
    ['search_sjtu_services', 'get_sjtu_timetable'],
  );
  assert.ok(tools.every((tool) => tool.annotations.readOnlyHint));
  return client;
}

async function signedOut(client) {
  const search = await client.callTool({
    name: 'search_sjtu_services',
    arguments: { query: '作业' },
  });
  assert.equal(search.structuredContent.services[0].url, 'https://oc.sjtu.edu.cn/');
  const denied = await client.callTool({ name: 'get_sjtu_timetable', arguments: {} });
  assert.ok(denied.isError && !denied.structuredContent && /login/.test(denied.content[0].text));
}
async function read(client, account = 'A') {
  const result = await client.callTool({ name: 'get_sjtu_timetable', arguments: {} });
  assert.ok(
    !result.isError && Array.isArray(result.structuredContent?.items),
    'missing MCP schedule',
  );
  assert.ok(!privateText.test(JSON.stringify(result)), 'sensitive text in MCP output');
  if (!live) assert.equal(result.structuredContent.items[0].courseName, `模拟课程 ${account}`);
  return result.structuredContent;
}

function signIn(scenario) {
  cli(['login'], 0, live ? undefined : scenario);
  const status = cli(['status'], 0, live ? undefined : 'persisted');
  assert.equal(status.state, 'connected');
  assert.ok(!status.items);
  assert.deepEqual(readdirSync(home), ['credentials']);
  assert.deepEqual(readdirSync(join(home, 'credentials')), ['teaching.bin']);
  assert.ok(!readFileSync(join(home, 'credentials', 'teaching.bin')).includes('fixture-private-'));
}

function checkFailures() {
  const file = join(home, 'credentials', 'teaching.bin');
  const original = readFileSync(file);
  for (const [scenario, code] of [
    ['cancel', 'cancelled'],
    ['no-browser', 'browser'],
    ['locked', 'keychain'],
    ['invalid', 'invalid_data'],
  ]) {
    assert.equal(cli(['login'], 1, scenario).error.code, code);
    assert.deepEqual(readFileSync(file), original);
  }
  for (const [scenario, state] of [
    ['expired', 'expired'],
    ['invalid', 'unavailable'],
    ['network', 'unavailable'],
  ]) {
    assert.equal(cli(['status'], 1, scenario).state, state);
    assert.deepEqual(readFileSync(file), original);
  }
  const date = cli(['timetable', '--date', '2026-09-23'], 0, 'persisted');
  assert.equal(date.week, 2);
  assert.equal(date.items[0].date, date.date);
  console.log(
    'PASS  cancel · locked keychain · missing browser · malformed data · expired SSO · network · calendar',
  );
}

try {
  install();
  console.log(
    live
      ? 'Real jAccount login required twice.'
      : 'Simulated school responses · native browser and OS keychain',
  );
  assert.equal(cli(['doctor']).ok, true);
  assert.equal(cli(['status']).state, 'signed_out');
  const initial = await connect(true);
  await signedOut(initial);
  await initial.close();
  console.log('PASS  doctor · generated npx config · anonymous CLI, search and protected tool');
  if (live) {
    const { CookieJar } = createRequire(entry)('tough-cookie');
    const { fetchTimetable } = await import(new URL('./timetable.js', pathToFileURL(entry)).href);
    await assert.rejects(fetchTimetable(new CookieJar(), {}), { code: 'expired' });
    console.log('PASS  anonymous timetable request was refused by the school');
  }
  signIn('first');
  if (!live) checkFailures();
  let a = await connect();
  const b = await connect();
  const [one, two] = await Promise.all([read(a), read(b)]);
  const fromCli = cli(['timetable'], 0, live ? undefined : 'persisted');
  for (const other of [two, fromCli]) {
    assert.ok(one.semester === other.semester && one.items.length === other.items.length);
    assert.ok(
      one.items.every(
        (row, i) =>
          row.courseName === other.items[i].courseName && row.periods === other.items[i].periods,
      ),
    );
  }
  await a.close();
  await read(b);
  a = await connect();
  await read(a);
  console.log('PASS  timetable validation · two independent MCP clients · restart · CLI parity');
  cli(['logout']);
  assert.equal(cli(['status']).state, 'signed_out');
  await Promise.all([signedOut(a), signedOut(b), signedOut(await connect())]);
  console.log('PASS  logout blocks all existing and new clients, search remains available');
  signIn('second');
  await read(await connect(), 'B');
  await read(a, 'B');
  if (!live) {
    signIn('first');
    await read(b, 'A');
  }
  assert.deepEqual(failures, []);
  console.log('PASS  fresh login and long-running clients · no private markers or protocol errors');
} finally {
  await Promise.allSettled([...clients].map((c) => c.close()));
  try {
    if (readdirSync(dir).includes('isolated')) cli(['logout']);
  } finally {
    rmSync(dir, { recursive: true, force: true, maxRetries: 3 });
  }
}
