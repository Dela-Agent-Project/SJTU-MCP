import { stripVTControlCharacters } from 'node:util';
import { type DefaultTreeAdapterTypes, parseFragment } from 'parse5';
import { z } from 'zod';
import { Failure, readBody } from '../core/common.js';

export const keyword = z
  .string()
  .trim()
  .min(1)
  .max(200)
  .regex(/^[^\p{Cc}]+$/u);
export const positive = z.int().positive();
export const page = positive.max(10000).optional().describe('从 1 开始的页码');
export const limit = positive.max(50).optional().describe('每页条数，最多 50');

const dateTime = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  dateStyle: 'medium',
  timeStyle: 'short',
  hour12: false,
});
export function localTime(value?: string | null) {
  if (!value) return '';
  const stamp = Date.parse(value);
  return Number.isFinite(stamp) ? dateTime.format(stamp) : value;
}

export function clean(value: string, max = 500) {
  const text = stripVTControlCharacters(value)
    .replace(/\r\n?/g, '\n')
    .replace(/[^\S\n]+/gu, ' ')
    .replace(/(?!\n)[\p{Cc}\p{Bidi_Control}]/gu, '')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
  return text.length > max ? `${text.slice(0, max)}…` : text;
}

export const field = z.string().transform((s) => clean(s).replaceAll('\n', ' '));

export function plainText(html: string, max = 2000) {
  // 只提取文本，不加载图片、链接或脚本。迭代遍历以支持嵌套很深的邮件。
  const parts: string[] = [];
  const stack: (DefaultTreeAdapterTypes.ChildNode | string)[] =
    parseFragment(html).childNodes.reverse();
  while (stack.length) {
    const node = stack.pop();
    if (typeof node === 'string') parts.push(node);
    else if (node && 'value' in node) parts.push(node.value);
    else if (node && 'tagName' in node) {
      if (
        /^(script|style|iframe|head|title|svg|template|noscript)$/i.test(node.tagName) ||
        node.attrs.some(({ name }) => name === 'hidden')
      )
        continue;
      if (/^(p|div|tr|li|h[1-6]|blockquote|pre|hr|br)$/i.test(node.tagName)) {
        parts.push('\n');
        stack.push('\n');
      } else if (/^(td|th)$/i.test(node.tagName)) stack.push(' ');
      for (let i = node.childNodes.length - 1; i >= 0; --i) {
        const child = node.childNodes[i];
        if (child) stack.push(child);
      }
    }
  }
  return clean(parts.join(''), max);
}

export function parseResponse<T>(schema: z.ZodType<T>, data: unknown): T {
  const result = schema.safeParse(data);
  if (!result.success) throw new Failure('response');
  return result.data;
}

export async function getJson(url: URL, headers: Record<string, string>, signal?: AbortSignal) {
  try {
    const timeout = AbortSignal.timeout(20000);
    const res = await fetch(url, {
      headers: { Accept: 'application/json', ...headers },
      redirect: 'manual',
      signal: signal ? AbortSignal.any([timeout, signal]) : timeout,
    });
    if (!res.ok) {
      await res.body?.cancel();
      if (res.status === 401) throw new Failure('expired');
      if (res.status === 403) throw new Failure('denied');
      if (res.status === 404) throw new Failure('not_found');
      if (res.status === 429) throw new Failure('rate_limit');
      throw new Failure('network');
    }
    const body = await readBody(res, 8 * 1024 * 1024, 'response');
    try {
      const data: unknown = JSON.parse(body);
      return { data, link: res.headers.get('link') };
    } catch {
      throw new Failure('response');
    }
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure(signal?.aborted ? 'interrupted' : 'network');
  }
}

// 一条定义供终端和 MCP 使用。远端数据与入口参数分别校验。
export function query<S extends z.ZodObject>(
  command: string,
  name: string,
  title: string,
  description: string,
  inputSchema: S,
  execute: (
    args: z.infer<S>,
    signal?: AbortSignal,
  ) => Promise<{ data: Record<string, unknown>; text: string }>,
) {
  return {
    command,
    name,
    title,
    description,
    inputSchema,
    async run(input: unknown, signal?: AbortSignal) {
      const parsed = inputSchema.safeParse(input);
      if (!parsed.success) throw new Failure('usage');
      if (signal?.aborted) throw new Failure('interrupted');
      const result = await execute(parsed.data, signal);
      if (signal?.aborted) throw new Failure('interrupted');
      return result;
    },
  };
}

export function rows<T>(
  data: { items: T[]; nextPage?: number | null },
  render: (row: T) => string,
) {
  const body = data.items.map(render).join('\n') || '没有匹配的记录。';
  return { data, text: data.nextPage ? `${body}\n下一页  --page ${data.nextPage}` : body };
}
