// Settings view: appearance (theme + accent), native zoom, updates, links, and environment diagnostics.
import { api } from "../api.js";
import { state, THEMES, ACCENTS, ZOOM_LEVELS, applyTheme, applyAccent, applyZoom } from "../store.js";
import { $, esc, errText, copyText } from "../utils/dom.js";
import { showStatus } from "../components/status.js";
import { setRefreshing } from "../components/header.js";

export function mountSettings() {
  const host = $("#view-settings");
  host.addEventListener("click", handleSettingsClick);
  renderSettings();
}

export async function loadDoctor() {
  setRefreshing(true);
  try {
    state.doctorReport = await api.runDoctor();
    renderSettings();
  } catch (err) {
    showStatus(errText(err), "err");
  } finally {
    setRefreshing(false);
  }
}

export function renderSettings() {
  const host = $("#view-settings");
  if (!host) return;
  const sub = state.settingsTab;
  const meta = state.meta;

  host.innerHTML = `
    <div class="sub-tabs" role="tablist" aria-label="设置分区">
      <button type="button" role="tab" data-set-tab="general" class="${sub === "general" ? "on" : ""}" aria-selected="${sub === "general"}">通用</button>
      <button type="button" role="tab" data-set-tab="diagnostics" class="${sub === "diagnostics" ? "on" : ""}" aria-selected="${sub === "diagnostics"}">环境诊断</button>
    </div>
    ${sub === "general" ? renderGeneralTab(meta) : renderDiagnosticsTab(meta)}
  `;
}

function renderGeneralTab(meta) {
  const themeButtons = THEMES.map(
    (t) =>
      `<button type="button" data-pref-theme="${t.id}" class="${state.prefs.theme === t.id ? "on" : ""}">${t.label}</button>`
  ).join("");

  const accentSwatches = ACCENTS.map(
    (a) =>
      `<button type="button" class="swatch ${state.prefs.accent === a.id ? "on" : ""}" style="--sw:${a.color}" data-pref-accent="${a.id}" title="${a.label}" aria-label="${a.label}" aria-pressed="${state.prefs.accent === a.id}"></button>`
  ).join("");

  const zoomButtons = ZOOM_LEVELS.map((z) => {
    const on = Math.abs(state.prefs.zoom - z) < 0.02;
    return `<button type="button" data-pref-zoom="${z}" class="${on ? "on" : ""}">${Math.round(z * 100)}%</button>`;
  }).join("");

  const versionLine = meta ? `版本 ${meta.version} · ${meta.os}/${meta.arch}` : "版本信息加载中…";
  const updateMsg = state.updateInfo?.message
    ? `<div class="update-hint ${state.updateInfo.available ? "avail" : ""}">${esc(state.updateInfo.message)}</div>`
    : "";

  const hasWebsite = Boolean(meta?.websiteUrl);
  const websiteSub = hasWebsite ? meta.websiteUrl.replace(/^https:\/\//, "").replace(/\/$/, "") : "官网地址待配置";
  const repoLabel = (meta?.repoUrl || "https://github.com/Dela-Agent-Project/SJTU-MCP").replace(/^https:\/\//, "");

  return `
    <div class="section-head"><span class="label">外观与显示</span></div>
    <div class="list">
      <div class="row pref-row">
        <div class="who">
          <div class="name">外观模式</div>
          <div class="sub">浅色、深色或跟随系统</div>
        </div>
        <div class="choice-seg" role="radiogroup" aria-label="外观模式">${themeButtons}</div>
      </div>

      <div class="row pref-row">
        <div class="who">
          <div class="name">强调色</div>
          <div class="sub">用于主按钮、链接与焦点状态</div>
        </div>
        <div class="accent-pick" role="radiogroup" aria-label="强调色">${accentSwatches}</div>
      </div>

      <div class="row pref-row">
        <div class="who">
          <div class="name">界面缩放</div>
          <div class="sub">原生 DPI 缩放，支持 Ctrl + / − / 0 快捷调整</div>
        </div>
        <div class="choice-seg" role="radiogroup" aria-label="界面缩放">${zoomButtons}</div>
      </div>
    </div>

    <div class="section-head"><span class="label">关于与更新</span></div>
    <div class="list">
      <div class="row pref-row">
        <div class="who">
          <div class="name">sjtu-mcp</div>
          <div class="sub">${esc(versionLine)}</div>
          ${updateMsg}
        </div>
        <div class="head-actions">
          ${
            state.updateInfo?.available && state.updateInfo?.downloadUrl
              ? `<button type="button" class="pill-btn primary" data-set-action="open-download">下载 v${esc(state.updateInfo.latestVersion)} ↗</button>`
              : ""
          }
          <button type="button" class="pill-btn" data-set-action="check-update" ${state.checkingUpdate ? "disabled" : ""}>
            ${state.checkingUpdate ? "检查中…" : "检查更新"}
          </button>
        </div>
      </div>

      <div class="row pref-row">
        <div class="who">
          <div class="name">官方网站</div>
          <div class="sub">${esc(websiteSub)}</div>
        </div>
        <button type="button" class="pill-btn" data-set-action="open-website" ${hasWebsite ? "" : "disabled"} title="${hasWebsite ? "在默认浏览器打开官网" : "官网上线后将在此开放直达"}">
          访问官网 ↗
        </button>
      </div>

      <div class="row pref-row">
        <div class="who">
          <div class="name">开源仓库</div>
          <div class="sub mono">${esc(repoLabel)}</div>
        </div>
        <button type="button" class="pill-btn" data-set-action="open-repo">打开 ↗</button>
      </div>
    </div>

    <p class="after-note">上海交通大学校园服务本地 MCP Server（非官方）· 凭据仅加密存于本机钥匙串。</p>
  `;
}

function renderDiagnosticsTab(meta) {
  const checks = state.doctorReport?.checks || [];
  const checksHTML = checks.length
    ? checks
        .map(
          (c) => `
            <div class="row">
              <div class="who">
                <div class="name">${esc(c.label)}</div>
                <div class="sub">${esc(c.message)}</div>
              </div>
              <span class="ind ${c.ok ? "ok" : "err"}">
                <span class="dot"></span>
                <span>${c.ok ? "正常" : "异常"}</span>
              </span>
            </div>
          `
        )
        .join("")
    : '<div class="empty-row">正在检查本机运行环境…</div>';

  const cmd = meta?.command || "";
  const mcpCmd = `${cmd || "sjtu-mcp"} ${(meta?.args || ["mcp"]).join(" ")}`;
  const dataHome = meta?.dataHome || "";

  return `
    <div class="section-head">
      <span class="label">运行环境</span>
      <button type="button" class="text-btn" data-set-action="run-doctor">重新检查</button>
    </div>
    <div class="list" id="doctor-checks">${checksHTML}</div>

    <div class="section-head"><span class="label">路径与命令</span></div>
    <div class="list">
      <div class="row kv-row">
        <span class="kv-k">程序路径</span>
        <code class="kv-v">${esc(cmd)}</code>
        <button type="button" class="text-btn quiet" data-copy-val="${esc(cmd)}">复制</button>
      </div>
      <div class="row kv-row">
        <span class="kv-k">MCP 命令</span>
        <code class="kv-v">${esc(mcpCmd)}</code>
        <button type="button" class="text-btn quiet" data-copy-val="${esc(mcpCmd)}">复制</button>
      </div>
      <div class="row kv-row">
        <span class="kv-k">数据目录</span>
        <code class="kv-v">${esc(dataHome)}</code>
        <button type="button" class="text-btn quiet" data-copy-val="${esc(dataHome)}">复制</button>
      </div>
    </div>
  `;
}

async function handleSettingsClick(e) {
  const tabBtn = e.target.closest("[data-set-tab]");
  if (tabBtn) {
    state.settingsTab = tabBtn.dataset.setTab;
    renderSettings();
    if (state.settingsTab === "diagnostics" && !state.doctorReport) {
      void loadDoctor();
    }
    return;
  }

  const themeBtn = e.target.closest("[data-pref-theme]");
  if (themeBtn) {
    applyTheme(themeBtn.dataset.prefTheme, true);
    renderSettings();
    return;
  }

  const accentBtn = e.target.closest("[data-pref-accent]");
  if (accentBtn) {
    applyAccent(accentBtn.dataset.prefAccent, true);
    renderSettings();
    return;
  }

  const zoomBtn = e.target.closest("[data-pref-zoom]");
  if (zoomBtn) {
    try {
      const applied = await applyZoom(Number(zoomBtn.dataset.prefZoom), true);
      renderSettings();
      showStatus(`缩放已设为 ${Math.round(applied * 100)}%`);
    } catch (err) {
      showStatus(errText(err), "err");
    }
    return;
  }

  const copyBtn = e.target.closest("[data-copy-val]");
  if (copyBtn) {
    if (copyBtn.dataset.copyVal) void copyText(copyBtn.dataset.copyVal, "已复制");
    return;
  }

  const actionBtn = e.target.closest("[data-set-action]");
  if (!actionBtn) return;
  const action = actionBtn.dataset.setAction;

  if (action === "run-doctor") {
    void loadDoctor();
  } else if (action === "check-update") {
    state.checkingUpdate = true;
    renderSettings();
    try {
      state.updateInfo = await api.checkUpdate();
    } catch (err) {
      showStatus(errText(err), "err");
    } finally {
      state.checkingUpdate = false;
      renderSettings();
    }
  } else if (action === "open-download") {
    const dl = state.updateInfo?.downloadUrl;
    if (dl) void api.openExternal(dl).catch((err) => showStatus(errText(err), "err"));
  } else if (action === "open-website") {
    void api.openWebsite().catch((err) => showStatus(errText(err), "err"));
  } else if (action === "open-repo") {
    const repo = state.meta?.repoUrl;
    if (repo) void api.openExternal(repo).catch((err) => showStatus(errText(err), "err"));
  }
}
