// AI Agents integration view: detected clients first, undetected folded, plus manual JSON snippet.
import { api } from "../api.js";
import { state } from "../store.js";
import { $, esc, errText, copyText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus } from "../components/status.js";
import { setRefreshing } from "../components/header.js";

const qoderIcon = { src: "agents/qoder-color.svg", tone: "qoder" };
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
  OpenCode: { src: "agents/opencode.svg", dark: "agents/opencode-dark.svg" },
  "Gemini CLI": { src: "agents/geminicli-color.svg" },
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
    <div class="head-note" id="install-warning" hidden></div>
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
        <span class="label">手动配置 JSON</span>
        <button type="button" class="text-btn" id="btn-copy-snippet">${ICONS.copy}<span>复制</span></button>
      </div>
      <pre class="code-box" id="config-snippet"></pre>
    </div>
  `;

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
  $("#btn-copy-snippet", host).addEventListener("click", () => {
    if (state.meta?.configSnippet) void copyText(state.meta.configSnippet, "已复制 JSON 配置");
  });
}

export function setAgentsSnippet(snippet) {
  const warning = $("#install-warning");
  warning.textContent = state.meta?.installWarning || "";
  warning.hidden = !warning.textContent;
  const el = $("#config-snippet");
  if (el) el.textContent = snippet || "";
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
  btn.disabled = n === 0;
  btn.textContent = n > 0 ? `写入配置 (${n})` : "写入配置";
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
      <input type="checkbox" data-agent="${esc(agent.name)}" ${checked ? "checked" : ""} />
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
  const names = Array.from(state.selectedAgents);
  if (names.length === 0) return;
  const btn = $("#btn-import-agents");
  btn.disabled = true;
  btn.textContent = "写入中…";
  try {
    const outcomes = await api.importAgents(names);
    let okCount = 0;
    for (const item of outcomes || []) {
      state.importOutcomes[item.name] = item;
      if (item.ok) okCount++;
    }
    renderAgents();
    showStatus(`已处理 ${outcomes.length} 个客户端（成功 ${okCount} 个）`, okCount === outcomes.length ? "ok" : "");
  } catch (err) {
    showStatus(errText(err), "err");
    renderAgents();
  }
}
