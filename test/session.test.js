import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import keyring from '@napi-rs/keyring';
import { CookieJar } from 'tough-cookie';
import { logout, saveLogin, withSession } from '../dist/core/session.js';

const site = 'https://i.sjtu.edu.cn/';
function cookies(account) {
  const jar = new CookieJar();
  jar.setCookieSync(`sid=${account}; Path=/; Secure; HttpOnly`, site);
  return jar;
}
const read = () => withSession((jar) => Promise.resolve(jar.getCookieStringSync(site)));

function setup(t) {
  const home = mkdtempSync(join(tmpdir(), 'sjtu-mcp-test-'));
  const previous = process.env.SJTU_MCP_HOME;
  process.env.SJTU_MCP_HOME = home;
  t.after(() => {
    if (previous === undefined) delete process.env.SJTU_MCP_HOME;
    else process.env.SJTU_MCP_HOME = previous;
    rmSync(home, { recursive: true, force: true });
  });
  const keys = {
    current: null,
    async setSecret(value) {
      keys.current = Buffer.from(value);
    },
    async getSecret() {
      return keys.current;
    },
    async deleteCredential() {
      keys.current = null;
      return true;
    },
  };
  function TestEntry() {
    return keys;
  }
  t.mock.method(keyring, 'AsyncEntry', TestEntry);
  return { home, keys, file: join(home, 'credentials', 'teaching.bin') };
}

test('a copied or damaged session is unusable without the matching system key', async (t) => {
  const { home, keys, file } = setup(t);
  await assert.rejects(read(), { code: 'signed_out' });
  assert.deepEqual(readdirSync(home), []);
  await saveLogin(cookies('sensitive-marker'));
  const bytes = readFileSync(file);
  assert.deepEqual(readdirSync(home), ['credentials']);
  assert.deepEqual(readdirSync(join(home, 'credentials')), ['teaching.bin']);
  assert.ok(!bytes.includes('sensitive-marker'));
  assert.ok(!bytes.includes(keys.current));
  const previous = keys.current;
  keys.current = null;
  await assert.rejects(read(), { code: 'unreadable' });
  assert.equal(keys.current, null);
  assert.deepEqual(readFileSync(file), bytes);
  keys.current = previous;
  assert.equal(await read(), 'sid=sensitive-marker');
  const damaged = Buffer.from(bytes);
  damaged[damaged.length - 1] ^= 1;
  writeFileSync(file, damaged);
  await assert.rejects(read(), { code: 'unreadable' });
  assert.deepEqual(readFileSync(file), damaged);
  await logout();
  assert.equal(keys.current, null);
});

test('renewal is committed only after successful validation, failures leave the original bytes intact', async (t) => {
  const { file, keys } = setup(t);
  await saveLogin(cookies('a'));
  const before = readFileSync(file);
  await assert.rejects(
    withSession(async (jar) => {
      jar.setCookieSync('sid=bad', site);
      throw new Error('temporary outage');
    }),
  );
  assert.deepEqual(readFileSync(file), before);
  await withSession(async (jar) => {
    jar.setCookieSync('sid=renewed', site);
  });
  assert.equal(await read(), 'sid=renewed');
  const renewed = readFileSync(file);
  t.mock.method(keys, 'getSecret', async () => {
    throw new Error('keychain-private-marker');
  });
  await assert.rejects(saveLogin(cookies('b')), { code: 'keychain' });
  assert.deepEqual(readFileSync(file), renewed);
});

test('an in-flight refresh can neither restore a logged-out account nor cross an account switch', async (t) => {
  setup(t);
  await saveLogin(cookies('a'));
  await assert.rejects(
    withSession(async (jar) => {
      jar.setCookieSync('sid=stale', site);
      await logout();
      return 'private';
    }),
    { code: 'signed_out' },
  );
  await assert.rejects(read(), { code: 'signed_out' });
  await saveLogin(cookies('a'));
  await assert.rejects(
    withSession(async () => {
      await saveLogin(cookies('b'));
      return 'old-data';
    }),
    { code: 'changed' },
  );
  assert.equal(await read(), 'sid=b');
  await logout();
  await logout();
  await assert.rejects(read(), { code: 'signed_out' });
});

test('overlapping reads can both return but a late response cannot replace a newer cookie', async (t) => {
  setup(t);
  await saveLogin(cookies('a'));
  await withSession(async (jar) => {
    jar.setCookieSync('sid=late', site);
    await withSession(async (other) => {
      other.setCookieSync('sid=fresh', site);
    });
  });
  assert.equal(await read(), 'sid=fresh');
});

test('logout removes the local file even when the system key cannot be deleted', async (t) => {
  const { file, keys } = setup(t);
  await saveLogin(cookies('a'));
  t.mock.method(keys, 'deleteCredential', async () => {
    throw new Error('denied');
  });
  await assert.rejects(logout(), { code: 'cleanup' });
  assert.throws(() => readFileSync(file), { code: 'ENOENT' });
  await assert.rejects(read(), { code: 'signed_out' });
});

test('cancelling while saving or failing to replace a file rolls back a newly created key', async (t) => {
  const { home, keys, file } = setup(t);
  const controller = new AbortController();
  const set = t.mock.method(keys, 'setSecret', async (key) => {
    keys.current = Buffer.from(key);
    controller.abort();
  });
  await assert.rejects(saveLogin(cookies('discard'), controller.signal), { code: 'cancelled' });
  assert.equal(keys.current, null);
  assert.deepEqual(readdirSync(join(home, 'credentials')), []);
  set.mock.restore();
  mkdirSync(file);
  await assert.rejects(saveLogin(cookies('discard')), { code: 'storage' });
  assert.equal(keys.current, null);
  assert.deepEqual(readdirSync(join(home, 'credentials')), ['teaching.bin']);
});

test('oversized sessions cannot make an existing account unreadable', async (t) => {
  const { file } = setup(t);
  await saveLogin(cookies('existing'));
  const before = readFileSync(file);
  const large = cookies('next');
  large.setCookieSync(`tooBig=${'x'.repeat(1024 * 1024)}`, site);
  await assert.rejects(saveLogin(large), { code: 'invalid_data' });
  assert.deepEqual(readFileSync(file), before);
  assert.equal(await read(), 'sid=existing');
});
