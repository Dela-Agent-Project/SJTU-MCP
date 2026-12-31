import assert from 'node:assert/strict';
import { test } from 'node:test';
import { stripVTControlCharacters } from 'node:util';
import stringWidth from 'string-width';
import { serviceIds } from '../dist/core/common.js';
import { agentTargets } from '../dist/mcp/agents.js';
import { instructions, serviceMeta } from '../dist/tui/content.js';
import { renderHome } from '../dist/tui/index.js';

test('TUI renders boxed layout on standard terminals and degrades cleanly on narrow ones', () => {
  const states = new Map(serviceIds.map((id) => [id, { state: 'signed_out', message: '未登录' }]));
  const wide = stripVTControlCharacters(
    renderHome({ selected: 'teaching', states, notice: '' }, 80, 24, 8),
  );
  assert.match(wide, /╭─ 交大校园 MCP/);
  assert.match(wide, /校园服务/);
  assert.match(wide, /接入与管理/);
  assert.match(wide, /↑↓ 移动 {3}Enter 确认 {3}Esc 退出/);
  assert.doesNotMatch(wide, /\b[JKLQR]\b/);

  const compact = stripVTControlCharacters(
    renderHome({ selected: 'teaching', states, notice: '' }, 36, 12, 8),
  );
  assert.doesNotMatch(compact, /╭─/);
  assert.match(compact, /SJTU-MCP/);
  for (const line of compact.split('\n')) assert.ok(stringWidth(line) < 36, line);
});

test('all five onboarding guides provide clear beginner copy and stay within viewport bounds', () => {
  for (const id of serviceIds) {
    assert.ok(serviceMeta[id].summary.length > 0);
    assert.equal(instructions[id].steps.length, 3);
    const frame = stripVTControlCharacters(
      renderHome(
        {
          selected: id,
          states: new Map(),
          notice: '',
          guide: { stage: 'start', cursor: 0 },
        },
        80,
        24,
        8,
      ),
    );
    assert.match(frame, /第 1\/3 步/);
    assert.match(frame, /● 1/);
    assert.match(frame, /○ 2/);
    assert.match(frame, /○ 3/);
    assert.match(frame, /↑↓ 选择/);
    assert.match(frame, /Esc 返回/);
    for (const line of frame.split('\n')) assert.ok(stringWidth(line) < 80, line);
  }
});

test('picker displays scroll indicators when viewport cannot fit every client at once', () => {
  const targets = agentTargets('/tmp/sjtu-mcp-tui-test', {}).map((t, i) => ({
    ...t,
    detected: i < 2,
  }));
  const frame = stripVTControlCharacters(
    renderHome(
      {
        selected: 'agents',
        states: new Map(),
        notice: '',
        picker: { targets, checked: new Set([targets[0]]), cursor: 0 },
      },
      80,
      18,
      8,
    ),
  );
  assert.match(frame, /导入到 Agent/);
  assert.match(frame, /已选 1\/12/);
  assert.match(frame, /↓ 还有 \d+ 项/);
  assert.match(frame, /Space\/Enter 勾选/);
  assert.match(frame, /→ 跳到确认/);
  for (const line of frame.split('\n')) assert.ok(stringWidth(line) < 80, line);
});
