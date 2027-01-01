// Settings view: appearance (theme + accent), native zoom, updates, links, and environment diagnostics.
import { api } from "../api.js";
import { state, THEMES, ACCENTS, applyTheme, applyAccent, applyZoom, setAutoUpdate } from "../store.js";
import { $, esc, errText, copyText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus } from "../components/status.js";
import { setRefreshing, positionThumb } from "../components/header.js";

export function mountSettings() {
  const host = $("#view-settings");
  host.innerHTML = `
    <div class="seg sub-tabs" role="tablist" aria-label="设置分区">
      <button type="button" role="tab" id="set-general" data-set-tab="general" aria-controls="settings-panel"><span class="nav-ic" aria-hidden="true">${ICONS.navSettings}</span><span>通用</span></button>
      <button type="button" role="tab" id="set-shortcuts" data-set-tab="shortcuts" aria-controls="settings-panel"><span class="nav-ic" aria-hidden="true">${ICONS.keyboard}</span><span>快捷键</span></button>
      <button type="button" role="tab" id="set-diagnostics" data-set-tab="diagnostics" aria-controls="settings-panel"><span class="nav-ic" aria-hidden="true">${ICONS.pulse}</span><span>环境诊断</span></button>
    </div>
    <div id="settings-panel" role="tabpanel"></div>
  `;
  const tabs = $(".sub-tabs", host);
  tabs.addEventListener("keydown", (e) => {
    const buttons = tabs.querySelectorAll("[role=tab]");
    const next = {
      ArrowLeft: e.target.previousElementSibling || buttons[buttons.length - 1],
      ArrowRight: e.target.nextElementSibling || buttons[0],
      Home: buttons[0],
      End: buttons[buttons.length - 1],
    }[e.key];
    if (!next) return;
    e.preventDefault();
    next.focus();
    next.click();
  });
  host.addEventListener("click", handleSettingsClick);
  renderSettings();
}

export async function checkUpdate(automatic = false) {
  if (state.checkingUpdate || state.installingUpdate || state.updateInfo?.installed) return;
  state.checkingUpdate = true;
  state.updateInfo = null;
  renderSettings();
  try {
    state.updateInfo = await api.checkUpdate();
  } catch (err) {
    if (!automatic) showStatus(errText(err), "err");
  } finally {
    state.checkingUpdate = false;
    renderSettings();
  }
  if (automatic && state.prefs.autoUpdate && state.updateInfo?.canInstall) await installUpdate();
}

async function installUpdate() {
  if (!state.updateInfo?.canInstall || state.installingUpdate) return;
  state.installingUpdate = true;
  renderSettings();
  try {
    state.updateInfo = await api.installUpdate();
    if (state.updateInfo.installed) showStatus(state.updateInfo.message);
  } catch (err) {
    showStatus(errText(err), "err");
  } finally {
    state.installingUpdate = false;
    renderSettings();
  }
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

function syncPreferenceControls() {
  const panel = $("#settings-panel");
  if (!panel) return false;
  const themeButtons = panel.querySelectorAll("[data-pref-theme]");
  const accentButtons = panel.querySelectorAll("[data-pref-accent]");
  const zoomButtons = panel.querySelectorAll("[data-pref-zoom]");
  if (!themeButtons.length || !accentButtons.length || !zoomButtons.length) return false;

  themeButtons.forEach((btn) => {
    const on = btn.dataset.prefTheme === state.prefs.theme;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-pressed", String(on));
  });
  accentButtons.forEach((btn) => {
    const on = btn.dataset.prefAccent === state.prefs.accent;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-pressed", String(on));
  });
  zoomButtons.forEach((btn) => {
    const on = Number(btn.dataset.prefZoom) === state.prefs.zoom;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-pressed", String(on));
  });
  return true;
}

export function renderSettings() {
  const panel = $("#settings-panel");
  if (!panel) return;
  const { settingsTab, meta } = state;
  document.querySelectorAll("[data-set-tab]").forEach((btn) => {
    const selected = btn.dataset.setTab === settingsTab;
    btn.classList.toggle("on", selected);
    btn.setAttribute("aria-selected", String(selected));
    btn.tabIndex = selected ? 0 : -1;
  });
  panel.setAttribute("aria-labelledby", `set-${settingsTab}`);
  if (settingsTab === "shortcuts") {
    panel.innerHTML = renderShortcutsTab(meta);
  } else if (settingsTab === "diagnostics") {
    panel.innerHTML = renderDiagnosticsTab(meta);
  } else {
    panel.innerHTML = renderGeneralTab(meta);
  }
}

function renderGeneralTab(meta) {
  const themeButtons = THEMES.map(
    (t) =>
      `<button type="button" data-pref-theme="${t.id}" aria-pressed="${state.prefs.theme === t.id}" class="${state.prefs.theme === t.id ? "on" : ""}">${t.label}</button>`
  ).join("");

  const accentSwatches = ACCENTS.map(
    (a) =>
      `<button type="button" class="swatch ${state.prefs.accent === a.id ? "on" : ""}" data-pref-accent="${a.id}" title="${a.label}" aria-label="${a.label}" aria-pressed="${state.prefs.accent === a.id}"></button>`
  ).join("");

  const zoomButtons = (meta?.zoomLevels ?? []).map((z) => {
    const on = state.prefs.zoom === z;
    return `<button type="button" data-pref-zoom="${z}" aria-pressed="${on}" class="${on ? "on" : ""}">${Math.round(z * 100)}%</button>`;
  }).join("");

  const versionLine = meta ? `版本 ${meta.version} · ${meta.os}/${meta.arch}` : "版本信息加载中…";
  const update = state.updateInfo;
  const updateMsg = state.installingUpdate ? `正在下载并安装 v${update.latestVersion}…` : update?.message;
  let updateAction = "";
  if (update?.installed) {
    updateAction = '<button type="button" class="pill-btn primary" data-set-action="restart-updated">立即重启</button>';
  } else if (state.installingUpdate) {
    updateAction = `<button type="button" class="pill-btn btn-spin" disabled>${ICONS.refresh}<span>安装中…</span></button>`;
  } else {
    if (update?.canInstall) {
      updateAction = `<button type="button" class="pill-btn primary" data-set-action="install-update">${ICONS.download}<span>安装新版</span></button>`;
    } else if (update?.available && update.downloadUrl) {
      updateAction = `<button type="button" class="pill-btn primary" data-set-action="open-download">${ICONS.download}<span>手动下载</span></button>`;
    }
    updateAction += `<button type="button" class="pill-btn ${state.checkingUpdate ? "btn-spin" : ""}" data-set-action="check-update" ${state.checkingUpdate ? "disabled" : ""}>
      ${state.checkingUpdate ? `${ICONS.refresh}<span>检查中…</span>` : "<span>检查更新</span>"}
    </button>`;
  }

  const hasWebsite = Boolean(meta?.websiteUrl);

  return `
    <div class="section-head"><span class="label">外观与显示</span></div>
    <div class="list">
      <div class="row pref-row">
        <span class="pref-ic" aria-hidden="true">${ICONS.appearance}</span>
        <div class="who">
          <div class="name">外观模式</div>
        </div>
        <div class="choice-seg" role="group" aria-label="外观模式">${themeButtons}</div>
      </div>

      <div class="row pref-row">
        <span class="pref-ic" aria-hidden="true">${ICONS.palette}</span>
        <div class="who">
          <div class="name">强调色</div>
        </div>
        <div class="accent-pick" role="group" aria-label="强调色">${accentSwatches}</div>
      </div>

      <div class="row pref-row">
        <span class="pref-ic" aria-hidden="true">${ICONS.zoom}</span>
        <div class="who">
          <div class="name">界面缩放</div>
        </div>
        <div class="choice-seg zoom-pick" role="group" aria-label="界面缩放">${zoomButtons}</div>
      </div>
    </div>

    <div class="section-head"><span class="label">关于与更新</span></div>
    <div class="list">
      <div class="row pref-row">
        <span class="pref-ic" aria-hidden="true">${ICONS.spark}</span>
        <div class="who">
          <div class="name">${esc(meta?.name || document.title)}</div>
          <div class="sub" id="about-version">${esc(versionLine)}</div>
          ${updateMsg ? `<div role="status" class="update-hint ${update?.available || update?.installed ? "avail" : ""}">${esc(updateMsg)}</div>` : ""}
        </div>
        <div class="head-actions">${updateAction}</div>
      </div>

      ${meta?.autoUpdate ? `
        <div class="row pref-row">
          <span class="pref-ic" aria-hidden="true">${ICONS.download}</span>
          <div class="who">
            <div class="name">启动时自动更新</div>
            <div class="sub">后台安装正式版，下次启动生效</div>
          </div>
          <div class="choice-seg" role="group" aria-label="启动时自动更新">
            ${[true, false].map((enabled) => `<button type="button" data-auto-update="${enabled}" aria-pressed="${state.prefs.autoUpdate === enabled}" class="${state.prefs.autoUpdate === enabled ? "on" : ""}" ${state.installingUpdate ? "disabled" : ""}>${enabled ? "开" : "关"}</button>`).join("")}
          </div>
        </div>` : ""}

      <div class="row pref-row link-row">
        <span class="pref-ic" aria-hidden="true">${ICONS.globe}</span>
        <div class="who">
          <div class="name">官方网站</div>
        </div>
        <button type="button" class="pill-btn external" data-set-action="open-website" ${hasWebsite ? "" : "disabled"} title="${hasWebsite ? "在默认浏览器打开官网" : "官网上线后将在此开放直达"}">
          ${ICONS.externalArrow}<span>打开官网</span>
        </button>
      </div>

      <div class="row pref-row link-row">
        <span class="pref-ic" aria-hidden="true">${ICONS.gitRepo}</span>
        <div class="who">
          <div class="name">开源仓库</div>
        </div>
        <button type="button" class="pill-btn external" data-set-action="open-repo" title="在默认浏览器打开开源仓库">${ICONS.externalArrow}<span>打开仓库</span></button>
      </div>
    </div>

    <div class="section-head"><span class="label">鸣谢</span></div>
    <div class="list">
      <div class="row pref-row link-row">
        <span class="ack-mark" aria-hidden="true">
          <img class="img-light" src="/assets/dela-mark-light.png" alt="" width="32" height="32" />
          <img class="img-dark" src="/assets/dela-mark-dark.png" alt="" width="32" height="32" />
        </span>
        <div class="who">
          <div class="name">Dela</div>
          <div class="sub">专为交大在校生打造的开源桌面 Agent</div>
        </div>
        <button type="button" class="pill-btn external" data-set-action="open-dela" title="在默认浏览器打开 Dela 官网">
          ${ICONS.externalArrow}<span>访问官网</span>
        </button>
      </div>
    </div>

    <p class="after-note">${ICONS.shield}<span>上海交通大学校园服务本地 MCP Server（非官方）· 凭据仅加密存于本机钥匙串。</span></p>
  `;
}

function renderShortcutsTab(meta) {
  const modifier = meta?.os === "darwin" ? "⌘" : "Ctrl";
  const groups = [
    {
      title: "导航与视图",
      items: [
        { label: "切换到校园服务", combos: [[modifier, "1"]] },
        { label: "切换到「接入 Agent」", combos: [[modifier, "2"]] },
        { label: "切换到校园网址", combos: [[modifier, "3"]] },
        { label: "切换到设置", combos: [[modifier, "4"], [modifier, ","]] },
        { label: "切换导航或设置标签", note: "聚焦标签栏时", combos: [["←", "→"]] },
      ],
    },
    {
      title: "显示与交互",
      items: [
        { label: "放大界面", combos: [[modifier, "+"]] },
        { label: "缩小界面", combos: [[modifier, "−"]] },
        { label: "重置界面缩放", combos: [[modifier, "0"]] },
        { label: "聚焦搜索框", note: "在校园服务或校园网址页", combos: [["/"], [modifier, "K"]] },
        { label: "清空工具搜索或收起服务面板", combos: [["Esc"]] },
      ],
    },
  ];

  return groups
    .map(
      (g) => `
        <div class="section-head"><span class="label">${esc(g.title)}</span></div>
        <div class="list">
          ${g.items
            .map((item) => {
              const keysHTML = item.combos
                .map(
                  (combo) =>
                    `<span class="shortcut-combo">${combo.map((k) => `<kbd>${esc(k)}</kbd>`).join("")}</span>`
                )
                .join('<span class="key-sep">/</span>');
              return `
                <div class="row shortcut-row">
                  <div class="who">
                    <div class="name">${esc(item.label)}</div>
                    ${item.note ? `<div class="sub">${esc(item.note)}</div>` : ""}
                  </div>
                  <div class="shortcut-keys">${keysHTML}</div>
                </div>
              `;
            })
            .join("")}
        </div>
      `
    )
    .join("");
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
        <span class="section-ic" aria-hidden="true">${ICONS.navAgents}</span>
        <span class="kv-k">程序路径</span>
        <code class="kv-v" title="${esc(cmd)}">${esc(cmd)}</code>
        <button type="button" class="text-btn quiet" data-copy-val="${esc(cmd)}" aria-label="复制程序路径" title="复制程序路径">${ICONS.copy}<span>复制</span></button>
      </div>
      <div class="row kv-row">
        <span class="section-ic" aria-hidden="true">${ICONS.code}</span>
        <span class="kv-k">MCP 命令</span>
        <code class="kv-v" title="${esc(mcpCmd)}">${esc(mcpCmd)}</code>
        <button type="button" class="text-btn quiet" data-copy-val="${esc(mcpCmd)}" aria-label="复制 MCP 命令" title="复制 MCP 命令">${ICONS.copy}<span>复制</span></button>
      </div>
      <div class="row kv-row">
        <span class="section-ic" aria-hidden="true">${ICONS.folder}</span>
        <span class="kv-k">数据目录</span>
        <code class="kv-v" title="${esc(dataHome)}">${esc(dataHome)}</code>
        <button type="button" class="text-btn quiet" data-copy-val="${esc(dataHome)}" aria-label="复制数据目录" title="复制数据目录">${ICONS.copy}<span>复制</span></button>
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
    if (!syncPreferenceControls()) renderSettings();
    return;
  }

  const accentBtn = e.target.closest("[data-pref-accent]");
  if (accentBtn) {
    applyAccent(accentBtn.dataset.prefAccent, true);
    if (!syncPreferenceControls()) renderSettings();
    return;
  }

  const zoomBtn = e.target.closest("[data-pref-zoom]");
  if (zoomBtn) {
    try {
      const applied = await applyZoom(Number(zoomBtn.dataset.prefZoom), true);
      positionThumb(true);
      if (!syncPreferenceControls()) renderSettings();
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

  const auto = e.target.closest("[data-auto-update]");
  if (auto) {
    setAutoUpdate(auto.dataset.autoUpdate === "true");
    renderSettings();
    return;
  }

  const actionBtn = e.target.closest("[data-set-action]");
  if (!actionBtn) return;
  const action = actionBtn.dataset.setAction;

  if (action === "run-doctor") {
    void loadDoctor();
  } else if (action === "check-update") {
    void checkUpdate();
  } else if (action === "install-update") {
    void installUpdate();
  } else if (action === "restart-updated") {
    void api.restartUpdated().catch((err) => showStatus(errText(err), "err"));
  } else if (action === "open-download") {
    const dl = state.updateInfo?.downloadUrl;
    if (dl) void api.openExternal(dl).catch((err) => showStatus(errText(err), "err"));
  } else if (action === "open-website") {
    void api.openWebsite().catch((err) => showStatus(errText(err), "err"));
  } else if (action === "open-dela") {
    const dela = state.meta?.delaUrl || "https://dela.changyo.me";
    void api.openExternal(dela).catch((err) => showStatus(errText(err), "err"));
  } else if (action === "open-repo") {
    const repo = state.meta?.repoUrl;
    if (repo) void api.openExternal(repo).catch((err) => showStatus(errText(err), "err"));
  }
}
