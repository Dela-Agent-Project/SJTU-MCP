// 由验收脚本用 Node --import 预加载。常规流程只模拟学校响应，另有缺少浏览器及钥匙串锁定的用例。
import { createRequire } from 'node:module';
import { pathToFileURL } from 'node:url';
import { mockImap, webResponse } from './mock-services.js';

const installed = createRequire(process.argv[1]);
const { chromium } = installed('playwright-core');
const site = 'https://i.sjtu.edu.cn';
const auth = 'https://jaccount.sjtu.edu.cn';
const scenario = process.env.FIXTURE;
const marker = 'fixture-private-';
const account = scenario === 'second' ? 'B' : 'A';

if (scenario === 'services') {
  const manifest = pathToFileURL(installed.resolve('imapflow/package.json'));
  const entry = installed('imapflow/package.json').exports['.'].import;
  mockImap((await import(new URL(entry, manifest).href)).ImapFlow);
}

if (scenario === 'locked') {
  installed('@napi-rs/keyring').AsyncEntry = class LockedEntry {
    constructor() {
      throw new Error(`${marker}keychain`);
    }
  };
}

const launch = chromium.launch.bind(chromium);
chromium.launch = async (options) => {
  if (scenario === 'no-browser') throw new Error(`${marker}browser-error`);
  const browser = await launch({
    ...options,
    headless: true,
    args: ['--host-resolver-rules=MAP * ~NOTFOUND'],
  });
  const create = browser.newContext.bind(browser);
  browser.newContext = async (config) => {
    const context = await create(config);
    if ((await context.cookies()).length) throw new Error('expected a clean login window');
    await context.route('https://**/*', (route) => {
      const { origin, pathname } = new URL(route.request().url());
      const html = (body, headers = {}) =>
        route.fulfill({ status: 200, contentType: 'text/html', headers, body });
      if (origin === site && pathname === '/jaccountlogin')
        return html(`<script>location.replace('${auth}/login')</script>`);
      if (origin === auth && pathname === '/login') {
        if (scenario === 'cancel') {
          setTimeout(
            () =>
              context
                .pages()[0]
                ?.close()
                .catch(() => {}),
            100,
          );
          return html('Waiting for a simulated sign-in');
        }
        return html(
          `<script>location.replace('http://i.sjtu.edu.cn/portal?ticket=${marker}ticket')</script>`,
          {
            'Set-Cookie': `sso=${marker}${account}; Secure; HttpOnly; Path=/`,
          },
        );
      }
      if (origin === site && pathname === '/portal')
        return html('Teaching portal', {
          'Set-Cookie': `sid=${marker}fresh; Secure; HttpOnly; Path=/`,
        });
      return route.abort();
    });
    return context;
  };
  return browser;
};

globalThis.fetch = async (url, options) => {
  const { origin, pathname } = new URL(url);
  if (scenario === 'services' && origin !== site && origin !== auth)
    return webResponse(url, options);
  const cookie = new Headers(options.headers).get('cookie') ?? '';
  const redirect = (Location) => new Response(null, { status: 302, headers: { Location } });
  const denied = () => {
    const r = new Response(null);
    Object.defineProperty(r, 'status', { value: 901 });
    return r;
  };
  if (scenario === 'network') throw new Error(`Cookie: ${cookie} ticket=${marker}ticket`);
  if (scenario === 'invalid') return new Response(`<html>${marker}server-page</html>`);
  if (origin === auth && pathname === '/login') {
    const match = cookie.match(/^sso=fixture-private-([AB])$/);
    if (!match || scenario === 'expired') return new Response('<input type="password">');
    return redirect(`${site}/callback/${match[1]}?ticket=${marker}ticket`);
  }
  if (origin !== site || cookie.includes('sso=')) throw new Error('unexpected destination');
  if (pathname === '/jaccountlogin') return redirect(`${auth}/login`);
  if (pathname.startsWith('/callback/'))
    return new Response('portal', {
      headers: { 'Set-Cookie': `sid=${marker}${pathname.at(-1)}; Path=/; HttpOnly; Secure` },
    });
  if (!pathname.startsWith('/kbcx/')) throw new Error('unexpected API');
  const identity = cookie.match(/^sid=fixture-private-([AB])$/)?.[1];
  if (scenario === 'expired' || !identity) {
    if (scenario === 'persisted') throw new Error('refreshed session was not saved');
    return denied();
  }
  const form = new URLSearchParams(options.body);
  const zs = Number(form.get('zs'));
  return Response.json({
    kbList: [
      {
        kcmc: `模拟课程 ${identity}`,
        xqj: '3',
        jc: '1-2节',
        zcd: '1-16周',
        cdmc: '模拟教室',
        xh: `${marker}user`,
      },
    ],
    zs,
    rqazcList: zs === 1 ? [{ xqj: 1, rq: '2026-09-14' }] : [{ xqj: 3, rq: '2026-09-23' }],
    student: `${marker}student`,
    authorization: `Bearer ${marker}token`,
  });
};
