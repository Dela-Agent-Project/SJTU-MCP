import assert from 'node:assert/strict';
import { test } from 'node:test';
import { CookieJar } from 'tough-cookie';
import { currentSemester, fetchTimetable, timetableInput } from '../dist/services/timetable.js';

const site = 'https://i.sjtu.edu.cn';
const sso = 'https://jaccount.sjtu.edu.cn';
const lesson = {
  kcmc: '高等数学',
  kch: 'MATH101',
  xqj: '3',
  jcs: '1-2',
  zcd: '1-16周(单)',
  xm: '测试教师',
  xqmc: '闵行',
  cdmc: '东上院',
  xh: 'private-id',
};
const sample = {
  kbList: [lesson],
  sjkList: [{ kcmc: '实验', jxdd: '实验楼' }],
  student: 'private-id',
};
const query = { semester: '2026-2027-1' };

function response(status, body = '', headers = {}) {
  // The teaching site sends 901, outside the range accepted by new Response().
  const result = new Response(typeof body === 'string' ? body : JSON.stringify(body), { headers });
  Object.defineProperty(result, 'status', { value: status });
  return result;
}

function script(t, ...steps) {
  const calls = [];
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    calls.push({ url: new URL(url), ...options, headers: new Headers(options.headers) });
    const next = steps.shift();
    if (next instanceof Error) throw next;
    if (!next) throw new Error('unexpected request');
    return next;
  });
  return calls;
}

test('academic terms follow Shanghai dates and reject nonconsecutive years or invalid weeks', () => {
  for (const [time, expected] of [
    ['2026-02-28T15:59Z', '2025-2026-1'],
    ['2026-02-28T16:00Z', '2025-2026-2'],
    ['2026-08-01T00:00Z', '2025-2026-3'],
    ['2026-09-01T00:00Z', '2026-2027-1'],
    ['2027-01-01T00:00Z', '2026-2027-1'],
  ])
    assert.equal(currentSemester(new Date(time)), expected);
  for (const invalid of [
    { semester: '2026-2028-1' },
    { semester: '2026-2027-4' },
    { week: 0 },
    { week: 1.5 },
    { week: 31 },
    { week: '2' },
    { weekday: 8 },
    { url: site },
    { student: 'other' },
  ])
    assert.equal(timetableInput.safeParse(invalid).success, false);
});

test('a 901 refreshes once, follows safe redirects with host-specific cookies and retries the exact form', async (t) => {
  const jar = new CookieJar();
  jar.setCookieSync('auth=secret-sso; Secure; Path=/', sso);
  jar.setCookieSync('sid=old; Secure; Path=/', site);
  const calls = script(
    t,
    response(901),
    response(302, '', { Location: `${sso}/signin` }),
    response(302, '', { Location: 'http://i.sjtu.edu.cn/return?ticket=private-ticket' }),
    response(302, '', { Location: '/home', 'Set-Cookie': 'sid=new; Path=/; HttpOnly' }),
    response(200, '<html>Portal</html>'),
    response(200, sample),
  );
  const data = await fetchTimetable(jar, query);
  assert.equal(calls.length, 6);
  assert.ok(calls.every((c) => c.redirect === 'manual' && c.url.protocol === 'https:' && c.signal));
  assert.equal(calls[0].method, 'POST');
  assert.equal(calls[0].headers.get('x-requested-with'), 'XMLHttpRequest');
  assert.match(calls[0].headers.get('referer'), /xskbcx_cxXsgrkbIndex/);
  assert.deepEqual(Object.fromEntries(new URLSearchParams(calls[0].body)), {
    xnm: '2026',
    xqm: '3',
    kzlx: 'ck',
    xsdm: '',
  });
  assert.equal(calls[0].url.href, calls[5].url.href);
  assert.equal(String(calls[0].body), String(calls[5].body));
  assert.equal(calls[1].url.href, `${site}/jaccountlogin`);
  assert.equal(calls[2].headers.get('cookie'), 'auth=secret-sso');
  assert.equal(calls[3].headers.get('cookie'), 'sid=old');
  assert.equal(calls[5].headers.get('cookie'), 'sid=new');
  assert.equal(data.items[0].courseName, lesson.kcmc);
  assert.equal(data.items[0].weekday, 3);
  assert.equal(data.items[0].periods, '1-2');
  assert.equal(data.practice[0].courseName, '实验');
  assert.doesNotMatch(JSON.stringify(data), /private|secret-sso|sid=/);
});

test('empty arrays are valid, unexpected pages and damaged records are not empty schedules', async (t) => {
  const calls = script(
    t,
    response(200, { kbList: [] }),
    response(200, '<html>Maintenance</html>'),
    response(200, { kbList: null }),
    response(200, { kbList: [{}] }),
    response(200, '{"kbList":'),
  );
  assert.deepEqual((await fetchTimetable(new CookieJar(), query)).items, []);
  for (let i = 0; i < 4; i++)
    await assert.rejects(fetchTimetable(new CookieJar(), query), { code: 'invalid_data' });
  assert.equal(calls.length, 5);
});

test('week queries use the school week and reject a different or missing week', async (t) => {
  const row = { kbList: [lesson], rqazcList: [{ xqj: 3, rq: '2027-03-03' }] };
  const calls = script(
    t,
    response(200, { ...row, zs: '2' }),
    response(200, { ...row, zs: '3' }),
    response(200, row),
  );
  const params = { semester: '2026-2027-2', week: 2, weekday: 3 };
  const data = await fetchTimetable(new CookieJar(), params);
  assert.equal(data.items[0].date, '2027-03-03');
  assert.equal(data.week, 2);
  assert.match(calls[0].url.pathname, /xskbcxMobile/);
  const form = new URLSearchParams(calls[0].body);
  assert.equal(form.get('xqm'), '12');
  assert.equal(form.get('zs'), '2');
  for (let i = 0; i < 2; i++)
    await assert.rejects(fetchTimetable(new CookieJar(), params), { code: 'wrong_week' });
});

test('an expired SSO login page or a second rejection stops with a login instruction', async (t) => {
  const calls = script(
    t,
    response(401),
    response(302, '', { Location: `${sso}/login` }),
    response(200, '<input type="password">'),
    response(403),
    response(200),
    response(901),
    response(200, '<html><form action="/jaccountlogin"><input type="password"></form></html>'),
    response(401),
  );
  for (let i = 0; i < 3; i++)
    await assert.rejects(fetchTimetable(new CookieJar(), query), {
      code: 'expired',
      message: /login/,
    });
  assert.equal(calls.length, 8);
});

test('date queries confirm the target against the returned school calendar, including across New Year', async (t) => {
  const first = { kbList: [], zs: 1, rqazcList: [{ xqj: 1, rq: '2026-09-14' }] };
  const selected = {
    kbList: [lesson, { ...lesson, xqj: '5' }],
    zs: 16,
    rqazcList: [{ xqj: 5, rq: '2027-01-01' }],
  };
  const calls = script(
    t,
    response(200, first),
    response(200, selected),
    response(200, first),
    response(200, { ...selected, rqazcList: [] }),
    response(200, first),
  );
  const day = await fetchTimetable(new CookieJar(), { date: '2027-01-01' });
  assert.equal(day.semester, query.semester);
  assert.equal(day.week, 16);
  assert.equal(day.weekday, 5);
  assert.equal(day.items.length, 1);
  assert.equal(day.items[0].date, '2027-01-01');
  assert.equal(new URLSearchParams(calls[1].body).get('zs'), '16');
  await assert.rejects(fetchTimetable(new CookieJar(), { date: '2027-01-01' }), {
    code: 'wrong_date',
  });
  await assert.rejects(fetchTimetable(new CookieJar(), { date: '2026-09-01' }), {
    code: 'wrong_date',
  });
  for (const invalid of [
    { date: '2027-02-29' },
    { date: 'today', week: 1 },
    { date: 'tomorrow', weekday: 1 },
  ])
    assert.equal(timetableInput.safeParse(invalid).success, false);
});

test('current and next teaching week use Shanghai time and keep the requested weekday filter', async (t) => {
  t.mock.method(Date, 'now', () => Date.parse('2026-09-20T16:30:00Z'));
  const start = { kbList: [], zs: 1, rqazcList: [{ xqj: 1, rq: '2026-09-14' }] };
  const rows = [lesson, { ...lesson, xqj: '1' }];
  const calls = script(
    t,
    response(200, start),
    response(200, {
      zs: 2,
      kbList: rows,
      rqazcList: [
        { xqj: 1, rq: '2026-09-21' },
        { xqj: 3, rq: '2026-09-23' },
      ],
    }),
    response(200, start),
    response(200, {
      zs: 3,
      kbList: rows,
      rqazcList: [
        { xqj: 1, rq: '2026-09-28' },
        { xqj: 3, rq: '2026-09-30' },
      ],
    }),
  );
  const current = await fetchTimetable(new CookieJar(), timetableInput.parse({ week: 'current' }));
  assert.equal(current.week, 2);
  assert.equal(current.items.length, 2);
  assert.equal(current.items[0].weekday, 1);
  const next = await fetchTimetable(
    new CookieJar(),
    timetableInput.parse({ week: 'next', weekday: 3 }),
  );
  assert.equal(next.week, 3);
  assert.equal(next.items.length, 1);
  assert.equal(next.items[0].date, '2026-09-30');
  assert.equal(calls.length, 4);
});

test('SSO never follows untrusted origins, nonstandard ports, embedded user info or endless redirects', async (t) => {
  const destinations = [
    'https://other.test/',
    'https://i.sjtu.edu.cn.example.org/',
    'https://i.sjtu.edu.cn:444/login',
    'http://jaccount.sjtu.edu.cn/login',
    'blob:https://i.sjtu.edu.cn/invalid',
    'https://user@i.sjtu.edu.cn/',
  ];
  const calls = script(
    t,
    ...destinations.flatMap((Location) => [response(901), response(302, '', { Location })]),
    response(901),
    ...Array.from({ length: 15 }, () => response(302, '', { Location: '/loop' })),
  );
  for (const _ of destinations)
    await assert.rejects(fetchTimetable(new CookieJar(), query), { code: 'expired' });
  assert.equal(calls.length, destinations.length * 2);
  await assert.rejects(fetchTimetable(new CookieJar(), query), { code: 'expired' });
  assert.ok(calls.length <= destinations.length * 2 + 11);
  assert.ok(calls.every((c) => c.url.origin === site));
});

test('transient failures do not loop or reveal a ticket or the upstream error', async (t) => {
  const calls = script(
    t,
    new Error('ticket=leak'),
    response(503, 'leak'),
    response(901),
    response(502, 'leak'),
  );
  for (let i = 0; i < 3; i++)
    await assert.rejects(
      fetchTimetable(new CookieJar(), query),
      (e) => e.code === 'network' && !String(e).includes('leak'),
    );
  assert.equal(calls.length, 4);
});

test('cancellation reaches the pending request and a pre-cancelled request never starts', async (t) => {
  let calls = 0;
  t.mock.method(globalThis, 'fetch', async (_url, options) => {
    calls++;
    return new Promise((_resolve, reject) => {
      options.signal.addEventListener('abort', () => reject(new Error('ticket=discard')));
    });
  });
  const controller = new AbortController();
  const pending = fetchTimetable(new CookieJar(), query, controller.signal);
  controller.abort();
  await assert.rejects(pending, { code: 'cancelled' });
  await assert.rejects(fetchTimetable(new CookieJar(), query, controller.signal), {
    code: 'cancelled',
  });
  assert.equal(calls, 1);
});

test('response size limits, interrupted downloads and terminal control characters are handled safely', async (t) => {
  const stream = new ReadableStream({
    start(controller) {
      controller.error(new Error('private-connection-data'));
    },
  });
  script(
    t,
    response(200, 'x'.repeat(4 * 1024 * 1024 + 1)),
    new Response(stream),
    response(200, { kbList: [{ ...lesson, kcmc: '\u001b[31m示例\u001b[0m\n课程' }] }),
  );
  await assert.rejects(fetchTimetable(new CookieJar(), query), { code: 'invalid_data' });
  await assert.rejects(fetchTimetable(new CookieJar(), query), { code: 'network' });
  const data = await fetchTimetable(new CookieJar(), query);
  assert.equal(data.items[0].courseName, '示例 课程');
});
