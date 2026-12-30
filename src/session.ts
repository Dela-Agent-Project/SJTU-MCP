import { createCipheriv, createDecipheriv, createHash, randomBytes, randomUUID } from 'node:crypto';
import {
  lstatSync,
  mkdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import { homedir } from 'node:os';
import { isAbsolute, join } from 'node:path';
import { lock } from 'proper-lockfile';
import { CookieJar } from 'tough-cookie';
import { Failure } from './common.js';

function directory(create = false) {
  try {
    const home = process.env.SJTU_MCP_HOME ?? join(homedir(), '.sjtu-mcp');
    if (!isAbsolute(home)) throw new Failure('storage');
    const path = join(home, 'credentials');
    if (create) mkdirSync(path, { recursive: true, mode: 0o700 });
    const stat = lstatSync(path, { throwIfNoEntry: false });
    if (!stat) throw new Failure('signed_out');
    if (!stat.isDirectory() || stat.isSymbolicLink()) throw new Failure('storage');
    return realpathSync.native(path);
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('storage');
  }
}

const file = (dir: string) => join(dir, 'teaching.bin');

async function keyEntry(dir: string) {
  const { default: keyring } = await import('@napi-rs/keyring');
  const profile = createHash('sha256').update(dir).digest('hex');
  return new keyring.AsyncEntry(`sjtu-mcp.${profile}`, 'teaching', {
    linux: { store: 'secret-service' },
  });
}

async function keyFor(dir: string, create = false) {
  try {
    const entry = await keyEntry(dir);
    let secret = await entry.getSecret();
    if (!secret && create) {
      const key = randomBytes(32);
      await entry.setSecret(key);
      secret = await entry.getSecret();
      if (!secret || !key.equals(Buffer.from(secret))) throw new Failure('keychain');
    }
    if (secret?.length !== 32) throw new Failure('unreadable');
    return Buffer.from(secret);
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('keychain');
  }
}

export async function checkKeychain() {
  try {
    const entry = await keyEntry(`probe-${randomUUID()}`);
    const key = randomBytes(32);
    await entry.setSecret(key);
    try {
      const result = await entry.getSecret();
      if (!result || !key.equals(Buffer.from(result))) throw new Failure('keychain');
    } finally {
      await entry.deleteCredential();
    }
  } catch {
    throw new Failure('keychain');
  }
}

function atomicWrite(target: string, data: Buffer) {
  const temp = `${target}.${randomUUID()}.tmp`;
  try {
    writeFileSync(temp, data, { mode: 0o600, flag: 'wx' });
    renameSync(temp, target);
  } finally {
    rmSync(temp, { force: true });
  }
}

export function checkDirectory() {
  const path = join(directory(true), `.check-${randomUUID()}`);
  try {
    try {
      atomicWrite(path, Buffer.alloc(0));
    } finally {
      rmSync(path, { force: true });
    }
  } catch {
    throw new Failure('storage');
  }
}

async function exclusive<T>(dir: string, action: () => Promise<T>) {
  try {
    const release = await lock(dir, {
      retries: { retries: 20, minTimeout: 30, maxTimeout: 200 },
      stale: 15000,
    });
    try {
      return await action();
    } finally {
      await release();
    }
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure((error as NodeJS.ErrnoException).code === 'ELOCKED' ? 'busy' : 'storage');
  }
}

const purpose = Buffer.from('sjtu-mcp/teaching/v1');
function serialize(id: string, jar: CookieJar) {
  return JSON.stringify({ id, jar }, (k, v) => (k === 'lastAccessed' ? undefined : v));
}

function seal(payload: string, key: Buffer) {
  const iv = randomBytes(12);
  const cipher = createCipheriv('aes-256-gcm', key, iv);
  cipher.setAAD(purpose);
  const encrypted = Buffer.concat([cipher.update(payload, 'utf8'), cipher.final()]);
  return Buffer.concat([Buffer.from([1]), iv, cipher.getAuthTag(), encrypted]);
}

async function load(dir: string) {
  const path = file(dir);
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (!stat) throw new Failure('signed_out');
  if (!stat.isFile() || stat.size > 1024 * 1024) throw new Failure('unreadable');
  const key = await keyFor(dir);
  const bytes = readFileSync(path);
  try {
    if (bytes[0] !== 1 || bytes.length <= 29) throw new Failure('unreadable');
    const decipher = createDecipheriv('aes-256-gcm', key, bytes.subarray(1, 13), {
      authTagLength: 16,
    });
    decipher.setAAD(purpose);
    decipher.setAuthTag(bytes.subarray(13, 29));
    const payload = Buffer.concat([decipher.update(bytes.subarray(29)), decipher.final()]).toString(
      'utf8',
    );
    const { id, jar } = JSON.parse(payload);
    if (typeof id !== 'string') throw new Failure('unreadable');
    return { id, jar: CookieJar.deserializeSync(jar), bytes, key, payload };
  } catch {
    throw new Failure('unreadable');
  }
}

export async function saveLogin(jar: CookieJar, signal?: AbortSignal) {
  const dir = directory(true);
  await exclusive(dir, async () => {
    const key = await keyFor(dir, true);
    if (signal?.aborted) throw new Failure('cancelled');
    atomicWrite(file(dir), seal(serialize(randomUUID(), jar), key));
  });
}

export async function withSession<T>(query: (jar: CookieJar) => Promise<T>) {
  const dir = directory();
  const snapshot = await exclusive(dir, () => load(dir));
  const result = await query(snapshot.jar);
  // 网络请求期间允许退出和换号。返回数据前再次核对本次登录和文件版本。
  return exclusive(dir, async () => {
    const current = await load(dir);
    if (snapshot.id !== current.id) throw new Failure('changed');
    const payload = serialize(snapshot.id, snapshot.jar);
    if (current.bytes.equals(snapshot.bytes) && payload !== snapshot.payload)
      atomicWrite(file(dir), seal(payload, current.key));
    return result;
  });
}

export async function logout() {
  let dir: string;
  try {
    dir = directory();
  } catch (error) {
    if (error instanceof Failure && error.code === 'signed_out') return;
    throw error;
  }
  await exclusive(dir, async () => {
    rmSync(file(dir), { force: true });
    try {
      await (await keyEntry(dir)).deleteCredential();
    } catch {
      throw new Failure('cleanup');
    }
  });
}
