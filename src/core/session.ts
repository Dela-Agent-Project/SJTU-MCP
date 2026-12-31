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
import { z } from 'zod';
import { type ExtraService, Failure, type Service, serviceIds } from './common.js';

const token = z
  .string()
  .trim()
  .min(1)
  .max(4096)
  .regex(/^[!-~]+$/);
export const credentials = {
  canvas: token,
  jcourse: token,
  shuiyuan: z.object({ key: token, clientId: token }),
  mail: z.object({
    address: z
      .string()
      .trim()
      .max(254)
      .pipe(z.email())
      .refine((s) => s.toLowerCase().endsWith('@sjtu.edu.cn')),
    password: z
      .string()
      .min(1)
      .max(4096)
      .regex(/^[^\p{Cc}]+$/u),
  }),
};
export type Credential<K extends ExtraService> = z.infer<(typeof credentials)[K]>;

export function dataHome() {
  const home = process.env.SJTU_MCP_HOME ?? join(homedir(), '.sjtu-mcp');
  if (!isAbsolute(home)) throw new Failure('storage');
  return home;
}

function directory(create = false) {
  try {
    const path = join(dataHome(), 'credentials');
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

const file = (dir: string, service: Service) => join(dir, `${service}.bin`);

async function keyEntry(dir: string, service: Service) {
  const { default: keyring } = await import('@napi-rs/keyring');
  const profile = createHash('sha256').update(dir).digest('hex');
  // Windows 以服务名区分条目。保留旧版 teaching 的完整名称。
  const suffix = service === 'teaching' ? '' : `.${service}`;
  return new keyring.AsyncEntry(`sjtu-mcp.${profile}${suffix}`, service, {
    linux: { store: 'secret-service' },
  });
}

async function keyFor(dir: string, service: Service, create = false) {
  try {
    const entry = await keyEntry(dir, service);
    const secret = await entry.getSecret();
    if (secret?.length === 32) return { key: Buffer.from(secret), fresh: undefined };
    if (secret || !create) throw new Failure('unreadable');
    const key = randomBytes(32);
    await entry.setSecret(key);
    try {
      const saved = await entry.getSecret();
      if (!saved || !key.equals(Buffer.from(saved))) throw new Failure('keychain');
      return { key, fresh: entry };
    } catch (error) {
      await entry.deleteCredential();
      throw error;
    }
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('keychain');
  }
}

export async function checkKeychain() {
  try {
    const { fresh } = await keyFor(`probe-${randomUUID()}`, 'teaching', true);
    if (!fresh || !(await fresh.deleteCredential())) throw new Failure('keychain');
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

const purpose = (service: Service) => Buffer.from(`sjtu-mcp/${service}/v1`);
const maxSessionBytes = 1024 * 1024;
function serialize(id: string, jar: CookieJar) {
  const payload = JSON.stringify({ id, jar }, (k, v) => (k === 'lastAccessed' ? undefined : v));
  if (Buffer.byteLength(payload) + 29 > maxSessionBytes) throw new Failure('invalid_data');
  return payload;
}

function seal(service: Service, payload: string, key: Buffer) {
  const iv = randomBytes(12);
  const cipher = createCipheriv('aes-256-gcm', key, iv);
  cipher.setAAD(purpose(service));
  const encrypted = Buffer.concat([cipher.update(payload, 'utf8'), cipher.final()]);
  return Buffer.concat([Buffer.from([1]), iv, cipher.getAuthTag(), encrypted]);
}

async function load(dir: string, service: Service) {
  const path = file(dir, service);
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (!stat) throw new Failure('signed_out', service);
  if (!stat.isFile() || stat.size > maxSessionBytes) throw new Failure('unreadable');
  const { key } = await keyFor(dir, service);
  const bytes = readFileSync(path);
  try {
    if (bytes[0] !== 1 || bytes.length <= 29) throw new Failure('unreadable');
    const decipher = createDecipheriv('aes-256-gcm', key, bytes.subarray(1, 13), {
      authTagLength: 16,
    });
    decipher.setAAD(purpose(service));
    decipher.setAuthTag(bytes.subarray(13, 29));
    const payload = Buffer.concat([decipher.update(bytes.subarray(29)), decipher.final()]).toString(
      'utf8',
    );
    const { id, jar, credential } = JSON.parse(payload);
    if (typeof id !== 'string') throw new Failure('unreadable');
    return { id, jar, credential, bytes, key, payload };
  } catch {
    throw new Failure('unreadable');
  }
}

async function save(service: Service, payload: string, signal?: AbortSignal) {
  const dir = directory(true);
  await exclusive(dir, async () => {
    if (signal?.aborted) throw new Failure('cancelled');
    const { key, fresh } = await keyFor(dir, service, true);
    try {
      if (signal?.aborted) throw new Failure('cancelled');
      atomicWrite(file(dir, service), seal(service, payload, key));
    } catch (error) {
      await fresh?.deleteCredential();
      throw error;
    }
  });
}

export async function saveLogin(jar: CookieJar, signal?: AbortSignal) {
  await save('teaching', serialize(randomUUID(), jar), signal);
}

export async function saveCredential<K extends ExtraService>(service: K, value: Credential<K>) {
  const result = credentials[service].safeParse(value);
  if (!result.success) throw new Failure('invalid_credential');
  await save(service, JSON.stringify({ id: randomUUID(), credential: result.data }));
}

export async function withCredential<K extends ExtraService, T>(
  service: K,
  query: (value: Credential<K>, loginId: string) => Promise<T>,
) {
  try {
    const dir = directory();
    const snapshot = await exclusive(dir, () => load(dir, service));
    const parsed = credentials[service].safeParse(snapshot.credential);
    if (!parsed.success) throw new Failure('unreadable');
    const result = await query(parsed.data as Credential<K>, snapshot.id);
    return await exclusive(dir, async () => {
      const current = await load(dir, service);
      if (current.id !== snapshot.id) throw new Failure('changed');
      return result;
    });
  } catch (error) {
    if (error instanceof Failure && (error.code === 'signed_out' || error.code === 'expired'))
      throw new Failure(error.code, service);
    throw error;
  }
}

export async function withSession<T>(query: (jar: CookieJar) => Promise<T>) {
  const dir = directory();
  const snapshot = await exclusive(dir, () => load(dir, 'teaching'));
  const jar = CookieJar.deserializeSync(snapshot.jar);
  const result = await query(jar);
  // 网络请求期间允许退出和换号。返回数据前再次核对本次登录和文件版本。
  return exclusive(dir, async () => {
    const current = await load(dir, 'teaching');
    if (snapshot.id !== current.id) throw new Failure('changed');
    const payload = serialize(snapshot.id, jar);
    if (current.bytes.equals(snapshot.bytes) && payload !== snapshot.payload)
      atomicWrite(file(dir, 'teaching'), seal('teaching', payload, current.key));
    return result;
  });
}

export async function logout(service?: Service, expectedLogin?: string) {
  let dir: string;
  try {
    dir = directory();
  } catch (error) {
    if (error instanceof Failure && error.code === 'signed_out') return;
    throw error;
  }
  await exclusive(dir, async () => {
    if (expectedLogin && service && (await load(dir, service)).id !== expectedLogin)
      throw new Failure('changed');
    let failed = false;
    for (const id of service ? [service] : serviceIds) {
      rmSync(file(dir, id), { force: true });
      try {
        await (await keyEntry(dir, id)).deleteCredential();
      } catch {
        failed = true;
      }
    }
    if (failed) throw new Failure('cleanup');
  });
}
