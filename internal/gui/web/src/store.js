// Central UI state and local preference persistence (theme, accent color, zoom).
import { api } from "./api.js";

const STORAGE_KEYS = {
  theme: "sjtu-mcp:theme",
  accent: "sjtu-mcp:accent",
  zoom: "sjtu-mcp:zoom",
};

export const THEMES = [
  { id: "system", label: "跟随系统" },
  { id: "light", label: "浅色" },
  { id: "dark", label: "深色" },
];

export const ACCENTS = [
  { id: "graphite", label: "石墨", color: "#52525b" },
  { id: "indigo", label: "靛蓝", color: "#4f46e5" },
  { id: "blue", label: "蔚蓝", color: "#0071e3" },
  { id: "emerald", label: "青绿", color: "#15803d" },
  { id: "crimson", label: "绯红", color: "#a61c2b" },
];

export const ZOOM_LEVELS = [0.9, 1.0, 1.1, 1.25];

export const state = {
  meta: null,
  activeTab: "services",
  settingsTab: "general", // "general" | "diagnostics"

  prefs: {
    theme: "system",
    accent: "graphite",
    zoom: 1.0,
  },

  serviceStates: {},
  loadingServices: false,
  openService: null,
  openServiceMode: "auto", // "auto" | "connect"
  serviceMsg: {},
  shuiyuanAgreed: false,
  shuiyuanStarted: false,
  busyService: null,

  agents: [],
  selectedAgents: new Set(),
  importOutcomes: {},
  agentsFoldOpen: false,

  directoryItems: [],
  doctorReport: null,
  updateInfo: null,
  checkingUpdate: false,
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

  const accent = readStorage(STORAGE_KEYS.accent, "graphite");
  state.prefs.accent = ACCENTS.some((a) => a.id === accent) ? accent : "graphite";

  const zoom = Number(readStorage(STORAGE_KEYS.zoom, "1"));
  state.prefs.zoom = Number.isFinite(zoom) && zoom >= 0.75 && zoom <= 1.5 ? zoom : 1.0;

  applyTheme(state.prefs.theme, false);
  applyAccent(state.prefs.accent, false);
}

export function applyTheme(theme, persist = true) {
  state.prefs.theme = theme;
  const root = document.documentElement;
  if (theme === "light" || theme === "dark") {
    root.dataset.theme = theme;
  } else {
    delete root.dataset.theme;
  }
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
  if (accent && accent !== "graphite") {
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
  const idx = ZOOM_LEVELS.findIndex((z) => Math.abs(z - state.prefs.zoom) < 0.02);
  let next;
  if (delta === 0) {
    next = 1.0;
  } else if (idx >= 0) {
    const target = Math.max(0, Math.min(ZOOM_LEVELS.length - 1, idx + delta));
    next = ZOOM_LEVELS[target];
  } else {
    next = Math.max(0.75, Math.min(1.5, Math.round((state.prefs.zoom + delta * 0.1) * 100) / 100));
  }
  return applyZoom(next, true);
}
