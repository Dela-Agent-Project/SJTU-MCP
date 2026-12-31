import { randomUUID } from 'node:crypto';
import {
  existsSync,
  linkSync,
  lstatSync,
  mkdirSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import { homedir } from 'node:os';
import { dirname, isAbsolute, join } from 'node:path';
import { isDeepStrictEqual } from 'node:util';
import { applyEdits, getNodeValue, modify, type ParseError, parseTree } from 'jsonc-parser';
import { lockSync } from 'proper-lockfile';
import { parse as parseToml } from 'smol-toml';
import { isSeq, parseDocument } from 'yaml';
import { serverCommand } from '../core/common.js';

// 浏览列表只检测配置目录是否存在，确认导入后才读取选中项。
export function agentTargets(home = homedir(), env: NodeJS.ProcessEnv = process.env) {
  const dir = (path: string | undefined, fallback: string) =>
    path && isAbsolute(path) ? path : join(home, fallback);
  const opencode = dir(env.OPENCODE_CONFIG_DIR, '.config/opencode');
  const openFile = join(opencode, 'opencode.jsonc');
  const claude = dir(env.CLAUDE_CONFIG_DIR, '.claude');
  const workbuddy = dir(env.WORKBUDDY_CONFIG_DIR, '.workbuddy');
  const qoder = dir(env.QODER_CONFIG_DIR, '.qoder');
  const qoderCN = dir(env.QODERCN_CONFIG_DIR, '.qoder-cn');
  const china = existsSync(qoderCN);
  const targets = [
    { name: 'Codex', file: join(dir(env.CODEX_HOME, '.codex'), 'config.toml') },
    { name: 'Claude Code', file: join(env.CLAUDE_CONFIG_DIR ? claude : home, '.claude.json') },
    {
      name: 'MiniMax Code',
      file: join(dir(env.MINIMAX_DATA_DIR || env.MAVIS_DATA_DIR, '.minimax'), 'mcp.json'),
    },
    { name: 'Dela', file: join(home, '.dela', 'mcp.json') },
    { name: 'DeepSeek Harness', file: join(dir(env.DSH_HOME, '.dsh'), 'cordis.patch.yml') },
    {
      name: 'ZCode',
      file: join(home, '.zcode', 'cli', 'config.json'),
      shared: join(home, '.agents', 'mcp.json'),
    },
    {
      name: 'WorkBuddy',
      file: join(workbuddy, existsSync(join(workbuddy, '.mcp.json')) ? '.mcp.json' : 'mcp.json'),
    },
    { name: 'Qoder', file: join(china && !existsSync(qoder) ? qoderCN : qoder, 'settings.json') },
    ...(china && existsSync(qoder)
      ? [{ name: 'Qoder CN' as const, file: join(qoderCN, 'settings.json') }]
      : []),
    { name: 'OpenCode', file: existsSync(openFile) ? openFile : join(opencode, 'opencode.json') },
    { name: 'Gemini CLI', file: join(home, '.gemini', 'settings.json') },
    { name: 'Cursor', file: join(home, '.cursor', 'mcp.json') },
    {
      name: 'GitHub Copilot CLI',
      file: join(dir(env.COPILOT_HOME, '.copilot'), 'mcp-config.json'),
    },
  ] as const;
  return targets
    .map((target) => ({
      ...target,
      detected:
        existsSync(target.file) ||
        existsSync(target.name === 'Claude Code' ? claude : dirname(target.file)) ||
        (target.name === 'ZCode' && existsSync(join(home, '.zcode'))),
    }))
    .sort((a, b) => Number(b.detected) - Number(a.detected));
}

export type Target = ReturnType<typeof agentTargets>[number];

function serverFor(target: Target) {
  const { command, args } = serverCommand;
  if (target.name === 'OpenCode') return { type: 'local', command: [command, ...args] };
  if (target.name === 'GitHub Copilot CLI')
    return { type: 'local', ...serverCommand, tools: ['*'] };
  if (target.name === 'Claude Code') return { type: 'stdio', ...serverCommand };
  return serverCommand;
}

function object(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function readConfig(text: string, keys: string[]) {
  if (keys[0] === 'mcp_servers') return parseToml(text);
  const errors: ParseError[] = [];
  const tree = parseTree(text, errors, { allowTrailingComma: true });
  if (tree?.type !== 'object' || errors.length) throw new Error();
  let node = tree;
  for (const key of keys) {
    const sections = node.children?.filter((entry) => entry.children?.[0]?.value === key);
    if (!sections?.length) break;
    const section = sections[0]?.children?.[1];
    if (sections.length > 1 || section?.type !== 'object') throw new Error();
    node = section;
  }
  return getNodeValue(tree) as Record<string, unknown>;
}

// DSH 的用户级配置是插件补丁列表。只追加独立的一行插件，不替换其他插件的 config。
function editHarness(original: string | undefined) {
  const config = { serverName: 'sjtu', transport: 'stdio', ...serverCommand };
  const plugin = { id: 'mcp-sjtu', name: '@deepseek-ai/dsh-mcp-client', config };
  const text = original ?? '';
  const doc = parseDocument(text.replace(/^\s*#.*$/gm, '').trim() ? text : `${text}\n[]`);
  if (doc.errors.length || doc.warnings.length || !isSeq(doc.contents)) throw new Error();
  const before: unknown[] = doc.toJS();
  for (const row of before) {
    if (!object(row)) throw new Error();
    for (const entry of [row, ...(Array.isArray(row.insert) ? row.insert : [])]) {
      if (!object(entry)) throw new Error();
      if (entry.id === 'mcp-sjtu' || (object(entry.config) && entry.config.serverName === 'sjtu')) {
        return {
          result:
            entry.name === plugin.name && isDeepStrictEqual(entry.config, config)
              ? '已存在'
              : '同名，已保留',
        };
      }
    }
  }
  doc.contents.flow = false;
  const patch = { insert: [plugin] };
  doc.add(patch);
  const next = doc.toString({ lineWidth: 0 });
  const after = parseDocument(next);
  if (after.errors.length || !isDeepStrictEqual(after.toJS(), [...before, patch]))
    throw new Error();
  return { result: '已导入', next };
}

function editConfig(target: Target, original: string | undefined) {
  if (target.name === 'DeepSeek Harness') return editHarness(original);
  const toml = target.name === 'Codex';
  const keys = toml
    ? ['mcp_servers']
    : target.name === 'OpenCode'
      ? ['mcp']
      : target.name === 'ZCode'
        ? ['mcp', 'servers']
        : ['mcpServers'];
  const server = serverFor(target);
  const text = original ?? (toml ? '' : '{}\n');
  const root = readConfig(text, keys);
  let servers: Record<string, unknown> = root;
  for (const key of keys) {
    const section = Object.hasOwn(servers, key) ? servers[key] : {};
    if (!object(section)) throw new Error();
    servers = section;
  }
  // ZCode 一旦有原生条目，就会忽略同一级 .agents 中的所有服务。
  if (target.name === 'ZCode' && !Object.keys(servers).length && existsSync(target.shared)) {
    if (!lstatSync(target.shared).isFile()) return { result: '请先检查 .agents/mcp.json' };
    const shared = readConfig(readFileSync(target.shared, 'utf8'), ['mcpServers']).mcpServers;
    if (object(shared) && Object.keys(shared).length)
      return { result: '请先把 .agents 的服务导入 ZCode' };
  }
  if (Object.hasOwn(servers, 'sjtu')) {
    const existing = servers.sjtu;
    const same =
      object(existing) &&
      isDeepStrictEqual(existing.command, server.command) &&
      isDeepStrictEqual(existing.args, 'args' in server ? server.args : undefined);
    return { result: same ? '已存在' : '同名，已保留' };
  }
  const eol = text.includes('\r\n') ? '\r\n' : '\n';
  let next: string;
  if (toml) {
    // 追加独立表，保留原有注释、顺序和所有用户设置。
    next =
      (text ? text + eol : '') +
      [
        '[mcp_servers.sjtu]',
        `command = ${JSON.stringify(serverCommand.command)}`,
        `args = ${JSON.stringify(serverCommand.args)}`,
        '',
      ].join(eol);
  } else {
    const indent = text.match(/\n([ \t]+)"/)?.[1];
    next = applyEdits(
      text,
      modify(text, [...keys, 'sjtu'], server, {
        formattingOptions: {
          insertSpaces: !indent?.includes('\t'),
          tabSize: indent?.length || 2,
          eol,
        },
      }),
    );
  }
  // 再解析一遍，确认新增 sjtu 之外的配置语义未变。
  const after = readConfig(next, keys);
  let updated: Record<string, unknown> = after;
  let previous: Record<string, unknown> = root;
  for (const key of keys) {
    const block = updated[key];
    if (!object(block)) throw new Error();
    if (!Object.hasOwn(previous, key)) delete updated[key];
    previous = (previous[key] ?? {}) as Record<string, unknown>;
    updated = block;
  }
  if (!object(updated.sjtu) || !isDeepStrictEqual({ ...updated.sjtu }, server)) throw new Error();
  delete updated.sjtu;
  if (!isDeepStrictEqual(after, root)) throw new Error();
  return { result: '已导入', next };
}

export function importServer(target: Target) {
  const { file } = target;
  try {
    const parent = dirname(file);
    mkdirSync(parent, { recursive: true, mode: 0o700 });
    if (!lstatSync(parent).isDirectory()) return '目录为链接，已跳过';
    const unlock = lockSync(file, { realpath: false });
    try {
      const stat = lstatSync(file, { throwIfNoEntry: false });
      if (stat && (!stat.isFile() || stat.nlink !== 1)) return '非普通文件，已跳过';
      const original = stat ? readFileSync(file) : undefined;
      let edit: ReturnType<typeof editConfig>;
      try {
        const text =
          original && new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(original);
        edit = editConfig(target, text);
      } catch {
        return '格式不兼容，已跳过';
      }
      if (edit.next === undefined) return edit.result;
      const temp = `${file}.${randomUUID()}.tmp`;
      try {
        writeFileSync(temp, edit.next, { flag: 'wx', mode: 0o600 });
        if (original) {
          if (!readFileSync(file).equals(original)) return '文件已变动，请重试';
          renameSync(temp, file);
        } else linkSync(temp, file);
      } finally {
        rmSync(temp, { force: true });
      }
      return edit.result;
    } finally {
      unlock();
    }
  } catch {
    return '未写入，请检查权限或占用';
  }
}
