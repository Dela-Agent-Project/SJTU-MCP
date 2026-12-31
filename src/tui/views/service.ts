import { run, type Service, services } from '../../core/common.js';
import { renderLogo, serviceMeta } from '../content.js';
import type { View } from '../state.js';
import { choose, fit, measureFrame, pad, renderFrame, statusBadge, type Theme } from '../theme.js';

export function renderExamples(
  view: View,
  service: Service,
  columns: number,
  rows: number,
  theme: Theme,
) {
  const meta = serviceMeta[service];
  const metrics = measureFrame(columns, rows, {
    allowLogo: true,
    minLogoRows: 23,
    footerRows: 1,
    fixedHeight: rows >= 23 && columns >= 63 ? 22 : rows >= 14 && columns >= 52 ? 16 : undefined,
  });
  const { width, boxed, showLogo, bodyBudget } = metrics;
  const commands = meta.examples;
  const showNames = width >= 56;
  const labelWidth = 13;
  const cmdRoom = width - (showNames ? labelWidth : 2);
  const full = commands.every(([, cmd]) => fit(`${run} ${cmd}`, cmdRoom) === `${run} ${cmd}`);

  const body: string[] = [];
  const intro =
    bodyBudget >= 8
      ? theme.muted(
          fit(
            full
              ? '在终端中直接运行（接入 Agent 后可直接自然语言调用）：'
              : `以下命令接在 ${run} 后：`,
            width,
          ),
        )
      : bodyBudget >= 6
        ? theme.muted(fit(full ? '在终端中运行' : `接在 ${run} 后`, width))
        : undefined;
  if (intro) {
    body.push(intro);
    if (bodyBudget >= 9) body.push('');
  }

  const maxCommands = Math.max(1, bodyBudget - body.length - (bodyBudget >= 8 ? 2 : 1));
  for (const [label, command] of commands.slice(0, maxCommands)) {
    const prefix = showNames ? `  ${pad(theme.muted(label), labelWidth - 2)}` : '  ';
    const text = full ? `${run} ${command}` : command;
    body.push(prefix + theme.accent(fit(text, cmdRoom), false));
  }

  if (bodyBudget >= 8 && body.length + 2 <= bodyBudget) body.push('');
  body.push(choose(theme, true, '返回服务菜单'));

  const title = width >= 38 ? `${services[service]} · 命令示例` : services[service];
  return renderFrame(theme, metrics, {
    logoLines: showLogo ? renderLogo(theme) : undefined,
    title,
    right: statusBadge(theme, view.states.get(service)),
    body: body.slice(0, bodyBudget),
    footer: [theme.muted(fit(meta.exampleTip, width))],
    keys: [['Enter / Esc', '返回服务菜单']],
    anchorHeight: showLogo ? 22 : boxed ? 16 : undefined,
  });
}
