import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { Client } from '@modelcontextprotocol/client';
import { StdioClientTransport } from '@modelcontextprotocol/client/stdio';

const entry = fileURLToPath(new URL('../dist/index.js', import.meta.url));

test('CLI supports Chinese and English searches and rejects unsupported commands', () => {
  for (const query of ['作业', ' CaNvAs ', 'Ｃａｎｖａｓ 作业']) {
    const result = spawnSync(process.execPath, [entry, 'search', query], { encoding: 'utf8' });
    assert.equal(result.status, 0);
    assert.equal(result.stdout.trim(), 'Canvas 在线教学平台  https://oc.sjtu.edu.cn/');
  }
  const invalid = spawnSync(process.execPath, [entry, 'login'], { encoding: 'utf8' });
  assert.equal(invalid.status, 1);
  assert.equal(invalid.stdout, '');
});

test('stdio exposes one read-only directory tool with structured results', {
  timeout: 15000,
}, async () => {
  const client = new Client({ name: 'sjtu-mcp-test', version: '1.0.0' });
  try {
    await client.connect(new StdioClientTransport({ command: process.execPath, args: [entry] }));
    const { tools } = await client.listTools();
    const name = 'search_sjtu_services';
    assert.deepEqual(
      tools.map((tool) => tool.name),
      [name],
    );
    assert.equal(tools[0].annotations.readOnlyHint, true);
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
