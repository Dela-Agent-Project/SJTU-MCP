import type { CookieJar } from 'tough-cookie';
import { Failure } from './common.js';

export const teaching = 'https://i.sjtu.edu.cn';
export const jaccount = 'https://jaccount.sjtu.edu.cn';
export const loginUrl = `${teaching}/jaccountlogin`;

export function schoolUrl(value: string, base?: string): URL {
  let url: URL;
  try {
    url = new URL(value, base);
  } catch {
    throw new Failure('expired');
  }
  if (url.origin === 'http://i.sjtu.edu.cn') url.protocol = 'https:';
  if (
    url.protocol !== 'https:' ||
    (url.origin !== teaching && url.origin !== jaccount) ||
    url.username ||
    url.password
  )
    throw new Failure('expired');
  return url;
}

function rejected(status: number) {
  return status === 901 || status === 401 || status === 403 || (status >= 300 && status < 400);
}

async function send(jar: CookieJar, url: URL, options: RequestInit) {
  const headers = new Headers(options.headers);
  const cookies = jar.getCookieStringSync(url.href);
  if (cookies) headers.set('Cookie', cookies);
  const response = await fetch(url, { ...options, headers, redirect: 'manual' });
  for (const field of response.headers.getSetCookie())
    jar.setCookieSync(field, url.href, { ignoreError: true });
  return response;
}

async function renew(jar: CookieJar, signal: AbortSignal) {
  let url = new URL(loginUrl);
  for (let hop = 0; hop < 10; hop++) {
    const response = await send(jar, url, { signal });
    await response.body?.cancel();
    if (response.status === 200 && url.origin === teaching) return;
    const location = response.headers.get('location');
    if (response.status >= 300 && response.status < 400 && location) {
      url = schoolUrl(location, url.href);
    } else if (response.status === 200 || rejected(response.status)) {
      break;
    } else {
      throw new Failure('network');
    }
  }
  throw new Failure('expired');
}

async function readBody(response: Response) {
  if (!response.body) throw new Failure('invalid_data');
  const reader = response.body.getReader();
  const parts: Uint8Array[] = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return Buffer.concat(parts).toString('utf8');
    size += value.byteLength;
    if (size > 4 * 1024 * 1024) {
      await reader.cancel();
      throw new Failure('invalid_data');
    }
    parts.push(value);
  }
}

async function query(jar: CookieJar, url: URL, options: RequestInit) {
  const response = await send(jar, url, options);
  if (response.status !== 200) {
    await response.body?.cancel();
    throw new Failure(rejected(response.status) ? 'expired' : 'network');
  }
  const text = (await readBody(response)).trim();
  if (text.startsWith('<') && /jaccount|type\s*=\s*["']?password|统一身份认证/i.test(text))
    throw new Failure('expired');
  try {
    return JSON.parse(text) as unknown;
  } catch {
    throw new Failure('invalid_data');
  }
}

// 只重放一次原表单，单点登录的所有跳转共用同一时限。
export async function teachingPost(
  jar: CookieJar,
  path: string,
  referer: string,
  form: Record<string, string>,
  cancellation?: AbortSignal,
) {
  const url = schoolUrl(teaching + path);
  if (url.origin !== teaching) throw new Failure('invalid_data');
  const controller = new AbortController();
  const abort = () => controller.abort();
  cancellation?.addEventListener('abort', abort, { once: true });
  const timeout = setTimeout(abort, 20000);
  const options: RequestInit = {
    method: 'POST',
    signal: controller.signal,
    headers: {
      'X-Requested-With': 'XMLHttpRequest',
      'Content-Type': 'application/x-www-form-urlencoded; charset=UTF-8',
      Referer: teaching + referer,
    },
    body: new URLSearchParams(form).toString(),
  };
  try {
    cancellation?.throwIfAborted();
    try {
      return await query(jar, url, options);
    } catch (error) {
      if (!(error instanceof Failure && error.code === 'expired')) throw error;
    }
    await renew(jar, controller.signal);
    return await query(jar, url, options);
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure(cancellation?.aborted ? 'cancelled' : 'network');
  } finally {
    clearTimeout(timeout);
    cancellation?.removeEventListener('abort', abort);
  }
}
