import { z } from 'zod';
import { Failure } from '../core/common.js';
import { withCredential } from '../core/session.js';
import {
  field,
  getJson,
  keyword,
  limit,
  localTime,
  page,
  parseResponse,
  plainText,
  positive,
  query,
  rows,
} from './queries.js';

const origin = 'https://oc.sjtu.edu.cn';
const api = `${origin}/api/v1/`;
const auth = (token: string) => ({ Authorization: `Bearer ${token}` });

export async function checkCanvas(token: string, signal?: AbortSignal) {
  const { data } = await getJson(new URL('users/self/profile', api), auth(token), signal);
  parseResponse(z.object({ id: positive }), data);
}

const list = { query: keyword.optional().describe('按名称或标题筛选'), page, limit };
const course = positive.describe('Canvas 课程 id，由 list_canvas_courses 返回');
const forCourse = z.strictObject({ course, ...list });

async function canvasPage<T>(
  path: string,
  schema: z.ZodType<T>,
  input: z.infer<typeof forCourse> | z.infer<typeof coursesInput>,
  matches: (item: T) => string,
  signal?: AbortSignal,
) {
  const { page = 1, limit = 15 } = input;
  const needle = input.query?.normalize('NFKC').toLowerCase();
  const start = (page - 1) * limit;
  return withCredential('canvas', async (token) => {
    const first = new URL(path, api);
    first.searchParams.set('per_page', '50');
    let url = first;
    const seen = new Set<string>();
    const items: T[] = [];
    try {
      for (;;) {
        if (seen.has(url.href) || seen.size >= 20) throw new Failure('pagination');
        seen.add(url.href);
        const { data, link } = await getJson(url, auth(token), signal);
        const batch = parseResponse(z.array(schema), data);
        for (const item of batch) {
          if (!needle || matches(item).normalize('NFKC').toLowerCase().includes(needle))
            items.push(item);
        }
        const next = link?.match(/<([^>]+)>\s*;\s*rel="?next"?/i)?.[1];
        if (!next || items.length > start + limit) break;
        // 分页链接由站点提供，绝不能向其他域名或别的 API 转发密钥。
        if (!URL.canParse(next, first)) throw new Failure('response');
        url = new URL(next, first);
        if (
          url.origin !== origin ||
          url.pathname !== first.pathname ||
          url.username ||
          url.password
        )
          throw new Failure('response');
      }
    } catch (error) {
      if (error instanceof Failure && (error.code === 'expired' || error.code === 'denied')) {
        await checkCanvas(token, signal);
        throw new Failure('denied');
      }
      throw error;
    }
    return {
      items: items.slice(start, start + limit),
      nextPage: items.length > start + limit ? page + 1 : null,
    };
  });
}

const coursesInput = z.strictObject(list);
const courseRow = z
  .object({
    id: positive,
    name: field.nullish(),
    course_code: field.nullish(),
    term: z.object({ name: field.nullish() }).nullish(),
  })
  .transform((c) => ({
    id: c.id,
    name: c.name || c.course_code || '未命名课程',
    code: c.course_code,
    term: c.term?.name,
    url: `${origin}/courses/${c.id}`,
  }));

const assignment = z.object({
  id: positive,
  name: field,
  description: z.string().nullish(),
  due_at: field.nullish(),
  submission_types: z.array(field).nullish(),
  points_possible: z.number().nullish(),
  submission: z
    .object({
      workflow_state: field.nullish(),
      submitted_at: field.nullish(),
      missing: z.boolean().nullish(),
      late: z.boolean().nullish(),
      excused: z.boolean().nullish(),
      redo_request: z.boolean().nullish(),
    })
    .nullish(),
});

function submissionStatus(row: z.infer<typeof assignment>) {
  const s = row.submission;
  if (s?.excused) return '已豁免';
  if (s?.redo_request) return '需重交';
  if (s?.missing) return '缺交';
  if (s?.workflow_state === 'graded') return '已批改';
  if (s?.submitted_at || ['submitted', 'pending_review'].includes(s?.workflow_state ?? ''))
    return s?.late ? '已迟交' : '已提交';
  if (
    row.submission_types?.length &&
    row.submission_types.every((t) => t === 'on_paper' || t === 'none')
  )
    return '线下或无需提交';
  return s?.workflow_state === 'unsubmitted' ? '未提交' : '状态未知';
}

const announcement = z.object({
  id: positive,
  title: field,
  posted_at: field.nullish(),
  message: z.string().nullish(),
});
const file = z.object({
  id: positive,
  display_name: field,
  size: z.int().nonnegative().nullish(),
  updated_at: field.nullish(),
  locked_for_user: z.boolean().nullish(),
});

export const canvasQueries = [
  query(
    'canvas courses',
    'list_canvas_courses',
    'Canvas 课程',
    '列出本人可见的 Canvas 课程，可按课程名、代码或学期查找。课程 id 用于查作业、公告和文件。',
    coursesInput,
    async (input, signal) => {
      const data = await canvasPage(
        'courses?include[]=term',
        courseRow,
        input,
        (c) => [c.name, c.code, c.term].filter(Boolean).join(' '),
        signal,
      );
      return rows(data, (c) => `${c.id}  ${c.name}  ${c.term ?? ''}  ${c.code ?? ''}`.trimEnd());
    },
  ),
  query(
    'canvas assignments',
    'list_canvas_assignments',
    'Canvas 作业',
    '查询一门课的作业、要求、截止时间和本人的提交状态。不提交作业。',
    forCourse,
    async (input, signal) => {
      const path = `courses/${input.course}/assignments?include[]=submission`;
      const data = await canvasPage(path, assignment, input, (a) => a.name, signal);
      const items = data.items.map((a) => ({
        id: a.id,
        name: a.name,
        dueAt: a.due_at,
        status: submissionStatus(a),
        submittedAt: a.submission?.submitted_at,
        points: a.points_possible,
        description: plainText(a.description ?? '', 2500),
        url: `${origin}/courses/${input.course}/assignments/${a.id}`,
      }));
      return rows(
        { ...data, items },
        (a) =>
          `${a.name}  ${a.status}  ${a.dueAt ? `截止 ${localTime(a.dueAt)}（上海）` : '未设截止时间'}\n${a.description}\n${a.url}`,
      );
    },
  ),
  query(
    'canvas announcements',
    'list_canvas_announcements',
    'Canvas 课程公告',
    '查询一门课的公告标题、发布时间和正文。',
    forCourse,
    async (input, signal) => {
      const data = await canvasPage(
        `courses/${input.course}/discussion_topics?only_announcements=true`,
        announcement,
        input,
        (a) => a.title,
        signal,
      );
      const items = data.items.map((a) => ({
        id: a.id,
        title: a.title,
        postedAt: a.posted_at,
        text: plainText(a.message ?? '', 3000),
        url: `${origin}/courses/${input.course}/discussion_topics/${a.id}`,
      }));
      return rows(
        { ...data, items },
        (a) => `${a.title}  ${localTime(a.postedAt)}\n${a.text}\n${a.url}`,
      );
    },
  ),
  query(
    'canvas files',
    'list_canvas_files',
    'Canvas 课程文件',
    '按名称查课件与课程文件，提供需本人登录的 Canvas 文件页面链接。',
    forCourse,
    async (input, signal) => {
      const data = await canvasPage(
        `courses/${input.course}/files`,
        file,
        input,
        (f) => f.display_name,
        signal,
      );
      const items = data.items.map((f) => ({
        id: f.id,
        name: f.display_name,
        size: f.size,
        updatedAt: f.updated_at,
        locked: f.locked_for_user,
        url: `${origin}/courses/${input.course}/files/${f.id}`,
      }));
      return rows({ ...data, items }, (f) => `${f.name}  ${f.locked ? '[锁定] ' : ''}${f.url}`);
    },
  ),
];
