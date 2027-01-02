// AI Agents integration view: detected clients first, undetected folded, plus manual JSON snippet.
import { api } from "../api.js";
import { state } from "../store.js";
import { $, $$, esc, errText, copyText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus } from "../components/status.js";
import { setRefreshing } from "../components/header.js";

const qoderIcon = { src: "agents/qoder-color.svg", tone: "qoder" };
const traeIcon = { src: "agents/trae-color.svg" };
const AGENT_ICONS = {
  Codex: { src: "agents/codex-color.svg" },
  "Claude Code": { src: "agents/claudecode-color.svg" },
  "MiniMax Code": { src: "agents/minimax-color.svg" },
  Dela: { src: "dela-mark-light.png", dark: "dela-mark-dark.png" },
  "DeepSeek Harness": { src: "agents/deepseek-harness.svg", dark: "agents/deepseek-harness-dark.svg" },
  ZCode: { src: "agents/zcode.png" },
  WorkBuddy: { src: "agents/workbuddy-color.svg" },
  Qoder: qoderIcon,
  "Qoder CN": qoderIcon,
  "Trae CN": traeIcon,
  Trae: traeIcon,
  OpenCode: { src: "agents/opencode.svg", dark: "agents/opencode-dark.svg" },
  "Gemini CLI": { src: "agents/geminicli-color.svg" },
  Antigravity: { src: "agents/antigravity-color.svg" },
  Cursor: { src: "agents/cursor.svg", tone: "mono" },
  "GitHub Copilot CLI": { src: "agents/githubcopilot.svg", tone: "mono" },
};

function renderAgentIcon(name) {
  const icon = AGENT_ICONS[name];
  if (!icon?.src) return "";
  const image = (src, cls = "") =>
    `<img class="agent-icon ${cls}" src="/assets/${src}" alt="" draggable="false" />`;
  return icon.dark
    ? image(icon.src, "img-light") + image(icon.dark, "img-dark")
    : image(icon.src, icon.tone);
}

export function mountAgents() {
  const host = $("#view-agents");
  host.innerHTML = `
    <div class="notice-banner" id="install-warning" role="alert" hidden></div>
    <fieldset class="list agent-scope" id="agent-scope" aria-label="工具范围" disabled>
      <div class="row">
        <div class="who">
          <div class="name">工具范围 <span class="head-note" id="scope-count"></span></div>
          <div class="sub" id="scope-note" aria-live="polite"></div>
          <div class="sub warn" id="trae-scope-note" role="status" hidden></div>
        </div>
        <div class="choice-seg" role="group" aria-label="选择工具范围">
          <button type="button" data-scope="all">全部</button>
          <button type="button" data-scope="accounts">仅账号</button>
          <button type="button" data-scope="public">仅公开</button>
          <button type="button" data-scope="custom" aria-controls="scope-options">自选</button>
        </div>
      </div>
      <div id="scope-options" hidden></div>
    </fieldset>
    <div class="row-head">
      <span id="agents-summary" class="head-note">正在扫描本机客户端…</span>
      <div class="head-actions">
        <button type="button" class="text-btn" id="btn-select-detected">全选已检测</button>
        <button type="button" class="pill-btn primary" id="btn-import-agents" disabled>写入配置</button>
      </div>
    </div>

    <div class="list" id="agents-list"></div>

    <div class="code-card">
      <div class="code-card-head">
        <button type="button" class="code-card-toggle" id="btn-toggle-snippet" aria-expanded="false" aria-controls="code-snippet-wrap" title="展开或收起手动配置 JSON">
          ${ICONS.chev}
          ${ICONS.code}
          <span class="label">手动配置 JSON</span>
          <span class="code-card-hint" id="snippet-toggle-hint">展开预览</span>
        </button>
        <button type="button" class="text-btn" id="btn-copy-snippet" disabled title="复制当前手动配置 JSON">${ICONS.copy}<span>复制</span></button>
      </div>
      <div class="fold-wrap code-box-wrap" id="code-snippet-wrap">
        <div class="fold-inner">
          <pre class="code-box" id="config-snippet"></pre>
        </div>
      </div>
    </div>
  `;

  const scope = $("#agent-scope", host);
  scope.addEventListener("click", (e) => {
    const button = e.target.closest("button[data-scope]");
    if (!button || state.importingAgents || state.agentScope === button.dataset.scope) return;
    state.agentScope = button.dataset.scope;
    updateScope();
  });
  scope.addEventListener("change", () => updateScope());

  const list = $("#agents-list", host);
  list.addEventListener("click", (e) => {
    const foldBtn = e.target.closest("#btn-fold-agents");
    if (!foldBtn) return;
    state.agentsFoldOpen = !state.agentsFoldOpen;
    const wrap = $("#agents-fold-wrap");
    const label = foldBtn.querySelector("[data-fold-label]");
    const undetectedCount = state.agents.filter((a) => !a.detected).length;
    foldBtn.setAttribute("aria-expanded", String(state.agentsFoldOpen));
    if (label) {
      label.textContent = state.agentsFoldOpen
        ? "收起未检测到的客户端"
        : `显示其他 ${undetectedCount} 款未检测到的客户端`;
    }
    if (wrap) {
      wrap.classList.toggle("open", state.agentsFoldOpen);
    } else {
      renderAgents();
    }
  });

  list.addEventListener("change", (e) => {
    const cb = e.target.closest('input[type="checkbox"][data-agent]');
    if (!cb) return;
    if (cb.checked) state.selectedAgents.add(cb.dataset.agent);
    else state.selectedAgents.delete(cb.dataset.agent);
    cb.closest(".agent-row")?.classList.toggle("selected", cb.checked);
    syncImportButton();
  });

  $("#btn-select-detected", host).addEventListener("click", () => {
    state.selectedAgents.clear();
    state.agents.filter((a) => a.detected).forEach((a) => state.selectedAgents.add(a.name));
    renderAgents();
  });
  $("#btn-import-agents", host).addEventListener("click", () => void importSelectedAgents());
  $("#btn-toggle-snippet", host).addEventListener("click", () => {
    const toggle = $("#btn-toggle-snippet", host);
    const wrap = $("#code-snippet-wrap", host);
    const hint = $("#snippet-toggle-hint", host);
    const nextOpen = toggle.getAttribute("aria-expanded") !== "true";
    toggle.setAttribute("aria-expanded", String(nextOpen));
    wrap.classList.toggle("open", nextOpen);
    if (hint) hint.textContent = nextOpen ? "收起" : "展开预览";
  });
  $("#btn-copy-snippet", host).addEventListener("click", () => {
    const snippet = $("#config-snippet").textContent;
    if (snippet) void copyText(snippet, "已复制 JSON 配置");
  });
}

export function setAgentsSnippet() {
  const warning = $("#install-warning");
  const warningText = state.meta?.installWarning || "";
  warning.innerHTML = warningText ? `${ICONS.alert}<span>${esc(warningText)}</span>` : "";
  warning.hidden = !warningText;
  const groups = new Map();
  for (const svc of [...state.meta.publicServices, state.meta.directoryService, ...state.meta.services]) {
    if (!groups.has(svc.group)) groups.set(svc.group, []);
    groups.get(svc.group).push(svc);
  }
  $("#scope-options").innerHTML = Array.from(groups, ([group, services]) => `
    <fieldset class="scope-group">
      <legend>${esc(group)}</legend>
      <div class="scope-grid">
        ${services.map((svc) => `
          <label title="${esc(svc.tags)}">
            <input type="checkbox" value="${esc(svc.id)}" />
            ${esc(svc.id === "directory" ? "站点检索" : svc.name)}
          </label>`).join("")}
      </div>
    </fieldset>`).join("");
  updateScope();
}

function updateScope() {
  const meta = state.meta;
  const mode = state.agentScope;
  for (const btn of $$("#agent-scope button[data-scope]")) {
    const on = mode === btn.dataset.scope;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-pressed", String(on));
  }
  $("#scope-options").hidden = mode !== "custom";
  const publicServices = [...meta.publicServices, meta.directoryService];
  const all = [...publicServices, ...meta.services];
  const checked = new Set($$("#scope-options input:checked").map((input) => input.value));
  const selected = {
    all,
    accounts: meta.services,
    public: publicServices,
    custom: all.filter((s) => checked.has(s.id)),
  }[mode];
  const scope = mode === "all" || mode === "public" ? mode : selected.map((s) => s.id).join(",");
  const tools = selected.reduce((n, svc) => n + svc.tools.length, 0);
  const hasAccounts = meta.services.some((s) => selected.includes(s));
  $("#scope-count").textContent = `· ${selected.length} 个服务，${tools} 个工具`;
  const actions = [];
  if (selected.some((s) => s.id === "share")) actions.push("花积分兑换资料");
  if (selected.some((s) => s.id === "wj")) actions.push("发布问卷");
  if (selected.some((s) => s.id === "pan")) actions.push("上传或修改云盘文件");
  if (selected.some((s) => s.id === "jwb")) actions.push("预填和暂存交我办表单");
  let note = hasAccounts ? "可使用所选账号权限。" : "仅含公开工具。";
  if (actions.length) note = "可用账号直接" + actions.join("、") + "。";
  let snippet = meta.configSnippet;
  if (!scope) {
    snippet = "";
    note = "请至少选择一个服务。";
  } else if (mode !== "all" && meta.updateBlocked) {
    snippet = "";
    note = "请先关闭占用旧版的客户端，再启动新版完成更新。";
  } else if (mode !== "all" && snippet) {
    const config = JSON.parse(snippet);
    config.mcpServers.sjtu.args.push("--services", scope);
    snippet = JSON.stringify(config, null, 2);
  }
  $("#scope-note").textContent = snippet
    ? note + "重启客户端生效。"
    : note;
  // Some Trae versions share a 40-tool limit across all MCP servers.
  $("#trae-scope-note").textContent = tools > 40
    ? "Trae 可能只加载部分工具。建议用「自选」缩小范围。"
    : "";
  $("#config-snippet").textContent = snippet;
  $("#config-snippet").dataset.scope = snippet ? scope : "";
  $("#btn-copy-snippet").disabled = !snippet;
  const toggleBtn = $("#btn-toggle-snippet");
  if (toggleBtn) toggleBtn.disabled = !snippet;
  if (!snippet) {
    $("#code-snippet-wrap")?.classList.remove("open");
    toggleBtn?.setAttribute("aria-expanded", "false");
    const hint = $("#snippet-toggle-hint");
    if (hint) hint.textContent = "展开预览";
  }
  state.importOutcomes = {};
  renderAgents();
}

export async function loadAgents(resetOutcomes = false) {
  if (resetOutcomes) state.importOutcomes = {};
  setRefreshing(true);
  try {
    const list = await api.listAgents();
    state.agents = list || [];
    if (state.selectedAgents.size === 0) {
      state.agents.filter((a) => a.detected).forEach((a) => state.selectedAgents.add(a.name));
    }
    renderAgents();
  } catch (err) {
    showStatus(errText(err), "err");
  } finally {
    setRefreshing(false);
  }
}

function syncImportButton() {
  const n = state.selectedAgents.size;
  const btn = $("#btn-import-agents");
  if (!btn) return;
  const traeNote = $("#trae-scope-note");
  const hasTrae = state.selectedAgents.has("Trae") || state.selectedAgents.has("Trae CN");
  traeNote.hidden = !hasTrae || !traeNote.textContent;
  btn.disabled = state.importingAgents || n === 0 || !$("#config-snippet").dataset.scope;
  btn.textContent = state.importingAgents ? "写入中…" : n > 0 ? `写入配置 (${n})` : "写入配置";
  $("#agent-scope").disabled = state.importingAgents;
  $("#btn-select-detected").disabled = state.importingAgents;
}

function renderAgentRow(agent) {
  const checked = state.selectedAgents.has(agent.name);
  const out = state.importOutcomes[agent.name];
  let indHTML = agent.detected
    ? '<span class="ind ok"><span class="dot"></span><span>已检测</span></span>'
    : '<span class="ind"><span class="dot"></span><span>未检测</span></span>';
  if (out) {
    indHTML = `<span class="ind ${out.ok ? "ok" : "warn"}"><span class="dot"></span><span>${esc(out.result)}</span></span>`;
  }
  const subHTML = out?.notice
    ? `<div class="sub warn">${esc(out.notice)}</div>`
    : `<div class="sub mono" title="${esc(agent.file)}">${esc(agent.file)}</div>`;

  return `
    <label class="row interactive agent-row ${checked ? "selected" : ""}">
      <input type="checkbox" data-agent="${esc(agent.name)}" ${checked ? "checked" : ""} ${state.importingAgents ? "disabled" : ""} />
      ${renderAgentIcon(agent.name)}
      <div class="who">
        <div class="name">${esc(agent.name)}</div>
        ${subHTML}
      </div>
      ${indHTML}
    </label>
  `;
}

export function renderAgents() {
  const detected = state.agents.filter((a) => a.detected);
  const undetected = state.agents.filter((a) => !a.detected);

  $("#agents-summary").textContent = `已检测到 ${detected.length} 款客户端 · 共支持 ${state.agents.length} 款`;
  syncImportButton();

  let html = "";
  if (detected.length > 0) {
    html += detected.map(renderAgentRow).join("");
  } else if (undetected.length > 0 && !state.agentsFoldOpen) {
    html += '<div class="empty-row">未在本机检测到常见 AI 客户端目录，可展开下方列表手动勾选或复制 JSON。</div>';
  }

  if (undetected.length > 0) {
    html += `
      <button type="button" class="fold-btn" id="btn-fold-agents" aria-expanded="${state.agentsFoldOpen}">
        <span data-fold-label>${state.agentsFoldOpen ? "收起未检测到的客户端" : `显示其他 ${undetected.length} 款未检测到的客户端`}</span>
        ${ICONS.chevDown}
      </button>
      <div class="fold-wrap ${state.agentsFoldOpen ? "open" : ""}" id="agents-fold-wrap">
        <div class="fold-inner">
          ${undetected.map(renderAgentRow).join("")}
        </div>
      </div>
    `;
  }

  $("#agents-list").innerHTML = html;
}

async function importSelectedAgents() {
  const scope = $("#config-snippet").dataset.scope;
  const names = Array.from(state.selectedAgents);
  if (!scope || names.length === 0 || state.importingAgents) return;
  state.importingAgents = true;
  renderAgents();
  try {
    const outcomes = await api.importAgents(names, scope);
    let okCount = 0;
    for (const item of outcomes || []) {
      state.importOutcomes[item.name] = item;
      if (item.ok) okCount++;
    }
    showStatus(`已处理 ${outcomes.length} 个客户端（成功 ${okCount} 个）`, okCount === outcomes.length ? "ok" : "");
  } catch (err) {
    showStatus(errText(err), "err");
  } finally {
    state.importingAgents = false;
    renderAgents();
  }
}
