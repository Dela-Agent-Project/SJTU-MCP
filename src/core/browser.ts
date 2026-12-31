import type { Browser, Cookie as BrowserCookie, Page } from 'playwright-core';
import { Cookie, CookieJar } from 'tough-cookie';
import { fetchTimetable } from '../services/timetable.js';
import { Failure, safeFailure } from './common.js';
import { checkDirectory, checkKeychain, saveLogin } from './session.js';
import { jaccount, loginUrl, schoolUrl, teaching } from './teaching.js';

type Choice = 'chrome' | 'edge';
const channels = { chrome: 'chrome', edge: 'msedge' };

async function openBrowser(headless: boolean, choice?: Choice) {
  // Playwright 的协议调试日志包含跳转地址和 Cookie，登录进程关闭这类日志。
  for (const key of ['DEBUG', 'DEBUG_FILE', 'PWDEBUG', 'PWDEBUGIMPL', 'SSLKEYLOGFILE'])
    delete process.env[key];
  const { chromium } = await import('playwright-core');
  const candidates: Choice[] = choice ? [choice] : ['chrome', 'edge'];
  for (const candidate of candidates) {
    try {
      const browser = await chromium.launch({
        channel: channels[candidate],
        headless,
        chromiumSandbox: true,
        timeout: 12000,
        handleSIGINT: false,
        handleSIGTERM: false,
      });
      return { browser, name: candidate === 'chrome' ? 'Chrome' : 'Edge' };
    } catch {
      if (choice) break;
    }
  }
  throw new Failure('browser');
}

export function browserCookies(cookies: BrowserCookie[]) {
  const jar = new CookieJar();
  for (const item of cookies) {
    const domain = item.domain.replace(/^\./, '');
    const hostOnly = !item.domain.startsWith('.');
    if (item.partitionKey || (item.expires !== -1 && item.expires <= Date.now() / 1000)) continue;
    const origin = `https://${domain}`;
    if (origin !== teaching && origin !== jaccount && !(domain === 'sjtu.edu.cn' && !hostOnly))
      continue;
    const cookie = new Cookie({
      key: item.name,
      value: item.value,
      domain: hostOnly ? undefined : domain,
      path: item.path,
      secure: item.secure,
      httpOnly: item.httpOnly,
      sameSite: item.sameSite.toLowerCase(),
      expires: item.expires === -1 ? 'Infinity' : new Date(item.expires * 1000),
    });
    jar.setCookieSync(cookie, origin, { ignoreError: true });
  }
  return jar;
}

// 学校会返回 HTTP 回跳地址。常规 page.route 只拦截重定向链的第一跳。
async function protectRedirects(page: Page, controller: AbortController) {
  const cdp = await page.context().newCDPSession(page);
  cdp.on('Fetch.requestPaused', ({ requestId, request }) => {
    let action: Promise<unknown>;
    try {
      const target = schoolUrl(request.url);
      action = cdp.send('Fetch.fulfillRequest', {
        requestId,
        responseCode: 307,
        responseHeaders: [
          { name: 'Location', value: target.href },
          { name: 'Cache-Control', value: 'no-store' },
        ],
      });
    } catch {
      action = cdp.send('Fetch.failRequest', { requestId, errorReason: 'BlockedByClient' });
    }
    action.catch(() => controller.abort(new Failure('network')));
  });
  await cdp.send('Fetch.enable', {
    patterns: [{ urlPattern: 'http://*', requestStage: 'Request' }],
  });
}

async function waitForLogin(page: Page) {
  const first = await page.goto(loginUrl, { waitUntil: 'commit', timeout: 20000 });
  if (!first?.ok()) throw new Failure('network');
  await page.waitForURL((url) => url.origin === teaching && url.pathname !== '/jaccountlogin', {
    waitUntil: 'domcontentloaded',
    timeout: 0,
  });
  return browserCookies(await page.context().cookies());
}

export async function login(
  choice: Choice | undefined,
  progress: (message: string, checking: boolean) => void,
) {
  checkDirectory();
  await checkKeychain();
  const controller = new AbortController();
  let browser: Browser | undefined;
  const cancel = () => controller.abort(new Failure('cancelled'));
  const close = () => {
    void browser?.close().catch(() => {});
  };
  controller.signal.addEventListener('abort', close, { once: true });
  process.once('SIGINT', cancel);
  process.once('SIGTERM', cancel);
  const timeout = setTimeout(() => controller.abort(new Failure('timeout')), 300000);
  try {
    const opened = await openBrowser(false, choice);
    browser = opened.browser;
    controller.signal.throwIfAborted();
    const context = await browser.newContext({
      acceptDownloads: false,
      serviceWorkers: 'block',
      locale: 'zh-CN',
      viewport: null,
    });
    const page = await context.newPage();
    page.once('close', cancel);
    await protectRedirects(page, controller);
    page.on('framenavigated', (frame) => {
      if (frame !== page.mainFrame()) return;
      const url = new URL(frame.url());
      if (
        url.href !== 'about:blank' &&
        (url.protocol !== 'https:' || (url.origin !== teaching && url.origin !== jaccount))
      )
        controller.abort(new Failure('network'));
    });
    progress(`请在 ${opened.name} 的学校页面完成认证。关闭窗口或按 Ctrl+C 可取消。`, false);
    const jar = await waitForLogin(page);
    controller.signal.throwIfAborted();
    progress('正在向教学信息服务网验证课表访问权限…', true);
    await fetchTimetable(jar, {}, controller.signal);
    await saveLogin(jar, controller.signal);
    page.off('close', cancel);
  } catch (error) {
    if (controller.signal.aborted) throw controller.signal.reason;
    if (error instanceof Failure) throw error;
    throw new Failure(browser?.isConnected() ? 'network' : 'cancelled');
  } finally {
    clearTimeout(timeout);
    process.off('SIGINT', cancel);
    process.off('SIGTERM', cancel);
    controller.signal.removeEventListener('abort', close);
    await browser?.close().catch(() => {});
  }
}

export async function doctor(choice?: Choice) {
  const checks = [];
  for (const [label, check] of [
    ['本地目录', checkDirectory],
    ['系统钥匙串', checkKeychain],
    [
      '浏览器',
      async () => {
        const { browser, name } = await openBrowser(true, choice);
        try {
          return `${name} ${browser.version()}`;
        } finally {
          await browser.close();
        }
      },
    ],
  ] as const) {
    try {
      checks.push({ label, ok: true, message: (await check()) ?? '可用' });
    } catch (error) {
      checks.push({ label, ok: false, message: safeFailure(error).message });
    }
  }
  return { ok: checks.every((c) => c.ok), checks };
}
