import { homedir } from 'node:os';
import stringWidth from 'string-width';
import { renderLogo } from '../content.js';
import { type Picker, pickerItems } from '../state.js';
import { choose, fit, measureFrame, renderFrame, split, type Theme } from '../theme.js';

export function renderPicker(picker: Picker, columns: number, rows: number, theme: Theme) {
  const { targets, checked, cursor, results } = picker;
  const items = pickerItems(picker);
  const focus = items[cursor];
  const working = Boolean(results && results.size < checked.size);
  const enableWorkBuddy = Boolean(
    results &&
      [...results].some(
        ([target, result]) =>
          target.name === 'WorkBuddy' && (result === '已导入' || result === '已存在'),
      ),
  );

  const heading = results ? (working ? '正在导入到 Agent' : '导入结果') : '导入到 Agent';
  const counter = results
    ? `${results.size}/${checked.size}`
    : `已选 ${checked.size}/${targets.length}`;
  const counterStyled = results
    ? working
      ? theme.accent(counter)
      : theme.success(counter, true)
    : checked.size
      ? theme.success(counter, true)
      : theme.muted(counter);

  const metrics = measureFrame(columns, rows, {
    allowLogo: true,
    minLogoRows: 27,
    footerRows: 1,
  });
  const { width, showLogo, bodyBudget } = metrics;

  const body: string[] = [];
  let listBudget = bodyBudget;

  if (listBudget >= 7) {
    const intro = results
      ? enableWorkBuddy
        ? '请重启已导入的 Agent，并在 WorkBuddy 的 MCP 设置中手动启用 sjtu'
        : '导入完成。请重启已导入的 Agent，在 MCP 列表中查看 sjtu'
      : '仅写入本地 MCP 启动命令，不写入校园登录凭据；同名配置保留不变';
    body.push(theme.muted(fit(intro, width)));
    listBudget -= 1;
    if (listBudget >= 8) {
      body.push('');
      listBudget -= 1;
    }
  }

  const detected = targets.filter((t) => t.detected);
  const allDetected = detected.length > 0 && detected.every((t) => checked.has(t));

  // 为长列表预留上下滚动指示行，让新手一眼看出下面还有更多客户端。
  const capacity = Math.max(1, listBudget);
  let windowSize = capacity;
  let start = Math.max(0, Math.min(items.length - windowSize, cursor - Math.floor(windowSize / 2)));
  const hasAbove = start > 0;
  const hasBelow = start + windowSize < items.length;
  const indicators = (hasAbove && capacity >= 4 ? 1 : 0) + (hasBelow && capacity >= 4 ? 1 : 0);
  if (indicators > 0) {
    windowSize = Math.max(1, capacity - indicators);
    start = Math.max(0, Math.min(items.length - windowSize, cursor - Math.floor(windowSize / 2)));
  }

  if (start > 0 && capacity >= 4) {
    body.push(theme.muted(fit(`  ↑ 上方还有 ${start} 项`, width)));
  }

  const end = Math.min(items.length, start + windowSize);
  let separated = false;
  for (let index = start; index < end; index++) {
    const item = items[index];
    if (!item) continue;
    const active = cursor === index;
    if (typeof item === 'string') {
      if (!separated && index > start && items.length < capacity) {
        body.push('');
        separated = true;
      }
      const text =
        item === 'back'
          ? '返回主页'
          : item === 'confirm'
            ? `确认导入（${checked.size}）`
            : allDetected
              ? '取消全选已检测项'
              : '全选已检测的 Agent';
      body.push(choose(theme, active, fit(text, width - 2)));
    } else {
      const result = results?.get(item);
      const ok = result === '已导入' || result === '已存在';
      const checkMark = checked.has(item) ? theme.success('◼') : theme.muted('◻');
      const marker = results
        ? result
          ? ok
            ? theme.success('✓')
            : theme.warm('!')
          : theme.accent('◌', false)
        : checkMark;
      const nameText = active ? theme.accent(item.name) : item.name;
      const left = `${active ? theme.accent('❯') : ' '} ${marker} ${nameText}`;
      const statusText =
        ok && item.name === 'WorkBuddy'
          ? `${result} · 需启用`
          : results
            ? (result ?? '等待写入')
            : item.detected
              ? '已检测'
              : '未检测';
      const statusStyled =
        results && ok
          ? theme.success(statusText)
          : results && result
            ? theme.warm(statusText)
            : item.detected && !results
              ? theme.accent(statusText, false)
              : theme.muted(statusText);
      body.push(
        stringWidth(left) + stringWidth(statusText) + 1 <= width
          ? split(left, statusStyled, width)
          : fit(left, width),
      );
    }
  }

  const remaining = items.length - end;
  if (remaining > 0 && capacity >= 4) {
    body.push(theme.muted(fit(`  ↓ 还有 ${remaining} 项`, width)));
  }

  let description = '返回校园服务列表';
  if (typeof focus === 'object') {
    const path = focus.file.replace(homedir(), '~').replaceAll(/[\p{Cc}\p{Bidi_Control}]/gu, '');
    description =
      enableWorkBuddy && focus.name === 'WorkBuddy'
        ? '请在 WorkBuddy 的 MCP 设置中手动启用 sjtu'
        : (results?.get(focus) ?? `配置文件  ${path}`);
  } else if (focus === 'confirm') {
    description = checked.size
      ? '仅勾选的 Agent 将能使用当前本机保存的校园账号'
      : '请先用 Space 或 Enter 勾选至少一个 Agent';
  } else if (focus === 'detected') {
    description = '按本机配置目录自动识别，也可手动勾选其他客户端';
  } else if (results) {
    description = enableWorkBuddy
      ? '重启客户端，并在 WorkBuddy 中启用 sjtu'
      : '同名配置保留不变，重启客户端后生效';
  }

  const footerLine =
    focus === 'confirm'
      ? theme.warm(fit(description, width))
      : theme.muted(fit(description, width));

  const keys = results
    ? ([
        ['↑↓', '查看'],
        ['Enter', '返回主页'],
        ['Esc', '返回'],
      ] as const)
    : ([
        ['↑↓', '移动'],
        ['Space/Enter', '勾选'],
        ['→', '跳到确认'],
        ['Esc', '返回'],
      ] as const);

  return renderFrame(theme, metrics, {
    logoLines: showLogo ? renderLogo(theme) : undefined,
    title: heading,
    right: counterStyled,
    body: body.slice(0, bodyBudget),
    footer: [footerLine],
    keys,
  });
}
