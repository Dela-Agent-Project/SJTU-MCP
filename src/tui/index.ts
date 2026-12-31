import { emitKeypressEvents, type Key } from 'node:readline';
import { checkService, loginService } from '../core/accounts.js';
import { type Service, safeFailure, serviceIds } from '../core/common.js';
import { importServer, type Target } from '../mcp/agents.js';
import { shuiyuanAuthorization } from '../services/shuiyuan.js';
import { guideChoices, instructions } from './content.js';
import {
  entries,
  type Guide,
  move,
  openPicker,
  type Picker,
  pickerItems,
  selectedService,
  serviceActions,
  tooSmall,
  type View,
} from './state.js';
import { createTheme, fit } from './theme.js';
import { renderGuide } from './views/guide.js';
import { renderOverview } from './views/overview.js';
import { renderPicker } from './views/picker.js';
import { renderExamples } from './views/service.js';

export type { Guide, Picker, View } from './state.js';

// 布局按终端列宽计算。中文通常占两列，颜色控制符不占列。
export function renderHome(view: View, columns: number, rows: number, depth: number) {
  if (tooSmall(columns, rows)) {
    if (view.guide?.stage === 'input') return fit('请放大窗口，Esc 取消', columns - 1);
    const exit = fit('❯ 退出程序  Enter', columns - 1);
    return rows > 1 ? `${fit('请放大窗口', columns - 1)}\n${exit}` : exit;
  }
  const theme = createTheme(depth);
  const service = selectedService(view);
  if (view.guide && service) {
    return renderGuide(view, service, view.guide, columns, rows, theme);
  }
  if (view.picker) {
    return renderPicker(view.picker, columns, rows, theme);
  }
  if (service && view.action === 'examples') {
    return renderExamples(view, service, columns, rows, theme);
  }
  return renderOverview(view, columns, rows, theme);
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

  function handlePickerKey(picker: Picker, key: string) {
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
    } else if (key === 'up' || key === 'down') {
      const delta = key === 'up' ? -1 : 1;
      picker.cursor = (picker.cursor + delta + items.length) % items.length;
    } else if (key === 'home') {
      picker.cursor = 0;
    } else if (key === 'end') {
      picker.cursor = items.length - 1;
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

      // 统一使用方向键、Enter、Space、Esc 与 Ctrl+C，不依赖字母快捷键。
      function keypress(_text: string, key: Key) {
        const k = key.name;
        if (key.ctrl && (k === 'c' || k === 'd')) return quit();
        if (tooSmall(stdout.columns || 80, stdout.rows || 24)) {
          if (k === 'return' || k === 'enter' || k === 'escape') quit();
          return;
        }
        // readline 也会把单独按下的 Esc 标为 meta。
        if (key.ctrl || (key.meta && k !== 'escape')) return;
        if (view.picker) return handlePickerKey(view.picker, k ?? '');

        const id = selectedService(view);
        const status = id && view.states.get(id);
        const enter = k === 'return' || k === 'enter';
        view.notice = '';

        if (view.guide && id) {
          const guide = view.guide;
          const choices = guideChoices(id, guide, !!view.direct);
          if (k === 'up' || k === 'down') {
            const delta = k === 'up' ? -1 : 1;
            guide.cursor = (guide.cursor + choices.length + delta) % choices.length;
          } else if (k === 'home') {
            guide.cursor = 0;
          } else if (k === 'end') {
            guide.cursor = Math.max(0, choices.length - 1);
          } else if (
            k === 'escape' ||
            k === 'left' ||
            ((enter || k === 'right') && guide.cursor === choices.length - 1)
          ) {
            if (view.direct) return quit();
            if (guide.stage === 'done') view.action = undefined;
            view.guide = undefined;
          } else if ((enter || k === 'right') && guide.stage === 'error') {
            view.guide = { stage: 'start', cursor: 0 };
          } else if (enter || k === 'right') {
            return finish(id);
          } else {
            return;
          }
          draw();
          return;
        }

        if (k === 'up' || k === 'down') {
          const delta = k === 'up' ? -1 : 1;
          if (view.action === 'examples') return;
          if (view.action) view.action = move(serviceActions, view.action, delta);
          else view.selected = move(entries, view.selected, delta);
        } else if (k === 'home' && !view.action) {
          view.selected = entries[0];
        } else if (k === 'end' && !view.action) {
          view.selected = entries[entries.length - 1] ?? view.selected;
        } else if (k === 'escape' || k === 'left') {
          if (!view.action && k === 'escape') return quit();
          if (!view.action && k === 'left') return;
          view.action = view.action === 'examples' ? 'commands' : undefined;
        } else if (enter || k === 'right') {
          if (
            k === 'right' &&
            !view.action &&
            (view.selected === 'refresh' || view.selected === 'quit')
          )
            return;
          const choice = view.action ?? view.selected;
          if (choice === 'quit') return quit();
          if (choice === 'agents') view.picker = openPicker();
          else if (choice === 'refresh') {
            if (view.states.size === serviceIds.length) return refresh();
          } else if (choice === 'login') {
            if (id && status) view.guide = { stage: 'start', cursor: 0 };
          } else if (choice === 'examples') {
            if (enter) view.action = 'commands';
          } else if (choice === 'commands') view.action = 'examples';
          else if (choice === 'back') view.action = undefined;
          else view.action = status?.state === 'connected' ? 'commands' : 'login';
        } else {
          return;
        }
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
          const { login } = await import('../core/browser.js');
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
          const failedStep = view.guide?.stage === 'checking' ? 2 : view.guide?.step;
          view.guide = {
            stage: 'error',
            cursor: 0,
            step: failedStep,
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
