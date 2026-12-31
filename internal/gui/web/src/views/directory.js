// Campus directory view: instant local search across public SJTU portals.
import { api } from "../api.js";
import { state } from "../store.js";
import { $, esc, errText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus } from "../components/status.js";

export function mountDirectory() {
  const host = $("#view-directory");
  host.innerHTML = `
    <div class="search-wrap">
      ${ICONS.search}
      <input id="directory-search" class="search-input" type="search" placeholder="筛选交大网址（课表、作业、录像、校历、图书馆…）" autocomplete="off" spellcheck="false" />
      <span class="search-meta">
        <span class="dir-count" id="directory-count"></span>
        <button type="button" class="search-clear" id="btn-clear-search" hidden aria-label="清空">✕</button>
      </span>
    </div>
    <div class="list" id="directory-list"></div>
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
  try {
    const items = await api.searchDirectory(q);
    state.directoryItems = items || [];
    renderDirectory();
  } catch (err) {
    showStatus(errText(err), "err");
  }
}

function renderDirectory() {
  const list = $("#directory-list");
  const count = $("#directory-count");
  if (count) count.textContent = `${state.directoryItems.length} 项`;
  if (!list) return;
  if (state.directoryItems.length === 0) {
    list.innerHTML = '<div class="empty-row">未找到匹配的校园网址</div>';
    return;
  }
  list.innerHTML = state.directoryItems
    .map(
      (item) => `
        <button type="button" class="row interactive dir-row" data-open-url="${esc(item.url)}">
          <span class="name">${esc(item.name)}</span>
          <span class="dir-url">${esc(item.url.replace(/^https:\/\//, "").replace(/\/$/, ""))}</span>
          <span class="dir-open" aria-hidden="true"><span>打开</span>${ICONS.externalArrow}</span>
        </button>
      `
    )
    .join("");
}
