// Application bootstrap: mounts modular views, wires shortcuts, hydrates initial state.
import { api } from "./api.js";
import { state, loadPreferences, applyZoom, toggleQuickTheme, stepZoom } from "./store.js";
import { $, $$, errText } from "./utils/dom.js";
import { showStatus } from "./components/status.js";
import { mountHeader, setActiveNav, setHeaderScrolled, positionThumb } from "./components/header.js";
import { mountServices, refreshServices, closeOpenService } from "./views/services.js";
import { mountAgents, loadAgents, setAgentsSnippet } from "./views/agents.js";
import { mountDirectory, loadDirectory } from "./views/directory.js";
import { mountSettings, renderSettings, loadDoctor, checkUpdate } from "./views/settings.js";

const TAB_ORDER = ["services", "agents", "directory", "settings"];

function syncHeaderScroll() {
  const activeView = $(`#view-${state.activeTab}`);
  setHeaderScrolled((activeView?.scrollTop || 0) > 2);
}

function switchTab(tab, initial = false) {
  const next = TAB_ORDER.includes(tab) ? tab : "services";
  state.activeTab = next;

  $$("main.view").forEach((view) => {
    view.hidden = view.id !== `view-${next}`;
  });
  setActiveNav(next, initial);
  syncHeaderScroll();

  if (next === "agents" && state.agents.length === 0) void loadAgents();
  if (next === "directory" && state.directoryItems.length === 0) void loadDirectory();
  if (next === "settings") {
    renderSettings();
    if (state.settingsTab === "diagnostics" && !state.doctorReport) void loadDoctor();
  }
}

function handleRefresh() {
  switch (state.activeTab) {
    case "services":
      void refreshServices();
      break;
    case "agents":
      void loadAgents(true);
      break;
    case "directory":
      void loadDirectory();
      break;
    case "settings":
      if (state.settingsTab === "diagnostics") {
        void loadDoctor();
      } else {
        renderSettings();
        showStatus(state.settingsTab === "shortcuts" ? "快捷键列表已是最新" : "设置已是最新");
      }
      break;
  }
}

function isEditableTarget(el) {
  if (!el) return false;
  const tag = el.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || el.isContentEditable;
}

function bindShortcuts() {
  document.addEventListener("keydown", async (e) => {
    if (e.isComposing) return;
    if (e.key === "Escape") {
      if (state.activeTab === "services" && $("#tool-search")?.value) {
        e.preventDefault();
        $("#btn-clear-tools").click();
        return;
      }
      closeOpenService();
      return;
    }

    const mod = e.ctrlKey || e.metaKey;
    if ((!mod && e.key === "/" && !isEditableTarget(e.target)) || (mod && (e.key === "k" || e.key === "K"))) {
      if (state.activeTab === "directory" || (state.activeTab === "services" && !isEditableTarget(e.target))) {
        e.preventDefault();
        $(state.activeTab === "directory" ? "#directory-search" : "#tool-search")?.focus();
      }
      return;
    }
    if (!mod) return;

    const digit = Number(e.key);
    if (digit >= 1 && digit <= TAB_ORDER.length && !e.shiftKey && !e.altKey) {
      e.preventDefault();
      switchTab(TAB_ORDER[digit - 1]);
      return;
    }

    if (e.key === ",") {
      e.preventDefault();
      switchTab("settings");
    } else if (e.key === "=" || e.key === "+") {
      e.preventDefault();
      const applied = await stepZoom(1);
      positionThumb(true);
      if (state.activeTab === "settings") renderSettings();
      showStatus(`缩放 ${Math.round(applied * 100)}%`);
    } else if (e.key === "-") {
      e.preventDefault();
      const applied = await stepZoom(-1);
      positionThumb(true);
      if (state.activeTab === "settings") renderSettings();
      showStatus(`缩放 ${Math.round(applied * 100)}%`);
    } else if (e.key === "0") {
      e.preventDefault();
      const applied = await stepZoom(0);
      positionThumb(true);
      if (state.activeTab === "settings") renderSettings();
      showStatus(`缩放已重置为 ${Math.round(applied * 100)}%`);
    }
  });
}

async function boot() {
  loadPreferences();

  mountHeader({
    onTab: (tab) => switchTab(tab),
    onRefresh: handleRefresh,
    onToggleTheme: () => {
      toggleQuickTheme();
      if (state.activeTab === "settings") renderSettings();
    },
  });
  mountServices({ onJumpAgents: () => switchTab("agents") });
  mountAgents();
  mountDirectory();
  mountSettings();

  // A second launch can request a tab while the first window is still loading.
  let requestedTab;
  api.onOpenTab((tab) => {
    requestedTab = tab;
    if (state.meta) switchTab(tab);
  });

  $$("main.view").forEach((view) => {
    view.addEventListener("scroll", syncHeaderScroll, { passive: true });
  });

  try {
    const meta = await api.meta();
    state.meta = meta;
    await applyZoom(state.prefs.zoom ?? meta.defaultZoom, false);
    bindShortcuts();
    setAgentsSnippet();
    renderSettings();

    switchTab(requestedTab || meta.initialTab || "services", true);
    if (meta.installWarning) showStatus(meta.installWarning, "err");
    void refreshServices();
    void loadAgents();
    if (meta.autoUpdate && state.prefs.autoUpdate) void checkUpdate(true);
  } catch (err) {
    showStatus(errText(err), "err");
  }
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", () => void boot(), { once: true });
} else {
  void boot();
}
