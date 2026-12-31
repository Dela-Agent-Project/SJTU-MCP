import { homedir } from 'node:os';
import { emitKeypressEvents, type Key } from 'node:readline';
import stringWidth from 'string-width';
import { checkService, loginService } from './accounts.js';
import { agentTargets, importServer, type Target } from './agents.js';
import { run, type Service, safeFailure, serviceIds, services, version } from './common.js';
import { type Guide, guideChoices, instructions } from './guide.js';
import { shuiyuanAuthorization } from './shuiyuan.js';

const logo = [
  ['▄█████      ██  ██████  ██  ██', '      ', '██▄ ▄██  ▄█████  █████▄'],
  ['██          ██    ██    ██  ██', '      ', '███████  ██      ██  ██'],
  ['▀████▄      ██    ██    ██  ██', ' ▀▀▀▀ ', '██ ▀ ██  ██      █████▀'],
  ['    ██  ██  ██    ██    ██  ██', '      ', '██   ██  ██      ██'],
  ['█████▀  ▀████▀    ██    ▀████▀', '      ', '██   ██  ▀█████  ██'],
] as const;

const examples = {
  teaching: [
    ['今日课表', 'timetable --today'],
    ['明日', 'timetable --tomorrow'],
    ['本周', 'timetable --week current'],
    ['下周', 'timetable --week next'],
  ],
  canvas: [
    ['课程', 'canvas courses'],
    ['作业', 'canvas assignments --course 123'],
    ['公告', 'canvas announcements --course 123'],
    ['文件', 'canvas files --course 123'],
  ],
  jcourse: [
    ['课程', 'jcourse courses --query 数学'],
    ['详情', 'jcourse course --course 123'],
    ['点评', 'jcourse reviews --course 123'],
    ['教师', 'jcourse teachers --query 张'],
  ],
  shuiyuan: [
    ['分类', 'shuiyuan categories'],
    ['主题', 'shuiyuan topics'],
    ['搜索', 'shuiyuan search --query 图书馆'],
    ['楼层', 'shuiyuan topic --topic 123'],
  ],
  mail: [
    ['文件夹', 'mail folders'],
    ['未读', 'mail search --unread'],
    ['正文', 'mail read --id 123-0123456789abcdef'],
    ['附件', 'mail download --id 123-0123456789abcdef --part 2'],
  ],
} as const;

const guidance = {
  teaching: '在浏览器中使用 jAccount 登录',
  canvas: '使用 Canvas 设置中的个人访问令牌登录',
  jcourse: '使用选课社区的个人 API Key 登录',
  shuiyuan: '取得社区书面许可后，使用水源的只读授权登录',
  mail: '使用交大邮箱地址和邮箱密码登录',
};

type Status = Awaited<ReturnType<typeof checkService>>;
const entries = [...serviceIds, 'agents', 'refresh', 'quit'] as const;
const actions = ['login', 'commands', 'back'] as const;
type Picker = {
  targets: Target[];
  checked: Set<Target>;
  cursor: number;
  results?: Map<Target, string>;
};

function openPicker(): Picker {
  return { targets: agentTargets(), checked: new Set(), cursor: 0 };
}

function pickerItems(picker: Picker) {
  if (picker.results) return [...picker.checked, 'back'] as const;
  return [
    ...picker.targets,
    ...(picker.targets.some((t) => t.detected) ? ['detected' as const] : []),
    'confirm',
    'back',
  ] as const;
}

type View = {
  selected: (typeof entries)[number];
  action?: (typeof actions)[number] | 'examples';
  guide?: Guide;
  direct?: boolean;
  picker?: Picker;
  states: Map<Service, Status>;
  notice: string;
};

const badges = {
  checking: ['◌ 检查中', 36, 81],
  signed_out: ['○ 未登录', 90, 245],
  connected: ['● 已连接', 32, 42],
  expired: ['! 需重登', 33, 214],
  unavailable: ['× 未验证', 31, 203],
} as const;

function fit(text: string, width: number) {
  if (stringWidth(text) <= width) return text;
  let result = '';
  for (const c of text) {
    if (stringWidth(result + c) >= width) break;
    result += c;
  }
  return `${result}…`;
}

function wrap(text: string, width: number) {
  const result: string[] = [];
  let line = '';
  for (const part of text.match(/[a-zA-Z0-9._@:/-]+|./gu) ?? []) {
    if (line && stringWidth(line + part) > width) {
      result.push(line);
      line = '';
    }
    for (const char of part) {
      if (stringWidth(line + char) > width) {
        result.push(line);
        line = '';
      }
      line += char;
    }
  }
  if (line) result.push(line);
  return result;
}

function selectedService(view: View) {
  return serviceIds.find((id) => id === view.selected);
}

function move<T>(items: readonly T[], item: T, delta: number) {
  return items[(items.indexOf(item) + delta + items.length) % items.length] ?? item;
}

function tooSmall(columns: number, rows: number) {
  return columns < 26 || rows < 8;
}

// 布局按终端列宽计算。中文通常占两列，颜色控制符不占列。
export function renderHome(view: View, columns: number, rows: number, depth: number) {
  if (tooSmall(columns, rows)) {
    if (view.guide?.stage === 'input') return fit('请放大窗口，Esc 取消', columns - 1);
    const exit = fit('❯ 退出程序  Enter', columns - 1);
    return rows > 1 ? `${fit('请放大窗口', columns - 1)}\n${exit}` : exit;
  }
  const { selected, states, action, notice, picker, guide } = view;
  const service = selectedService(view);
  const status = service && states.get(service);
  const width = Math.min(76, columns - (columns < 50 ? 2 : 6));
  const indent = ' '.repeat(Math.floor((columns - width) / 2));
  const color = (text: string, basic: number, rich: number, bold = false) =>
    depth < 4
      ? text
      : `\x1b[${bold ? '1;' : ''}${depth >= 8 ? `38;5;${rich}` : basic}m${text}\x1b[0m`;
  const accent = (text: string) => color(text, 36, 81, true);
  const muted = (text: string) => color(text, 90, 245);
  const warm = (text: string) => color(text, 33, 215);
  const pad = (text: string, size: number) =>
    text + ' '.repeat(Math.max(0, size - stringWidth(text)));
  const split = (left: string, right: string) => pad(left, width - stringWidth(right)) + right;
  const badge = (id: Service) => {
    const [label, basic, rich] = badges[states.get(id)?.state ?? 'checking'];
    return color(label, basic, rich);
  };
  const lines: string[] = [];
  const large = width >= 59 && rows >= (picker ? 26 : 20);
  if (large) {
    const offset = ' '.repeat(Math.floor((width - 59) / 2));
    for (const [i, [sjtu, dash, mcp]] of logo.entries()) {
      lines.push(offset + color(sjtu, 31, 203 + i * 6) + muted(dash) + color(mcp, 36, 87 - i * 6));
    }
    lines.push('');
  }

  const connected = [...states.values()].filter((s) => s.state === 'connected').length;
  const count = `${connected}/${serviceIds.length} 已连接`;
  const rule = muted('─'.repeat(width));
  const available = rows - lines.length;
  const choose = (active: boolean, text: string) => (active ? accent(`❯ ${text}`) : `  ${text}`);
  const shortcuts = `${accent('↑↓')} 选择   ${accent('Enter')} 确认`;
  const compact = available < 12;
  const frame = () => {
    // 主页与向导的页眉保持在同一行，不随按钮数量上下跳动。
    const top = Math.max(0, Math.floor((rows - Math.max(lines.length, large ? 22 : 16)) / 2));
    return '\n'.repeat(top) + lines.map((line) => (line ? indent + line : '')).join('\n');
  };
  if (guide && service) {
    const { stage, message, cursor, filled } = guide;
    const info = instructions[service];
    const done = stage === 'done';
    const failed = stage === 'error';
    const input = stage === 'input';
    const current = done || stage === 'checking' ? 2 : (guide.step ?? 0);
    const success = (text: string) => color(text, 32, 42, true);
    const progress = done
      ? success('✓ 已连接')
      : failed
        ? warm('未连接')
        : accent(`第 ${current + 1}/3 步`);
    const title = `连接${service === 'canvas' ? ' ' : ''}${services[service]}`;
    lines.push(split(accent(fit(title, width - stringWidth(progress) - 1)), progress));
    if (available >= 11) lines.push(rule);
    const choices = guideChoices(service, guide, !!view.direct);
    const footer: string[] = [];
    if (input) {
      const key = current === 0 ? '下一步' : '验证';
      const label = message ?? '';
      const state = filled
        ? success('● 已输入')
        : muted(service === 'mail' ? '▏等待输入' : '▏在此粘贴');
      footer.push(split(accent(fit(label, width - stringWidth(state) - 1)), state));
      footer.push(
        width >= 39
          ? muted(`输入不显示   Enter ${key}   Esc 取消登录`)
          : muted(`Enter ${key}  Esc 取消`),
      );
    } else if (done) {
      footer.push(success(`✓ ${services[service]} 已连接`));
      if (width >= 42) footer.push(muted(fit(`试试看   ${run} ${examples[service][0][1]}`, width)));
    } else if (failed) {
      for (const line of wrap(message ?? '连接未完成，请重试', width).slice(
        0,
        available >= 12 ? 3 : 2,
      ))
        footer.push(warm(line));
    } else if (stage !== 'start') {
      const status = message ?? (stage === 'checking' ? '正在验证，请稍候…' : '正在准备登录…');
      for (const line of wrap(status, width).slice(0, 3)) footer.push(accent(line));
    }
    for (const [i, label] of choices.entries()) {
      const button = choose(cursor === i, fit(label, width - 2));
      footer.push(
        i === 0 && width >= 55 ? split(button, done ? muted('Enter 确认') : shortcuts) : button,
      );
    }
    const space =
      rows - lines.length - 1 - (available >= 14 ? Math.max(footer.length, 3) : footer.length);
    const titles: string[] = [];
    const details: string[][] = [];
    for (const [i, [name, ...help]] of info.steps.entries()) {
      const checked = done || i < current;
      const label = fit(name, width - 4);
      const text = checked
        ? success(` ✓  ${label}`)
        : i === current
          ? accent(` ${i + 1}  ${label}`)
          : ` ${i + 1}  ${label}`;
      titles.push(
        i === 0 && 'url' in info && stringWidth(text) + stringWidth(info.url) + 2 <= width
          ? split(text, muted(info.url))
          : text,
      );
      details.push(
        help
          .flatMap((line) => wrap(line, width - 4))
          .map((line) => muted(i === 2 ? '    ' : ' │  ') + (i === current ? line : muted(line))),
      );
    }
    const body: string[] = [];
    const show = new Set<number>();
    let left = space - titles.length;
    for (const i of [current, 1, 0, 2]) {
      const length = details[i]?.length ?? 0;
      if (!show.has(i) && length <= left) {
        show.add(i);
        left -= length;
      }
    }
    for (const [i, title] of titles.entries()) {
      if (i && left >= 2) body.push(muted(' │'));
      body.push(title);
      if (show.has(i)) body.push(...(details[i] ?? []));
    }
    if (space > 1 && !show.has(current) && !done && !failed) {
      lines.push(titles[current] ?? '', ...(details[current] ?? []).slice(0, space - 1));
    } else if (space >= 3) lines.push(...body);
    else if (space > 0) lines.push(titles[current] ?? '');
    while (lines.length < rows - Math.max(footer.length, 3) - 1 && lines.length < (large ? 17 : 11))
      lines.push('');
    lines.push(available >= 11 ? rule : '', ...footer);
    return frame();
  }
  if (picker) {
    const { targets, checked, cursor, results } = picker;
    const items = pickerItems(picker);
    const focus = items[cursor];
    const working = results && results.size < checked.size;
    const enableWorkBuddy =
      results &&
      [...results].some(
        ([target, result]) =>
          target.name === 'WorkBuddy' && (result === '已导入' || result === '已存在'),
      );
    const heading = results ? (working ? '正在导入' : '导入结果') : '导入到 Agent';
    const total = results
      ? `${results.size}/${checked.size}`
      : `已选 ${checked.size}/${targets.length}`;
    lines.push(split(accent(heading), warm(total)));
    if (available >= 12)
      lines.push(
        muted(
          fit(
            results
              ? enableWorkBuddy
                ? '请重启 Agent，并在 WorkBuddy 的 MCP 设置中启用 sjtu'
                : '请重启已导入的 Agent，再检查 MCP 列表'
              : '↑↓ 移动   空格或回车勾选   → 前往确认',
            width,
          ),
        ),
      );
    if (available >= 10) lines.push(rule);
    const capacity = rows - lines.length - 2;
    const start = Math.max(0, Math.min(items.length - capacity, cursor - Math.floor(capacity / 2)));
    const detected = targets.filter((t) => t.detected);
    const all = detected.every((t) => checked.has(t));
    for (const [index, item] of items.entries()) {
      if (index < start || index >= start + capacity) continue;
      const active = cursor === index;
      if (typeof item === 'string') {
        const text =
          item === 'back'
            ? '返回主页'
            : item === 'confirm'
              ? `确认导入（${checked.size}）`
              : all
                ? '取消全选已检测项'
                : '全选已检测的 Agent';
        lines.push(choose(active, text));
      } else {
        const result = results?.get(item);
        const ok = result === '已导入' || result === '已存在';
        const checkedMark = checked.has(item) ? color('◼', 32, 42) : muted('◻');
        const marker = results
          ? result
            ? ok
              ? color('✓', 32, 42)
              : warm('!')
            : '…'
          : checkedMark;
        const name = `${active ? accent('❯ ') : '  '}${marker} ${active ? accent(item.name) : item.name}`;
        const status =
          ok && item.name === 'WorkBuddy'
            ? `${result} · 需启用`
            : results
              ? (result ?? '等待写入')
              : item.detected
                ? '已检测'
                : '未检测';
        const label = results && ok ? color(status, 32, 42) : muted(status);
        lines.push(
          stringWidth(name) + stringWidth(status) + 1 <= width ? split(name, label) : name,
        );
      }
    }
    if (available >= 10) lines.push(rule);
    else lines.push('');
    let description = '返回服务列表';
    if (typeof focus === 'object') {
      const path = focus.file.replace(homedir(), '~').replaceAll(/[\p{Cc}\p{Bidi_Control}]/gu, '');
      description =
        enableWorkBuddy && focus.name === 'WorkBuddy'
          ? '请在 WorkBuddy 的 MCP 设置中启用 sjtu'
          : (results?.get(focus) ?? path);
    } else if (focus === 'confirm') {
      description = checked.size ? '仅勾选的 Agent 将能使用当前校园账号' : '请先勾选至少一个 Agent';
    } else if (focus === 'detected') description = '按配置目录判断，可手动选择其他 Agent';
    else if (results)
      description = enableWorkBuddy
        ? '需在 WorkBuddy 中启用 sjtu'
        : '同名配置保留不变，重启 Agent 后生效';
    lines.push(
      focus === 'confirm' ? warm(fit(description, width)) : muted(fit(description, width)),
    );
    return frame();
  }
  let hint = '';
  if (service && action === 'examples') {
    const title = accent(services[service]) + (width >= 42 ? muted('  /  命令示例') : '');
    lines.push(split(title, badge(service)));
    if (!compact) lines.push(rule);
    const commands = examples[service];
    const names = width >= 60;
    const room = width - (names ? 11 : 0);
    const full = commands.every(([, cmd]) => stringWidth(`${run} ${cmd}`) <= room);
    lines.push(muted(fit(full ? '在终端中运行' : `以下命令接在 ${run} 后`, width)));
    for (const [label, command] of commands) {
      const prefix = names ? pad(label, 11) : '';
      lines.push(prefix + accent(fit(full ? `${run} ${command}` : command, room)));
    }
    if (!compact) lines.push(rule);
    lines.push(split(choose(true, '返回服务菜单'), muted('Enter')));
    hint =
      service === 'teaching'
        ? '按上海时间查询，日期和周次任选一种'
        : '使用时请将示例编号换成查询结果中的编号';
  } else {
    const title =
      accent(large ? '校园服务' : 'SJTU-MCP') + (width >= 40 ? muted(`  v${version}`) : '');
    const header = width >= 61 ? pad(title, 25) + shortcuts : title;
    if (available > 8 || action)
      lines.push(split(header, connected ? color(count, 32, 42, true) : muted(count)));
    if (!compact) lines.push(rule);
    for (const id of serviceIds) {
      const active = selected === id;
      if (action && compact && !active) continue;
      const label = width < 27 && id === 'teaching' ? '教务网' : services[id];
      const name = active && action ? accent(`▾ ${label}`) : choose(active, label);
      const features = examples[id].map(([label]) => label).join(' · ');
      let left = width >= 62 ? pad(name, 20) + (active ? features : muted(features)) : name;
      if (active && !action && width >= 39) {
        left = pad(width >= 72 ? left : name, width - 21) + warm('登录与命令');
      }
      lines.push(split(left, badge(id)));
      if (!active || !action) continue;
      const login = status?.state === 'signed_out' ? '登录' : '重新登录';
      const options = {
        login: status ? `${login} ${label}` : '正在检查登录状态…',
        commands: '查看命令示例',
        back: '返回服务列表',
      };
      for (const item of actions) {
        const branch = muted(item === 'back' ? '  ╰ ' : '  │ ');
        lines.push(branch + choose(action === item, fit(options[item], width - 6)));
      }
    }
    if (!compact) lines.push(rule);
    if (!action) {
      const pending = states.size < serviceIds.length;
      lines.push(choose(selected === 'agents', '导入到 Agent'));
      lines.push(choose(selected === 'refresh', pending ? '正在刷新全部状态…' : '刷新全部状态'));
      lines.push(choose(selected === 'quit', '退出程序'));
    }
    if (selected === 'agents') hint = '选择 Codex、Claude Code 等客户端，导入本地 MCP 服务';
    else if (selected === 'quit') hint = '关闭主页，保留已登录的账号';
    else if (selected === 'refresh') hint = '重新检查所有服务的登录状态';
    else if (action === 'commands') hint = '只显示命令用法，不会发起查询';
    else if (action === 'back') hint = '返回总览，继续选择其他服务';
    else if (action === 'login') hint = guidance[selected];
    else if (status?.state === 'unavailable') hint = status.message;
    else if (width < 39) hint = '按 Enter 查看登录与命令';
    else if (status?.state === 'connected') hint = `$ ${run} ${examples[selected][0][1]}`;
    else hint = guidance[selected];
  }

  if (lines.length < rows && (notice || hint)) {
    if (rows - lines.length >= 3 && !action) lines.push('');
    lines.push(notice ? warm(fit(notice, width)) : muted(fit(hint, width)));
  }
  if (width < 61 && lines.length < rows && action !== 'examples') lines.push(shortcuts);
  return frame();
}

export async function home(
  options: { install?: boolean; login?: Service; browser?: 'chrome' | 'edge' } = {},
) {
  const { stdin, stdout } = process;
  let { install } = options;
  const view: View = { selected: options.login ?? 'teaching', states: new Map(), notice: '' };
  if (options.login) {
    view.guide = { stage: 'start', cursor: 0 };
    view.direct = true;
  }
  if (install) {
    view.selected = 'agents';
    view.picker = openPicker();
  }
  const plain = process.env.TERM === 'dumb';
  const depth = plain || process.env.NO_COLOR ? 1 : stdout.getColorDepth();
  const cancel = new AbortController();
  const raw = stdin.isRaw;
  let active = false;
  let queued = false;

  function draw() {
    if (!active) return;
    const frame = renderHome(view, stdout.columns || 80, stdout.rows || 24, depth);
    stdout.write(plain ? `${frame}\n` : `\x1b[H${frame.replaceAll('\n', '\x1b[K\r\n')}\x1b[J`);
  }

  function refresh() {
    view.notice = '';
    view.states.clear();
    draw();
    for (const id of serviceIds) {
      void checkService(id, cancel.signal).then((status) => {
        view.states.set(id, status);
        // 多个本地检查可能同时结束，合并同一轮的重绘。
        if (queued || (plain && view.states.size < serviceIds.length)) return;
        queued = true;
        setImmediate(() => {
          queued = false;
          draw();
        });
      });
    }
  }

  function chooseAgent(picker: Picker, key: string) {
    const { checked, results } = picker;
    if (results && results.size < checked.size) return;
    const items = pickerItems(picker);
    const item = items[picker.cursor];
    const enter = key === 'return' || key === 'enter';
    if (key === 'escape' || key === 'left' || (enter && (item === 'back' || results))) {
      view.picker = undefined;
      if (install) {
        install = false;
        refresh();
        return;
      }
    } else if (key === 'up' || key === 'k' || key === 'down' || key === 'j') {
      const delta = key === 'up' || key === 'k' ? -1 : 1;
      picker.cursor = (picker.cursor + delta + items.length) % items.length;
    } else if (!results && key === 'right') {
      picker.cursor = items.length - 2;
    } else if (!results && (enter || key === 'space')) {
      if (typeof item === 'object') {
        if (checked.has(item)) checked.delete(item);
        else checked.add(item);
      } else if (item === 'detected') {
        const detected = picker.targets.filter((t) => t.detected);
        const all = detected.every((t) => checked.has(t));
        for (const target of detected) {
          if (all) checked.delete(target);
          else checked.add(target);
        }
      } else if (item === 'confirm' && enter && checked.size) {
        const progress = new Map<Target, string>();
        picker.results = progress;
        picker.cursor = 0;
        const pending = [...checked];
        function next() {
          if (!active) return;
          const target = pending.shift();
          if (!target) return;
          progress.set(target, importServer(target));
          picker.cursor = progress.size;
          draw();
          if (pending.length) setImmediate(next);
        }
        setImmediate(next);
      }
    }
    draw();
  }

  function navigate() {
    return new Promise<Service | 'quit'>((resolve) => {
      function finish(action: Service | 'quit') {
        active = false;
        stdin.off('keypress', keypress);
        stdin.off('end', quit);
        stdout.off('resize', draw);
        process.off('SIGINT', quit);
        process.off('SIGTERM', quit);
        stdin.pause();
        if (action === 'quit' || action === 'teaching') stdin.setRawMode(raw);
        resolve(action);
      }
      const quit = () => finish('quit');
      function keypress(_text: string, key: Key) {
        const k = key.name;
        if (k === 'q' || (key.ctrl && (k === 'c' || k === 'd'))) return quit();
        if (tooSmall(stdout.columns || 80, stdout.rows || 24)) {
          if (k === 'return' || k === 'enter' || k === 'escape') quit();
          return;
        }
        // readline 也会把单独按下的 Esc 标为 meta。
        if (key.ctrl || (key.meta && k !== 'escape')) return;
        if (view.picker) return chooseAgent(view.picker, k ?? '');
        const id = selectedService(view);
        const status = id && view.states.get(id);
        view.notice = '';
        if (view.guide && id) {
          const guide = view.guide;
          const choices = guideChoices(id, guide, !!view.direct);
          const enter = k === 'return' || k === 'enter';
          if (k === 'up' || k === 'k' || k === 'down' || k === 'j') {
            const delta = k === 'up' || k === 'k' ? -1 : 1;
            guide.cursor = (guide.cursor + choices.length + delta) % choices.length;
          } else if (
            k === 'escape' ||
            k === 'left' ||
            (enter && guide.cursor === choices.length - 1)
          ) {
            if (view.direct) return quit();
            if (guide.stage === 'done') view.action = undefined;
            view.guide = undefined;
          } else if (enter && guide.stage === 'error') {
            view.guide = { stage: 'start', cursor: 0 };
          } else if (enter) return finish(id);
          draw();
          return;
        }
        if (k === 'up' || k === 'k' || k === 'down' || k === 'j') {
          const delta = k === 'up' || k === 'k' ? -1 : 1;
          if (view.action === 'examples') return;
          if (view.action) view.action = move(actions, view.action, delta);
          else view.selected = move(entries, view.selected, delta);
        } else if (k === 'escape' || k === 'left') {
          if (!view.action && k === 'escape') return quit();
          view.action = view.action === 'examples' ? 'commands' : undefined;
        } else if (k === 'r' || k === 'l' || k === 'return' || k === 'enter') {
          const choice =
            k === 'r' ? 'refresh' : k === 'l' ? 'login' : (view.action ?? view.selected);
          if (choice === 'quit') return quit();
          if (choice === 'agents') view.picker = openPicker();
          else if (choice === 'refresh') {
            if (view.states.size === serviceIds.length) return refresh();
          } else if (choice === 'login') {
            if (id && status) view.guide = { stage: 'start', cursor: 0 };
          } else if (choice === 'examples') view.action = 'commands';
          else if (choice === 'commands') view.action = 'examples';
          else if (choice === 'back') view.action = undefined;
          else view.action = status?.state === 'connected' ? 'commands' : 'login';
        } else return;
        draw();
      }
      active = true;
      stdin.setRawMode(true);
      stdin.on('keypress', keypress);
      stdin.once('end', quit);
      stdout.on('resize', draw);
      process.once('SIGINT', quit);
      process.once('SIGTERM', quit);
      stdin.resume();
      draw();
    });
  }

  emitKeypressEvents(stdin);
  if (!plain) stdout.write('\x1b[?1049h\x1b[?25l');
  const leave = () => {
    if (!plain) stdout.write('\x1b[?25h\x1b[?1049l');
  };
  try {
    if (!install && !options.login) refresh();
    for (;;) {
      const id = await navigate();
      if (id === 'quit') {
        if (view.direct && view.guide?.stage !== 'done') process.exitCode = 1;
        break;
      }
      // 始终在同一个终端画面内更新步骤。输入期间卸下菜单按键监听，凭据只交给登录流程。
      const openPage = view.guide?.cursor === 0;
      active = true;
      stdout.on('resize', draw);
      const step = (stage: Guide['stage'], message?: string, current?: 0 | 1, filled?: boolean) => {
        view.guide = { stage, message, step: current, filled, cursor: 0 };
        draw();
      };
      step('opening');
      try {
        if (id === 'teaching') {
          const { login } = await import('./browser.js');
          await login(options.browser, (message, checking) =>
            step(checking ? 'checking' : 'opening', message, 1),
          );
        } else {
          const challenge = id === 'shuiyuan' ? shuiyuanAuthorization() : undefined;
          const info = instructions[id];
          const url = challenge?.url.href ?? ('url' in info ? info.url : undefined);
          if (openPage && url) {
            try {
              const { default: open } = await import('open');
              const child = await open(url);
              if (!child.pid) {
                child.once('error', () => {});
                throw new Error();
              }
            } catch {
              step('error', '浏览器未能打开，请检查系统默认浏览器后重试。');
              continue;
            }
          }
          await loginService(id, false, {
            challenge,
            input: (label, filled, last) => step('input', label, last ? 1 : 0, filled),
            checking: () => {
              stdin.setRawMode(true);
              step('checking');
            },
          });
        }
        view.states.set(id, { state: 'connected', message: '已连接' });
        view.guide = { stage: 'done', cursor: 0 };
      } catch (error) {
        const { code, message } = safeFailure(error);
        if (code === 'cancelled' && !view.direct) {
          view.guide = undefined;
          view.notice = '已取消登录';
        } else {
          const step = view.guide?.stage === 'checking' ? 2 : view.guide?.step;
          view.guide = {
            stage: 'error',
            cursor: 0,
            step,
            message: code === 'cancelled' ? '已取消登录' : message,
          };
        }
      } finally {
        stdout.off('resize', draw);
      }
    }
  } finally {
    active = false;
    stdin.setRawMode(raw);
    cancel.abort();
    leave();
  }
}
