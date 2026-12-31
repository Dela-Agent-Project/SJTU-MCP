// Application bootstrap: mounts modular views, wires shortcuts, hydrates initial state.
import { api } from "./api.js";
import { state, loadPreferences, applyZoom, toggleQuickTheme, stepZoom } from "./store.js";
import { $$, errText } from "./utils/dom.js";
import { showStatus } from "./components/status.js";
import { mountHeader, setHeaderVersion, setActiveNav } from "./components/header.js";
import { mountServices, refreshServices, closeOpenService } from "./views/services.js";
import { mountAgents, loadAgents, setAgentsSnippet } from "./views/agents.js";
import { mountDirectory, loadDirectory } from "./views/directory.js";
import { mountSettings, renderSettings, loadDoctor } from "./views/settings.js";

function switchTab(tab, initial = false) {
  const valid = ["services", "agents", "directory", "settings"];
  const next = valid.includes(tab) ? tab : "services";
  state.activeTab = next;

  $$("main.view").forEach((view) => {
    view.hidden = view.id !== `view-${next}`;
  });
  setActiveNav(next, initial);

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
      if (state.settingsTab === "diagnostics") void loadDoctor();
      else renderSettings();
      break;
  }
}

function bindShortcuts() {
  document.addEventListener("keydown", async (e) => {
    if (e.key === "Escape") {
      closeOpenService();
      return;
    }

    const mod = e.ctrlKey || e.metaKey;
    if (!mod) return;

    if (e.key === ",") {
      e.preventDefault();
      switchTab("settings");
    } else if (e.key === "=" || e.key === "+") {
      e.preventDefault();
      const applied = await stepZoom(1);
      if (state.activeTab === "settings") renderSettings();
      showStatus(`缩放 ${Math.round(applied * 100)}%`);
    } else if (e.key === "-") {
      e.preventDefault();
      const applied = await stepZoom(-1);
      if (state.activeTab === "settings") renderSettings();
      showStatus(`缩放 ${Math.round(applied * 100)}%`);
    } else if (e.key === "0") {
      e.preventDefault();
      const applied = await stepZoom(0);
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
  bindShortcuts();

  try {
    const meta = await api.meta();
    state.meta = meta;
    setHeaderVersion(meta.version);
    setAgentsSnippet(meta.configSnippet);
    renderSettings();

    if (Math.abs(state.prefs.zoom - 1.0) > 0.01) {
      await applyZoom(state.prefs.zoom, false);
    }

    switchTab(meta.initialTab || "services", true);
    void refreshServices();
    void loadAgents();
  } catch (err) {
    showStatus(errText(err), "err");
  }
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", () => void boot(), { once: true });
} else {
  void boot();
}
