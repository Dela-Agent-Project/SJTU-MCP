// Campus directory view: instant local search across public SJTU portals.
import { api } from "../api.js";
import { state } from "../store.js";
import { $, esc, errText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus } from "../components/status.js";

let searchRevision = 0;

function categoryIcon(category) {
  if (/教学|教务|选课|学习|课程/.test(category)) return ICONS.jwc;
  if (/图书|学术|科研|论文/.test(category)) return ICONS.library;
  if (/生活|校园|后勤|出行/.test(category)) return ICONS.map;
  if (/网络|信息|计算|软件|IT/i.test(category)) return ICONS.it;
  if (/社区|交流|学生/.test(category)) return ICONS.shuiyuan;
  if (/办事|综合|管理|行政|服务/.test(category)) return ICONS.gates;
  return ICONS.globe;
}

export function mountDirectory() {
  const host = $("#view-directory");
  host.innerHTML = `
    <div class="search-wrap">
      ${ICONS.search}
      <input id="directory-search" class="search-input" type="search" aria-label="搜索校园网址" placeholder="搜分类、站名或用途，如 图书馆 查书" autocomplete="off" spellcheck="false" />
      <span class="search-meta">
        <span class="dir-count" id="directory-count" aria-live="polite"></span>
        <kbd class="search-kbd" aria-hidden="true">/</kbd>
        <button type="button" class="search-clear" id="btn-clear-search" hidden aria-label="清空" title="清空搜索">${ICONS.close}</button>
      </span>
    </div>
    <div id="directory-list"></div>
  `;

  const input = $("#directory-search", host);
  const clearBtn = $("#btn-clear-search", host);

  input.addEventListener("input", () => {
    clearBtn.hidden = !input.value;
    void loadDirectory(input.value);
  });
  clearBtn.addEventListener("click", () => {
    input.value = "";
    clearBtn.hidden = true;
    void loadDirectory("");
    input.focus();
  });

  $("#directory-list", host).addEventListener("click", (e) => {
    const row = e.target.closest("[data-open-url]");
    if (row) void api.openExternal(row.dataset.openUrl).catch((err) => showStatus(errText(err), "err"));
  });
}

export async function loadDirectory(query) {
  const q = query ?? $("#directory-search")?.value ?? "";
  const revision = ++searchRevision;
  try {
    const items = await api.searchDirectory(q);
    if (revision !== searchRevision) return;
    state.directoryItems = items || [];
    renderDirectory();
  } catch (err) {
    if (revision === searchRevision) showStatus(errText(err), "err");
  }
}

function renderDirectory() {
  const list = $("#directory-list");
  const count = $("#directory-count");
  if (count) count.textContent = `${state.directoryItems.length} 项`;
  if (!list) return;
  if (state.directoryItems.length === 0) {
    list.innerHTML = '<div class="list empty-row">未找到匹配的校园网址</div>';
    return;
  }
  const groups = new Map();
  for (const item of state.directoryItems) {
    if (!groups.has(item.category)) groups.set(item.category, []);
    groups.get(item.category).push(item);
  }
  list.innerHTML = [...groups].map(([category, items]) => `
    <div class="section-head">
      <span class="section-head-lead">
        <span class="section-ic" aria-hidden="true">${categoryIcon(category)}</span>
        <span class="label">${esc(category)}</span>
      </span>
      <span class="section-meta">${items.length}</span>
    </div>
    <div class="list dir-grid">
      ${items.map((item) => {
        const displayUrl = item.url.replace(/^https:\/\//, "").replace(/\/$/, "");
        return `
        <button type="button" class="row interactive dir-row" data-open-url="${esc(item.url)}" title="${esc(item.name)} · ${esc(item.url)}">
          <span class="dir-main">
            <span class="name">${esc(item.name)}</span>
            <span class="dir-url">${esc(displayUrl)}</span>
          </span>
          <span class="dir-open" aria-hidden="true">${ICONS.externalArrow}</span>
        </button>
      `;
      }).join("")}
    </div>
  `).join("");
}
