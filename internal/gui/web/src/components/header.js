// The main window's title bar shares one row with navigation and utilities.
import { $, $$, esc } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";

const TABS = [
  { id: "services", label: "校园服务", icon: ICONS.navServices },
  { id: "agents", label: "接入 Agent", icon: ICONS.navAgents },
  { id: "directory", label: "校园网址", icon: ICONS.navDirectory },
  { id: "settings", label: "设置", icon: ICONS.navSettings },
];

let navObserver = null;

export function mountHeader({ onTab, onRefresh, onToggleTheme }) {
  const host = $("#app-header");
  host.innerHTML = `
    <div class="brand">
      <span class="logo" aria-hidden="true">${ICONS.brand}</span>
      <span class="brand-name">${esc(document.title)}</span>
    </div>

    <nav class="seg" id="nav" role="tablist" aria-label="主导航">
      <span class="thumb" id="nav-thumb" aria-hidden="true"></span>
      ${TABS.map(
        (t, i) =>
          `<button type="button" role="tab" data-tab="${t.id}" class="${i === 0 ? "on" : ""}" aria-selected="${i === 0}" tabindex="${i === 0 ? 0 : -1}"><span class="nav-ic" aria-hidden="true">${t.icon}</span><span>${t.label}</span></button>`
      ).join("")}
    </nav>

    <div class="top-actions">
      <button type="button" class="icon-btn" id="btn-refresh" title="刷新当前页面" aria-label="刷新当前页面">
        ${ICONS.refresh}
      </button>
      <button type="button" class="icon-btn" id="btn-theme" title="切换浅色 / 深色主题" aria-label="切换浅色 / 深色主题">
        ${ICONS.sun}${ICONS.moon}
      </button>
    </div>
  `;

  const nav = $("#nav");
  $$("#nav button[data-tab]").forEach((btn) => {
    btn.addEventListener("click", () => onTab(btn.dataset.tab));
  });
  nav.addEventListener("keydown", (e) => {
    const buttons = Array.from(nav.querySelectorAll("button[data-tab]"));
    const idx = buttons.indexOf(e.target);
    if (idx === -1) return;
    let nextIdx = -1;
    if (e.key === "ArrowLeft") nextIdx = (idx - 1 + buttons.length) % buttons.length;
    else if (e.key === "ArrowRight") nextIdx = (idx + 1) % buttons.length;
    else if (e.key === "Home") nextIdx = 0;
    else if (e.key === "End") nextIdx = buttons.length - 1;
    if (nextIdx === -1) return;
    e.preventDefault();
    buttons[nextIdx].focus();
    buttons[nextIdx].click();
  });

  $("#btn-refresh").addEventListener("click", onRefresh);
  $("#btn-theme").addEventListener("click", onToggleTheme);
  window.addEventListener("resize", () => positionThumb(true));

  if (typeof ResizeObserver !== "undefined") {
    navObserver?.disconnect();
    navObserver = new ResizeObserver(() => positionThumb(true));
    navObserver.observe(nav);
  }
  document.fonts?.ready?.then(() => positionThumb(true));
}

export function setActiveNav(tab, still = false) {
  $$("#nav button[data-tab]").forEach((btn) => {
    const on = btn.dataset.tab === tab;
    btn.classList.toggle("on", on);
    btn.setAttribute("aria-selected", String(on));
    btn.tabIndex = on ? 0 : -1;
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

export function setHeaderScrolled(scrolled) {
  const host = $("#app-header");
  if (host) host.classList.toggle("scrolled", Boolean(scrolled));
}
