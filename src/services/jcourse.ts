import { z } from 'zod';
import { Failure } from '../core/common.js';
import { withCredential } from '../core/session.js';
import {
  clean,
  field,
  getJson,
  keyword,
  limit,
  page,
  parseResponse,
  positive,
  query,
  rows,
} from './queries.js';

const origin = 'https://course.sjtu.plus';
async function request(
  key: string,
  path: string,
  params: Record<string, string | number | undefined>,
  signal?: AbortSignal,
) {
  const url = new URL(`/api/${path}`, origin);
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined) url.searchParams.set(k, String(v));
  }
  return (await getJson(url, { Authorization: `Bearer ${key}` }, signal)).data;
}

export async function checkJcourse(key: string, signal?: AbortSignal) {
  parseResponse(
    z.object({ id: positive, username: z.string().min(1) }),
    await request(key, 'auth/me', {}, signal),
  );
}

const teacherRow = z.object({
  id: positive,
  name: field,
  department: field.nullish(),
  title: field.nullish(),
});
const rating = z.object({ count: z.int().nonnegative(), avg: z.number().nullish() });
const courseRow = z.object({
  id: positive,
  code: field,
  name: field,
  credit: z.number().nullish(),
  department: field.nullish(),
  main_teacher: teacherRow.nullish(),
  last_semester: field.nullish(),
  rating: rating.nullish(),
});
const detail = courseRow.extend({
  rating: rating.extend({ distribution: z.array(z.int().nonnegative()).nullish() }).nullish(),
  offered_courses: z.array(z.object({ semester: field })).nullish(),
  same_code_courses: z.array(courseRow).nullish(),
});
const review = z.object({
  id: positive,
  course_id: positive,
  semester: field.nullish(),
  rating: z.number(),
  score: field.nullish(),
  content: z.string().transform((s) => clean(s, 4000)),
  created_at: field.nullish(),
});

const list = { query: keyword.optional(), page, limit };
const course = positive.describe(
  '选课社区的课程 id，来自 search_jcourse_courses，与 Canvas 的编号不同',
);
async function listPage<T>(
  path: string,
  schema: z.ZodType<T>,
  input: { query?: string; page?: number; limit?: number },
  filters: Record<string, string | undefined>,
  signal?: AbortSignal,
) {
  const { query: q, page = 1, limit = 10 } = input;
  return withCredential('jcourse', async (key) => {
    const raw = await request(key, path, { q, page, page_size: limit, ...filters }, signal);
    const result = parseResponse(
      z.object({
        items: z.array(schema),
        total: z.int().nonnegative(),
        page: positive,
        page_size: positive,
      }),
      raw,
    );
    if (result.page !== page) throw new Failure('response');
    return {
      items: result.items,
      total: result.total,
      nextPage: result.page * result.page_size < result.total ? page + 1 : null,
    };
  });
}

function courseSummary(c: z.infer<typeof courseRow>) {
  return {
    id: c.id,
    code: c.code,
    name: c.name,
    teacher: c.main_teacher?.name,
    teacherId: c.main_teacher?.id,
    department: c.department,
    credits: c.credit,
    lastSemester: c.last_semester,
    average: c.rating?.count ? c.rating.avg : null,
    count: c.rating?.count ?? 0,
    url: `${origin}/course/${c.id}`,
  };
}
function courseLine(c: ReturnType<typeof courseSummary>) {
  return `${c.id}  ${c.code} ${c.name}  ${c.teacher ?? '未列教师'}  ${c.average?.toFixed(2) ?? '暂无评分'}（${c.count} 条）`;
}

export const jcourseQueries = [
  query(
    'jcourse courses',
    'search_jcourse_courses',
    '选课社区 · 课程搜索',
    '按课程名、代码或开课院系搜索学生社区的课程与评分。也可单独按教师 id 列出该教师的课程。',
    z
      .strictObject({ ...list, department: keyword.optional(), teacher: positive.optional() })
      .refine(
        (a) => !a.teacher || (!a.query && !a.department),
        '指定教师时不能同时按关键词或院系搜索',
      ),
    async (input, signal) => {
      const path = input.teacher ? `teacher/${input.teacher}/course` : 'course/';
      const data = await listPage(path, courseRow, input, { department: input.department }, signal);
      return rows({ ...data, items: data.items.map(courseSummary) }, courseLine);
    },
  ),
  query(
    'jcourse course',
    'get_jcourse_course',
    '选课社区 · 课程详情',
    '查看一门课的学分、开课学期、各星级评价人数和同代码课程。',
    z.strictObject({ course }),
    async ({ course }, signal) =>
      withCredential('jcourse', async (key) => {
        const c = parseResponse(detail, await request(key, `course/${course}`, {}, signal));
        if (c.id !== course) throw new Failure('response');
        const data = {
          ...courseSummary(c),
          distribution: c.rating?.distribution,
          semesters: c.offered_courses?.map((o) => o.semester) ?? [],
          alternatives: c.same_code_courses?.map(courseSummary) ?? [],
        };
        return {
          data,
          text: [
            courseLine(data),
            `${data.department ?? ''}  ${data.credits ?? '未知'} 学分`,
            `开课学期  ${data.semesters.join('、') || data.lastSemester || '未列出'}`,
            `一至五星人数  ${data.distribution?.join(' / ') || '未列出'}`,
            data.url,
            ...data.alternatives.map((item) => `同课号  ${courseLine(item)}`),
          ].join('\n'),
        };
      }),
  ),
  query(
    'jcourse reviews',
    'list_jcourse_reviews',
    '选课社区 · 课程点评',
    '查看同学对指定课程的评价，可按学期和关键词筛选。成绩由发帖人自填，不代表教务网成绩。',
    z.strictObject({ ...list, course, semester: keyword.optional() }),
    async (input, signal) => {
      const data = await listPage(
        `course/${input.course}/review`,
        review,
        input,
        { semester: input.semester },
        signal,
      );
      if (data.items.some((r) => r.course_id !== input.course)) throw new Failure('response');
      return rows(
        data,
        (r) =>
          `${r.semester ?? ''}  ${r.rating} 星${r.score ? `  自报成绩 ${r.score}` : ''}\n${r.content}`,
      );
    },
  ),
  query(
    'jcourse teachers',
    'search_jcourse_teachers',
    '选课社区 · 教师搜索',
    '按姓名和院系查教师。将结果 id 传给 search_jcourse_courses 的 teacher 参数可查该教师的课程。',
    z.strictObject({ ...list, department: keyword.optional() }),
    async (input, signal) => {
      const data = await listPage(
        'teacher/',
        teacherRow,
        input,
        { department: input.department },
        signal,
      );
      return rows(data, (t) =>
        `${t.id}  ${t.name}  ${t.department ?? ''}  ${t.title ?? ''}`.trimEnd(),
      );
    },
  ),
];
