import type { checkService } from '../core/accounts.js';
import { type Service, serviceIds } from '../core/common.js';
import { agentTargets, type Target } from '../mcp/agents.js';

export type ServiceStatus = Awaited<ReturnType<typeof checkService>>;

export const entries = [...serviceIds, 'agents', 'refresh', 'quit'] as const;
export type Entry = (typeof entries)[number];

export const serviceActions = ['login', 'commands', 'back'] as const;
export type ServiceAction = (typeof serviceActions)[number];

export type Guide = {
  stage: 'start' | 'opening' | 'input' | 'checking' | 'done' | 'error';
  cursor: number;
  message?: string;
  step?: 0 | 1 | 2;
  filled?: boolean;
};

export type Picker = {
  targets: Target[];
  checked: Set<Target>;
  cursor: number;
  results?: Map<Target, string>;
};

export type View = {
  selected: Entry;
  action?: ServiceAction | 'examples';
  guide?: Guide;
  direct?: boolean;
  picker?: Picker;
  states: Map<Service, ServiceStatus>;
  notice: string;
};

export function openPicker(): Picker {
  return { targets: agentTargets(), checked: new Set(), cursor: 0 };
}

export function pickerItems(picker: Picker) {
  if (picker.results) return [...picker.checked, 'back'] as const;
  return [
    ...picker.targets,
    ...(picker.targets.some((t) => t.detected) ? ['detected' as const] : []),
    'confirm',
    'back',
  ] as const;
}

export function selectedService(view: View): Service | undefined {
  return serviceIds.find((id) => id === view.selected);
}

export function move<T>(items: readonly T[], item: T, delta: number): T {
  return items[(items.indexOf(item) + delta + items.length) % items.length] ?? item;
}

export function tooSmall(columns: number, rows: number) {
  return columns < 26 || rows < 8;
}
