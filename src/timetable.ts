import { stripVTControlCharacters } from 'node:util';
import type { CookieJar } from 'tough-cookie';
import { z } from 'zod';
import { Failure } from './common.js';
import { teachingPost } from './teaching.js';

export function currentSemester(now = new Date()) {
  const local = new Intl.DateTimeFormat('en-CA', {
    year: 'numeric',
    month: 'numeric',
    timeZone: 'Asia/Shanghai',
  }).formatToParts(now);
  const year = Number(local.find((part) => part.type === 'year')?.value);
  const month = Number(local.find((part) => part.type === 'month')?.value);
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
export const timetableInput = z.strictObject({
  semester: semester
    .optional()
    .describe('例如 2026-2027-1，末位 1 秋、2 春、3 夏。默认按上海月份推算。'),
  week: week.optional().describe('教学周，1 到 30。留空查询全学期。'),
  weekday: weekday.optional().describe('只看指定星期的课程。1 是周一，7 是周日。'),
});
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

export async function fetchTimetable(
  jar: CookieJar,
  { semester = currentSemester(), week, weekday }: Query,
  signal?: AbortSignal,
): Promise<Timetable> {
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
  const { kbList, zs, rqazcList, sjkList } = parsed.data;
  if (week !== undefined && Number(zs) !== week) throw new Failure('wrong_week');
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
  return { semester, week, weekday, fetchedAt: new Date().toISOString(), items, practice };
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
      weekday && dayLabel(weekday),
      `本科课表 · ${items.length} 条`,
    ]
      .filter(Boolean)
      .join('  '),
  ];
  let day = 0;
  for (const item of items) {
    if (item.weekday !== day) {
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
