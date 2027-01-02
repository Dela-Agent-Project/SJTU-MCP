// Central UI state and local preference persistence (theme, accent color, zoom).
import { api } from "./api.js";

const STORAGE_KEYS = {
  theme: "sjtu-mcp:theme",
  accent: "sjtu-mcp:accent",
  zoom: "sjtu-mcp:zoom",
  autoUpdate: "sjtu-mcp:auto-update",
};

export const THEMES = [
  { id: "system", label: "跟随系统" },
  { id: "light", label: "浅色" },
  { id: "dark", label: "深色" },
];

const DEFAULT_ACCENT = "emerald";

export const ACCENTS = [
  { id: "graphite", label: "石墨" },
  { id: "indigo", label: "靛蓝" },
  { id: "violet", label: "紫罗兰" },
  { id: "blue", label: "蔚蓝" },
  { id: "sky", label: "天蓝" },
  { id: "teal", label: "青碧" },
  { id: "emerald", label: "青绿" },
  { id: "amber", label: "琥珀" },
  { id: "coral", label: "珊瑚" },
  { id: "crimson", label: "绯红" },
];

export const state = {
  meta: null,
  activeTab: "services",
  settingsTab: "general", // "general" | "diagnostics"

  prefs: {
    theme: "system",
    accent: DEFAULT_ACCENT,
    zoom: null,
    autoUpdate: true,
  },

  serviceStates: {},
  loadingServices: false,
  openService: null,
  openServiceMode: "auto", // "auto" | "connect"
  serviceMsg: {},
  serviceDrafts: {
    canvas: "",
    jcourse: "",
    shuiyuan: "",
    mailAddr: "",
    mailPass: "",
  },
  shuiyuanAgreed: false,
  shuiyuanStarted: false,
  busyService: null,

  agents: [],
  agentScope: "accounts",
  importingAgents: false,
  selectedAgents: new Set(),
  importOutcomes: {},
  agentsFoldOpen: false,

  directoryItems: [],
  doctorReport: null,
  updateInfo: null,
  checkingUpdate: false,
  installingUpdate: false,
};

function readStorage(key, fallback) {
  try {
    const val = localStorage.getItem(key);
    return val ?? fallback;
  } catch {
    return fallback;
  }
}

function writeStorage(key, value) {
  try {
    localStorage.setItem(key, String(value));
  } catch {}
}

export function loadPreferences() {
  const theme = readStorage(STORAGE_KEYS.theme, "system");
  state.prefs.theme = THEMES.some((t) => t.id === theme) ? theme : "system";

  const accent = readStorage(STORAGE_KEYS.accent, DEFAULT_ACCENT);
  state.prefs.accent = ACCENTS.some((a) => a.id === accent) ? accent : DEFAULT_ACCENT;

  const zoom = Number(readStorage(STORAGE_KEYS.zoom, null));
  state.prefs.zoom = Number.isFinite(zoom) && zoom > 0 ? zoom : null;
  state.prefs.autoUpdate = readStorage(STORAGE_KEYS.autoUpdate, "true") !== "false";

  applyTheme(state.prefs.theme, false);
  applyAccent(state.prefs.accent, false);
}

export function setAutoUpdate(enabled) {
  state.prefs.autoUpdate = enabled;
  writeStorage(STORAGE_KEYS.autoUpdate, enabled);
}

export function applyTheme(theme, persist = true) {
  state.prefs.theme = theme;
  const root = document.documentElement;
  if (theme === "light" || theme === "dark") {
    root.dataset.theme = theme;
  } else {
    delete root.dataset.theme;
  }
  void api.setWindowButtonsTheme(theme);
  if (persist) writeStorage(STORAGE_KEYS.theme, theme);
}

export function toggleQuickTheme() {
  const root = document.documentElement;
  const isDark =
    root.dataset.theme === "dark" ||
    (!root.dataset.theme && window.matchMedia("(prefers-color-scheme: dark)").matches);
  applyTheme(isDark ? "light" : "dark", true);
}

export function applyAccent(accent, persist = true) {
  state.prefs.accent = accent;
  const root = document.documentElement;
  if (accent && accent !== DEFAULT_ACCENT) {
    root.dataset.accent = accent;
  } else {
    delete root.dataset.accent;
  }
  if (persist) writeStorage(STORAGE_KEYS.accent, accent);
}

export async function applyZoom(factor, persist = true) {
  const applied = await api.setZoom(factor);
  state.prefs.zoom = applied;
  if (persist) writeStorage(STORAGE_KEYS.zoom, applied);
  return applied;
}

export async function stepZoom(delta) {
  const { defaultZoom, zoomLevels } = state.meta;
  if (delta === 0) return applyZoom(defaultZoom);
  const index = zoomLevels.indexOf(state.prefs.zoom);
  const next = Math.max(0, Math.min(zoomLevels.length - 1, index + delta));
  return applyZoom(zoomLevels[next]);
}
