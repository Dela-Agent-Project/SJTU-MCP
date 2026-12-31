import { stripVTControlCharacters } from 'node:util';
import type { CookieJar } from 'tough-cookie';
import { z } from 'zod';
import { Failure } from '../core/common.js';
import { teachingPost } from '../core/teaching.js';

function shanghaiDay(now: Date) {
  const local = new Intl.DateTimeFormat('en-CA', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    timeZone: 'Asia/Shanghai',
  }).formatToParts(now);
  return ['year', 'month', 'day']
    .map((key) => local.find((part) => part.type === key)?.value)
    .join('-');
}

export function currentSemester(now = new Date()) {
  const day = shanghaiDay(now);
  const year = Number(day.slice(0, 4));
  const month = Number(day.slice(5, 7));
  const start = month >= 9 ? year : year - 1;
  const term = month === 8 ? 3 : month >= 3 && month <= 7 ? 2 : 1;
  return `${start}-${start + 1}-${term}`;
}

const semester = z
  .string()
  .regex(/^\d{4}-\d{4}-[123]$/)
  .refine(
    (value) => Number(value.slice(5, 9)) === Number(value.slice(0, 4)) + 1,
    '学年需连续，例如 2026-2027-1',
  );
const weekday = z.int().min(1).max(7);
const week = z.int().min(1).max(30);
export const timetableInput = z
  .strictObject({
    semester: semester
      .optional()
      .describe('例如 2026-2027-1，末位 1 秋、2 春、3 夏。默认按上海月份推算。'),
    week: z
      .union([week, z.enum(['current', 'next'])])
      .optional()
      .describe('教学周为 1 到 30、current（本周）或 next（下周）。留空查询全学期。'),
    weekday: weekday.optional().describe('只看指定星期的课程。1 是周一，7 是周日。'),
    date: z
      .union([z.iso.date(), z.enum(['today', 'tomorrow'])])
      .optional()
      .describe('上海日期 YYYY-MM-DD、today 或 tomorrow。不能同时给 week 或 weekday。'),
  })
  .refine((q) => !q.date || (!q.week && !q.weekday), 'date 和 week、weekday 不能同时使用');
type Query = z.infer<typeof timetableInput>;

const field = z.string().transform((value) =>
  stripVTControlCharacters(value)
    .replace(/[\p{Cc}\p{Bidi_Control}]/gu, ' ')
    .trim(),
);
const title = field.pipe(z.string().min(1));
const optional = field.nullish().transform((s) => s || undefined);
const response = z.object({
  kbList: z.array(
    z.object({
      kcmc: title,
      kch: optional,
      jxbmc: optional,
      xm: optional,
      xf: optional,
      xqj: z.union([
        weekday,
        z
          .string()
          .regex(/^[1-7]$/)
          .transform(Number),
      ]),
      jc: optional,
      jcs: optional,
      zcd: optional,
      xqmc: optional,
      cdmc: optional,
    }),
  ),
  sjkList: z
    .array(
      z.object({
        kcmc: title,
        jsxm: optional,
        sksj: optional,
        jxdd: optional,
        qsjsz: optional,
        xf: optional,
      }),
    )
    .nullish(),
  zs: z.union([z.string(), z.number()]).nullish(),
  rqazcList: z
    .array(
      z.object({
        xqj: z.union([z.string(), z.number()]),
        rq: field,
      }),
    )
    .nullish(),
});

const text = z.string().optional();
export const timetableOutput = z.object({
  semester,
  date: z.iso.date().optional(),
  week: week.optional(),
  weekday: weekday.optional(),
  fetchedAt: z.string(),
  items: z.array(
    z.object({
      courseName: z.string(),
      courseCode: text,
      className: text,
      teacher: text,
      credits: text,
      weekday,
      date: text,
      periods: text,
      weeks: text,
      campus: text,
      classroom: text,
    }),
  ),
  practice: z.array(
    z.object({
      courseName: z.string(),
      teacher: text,
      time: text,
      location: text,
      weeks: text,
      credits: text,
    }),
  ),
});
type Timetable = z.infer<typeof timetableOutput>;

async function schedule(
  jar: CookieJar,
  semester: string,
  week: number | undefined,
  signal?: AbortSignal,
) {
  const xqm = ['3', '12', '16'][Number(semester.at(-1)) - 1];
  if (!xqm) throw new Failure('usage');
  const term = { xnm: semester.slice(0, 4), xqm };
  const raw =
    week === undefined
      ? await teachingPost(
          jar,
          '/kbcx/xskbcx_cxXsgrkb.html?gnmkdm=N2151',
          '/kbcx/xskbcx_cxXsgrkbIndex.html?gnmkdm=N2151',
          { ...term, kzlx: 'ck', xsdm: '' },
          signal,
        )
      : await teachingPost(
          jar,
          '/kbcx/xskbcxMobile_cxXsKb.html?gnmkdm=N2154',
          '/kbcx/xskbcxZccx_cxXskbcxIndex.html?gnmkdm=N2154',
          { ...term, zs: String(week), kblx: '1', doType: 'app', xh: '' },
          signal,
        );
  const parsed = response.safeParse(raw);
  if (!parsed.success) throw new Failure('invalid_data');
  if (week !== undefined && Number(parsed.data.zs) !== week) throw new Failure('wrong_week');
  return parsed.data;
}

const dayMs = 86400000;
export async function fetchTimetable(
  jar: CookieJar,
  input: Query,
  signal?: AbortSignal,
): Promise<Timetable> {
  let { weekday, date } = input;
  let week = typeof input.week === 'number' ? input.week : undefined;
  if (date === 'today' || date === 'tomorrow')
    date = shanghaiDay(new Date(Date.now() + (date === 'tomorrow' ? dayMs : 0)));
  const anchor =
    typeof input.week === 'string'
      ? shanghaiDay(new Date(Date.now() + (input.week === 'next' ? 7 * dayMs : 0)))
      : date;
  const semester = input.semester ?? currentSemester(anchor ? new Date(anchor) : new Date());
  let data = await schedule(jar, semester, anchor ? 1 : week, signal);
  if (anchor) {
    const monday = data.rqazcList?.find((day) => Number(day.xqj) === 1)?.rq;
    if (!monday || !z.iso.date().safeParse(monday).success || new Date(monday).getUTCDay() !== 1)
      throw new Failure('wrong_date');
    week = Math.floor((Date.parse(anchor) - Date.parse(monday)) / (7 * dayMs)) + 1;
    if (week < 1 || week > 30) throw new Failure('wrong_date');
    if (week !== 1) data = await schedule(jar, semester, week, signal);
    const anchorWeekday = new Date(anchor).getUTCDay() || 7;
    if (!data.rqazcList?.some((day) => day.rq === anchor && Number(day.xqj) === anchorWeekday))
      throw new Failure('wrong_date');
    if (date) weekday = anchorWeekday;
  }
  const { kbList, rqazcList, sjkList } = data;
  const items = kbList
    .filter((row) => !weekday || row.xqj === weekday)
    .map((row) => ({
      courseName: row.kcmc,
      courseCode: row.kch,
      className: row.jxbmc,
      teacher: row.xm,
      credits: row.xf,
      weekday: row.xqj,
      periods: row.jc || row.jcs,
      weeks: row.zcd,
      campus: row.xqmc,
      classroom: row.cdmc,
      date: week ? rqazcList?.find((day) => Number(day.xqj) === row.xqj)?.rq : undefined,
    }));
  const period = (s?: string) => Number(s?.match(/\d+/)?.[0] ?? 99);
  items.sort((a, b) => a.weekday - b.weekday || period(a.periods) - period(b.periods));
  const practice = weekday
    ? []
    : (sjkList ?? []).map((row) => ({
        courseName: row.kcmc,
        teacher: row.jsxm,
        time: row.sksj,
        location: row.jxdd,
        weeks: row.qsjsz,
        credits: row.xf,
      }));
  return { semester, week, weekday, date, fetchedAt: new Date().toISOString(), items, practice };
}

function dayLabel(day: number) {
  return `周${'一二三四五六日'[day - 1]}`;
}

export function formatTimetable(data: Timetable) {
  const { semester, week, weekday, items, practice } = data;
  const lines = [
    [
      semester,
      week ? `第 ${week} 周` : '全学期',
      data.date ?? (weekday && items[0]?.date),
      weekday && dayLabel(weekday),
      `本科课表 · ${items.length} 条`,
    ]
      .filter(Boolean)
      .join('  '),
  ];
  let day = 0;
  for (const item of items) {
    if (!weekday && item.weekday !== day) {
      day = item.weekday;
      lines.push('', [dayLabel(day), item.date].filter(Boolean).join('  '));
    }
    lines.push(
      '  ' +
        [item.periods || '节次待定', item.courseName, item.classroom].filter(Boolean).join('  '),
    );
    const detail = [item.campus, item.teacher, item.weeks, item.courseCode].filter(Boolean);
    if (detail.length) lines.push(`    ${detail.join(' · ')}`);
  }
  if (!items.length) lines.push('教务网本次未返回匹配的排课记录。请核对学期和筛选条件。');
  if (practice.length) {
    lines.push('', '实践教学');
    for (const p of practice)
      lines.push(
        `  ${[p.courseName, p.time, p.weeks, p.location, p.teacher].filter(Boolean).join('  ')}`,
      );
  }
  if (weekday) lines.push('按星期筛选时仅列出有固定星期的课程。');
  return lines.join('\n');
}
