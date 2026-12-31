// Top floating header with centered segmented tabs and utility icons.
import { $, $$ } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";

const TABS = [
  { id: "services", label: "校园服务" },
  { id: "agents", label: "AI 助手" },
  { id: "directory", label: "校园网址" },
  { id: "settings", label: "设置" },
];

export function mountHeader({ onTab, onRefresh, onToggleTheme }) {
  const host = $("#app-header");
  host.innerHTML = `
    <div class="brand">
      <span class="logo" aria-hidden="true">${ICONS.brand}</span>
      <span class="brand-name">sjtu-mcp</span>
      <span id="app-version" class="brand-ver"></span>
    </div>

    <nav class="seg" id="nav" role="tablist" aria-label="主导航">
      <span class="thumb" id="nav-thumb" aria-hidden="true"></span>
      ${TABS.map(
        (t, i) =>
          `<button type="button" role="tab" data-tab="${t.id}" class="${i === 0 ? "on" : ""}" aria-selected="${i === 0}">${t.label}</button>`
      ).join("")}
    </nav>

    <div class="top-actions">
      <button type="button" class="icon-btn" id="btn-refresh" title="刷新当前页面" aria-label="刷新">
        ${ICONS.refresh}
      </button>
      <button type="button" class="icon-btn" id="btn-theme" title="切换浅色 / 深色" aria-label="切换主题">
        ${ICONS.sun}${ICONS.moon}
      </button>
    </div>
  `;

  $$("#nav button[data-tab]").forEach((btn) => {
    btn.addEventListener("click", () => onTab(btn.dataset.tab));
  });
  $("#btn-refresh").addEventListener("click", onRefresh);
  $("#btn-theme").addEventListener("click", onToggleTheme);
  window.addEventListener("resize", () => positionThumb(true));
}

export function setHeaderVersion(version) {
  const el = $("#app-version");
  if (el) el.textContent = version;
}

export function setActiveNav(tab, still = false) {
  $$("#nav button[data-tab]").forEach((btn) => {
    const on = btn.dataset.tab === tab;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-selected", String(on));
  });
  positionThumb(still);
}

export function positionThumb(still = false) {
  const nav = $("#nav");
  const thumb = $("#nav-thumb");
  const active = nav?.querySelector("button.on");
  if (!active || !thumb) return;
  thumb.classList.toggle("still", still);
  thumb.style.width = `${active.offsetWidth}px`;
  thumb.style.transform = `translateX(${active.offsetLeft}px)`;
}

export function setRefreshing(spinning) {
  const btn = $("#btn-refresh");
  if (btn) btn.classList.toggle("spin", spinning);
}
