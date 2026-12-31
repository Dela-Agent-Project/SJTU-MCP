import assert from 'node:assert/strict';
import { test } from 'node:test';
import { browserCookies } from '../dist/core/browser.js';

test('conversion keeps host-only, scope and expiry, without unrelated or partitioned browser cookies', () => {
  const row = {
    domain: 'i.sjtu.edu.cn',
    name: 'sid',
    value: 'site',
    secure: true,
    httpOnly: true,
    path: '/',
    sameSite: 'Lax',
    expires: -1,
  };
  const jar = browserCookies([
    row,
    { ...row, name: 'sso', value: 'login', domain: 'jaccount.sjtu.edu.cn' },
    { ...row, name: 'wide', value: 'school', domain: '.sjtu.edu.cn' },
    { ...row, name: 'other', domain: 'v.sjtu.edu.cn' },
    { ...row, name: 'parent', domain: '.edu.cn' },
    { ...row, name: 'expired', expires: 1 },
    { ...row, name: 'partitioned', partitionKey: 'https://foreign.test' },
    { ...row, name: 'foreign', domain: 'sjtu.edu.cn.bad.example' },
  ]);
  const keys = (url) =>
    jar
      .getCookiesSync(url)
      .map((cookie) => cookie.key)
      .sort();
  assert.deepEqual(keys('https://i.sjtu.edu.cn/'), ['sid', 'wide']);
  assert.deepEqual(keys('https://jaccount.sjtu.edu.cn/'), ['sso', 'wide']);
  assert.deepEqual(keys('https://sub.i.sjtu.edu.cn/'), ['wide']);
  assert.deepEqual(keys('http://i.sjtu.edu.cn/'), []);
  assert.deepEqual(
    jar
      .serializeSync()
      .cookies.map((c) => c.key)
      .sort(),
    ['sid', 'sso', 'wide'],
  );
});
