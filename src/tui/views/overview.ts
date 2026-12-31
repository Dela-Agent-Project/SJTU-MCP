import { run, serviceIds, services, version } from '../../core/common.js';
import { renderLogo, serviceMeta } from '../content.js';
import { selectedService, serviceActions, type View } from '../state.js';
import {
  choose,
  fit,
  measureFrame,
  pad,
  renderFrame,
  split,
  statusBadge,
  type Theme,
} from '../theme.js';

export function renderOverview(view: View, columns: number, rows: number, theme: Theme) {
  const { selected, states, action, notice } = view;
  const service = selectedService(view);
  const status = service && states.get(service);
  const connected = [...states.values()].filter((s) => s.state === 'connected').length;
  const count = `${connected}/${serviceIds.length} 已连接`;
  const countText = connected ? theme.success(count, true) : theme.muted(count);

  const metrics = measureFrame(columns, rows, {
    allowLogo: true,
    minLogoRows: 23,
    footerRows: 1,
    fixedHeight: rows >= 23 && columns >= 63 ? 22 : rows >= 14 && columns >= 52 ? 16 : undefined,
  });
  const { width, boxed, showLogo, bodyBudget } = metrics;
  const compact = bodyBudget < 10;

  const body: string[] = [];
  const showSections = !compact && bodyBudget >= (action ? 10 : 11);
  if (showSections) body.push(theme.muted('校园服务'));

  const showTags = width >= 54;
  const nameCol = width >= 62 ? 18 : 16;

  for (const id of serviceIds) {
    const active = selected === id;
    if (action && compact && !active) continue;
    const label = width < 27 ? serviceMeta[id].short : services[id];
    const rowName = active && action ? theme.accent(`▾ ${label}`) : choose(theme, active, label);
    let left = showTags
      ? pad(rowName, nameCol) +
        (active
          ? fit(serviceMeta[id].tags, width - nameCol - 10)
          : theme.muted(fit(serviceMeta[id].tags, width - nameCol - 10)))
      : rowName;
    if (active && !action && width >= 44 && !showTags) {
      left = pad(rowName, width - 20) + theme.warm('Enter 展开');
    }
    body.push(split(left, statusBadge(theme, states.get(id)), width));

    if (!active || !action) continue;
    const loginWord = status?.state === 'signed_out' ? '登录' : '重新登录';
    const options = {
      login: status ? `${loginWord} ${label}` : '正在检查登录状态…',
      commands: '查看命令示例',
      back: '返回服务列表',
    };
    for (const item of serviceActions) {
      const branch = theme.border(item === 'back' ? '    ╰ ' : '    │ ');
      body.push(branch + choose(theme, action === item, fit(options[item], width - 8)));
    }
  }

  if (!action) {
    if (!compact && bodyBudget >= 12) body.push('');
    if (showSections) body.push(theme.muted('接入与管理'));
    const pending = states.size < serviceIds.length;
    const actionRows: readonly [typeof selected, string, string][] = [
      ['agents', '导入到 Agent', '接入 Codex、Claude Code、Cursor 等客户端'],
      ['refresh', pending ? '正在刷新状态…' : '刷新全部状态', '重新在线检查 5 项服务连接'],
      ['quit', '退出程序', '关闭界面，保留已保存的登录凭据'],
    ];
    for (const [key, label, desc] of actionRows) {
      const active = selected === key;
      const left = choose(theme, active, fit(label, width - 2));
      if (showTags) {
        const descRoom = width - nameCol;
        const rightDesc = fit(desc, descRoom);
        body.push(pad(left, nameCol) + (active ? rightDesc : theme.muted(rightDesc)));
      } else {
        body.push(left);
      }
    }
  }

  let hint = '';
  if (selected === 'agents') hint = '勾选信任的 AI 助手，一键写入本地 MCP 启动配置';
  else if (selected === 'quit') hint = '退出终端界面，已保存的登录凭据保持不变';
  else if (selected === 'refresh') hint = '重新在线验证全部 5 项校园服务的连接状态';
  else if (action === 'commands') hint = '查看 CLI 命令示例，不会自动发起网络请求';
  else if (action === 'back') hint = '收起菜单，返回校园服务列表';
  else if (action === 'login') hint = serviceMeta[selected].summary;
  else if (status?.state === 'unavailable') hint = status.message;
  else if (status?.state === 'connected')
    hint =
      width >= 46
        ? `已连接 · 试试 ${run} ${serviceMeta[selected].examples[0]?.[1] ?? ''}`
        : '已连接 · 按 Enter 查看命令或重登';
  else hint = width < 40 ? '按 Enter 开始登录或查看示例' : `${serviceMeta[selected].summary}`;

  const footerLine = notice ? theme.warm(fit(notice, width)) : theme.muted(fit(hint, width));
  const title = boxed
    ? `交大校园 MCP  v${version}`
    : width >= 36
      ? `SJTU-MCP  v${version}`
      : 'SJTU-MCP';

  const keys = action
    ? ([
        ['↑↓', '选择'],
        ['Enter', '确认'],
        ['Esc', '返回'],
      ] as const)
    : ([
        ['↑↓', '移动'],
        ['Enter', '确认'],
        ['Esc', '退出'],
      ] as const);

  let visibleBody = body;
  if (body.length > bodyBudget) {
    const focusIndex = Math.max(
      0,
      body.findIndex((line) => line.includes('❯')),
    );
    const start = Math.max(
      0,
      Math.min(body.length - bodyBudget, focusIndex - Math.floor(bodyBudget / 2)),
    );
    visibleBody = body.slice(start, start + bodyBudget);
  }

  return renderFrame(theme, metrics, {
    logoLines: showLogo ? renderLogo(theme) : undefined,
    title,
    right: countText,
    body: visibleBody,
    footer: [footerLine],
    keys,
    anchorHeight: showLogo ? 22 : boxed ? 16 : undefined,
  });
}
