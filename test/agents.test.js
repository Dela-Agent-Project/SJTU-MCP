import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { stripVTControlCharacters } from 'node:util';
import { parse as jsonc } from 'jsonc-parser';
import { parse as toml } from 'smol-toml';
import stringWidth from 'string-width';
import { parse as yaml } from 'yaml';
import { serverCommand } from '../dist/core/common.js';
import { agentTargets, importServer } from '../dist/mcp/agents.js';
import { renderHome } from '../dist/tui/index.js';

function isolatedHome(t) {
  const home = mkdtempSync(join(tmpdir(), 'sjtu-mcp-import-'));
  t.after(() => rmSync(home, { recursive: true, force: true }));
  return home;
}

function save(file, text) {
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, text);
}

test('imports all 12 user-level configs without inserting credentials, then leaves each untouched', (t) => {
  const home = isolatedHome(t);
  const targets = agentTargets(home, {});
  assert.equal(targets.length, 12);
  assert.ok(targets.every(({ detected }) => !detected));
  assert.deepEqual(readdirSync(home), []);
  for (const target of targets) {
    const { name, file } = target;
    assert.equal(importServer(target), '已导入', name);
    const text = readFileSync(file, 'utf8');
    assert.equal(importServer(target), '已存在', name);
    assert.equal(readFileSync(file, 'utf8'), text);
    assert.deepEqual(Object.keys(serverCommand), ['command', 'args']);
    if (name === 'Codex') {
      assert.deepEqual({ ...toml(text).mcp_servers.sjtu }, serverCommand);
    } else if (name === 'DeepSeek Harness') {
      assert.deepEqual(yaml(text), [
        {
          insert: [
            {
              id: 'mcp-sjtu',
              name: '@deepseek-ai/dsh-mcp-client',
              config: { serverName: 'sjtu', transport: 'stdio', ...serverCommand },
            },
          ],
        },
      ]);
    } else {
      const config = JSON.parse(text);
      if (name === 'ZCode') assert.deepEqual(config.mcp.servers.sjtu, serverCommand);
      else if (name === 'OpenCode')
        assert.deepEqual(config.mcp.sjtu, {
          type: 'local',
          command: ['npx', ...serverCommand.args],
        });
      else {
        const expected =
          name === 'Claude Code'
            ? { type: 'stdio', ...serverCommand }
            : name === 'GitHub Copilot CLI'
              ? { type: 'local', ...serverCommand, tools: ['*'] }
              : serverCommand;
        assert.deepEqual(config.mcpServers.sjtu, expected);
      }
    }
  }
  assert.equal(agentTargets(home, {}).filter(({ detected }) => detected).length, 12);
});

test('preserves existing settings, JSONC and plugins, including separate Qoder CN profiles', (t) => {
  const home = isolatedHome(t);
  const code = join(home, 'codex-custom');
  const env = {
    CODEX_HOME: code,
    DSH_HOME: join(home, 'dsh'),
    WORKBUDDY_CONFIG_DIR: join(home, 'workbuddy'),
  };
  save(join(code, 'config.toml'), '# keep me\r\n[mcp_servers.other]\r\ncommand="other"\r\n');
  save(
    join(home, '.config/opencode/opencode.jsonc'),
    '{\n// keep me\n"mcp":{"old":{"enabled":false},},\n}',
  );
  save(
    join(home, '.zcode/cli/config.json'),
    '{"theme":"dark","mcp":{"servers":{"old":{"command":"old"}}}}',
  );
  save(
    join(home, 'dsh/cordis.patch.yml'),
    '# keep me\n- insert:\n    - id: old\n      name: example\n',
  );
  save(join(home, 'workbuddy/.mcp.json'), '{"mcpServers":{}}');
  const china = join(home, '.qoder-cn/settings.json');
  save(china, '{"theme":"dark"}');
  let targets = agentTargets(home, env);
  assert.equal(targets.find((target) => target.name === 'Qoder').file, china);
  mkdirSync(join(home, '.qoder'));
  targets = agentTargets(home, env);
  assert.equal(targets.find((target) => target.name === 'Qoder CN').file, china);
  assert.equal(
    targets.find((target) => target.name === 'Qoder').file,
    join(home, '.qoder/settings.json'),
  );
  const select = (name) => targets.find((target) => target.name === name);
  assert.equal(select('WorkBuddy').file, join(home, 'workbuddy/.mcp.json'));
  for (const target of targets.filter((target) => target.detected)) {
    assert.equal(importServer(target), '已导入', target.name);
  }
  const contents = (name) => readFileSync(select(name).file, 'utf8');
  assert.match(contents('Codex'), /^# keep me\r\n/);
  assert.equal(toml(contents('Codex')).mcp_servers.other.command, 'other');
  assert.match(contents('OpenCode'), /keep me/);
  assert.equal(jsonc(contents('OpenCode')).mcp.old.enabled, false);
  assert.equal(yaml(contents('DeepSeek Harness'))[0].insert[0].id, 'old');
  assert.match(contents('DeepSeek Harness'), /keep me/);
  assert.equal(JSON.parse(contents('ZCode')).mcp.servers.old.command, 'old');
  assert.equal(JSON.parse(contents('Qoder CN')).theme, 'dark');
});

test('adding a first ZCode server cannot hide the existing shared agent servers', (t) => {
  const home = isolatedHome(t);
  const target = agentTargets(home, {}).find(({ name }) => name === 'ZCode');
  const original = '{"mcpServers":{"example":{"command":"existing"}}}';
  save(join(home, '.agents/mcp.json'), original);
  assert.match(importServer(target), /先把 .agents 的服务导入 ZCode/);
  assert.equal(existsSync(target.file), false);
  assert.equal(readFileSync(target.shared, 'utf8'), original);
});

test('never overwrites a different sjtu or broken config', (t) => {
  const home = isolatedHome(t);
  const targets = agentTargets(home, {});
  for (const [name, text, expected] of [
    ['Codex', '[mcp_servers.sjtu]\ncommand="mine"', '同名，已保留'],
    ['Claude Code', '{"mcpServers":{"sjtu":{"url":"https://example.org"}}}', '同名，已保留'],
    ['DeepSeek Harness', '- insert:\n    - id: mcp-sjtu\n      name: custom\n', '同名，已保留'],
    ['Qoder', '{"mcpServers":[]}', '格式不兼容，已跳过'],
    ['ZCode', '{"mcp":{"servers":[]}}', '格式不兼容，已跳过'],
    ['Dela', '{"mcpServers":{}, "mcpServers":{}}', '格式不兼容，已跳过'],
    ['WorkBuddy', '{"mcpServers":{', '格式不兼容，已跳过'],
    ['DeepSeek Harness', 'unexpected: true', '格式不兼容，已跳过'],
  ]) {
    const target = targets.find((target) => target.name === name);
    save(target.file, text);
    assert.equal(importServer(target), expected, name);
    assert.equal(readFileSync(target.file, 'utf8'), text);
  }
});

test('picker fits short and narrow terminals before, during and after import', (t) => {
  const home = isolatedHome(t);
  const targets = agentTargets(home, {}).map((target) => ({ ...target, detected: true }));
  const checked = new Set(targets);
  const results = new Map(targets.map((target) => [target, '已导入']));
  for (const [columns, rows] of [
    [26, 8],
    [28, 9],
    [45, 12],
    [64, 18],
    [80, 20],
    [80, 24],
    [80, 26],
    [120, 40],
  ]) {
    for (const [cursor, progress] of [
      [0, undefined],
      [13, undefined],
      [1, new Map()],
      [12, results],
    ]) {
      const text = renderHome(
        {
          selected: 'agents',
          states: new Map(),
          notice: '',
          picker: { targets, checked, cursor, results: progress },
        },
        columns,
        rows,
        8,
      );
      const lines = text.split('\n');
      assert.ok(lines.length <= rows);
      assert.equal(lines.filter((line) => line.includes('❯')).length, 1);
      for (const line of lines) assert.ok(stringWidth(line) < columns, line);
      if (columns >= 80 && progress === results) assert.match(text, /WorkBuddy.*需启用/s);
    }
  }
});

test(
  'install requires confirmation, supports multi-select and writes only selected configs',
  {
    timeout: 10000,
  },
  async (t) => {
    const home = isolatedHome(t);
    const bootstrap = `
    import {homedir} from 'node:os';
    if (homedir() !== process.env.TEST_HOME) process.exit(2);
    process.stdin.isTTY = process.stdout.isTTY = true;
    process.stdin.setRawMode = (raw) => { process.stdin.isRaw = raw };
  `;
    const entry = fileURLToPath(new URL('../dist/index.js', import.meta.url));
    const steps = [
      [/❯ ◻ Codex/, ' \x1b[B\r'],
      [/已选 2\/12/, '\x1b[C'],
      [/❯ 确认导入（2）.*仅勾选/s, '\r'],
      [/导入结果.*✓ Codex.*✓ Claude Code.*❯ 返回主页/s, '\x03'],
    ];
    const child = spawn(
      process.execPath,
      ['--import', `data:text/javascript,${encodeURIComponent(bootstrap)}`, entry, 'install'],
      {
        cwd: home,
        timeout: 7000,
        env: {
          PATH: process.env.PATH,
          SystemRoot: process.env.SystemRoot,
          USERPROFILE: home,
          HOME: home,
          TEST_HOME: home,
          SJTU_MCP_HOME: join(home, 'session'),
          TERM: 'xterm-256color',
          NO_COLOR: '1',
        },
      },
    );
    t.after(() => child.kill());
    const exit = once(child, 'close');
    let buffer = '';
    let errors = '';
    let before;
    child.stderr.on('data', (chunk) => {
      errors += chunk;
    });
    child.stdout.setEncoding('utf8').on('data', (chunk) => {
      buffer += stripVTControlCharacters(chunk);
      if (!steps[0]?.[0].test(buffer)) return;
      const [, keys] = steps.shift();
      if (keys === '\r') before = readdirSync(home);
      buffer = '';
      if (keys === '\x03') child.stdin.end(keys);
      else child.stdin.write(keys);
    });
    assert.equal((await exit)[0], 0, errors + buffer.slice(-700));
    assert.deepEqual(steps, []);
    assert.deepEqual(before, []);
    assert.deepEqual(readdirSync(home).sort(), ['.claude.json', '.codex']);
    assert.equal(existsSync(join(home, 'session')), false);
  },
);
