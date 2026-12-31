import stringWidth from 'string-width';
import { run, type Service, services } from '../../core/common.js';
import { guideChoices, instructions, renderLogo, serviceMeta } from '../content.js';
import type { Guide, View } from '../state.js';
import { choose, fit, measureFrame, renderFrame, split, type Theme, wrap } from '../theme.js';

export function renderGuide(
  view: View,
  service: Service,
  guide: Guide,
  columns: number,
  rows: number,
  theme: Theme,
) {
  const { stage, message, cursor, filled } = guide;
  const info = instructions[service];
  const done = stage === 'done';
  const failed = stage === 'error';
  const input = stage === 'input';
  const current = done || stage === 'checking' ? 2 : (guide.step ?? 0);

  const progress = done
    ? theme.success('✓ 已连接', true)
    : failed
      ? theme.warm('未连接', true)
      : theme.accent(`第 ${current + 1}/3 步`);

  const choices = guideChoices(service, guide, !!view.direct);

  // 先确定底部区域行数，保持不同步骤下卡片页眉固定不跳动。
  const allowLogo = true;
  const minLogoRows = 23;
  const boxed = columns >= 52 && rows >= 14;
  const outerWidth = Math.min(76, columns - (boxed ? 4 : 2));
  const width = boxed ? outerWidth - 4 : outerWidth;

  const footer: string[] = [];
  if (input) {
    const nextAction = current === 0 ? '下一步' : '验证';
    const label = message ?? '';
    const statePill = filled
      ? theme.success('● 已输入，按 Enter 继续', true)
      : theme.muted(service === 'mail' ? '○ 等待输入（已隐藏）' : '○ 等待粘贴（已隐藏）');
    const shortPill = filled
      ? theme.success('● 已输入', true)
      : theme.muted(service === 'mail' ? '▏等待输入' : '▏在此粘贴');
    const pill = stringWidth(label) + stringWidth(statePill) + 2 <= width ? statePill : shortPill;
    footer.push(split(theme.accent(fit(label, width - stringWidth(pill) - 1)), pill, width));
    const fullHint = `输入内容不显示以防旁窥 · Enter ${nextAction} · Esc 取消登录`;
    const mediumHint = `输入不显示 · Enter ${nextAction} · Esc 取消`;
    const shortHint = `Enter ${nextAction}  Esc 取消`;
    const hintText =
      stringWidth(fullHint) <= width
        ? fullHint
        : stringWidth(mediumHint) <= width
          ? mediumHint
          : fit(shortHint, width);
    footer.push(theme.muted(hintText));
  } else if (done) {
    const doneText =
      width >= 48
        ? `✓ ${services[service]} 已连接，凭据已加密保存在本机`
        : `✓ ${services[service]} 已连接`;
    footer.push(theme.success(fit(doneText, width), true));
    if (width >= 42) {
      footer.push(
        theme.muted(fit(`试试看  ${run} ${serviceMeta[service].examples[0]?.[1] ?? ''}`, width)),
      );
    }
  } else if (failed) {
    const maxErr = rows >= 16 ? 3 : 2;
    for (const line of wrap(message ?? '连接未完成，请重试', width).slice(0, maxErr)) {
      footer.push(theme.warm(line));
    }
  } else if (stage !== 'start') {
    const statusText =
      message ?? (stage === 'checking' ? '正在在线验证，请稍候…' : '正在准备登录…');
    for (const line of wrap(statusText, width).slice(0, 3)) {
      footer.push(theme.accent(line, false));
    }
  }

  for (const [i, label] of choices.entries()) {
    footer.push(choose(theme, cursor === i, fit(label, width - 2)));
  }

  // 固定锚点高度，使向导各个阶段页眉始终停在同一行。
  const fixedAnchor = rows >= minLogoRows && outerWidth >= 59 ? 22 : boxed ? 16 : undefined;
  const metrics = measureFrame(columns, rows, {
    allowLogo,
    minLogoRows,
    footerRows: footer.length,
    fixedHeight: fixedAnchor,
  });
  const { bodyBudget, showLogo } = metrics;

  const body: string[] = [];
  let space = bodyBudget;

  if (space >= 8 && !done) {
    const intro = wrap(info.subtitle, width).slice(0, 2);
    if (intro.length + 5 <= space) {
      for (const line of intro) body.push(theme.muted(line));
      body.push('');
      space -= intro.length + 1;
    }
  }

  const titles: string[] = [];
  const details: string[][] = [];
  for (const [i, [stepName, ...help]] of info.steps.entries()) {
    const checked = done || i < current;
    const label = fit(stepName, width - 6);
    const marker = checked
      ? theme.success(` ✓   ${label}`, true)
      : i === current
        ? theme.accent(` ● ${i + 1} ${label}`)
        : theme.muted(` ○ ${i + 1} ${label}`);
    const url = i === 0 && 'url' in info ? info.url.replace(/^https:\/\//, '') : undefined;
    titles.push(
      url && stringWidth(marker) + stringWidth(url) + 2 <= width
        ? split(marker, theme.muted(url), width)
        : marker,
    );
    const rail = i === 2 ? '     ' : ' │   ';
    details.push(
      help
        .flatMap((line) => wrap(line, width - 5))
        .map((line) => theme.border(rail) + (i === current ? line : theme.muted(line))),
    );
  }

  const showDetail = new Set<number>();
  let spare = space - titles.length;
  for (const i of [current, 1, 0, 2]) {
    const len = details[i]?.length ?? 0;
    if (!showDetail.has(i) && len <= spare) {
      showDetail.add(i);
      spare -= len;
    }
  }

  const stepLines: string[] = [];
  for (const [i, stepTitle] of titles.entries()) {
    if (i > 0 && spare >= 2) {
      stepLines.push(theme.border(' │'));
      spare -= 1;
    }
    stepLines.push(stepTitle);
    if (showDetail.has(i)) stepLines.push(...(details[i] ?? []));
  }

  if (space > 1 && !showDetail.has(current) && !done && !failed) {
    body.push(titles[current] ?? '', ...(details[current] ?? []).slice(0, space - 1));
  } else if (space >= 3) {
    body.push(...stepLines);
  } else if (space > 0) {
    body.push(titles[current] ?? '');
  }

  // 在有空间时补足空白，使底部区域稳定不上下抖动。
  while (body.length < Math.min(bodyBudget, boxed ? 9 : 6)) body.push('');

  const title = `连接${service === 'canvas' ? ' ' : ''}${services[service]}`;
  const keys = input
    ? ([
        ['Enter', current === 0 ? '下一步' : '提交验证'],
        ['Esc', '取消登录'],
      ] as const)
    : done
      ? ([['Enter', '继续']] as const)
      : choices.length > 0
        ? ([
            ['↑↓', '选择'],
            ['Enter', '确认'],
            ['Esc', '返回'],
          ] as const)
        : ([['Ctrl+C', '取消']] as const);

  return renderFrame(theme, metrics, {
    logoLines: showLogo ? renderLogo(theme) : undefined,
    title,
    right: progress,
    body: body.slice(0, bodyBudget),
    footer,
    keys,
    anchorHeight: fixedAnchor,
  });
}
