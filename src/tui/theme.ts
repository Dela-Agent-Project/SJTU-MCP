import stringWidth from 'string-width';
import type { ServiceStatus } from './state.js';

export type Theme = ReturnType<typeof createTheme>;

export function createTheme(depth: number) {
  const ansi = (text: string, code: string) => (depth < 4 ? text : `\x1b[${code}m${text}\x1b[0m`);
  const color = (text: string, basic: number, rich: number, bold = false) =>
    ansi(text, `${bold ? '1;' : ''}${depth >= 8 ? `38;5;${rich}` : basic}`);
  return {
    depth,
    color,
    bold: (text: string) => ansi(text, '1'),
    accent: (text: string, bold = true) => color(text, 36, 81, bold),
    success: (text: string, bold = false) => color(text, 32, 42, bold),
    warm: (text: string, bold = false) => color(text, 33, 215, bold),
    danger: (text: string) => color(text, 31, 203),
    muted: (text: string) => color(text, 90, 245),
    border: (text: string) => color(text, 90, 240),
  };
}

const statusBadges = {
  checking: ['◌ 检查中', 36, 81],
  signed_out: ['○ 未登录', 90, 245],
  connected: ['● 已连接', 32, 42],
  expired: ['! 需重登', 33, 214],
  unavailable: ['× 未验证', 31, 203],
} as const;

export function statusBadge(theme: Theme, status?: ServiceStatus) {
  const [label, basic, rich] = statusBadges[status?.state ?? 'checking'];
  return theme.color(label, basic, rich);
}

export function fit(text: string, width: number) {
  if (width <= 0) return '';
  if (stringWidth(text) <= width) return text;
  if (width === 1) return '…';
  let result = '';
  for (const char of text) {
    if (stringWidth(result + char) >= width) break;
    result += char;
  }
  return `${result}…`;
}

export function wrap(text: string, width: number) {
  if (width <= 0) return [];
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

export function pad(text: string, size: number) {
  return text + ' '.repeat(Math.max(0, size - stringWidth(text)));
}

export function split(left: string, right: string, width: number) {
  const rightWidth = stringWidth(right);
  if (rightWidth >= width) return fit(right, width);
  const gap = Math.max(1, width - stringWidth(left) - rightWidth);
  return left + ' '.repeat(gap) + right;
}

export function choose(theme: Theme, active: boolean, text: string) {
  return active ? theme.accent(`❯ ${text}`) : `  ${text}`;
}

export function keybar(
  theme: Theme,
  items: readonly (readonly [key: string, label: string])[],
  width: number,
) {
  const parts: string[] = [];
  let used = 0;
  for (const [key, label] of items) {
    const plain = `${key} ${label}`;
    const gap = parts.length ? 3 : 0;
    if (used + gap + stringWidth(plain) > width) continue;
    parts.push(`${theme.accent(key)} ${theme.muted(label)}`);
    used += gap + stringWidth(plain);
  }
  return parts.join('   ');
}

export type FrameMetrics = {
  columns: number;
  rows: number;
  boxed: boolean;
  showRules: boolean;
  showLogo: boolean;
  logoGap: boolean;
  outerWidth: number;
  width: number;
  chromeHeight: number;
  bodyBudget: number;
  showKeybar: boolean;
};

export function measureFrame(
  columns: number,
  rows: number,
  options: { allowLogo: boolean; minLogoRows: number; footerRows: number; fixedHeight?: number },
): FrameMetrics {
  const boxed = columns >= 52 && rows >= 14;
  const outerWidth = Math.min(76, columns - (boxed ? 4 : 2));
  const width = boxed ? outerWidth - 4 : outerWidth;
  const showLogo = options.allowLogo && outerWidth >= 59 && rows >= options.minLogoRows;
  const logoGap = showLogo && rows >= options.minLogoRows + 2;
  const logoHeight = showLogo ? 5 + (logoGap ? 1 : 0) : 0;
  const showRules = !boxed && rows - logoHeight >= 11;
  const showKeybar = rows >= (boxed ? 14 : 11);
  const frameHeight = Math.min(rows, options.fixedHeight ?? rows);
  const cardChrome = boxed
    ? (options.footerRows > 0 ? 3 : 2) + options.footerRows
    : 1 + (showRules ? 1 : 0) + options.footerRows + (showRules && options.footerRows > 0 ? 1 : 0);
  const chromeHeight = logoHeight + cardChrome + (showKeybar ? 1 : 0);
  const bodyBudget = Math.max(1, frameHeight - chromeHeight);
  return {
    columns,
    rows,
    boxed,
    showRules,
    showLogo,
    logoGap,
    outerWidth,
    width,
    chromeHeight,
    bodyBudget,
    showKeybar,
  };
}

export function renderFrame(
  theme: Theme,
  metrics: FrameMetrics,
  parts: {
    logoLines?: string[];
    title: string;
    right?: string;
    body: string[];
    footer?: string[];
    keys?: readonly (readonly [string, string])[];
    anchorHeight?: number;
  },
) {
  const { columns, rows, boxed, showLogo, logoGap, outerWidth, width, showKeybar } = metrics;
  const indent = ' '.repeat(Math.max(0, Math.floor((columns - outerWidth) / 2)));
  const output: string[] = [];

  if (showLogo && parts.logoLines?.length) {
    const offset = ' '.repeat(Math.max(0, Math.floor((outerWidth - 59) / 2)));
    for (const line of parts.logoLines) output.push(offset + line);
    if (logoGap) output.push('');
  }

  const footer = parts.footer ?? [];
  if (boxed) {
    const right = parts.right ?? '';
    const rightW = stringWidth(right);
    const titleMax = Math.max(4, outerWidth - rightW - (right ? 9 : 6));
    const title = fit(parts.title, titleMax);
    const titleW = stringWidth(title);
    const fill = Math.max(1, outerWidth - titleW - rightW - (right ? 8 : 5));
    const topBar = right
      ? theme.border('╭─ ') +
        theme.accent(title) +
        theme.border(` ${'─'.repeat(fill)} `) +
        right +
        theme.border(' ─╮')
      : theme.border('╭─ ') + theme.accent(title) + theme.border(` ${'─'.repeat(fill)}─╮`);
    output.push(topBar);
    const boxLine = (line: string) =>
      `${theme.border('│')} ${pad(line, width)} ${theme.border('│')}`;
    for (const line of parts.body) output.push(boxLine(line));
    if (footer.length) {
      output.push(theme.border(`├${'─'.repeat(outerWidth - 2)}┤`));
      for (const line of footer) output.push(boxLine(line));
    }
    output.push(theme.border(`╰${'─'.repeat(outerWidth - 2)}╯`));
  } else {
    const right = parts.right ?? '';
    const titleMax = Math.max(4, width - stringWidth(right) - (right ? 1 : 0));
    const title = theme.accent(fit(parts.title, titleMax));
    output.push(right ? split(title, right, width) : title);
    const rule = theme.border('─'.repeat(width));
    if (metrics.showRules) output.push(rule);
    output.push(...parts.body);
    if (footer.length) {
      if (metrics.showRules) output.push(rule);
      output.push(...footer);
    }
  }

  if (showKeybar && parts.keys?.length && output.length < rows) {
    const bar = keybar(theme, parts.keys, boxed ? outerWidth - 2 : width);
    if (bar) output.push((boxed ? '  ' : '') + bar);
  }

  const trimmed = output.slice(0, rows);
  const anchor = Math.min(rows, Math.max(trimmed.length, parts.anchorHeight ?? trimmed.length));
  const top = Math.max(0, Math.floor((rows - anchor) / 2));
  return '\n'.repeat(top) + trimmed.map((line) => (line ? indent + line : '')).join('\n');
}
