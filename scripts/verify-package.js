import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { publicEncrypt } from 'node:crypto';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { Client } from '@modelcontextprotocol/client';
import { getDefaultEnvironment, StdioClientTransport } from '@modelcontextprotocol/client/stdio';
import { fileBytes } from './mock-services.js';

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
const privateText =
  /fixture-private-|Bearer\s+[a-z0-9_.~+/-]+|Set-Cookie:|ticket=|npm_[A-Za-z0-9]{30,}/i;

function resolveNpmCli() {
  const fromEnv = process.env.npm_execpath;
  if (fromEnv && /npm-cli\.js$/i.test(fromEnv) && existsSync(fromEnv)) return fromEnv;
  const binDir = dirname(process.execPath);
  for (const candidate of [
    join(binDir, 'node_modules', 'npm', 'bin', 'npm-cli.js'),
    join(binDir, '..', 'lib', 'node_modules', 'npm', 'bin', 'npm-cli.js'),
  ]) {
    if (existsSync(candidate)) return candidate;
  }
  return undefined;
}
const npmCli = resolveNpmCli();

function npm(cwd, ...args) {
  const result = npmCli
    ? spawnSync(process.execPath, [npmCli, ...args], {
        encoding: 'utf8',
        cwd,
        timeout: 180000,
      })
    : spawnSync(process.platform === 'win32' ? 'npm.cmd' : 'npm', args, {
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
  const [pack] = JSON.parse(npm(process.cwd(), 'pack', '--json', '--pack-destination', dir));
  const allowed = [
    'README.md',
    'package.json',
    ...readdirSync('src', { recursive: true })
      .filter((f) => typeof f === 'string' && f.endsWith('.ts'))
      .map((f) => `dist/${f.replaceAll('\\', '/').slice(0, -3)}.js`),
  ];
  assert.deepEqual(pack.files.map((f) => f.path).sort(), allowed.sort());
  assert.equal(pack.version, manifest.version);
  writeFileSync(join(dir, 'package.json'), '{"private":true}');
  npm(dir, 'install', resolve(dir, pack.filename));
  for (const file of allowed) {
    const source = readFileSync(join(dir, 'node_modules', 'sjtu-mcp', file), 'utf8');
    assert.ok(!privateText.test(source), `sensitive text in ${file}`);
  }
  assert.equal(npm(dir, 'exec', '--offline', '--', 'sjtu-mcp', '--version'), manifest.version);
  console.log(`PASS  ${pack.filename} · ${allowed.length} files · clean install · npx`);
  console.log(pack.integrity);
}

function cli(args, expected = 0, scenario, input) {
  const interactive = live && args[0] === 'login';
  const argv = [...(scenario ? preload : []), entry, ...args, ...(interactive ? [] : ['--json'])];
  const result = spawnSync(process.execPath, argv, {
    cwd: dir,
    env: scenario ? { ...env, FIXTURE: scenario } : env,
    encoding: 'utf8',
    timeout: interactive ? 340000 : 60000,
    stdio: interactive ? 'inherit' : 'pipe',
    input,
    maxBuffer: 8 * 1024 * 1024,
  });
  assert.equal(result.status, expected, `unexpected exit for ${args[0]} (${scenario ?? 'native'})`);
  if (interactive) return;
  assert.ok(!privateText.test(result.stdout + result.stderr), 'sensitive text in CLI output');
  return JSON.parse(result.stdout);
}

async function connect(useConfig = false, scenario = 'persisted') {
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
        : { ...env, FIXTURE: scenario },
  });
  transport.stderr.on('data', (chunk) => {
    if (privateText.test(chunk.toString())) failures.push('sensitive stderr');
  });
  client.onerror = () => failures.push('invalid protocol message');
  await client.connect(transport);
  assert.equal(client.getServerVersion().version, manifest.version);
  const { tools } = await client.listTools();
  assert.equal(tools.length, 18);
  assert.equal(tools[0].name, 'search_sjtu_services');
  assert.equal(tools[1].name, 'get_sjtu_timetable');
  assert.deepEqual(
    tools.filter((t) => !t.annotations.readOnlyHint).map((t) => t.name),
    ['download_sjtu_mail_attachment'],
  );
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

async function simulateShuiyuanLogin() {
  const child = spawn(
    process.execPath,
    [...preload, entry, 'login', 'shuiyuan', '--json', '--stdin'],
    {
      cwd: dir,
      env: { ...env, FIXTURE: 'services' },
      timeout: 20000,
      stdio: 'pipe',
    },
  );
  let stderr = '',
    stdout = '',
    sent = false;
  child.stdout.on('data', (chunk) => {
    stdout += chunk;
  });
  child.stderr.on('data', (chunk) => {
    stderr += chunk;
    const line = stderr.match(
      /https:\/\/shuiyuan\.sjtu\.edu\.cn\/user-api-key\/new\?\S+\r?\n/,
    )?.[0];
    if (!line || sent) return;
    const params = new URL(line.trim()).searchParams;
    assert.equal(params.get('scopes'), 'read');
    assert.equal(params.get('padding'), 'oaep');
    const payload = JSON.stringify({ key: 'fixture-private-water', nonce: params.get('nonce') });
    child.stdin.end(
      publicEncrypt(params.get('public_key'), Buffer.from(payload)).toString('base64'),
    );
    sent = true;
  });
  const exit = await new Promise((resolve, reject) => {
    child.once('close', resolve);
    child.once('error', reject);
  });
  assert.equal(exit, 0);
  assert.ok(sent && !privateText.test(stdout + stderr));
  assert.equal(JSON.parse(stdout).state, 'connected');
}

async function checkServices() {
  const serviceCli = (args, input, expected = 0) => cli(args, expected, 'services', input);
  const a = await connect(false, 'services');
  const b = await connect(false, 'services');
  const read = async (client, name, args = {}) => {
    const result = await client.callTool({ name, arguments: args });
    assert.ok(!result.isError && !!result.structuredContent, `failed ${name}`);
    assert.ok(!privateText.test(JSON.stringify(result)), 'private field in service result');
    return result.structuredContent;
  };
  for (const [service, secret] of [
    ['canvas', 'fixture-private-canvas'],
    ['jcourse', 'fixture-private-jcourse'],
    ['mail', 'student@sjtu.edu.cn\nfixture-private-password'],
  ]) {
    const signIn = ['login', service, '--stdin'];
    assert.equal(serviceCli(signIn, secret).state, 'connected');
    const file = join(home, 'credentials', `${service}.bin`);
    const original = readFileSync(file);
    assert.ok(!original.includes('fixture-private-'));
    assert.equal(serviceCli(signIn, `${secret}-wrong`, 1).error.code, 'expired');
    assert.deepEqual(readFileSync(file), original);
  }
  await simulateShuiyuanLogin();
  assert.ok(!readFileSync(join(home, 'credentials', 'shuiyuan.bin')).includes('fixture-private-'));
  assert.ok(serviceCli(['status']).services.every((item) => item.state === 'connected'));
  const course = (await read(a, 'list_canvas_courses')).items[0].id;
  assert.equal((await read(b, 'list_canvas_assignments', { course })).items[0].status, '缺交');
  assert.equal(
    (await read(a, 'list_canvas_announcements', { course })).items[0].text,
    '正文 & 内容',
  );
  assert.equal((await read(a, 'list_canvas_files', { course })).items[0].name, '课件.pdf');
  assert.equal(serviceCli(['canvas', 'courses', '--query', '操作']).items[0].id, 3);
  const teacher = (await read(b, 'search_jcourse_teachers')).items[0].id;
  const id = (await read(a, 'search_jcourse_courses', { teacher })).items[0].id;
  assert.equal((await read(b, 'get_jcourse_course', { course: id })).distribution.length, 5);
  assert.equal((await read(a, 'list_jcourse_reviews', { course: id })).items[0].rating, 5);
  const category = (await read(a, 'list_shuiyuan_categories')).items[0].id;
  const topic = (await read(b, 'list_shuiyuan_topics', { category })).items[0].id;
  assert.equal((await read(a, 'search_shuiyuan_topics', { query: '校历' })).items[0].id, topic);
  assert.equal(
    (await read(b, 'read_shuiyuan_topic', { topic, page: 2, limit: 1 })).items[0].number,
    3,
  );
  assert.equal((await read(a, 'list_sjtu_mail_folders')).items[0].path, 'INBOX');
  const message = (await read(a, 'search_sjtu_mail', { unread: true, limit: 1 })).items[0];
  const input = { id: message.id, part: message.attachments[0].part };
  assert.equal((await read(b, 'read_sjtu_mail', { id: message.id })).body, '正文 & 内容');
  assert.deepEqual(readdirSync(home), ['credentials']);
  const file = await read(b, 'download_sjtu_mail_attachment', input);
  assert.deepEqual(readFileSync(file.path), fileBytes);
  const copy = serviceCli(['mail', 'download', '--id', input.id, '--part', input.part]);
  assert.notEqual(file.path, copy.path);
  assert.deepEqual(readFileSync(copy.path), fileBytes);
  serviceCli(['logout', 'mail']);
  for (const client of [a, b]) {
    const denied = await client.callTool({ name: 'read_sjtu_mail', arguments: { id: message.id } });
    assert.ok(
      denied.isError && !denied.structuredContent && /login mail/.test(denied.content[0].text),
    );
    await read(client, 'list_canvas_courses');
    await read(client, 'get_sjtu_timetable');
  }
  assert.equal(serviceCli(['status', 'mail']).state, 'signed_out');
  assert.ok(serviceCli(['status', 'canvas']).state === 'connected');
  serviceCli(['logout', 'shuiyuan', '--revoke']);
  serviceCli(['logout', 'jcourse']);
  serviceCli(['logout', 'canvas']);
  assert.deepEqual(readdirSync(join(home, 'credentials')), ['teaching.bin']);
  assert.deepEqual(readFileSync(file.path), fileBytes);
  await Promise.all([a.close(), b.close()]);
  console.log(
    'PASS  4 isolated logins · 16 tools · real keychain · account isolation · mail downloads',
  );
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
    const { fetchTimetable } = await import(
      new URL('./services/timetable.js', pathToFileURL(entry)).href
    );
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
  const fresh = await connect();
  await Promise.all([signedOut(a), signedOut(b), signedOut(fresh)]);
  console.log('PASS  logout blocks all existing and new clients, search remains available');
  signIn('second');
  await read(await connect(), 'B');
  await read(a, 'B');
  if (!live) {
    signIn('first');
    await read(b, 'A');
    await checkServices();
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
