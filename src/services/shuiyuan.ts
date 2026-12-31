import { constants, generateKeyPairSync, privateDecrypt, randomBytes } from 'node:crypto';
import { z } from 'zod';
import { Failure } from '../core/common.js';
import { type Credential, credentials, withCredential } from '../core/session.js';
import {
  field,
  getJson,
  keyword,
  limit,
  page,
  parseResponse,
  plainText,
  positive,
  query,
  rows,
} from './queries.js';

const origin = 'https://shuiyuan.sjtu.edu.cn';
type Access = Credential<'shuiyuan'>;
const headers = (auth: Access) => ({
  'User-Api-Key': auth.key,
  'User-Api-Client-Id': auth.clientId,
});

export function shuiyuanAuthorization() {
  const { privateKey, publicKey } = generateKeyPairSync('rsa', { modulusLength: 2048 });
  const clientId = randomBytes(16).toString('hex');
  const nonce = randomBytes(16).toString('hex');
  const url = new URL('/user-api-key/new', origin);
  url.search = new URLSearchParams({
    application_name: 'sjtu-mcp',
    scopes: 'read',
    padding: 'oaep',
    client_id: clientId,
    nonce,
    public_key: publicKey.export({ type: 'spki', format: 'pem' }).toString().trim(),
  }).toString();
  return {
    url,
    decode(value: string): Access {
      try {
        const data = privateDecrypt(
          { key: privateKey, padding: constants.RSA_PKCS1_OAEP_PADDING },
          Buffer.from(value.trim(), 'base64'),
        );
        const payload = z
          .object({ key: z.string(), nonce: z.literal(nonce) })
          .parse(JSON.parse(data.toString('utf8')));
        return credentials.shuiyuan.parse({ key: payload.key, clientId });
      } catch {
        throw new Failure('authorization');
      }
    },
  };
}

async function request(auth: Access, path: string, signal?: AbortSignal) {
  const url = new URL(path, origin);
  if (url.origin !== origin) throw new Failure('response');
  return (await getJson(url, headers(auth), signal)).data;
}

export async function checkShuiyuan(auth: Access, signal?: AbortSignal) {
  try {
    parseResponse(
      z.object({ current_user: z.object({ username: z.string().min(1) }) }),
      await request(auth, '/session/current.json', signal),
    );
  } catch (error) {
    if (error instanceof Failure && error.code === 'denied')
      throw new Failure('expired', 'shuiyuan');
    throw error;
  }
}

// 只有用户在 CLI 明确要求撤销时才调用。网络失败保留凭据，便于重试。
export async function revokeShuiyuan(auth: Access) {
  try {
    const res = await fetch(`${origin}/user-api-key/revoke`, {
      method: 'POST',
      headers: headers(auth),
      redirect: 'error',
      signal: AbortSignal.timeout(15000),
    });
    await res.body?.cancel();
    if (!res.ok) throw new Failure('revoke');
  } catch {
    throw new Failure('revoke');
  }
}

const categoryRow = z.object({
  id: positive,
  name: field,
  slug: field,
  parent_category_id: positive.nullish(),
});
async function categories(auth: Access, signal?: AbortSignal) {
  const data = await request(auth, '/site.json', signal);
  return parseResponse(z.object({ categories: z.array(categoryRow) }), data).categories;
}
const topicRow = z.object({
  id: positive,
  title: field,
  category_id: positive.nullish(),
  posts_count: z.int().nonnegative().nullish(),
  last_posted_at: field.nullish(),
  archetype: field.nullish(),
  tags: z.array(z.union([field, z.object({ name: field }).transform((t) => t.name)])).nullish(),
});
const post = z.object({
  id: positive,
  post_number: positive,
  username: field.nullish(),
  created_at: field.nullish(),
  cooked: z.string().nullish(),
  deleted_at: field.nullish(),
  hidden: z.boolean().nullish(),
});
const postStream = z.object({ posts: z.array(post) });
const topic = topicRow.extend({ post_stream: postStream.extend({ stream: z.array(positive) }) });
const feed = z.object({
  topic_list: z.object({ topics: z.array(topicRow), more_topics_url: z.string().nullish() }),
});
const search = z.object({
  topics: z.array(topicRow),
  posts: z.array(z.object({ topic_id: positive, blurb: z.string().nullish() })).optional(),
  grouped_search_result: z.object({ more_full_page_results: z.boolean().nullish() }).nullish(),
});

function topics(
  items: z.infer<typeof topicRow>[],
  nextPage: number | null,
  blurbs?: Map<number, string>,
) {
  const summaries = items
    .filter((t) => t.archetype !== 'private_message')
    .map((t) => ({
      id: t.id,
      title: t.title,
      category: t.category_id,
      tags: t.tags,
      posts: t.posts_count,
      updatedAt: t.last_posted_at,
      excerpt: blurbs?.get(t.id),
      url: `${origin}/t/topic/${t.id}`,
    }));
  return rows(
    { items: summaries, nextPage },
    (t) =>
      `${t.id}  ${t.title}${t.posts != null ? `（${t.posts} 楼）` : ''}${t.excerpt ? `\n${t.excerpt}` : ''}`,
  );
}

export const shuiyuanQueries = [
  query(
    'shuiyuan categories',
    'list_shuiyuan_categories',
    '水源 · 分类',
    '列出有权访问的水源社区分类和编号。',
    z.strictObject({}),
    async (_, signal) =>
      withCredential('shuiyuan', async (auth) => {
        const items = await categories(auth, signal);
        return rows({ items }, (c) => `${c.id}  ${c.name}`);
      }),
  ),
  query(
    'shuiyuan topics',
    'list_shuiyuan_topics',
    '水源 · 最新主题',
    '查看水源社区最新主题，可按分类编号筛选。',
    z.strictObject({ category: positive.optional(), page }),
    async ({ category, page = 1 }, signal) =>
      withCredential('shuiyuan', async (auth) => {
        let path = '/latest.json';
        if (category) {
          const match = (await categories(auth, signal)).find((c) => c.id === category);
          if (!match?.slug || /^\.{1,2}$/.test(match.slug)) throw new Failure('not_found');
          path = `/c/${encodeURIComponent(match.slug)}/${category}.json`;
        }
        const { topic_list } = parseResponse(
          feed,
          await request(auth, `${path}?page=${page - 1}`, signal),
        );
        return topics(topic_list.topics, topic_list.more_topics_url ? page + 1 : null);
      }),
  ),
  query(
    'shuiyuan search',
    'search_shuiyuan_topics',
    '水源 · 搜索',
    '搜索水源社区的主题和相关摘要。用结果 id 读取楼层。',
    z.strictObject({ query: keyword, page }),
    async ({ query, page = 1 }, signal) =>
      withCredential('shuiyuan', async (auth) => {
        const params = new URLSearchParams({ q: query, page: String(page) });
        const data = parseResponse(search, await request(auth, `/search.json?${params}`, signal));
        const blurbs = new Map<number, string>();
        for (const item of data.posts ?? [])
          if (item.blurb && !blurbs.has(item.topic_id))
            blurbs.set(item.topic_id, plainText(item.blurb, 400));
        return topics(
          data.topics,
          data.grouped_search_result?.more_full_page_results ? page + 1 : null,
          blurbs,
        );
      }),
  ),
  query(
    'shuiyuan topic',
    'read_shuiyuan_topic',
    '水源 · 阅读主题',
    '按主题编号分页读取正文和回复，默认每页 10 楼。只查看社区主题。',
    z.strictObject({ topic: positive, page, limit: limit.unwrap().max(20).optional() }),
    async ({ topic: id, page = 1, limit = 10 }, signal) =>
      withCredential('shuiyuan', async (auth) => {
        const data = parseResponse(topic, await request(auth, `/t/${id}.json`, signal));
        if (data.id !== id || data.archetype === 'private_message') throw new Failure('denied');
        const { stream, posts } = data.post_stream;
        const ids = stream.slice((page - 1) * limit, page * limit);
        const byId = new Map(posts.map((p) => [p.id, p]));
        const missing = ids.filter((pid) => !byId.has(pid));
        if (missing.length) {
          const params = new URLSearchParams();
          for (const pid of missing) params.append('post_ids[]', String(pid));
          const more = parseResponse(
            z.object({ post_stream: postStream }),
            await request(auth, `/t/${id}/posts.json?${params}`, signal),
          );
          for (const p of more.post_stream.posts) byId.set(p.id, p);
        }
        const items = ids.flatMap((pid) => {
          const p = byId.get(pid);
          return !p || p.deleted_at || p.hidden
            ? []
            : [
                {
                  number: p.post_number,
                  author: p.username,
                  createdAt: p.created_at,
                  text: plainText(p.cooked ?? '', 4000),
                },
              ];
        });
        const result = {
          title: data.title,
          url: `${origin}/t/topic/${id}`,
          items,
          nextPage: stream.length > page * limit ? page + 1 : null,
        };
        const { text } = rows(result, (p) => `#${p.number}  ${p.author ?? ''}\n${p.text}`);
        return { data: result, text: `${result.title}\n${result.url}\n${text}` };
      }),
  ),
];
