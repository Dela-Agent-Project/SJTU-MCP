(() => {
  const api = {
    call: (method, ...args) => window.mygo.call(`API.${method}`, ...args),
    on: (event, fn) => window.mygo.on(event, fn),
  };

  const ICONS = {
    teaching:
      '<svg viewBox="0 0 20 20" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><rect x="3.2" y="4.2" width="13.6" height="12.6" rx="2.4"/><path d="M6.8 2.6v3M13.2 2.6v3M3.2 8.2h13.6"/><path d="M7 11.8h2M11 11.8h2M7 14.5h2"/></svg>',
    canvas:
      '<svg viewBox="0 0 20 20" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 4.2h9.2a1.8 1.8 0 0 1 1.8 1.8v10H6.3a1.8 1.8 0 0 0-1.8 1.8V4.2Z"/><path d="M4.5 14.2a1.8 1.8 0 0 1 1.8-1.8h9.2"/><path d="M8 7.5h4.5"/></svg>',
    jcourse:
      '<svg viewBox="0 0 20 20" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="M10 3.2 12 7.4l4.6.6-3.3 3.2.8 4.6L10 13.6l-4.1 2.2.8-4.6L3.4 8l4.6-.6L10 3.2Z"/></svg>',
    shuiyuan:
      '<svg viewBox="0 0 20 20" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 4.5h11a1.5 1.5 0 0 1 1.5 1.5v6.5a1.5 1.5 0 0 1-1.5 1.5H8.2L4.5 17v-3H4.5A1.5 1.5 0 0 1 3 12.5V6a1.5 1.5 0 0 1 1.5-1.5Z"/><path d="M7 9h6"/></svg>',
    mail:
      '<svg viewBox="0 0 20 20" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4.5" width="14" height="11" rx="2"/><path d="m4 6 6 4.5L16 6"/></svg>',
    chev:
      '<svg class="chev" viewBox="0 0 12 12" width="11" height="11" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 2.5 8 6l-3.5 3.5"/></svg>',
    chevDown:
      '<svg viewBox="0 0 12 12" width="11" height="11" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4.5 6 8l3.5-3.5"/></svg>',
    eye:
      '<svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 8s2.5-4 6.5-4 6.5 4 6.5 4-2.5 4-6.5 4-6.5-4-6.5-4Z"/><circle cx="8" cy="8" r="1.75"/></svg>',
  };

  const state = {
    meta: null,
    activeTab: "services",
    serviceStates: {},
    loadingServices: false,
    openService: null,
    openServiceMode: "auto", // "auto" | "connect"
    serviceMsg: {},
    shuiyuanAgreed: false,
    shuiyuanStarted: false,
    busyService: null,

    agents: [],
    selectedAgents: new Set(),
    importOutcomes: {},
    agentsFoldOpen: false,

    directoryItems: [],
    doctorReport: null,
    pillTimer: null,
  };

  const $ = (sel) => document.querySelector(sel);
  const $$ = (sel) => Array.from(document.querySelectorAll(sel));

  function esc(str) {
    return String(str ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  function errText(err) {
    if (!err) return "操作失败";
    return typeof err === "string" ? err : err.message || String(err);
  }

  function showStatus(msg, tone = "") {
    const el = $("#status-pill");
    if (state.pillTimer) clearTimeout(state.pillTimer);
    el.textContent = msg;
    el.className = `status-pill ${tone}`.trim();
    el.hidden = false;
    state.pillTimer = setTimeout(() => {
      el.hidden = true;
    }, 2600);
  }

  async function copyText(text, label = "已复制") {
    try {
      await navigator.clipboard.writeText(text);
      showStatus(label, "ok");
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
      showStatus(label, "ok");
    }
  }

  /* ---- Theme Toggle ---- */
  function initTheme() {
    try {
      const saved = localStorage.getItem("sjtu-mcp-theme");
      if (saved === "light" || saved === "dark") {
        document.documentElement.dataset.theme = saved;
      }
    } catch {}
  }

  function toggleTheme() {
    const root = document.documentElement;
    const isDark =
      root.dataset.theme === "dark" ||
      (!root.dataset.theme && window.matchMedia("(prefers-color-scheme: dark)").matches);
    const next = isDark ? "light" : "dark";
    root.dataset.theme = next;
    try {
      localStorage.setItem("sjtu-mcp-theme", next);
    } catch {}
  }

  /* ---- Segmented Header Navigation ---- */
  function positionThumb(still = false) {
    const nav = $("#nav");
    const thumb = $("#nav-thumb");
    const active = nav.querySelector("button.on");
    if (!active) return;
    thumb.classList.toggle("still", still);
    thumb.style.width = `${active.offsetWidth}px`;
    thumb.style.transform = `translateX(${active.offsetLeft}px)`;
  }

  function switchTab(tab, initial = false) {
    state.activeTab = tab;
    $$("#nav button[data-tab]").forEach((btn) => {
      const on = btn.dataset.tab === tab;
      btn.classList.toggle("on", on);
      btn.setAttribute("aria-selected", String(on));
    });
    $$("main.view").forEach((view) => {
      view.hidden = view.id !== `view-${tab}`;
    });
    positionThumb(initial);

    if (tab === "agents" && state.agents.length === 0) void loadAgents();
    if (tab === "directory" && state.directoryItems.length === 0) void loadDirectory($("#directory-search").value);
    if (tab === "doctor" && !state.doctorReport) void loadDoctor();
  }

  /* ---- Services View (Magpie Grouped List + Inline Expandable Editor) ---- */
  function statusIndicatorHTML(st) {
    if (!st || st.state === "checking") {
      return '<span class="ind checking"><span class="dot"></span><span>检查中</span></span>';
    }
    switch (st.state) {
      case "connected":
        return '<span class="ind ok"><span class="dot"></span><span>已连接</span></span>';
      case "expired":
        return '<span class="ind warn"><span class="dot"></span><span>已过期</span></span>';
      case "unavailable":
        return '<span class="ind err"><span class="dot"></span><span>暂不可用</span></span>';
      default:
        return '<span class="ind"><span class="dot"></span><span>未连接</span></span>';
    }
  }

  function renderServiceEditor(svc, st) {
    const connected = st?.state === "connected";
    const mode = state.openServiceMode === "connect" ? "connect" : connected ? "manage" : "connect";
    const msg = state.serviceMsg[svc.id];
    const msgHTML = msg ? `<div class="ed-msg ${esc(msg.tone || "")}">${esc(msg.text)}</div>` : "";
    const busy = state.busyService === svc.id;

    if (mode === "manage") {
      const exRows = (svc.examples || [])
        .map(
          (ex, idx) => `
            <div class="ex-row">
              <span class="ex-lbl">${esc(ex.label)}</span>
              <span class="ex-cmd">${esc(ex.command)}</span>
              <button type="button" class="text-btn quiet" data-copy-ex="${esc(svc.id)}:${idx}">复制</button>
            </div>
          `
        )
        .join("");

      return `
        <div class="editor" data-editor="${esc(svc.id)}">
          <div class="ex-list">${exRows}</div>
          ${msgHTML}
          <div class="ed-bar">
            <button type="button" class="text-btn" data-ed-action="reconnect" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>重新连接</button>
            <div class="ed-bar-right">
              ${
                svc.id === "shuiyuan"
                  ? `<button type="button" class="text-btn danger" data-ed-action="revoke" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>撤销远端授权</button>`
                  : ""
              }
              <button type="button" class="text-btn danger" data-ed-action="logout" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>断开连接</button>
            </div>
          </div>
        </div>
      `;
    }

    if (svc.id === "teaching") {
      return `
        <div class="editor" data-editor="teaching">
          <p class="ed-note">将打开独立隔离的学校登录窗口，仅访问 <code>i.sjtu.edu.cn</code> 与 <code>jaccount.sjtu.edu.cn</code>，验证课表权限后自动清空临时窗口数据。</p>
          ${msgHTML}
          <div class="ed-bar">
            ${connected ? '<button type="button" class="text-btn" data-ed-action="back-manage" data-id="teaching">返回</button>' : "<span></span>"}
            <div class="ed-bar-right">
              <button type="button" class="pill-btn primary" data-ed-action="login-teaching" ${busy ? "disabled" : ""}>${busy ? "等待完成登录…" : "打开交大登录窗口"}</button>
            </div>
          </div>
        </div>
      `;
    }

    if (svc.id === "canvas" || svc.id === "jcourse") {
      const isCanvas = svc.id === "canvas";
      const openURL = isCanvas ? "https://oc.sjtu.edu.cn/profile/settings" : "https://course.sjtu.plus/api-key";
      const linkText = isCanvas ? "打开 Canvas 账号设置 ↗" : "打开选课社区 API Key 页面 ↗";
      const hint = isCanvas
        ? "在「已批准的集成」点击「+ 新访问令牌」生成个人令牌，粘贴到下方即可。"
        : "登录后点击「新建 API Key」，把生成的密钥粘贴到下方即可。";

      return `
        <form class="editor" data-editor="${esc(svc.id)}" data-token-form="${esc(svc.id)}">
          <div class="ed-row">
            <span class="ed-note" style="flex:1">${hint}</span>
            <button type="button" class="text-btn link" data-open-url="${esc(openURL)}">${linkText}</button>
          </div>
          <div class="ed-row">
            <div class="pass-wrap">
              <input class="ed-input" id="in-token-${esc(svc.id)}" type="password" placeholder="粘贴访问令牌" autocomplete="off" spellcheck="false" />
              <button type="button" class="pass-eye" data-toggle-pass="in-token-${esc(svc.id)}" aria-label="显示或隐藏">${ICONS.eye}</button>
            </div>
            <button type="submit" class="pill-btn primary" ${busy ? "disabled" : ""}>${busy ? "验证中…" : "验证并连接"}</button>
            ${connected ? `<button type="button" class="text-btn" data-ed-action="back-manage" data-id="${esc(svc.id)}">取消</button>` : ""}
          </div>
          ${msgHTML}
        </form>
      `;
    }

    if (svc.id === "shuiyuan") {
      return `
        <form class="editor" data-editor="shuiyuan" data-shuiyuan-form>
          <div class="ed-row">
            <label class="ed-check">
              <input type="checkbox" id="in-sy-tos" ${state.shuiyuanAgreed ? "checked" : ""} />
              <span>已阅读水源社区服务条款，了解非官方客户端使用限制</span>
            </label>
            <button type="button" class="text-btn link" data-open-url="https://shuiyuan.sjtu.edu.cn/tos">查看条款 ↗</button>
          </div>
          <div class="ed-row">
            <button type="button" class="pill-btn" id="btn-sy-start" ${!state.shuiyuanAgreed || busy ? "disabled" : ""}>打开水源授权页 ↗</button>
            <span class="ed-note">点击「授权」后，复制页面返回的密文粘贴到下方。</span>
          </div>
          <textarea class="ed-textarea" id="in-sy-cipher" placeholder="粘贴水源授权页返回的密文" spellcheck="false"></textarea>
          ${msgHTML}
          <div class="ed-bar">
            ${connected ? '<button type="button" class="text-btn" data-ed-action="back-manage" data-id="shuiyuan">取消</button>' : "<span></span>"}
            <div class="ed-bar-right">
              <button type="submit" class="pill-btn primary" id="btn-sy-submit" ${!state.shuiyuanAgreed || !state.shuiyuanStarted || busy ? "disabled" : ""}>${busy ? "验证中…" : "验证并连接"}</button>
            </div>
          </div>
        </form>
      `;
    }

    // mail
    return `
      <form class="editor" data-editor="mail" data-mail-form>
        <p class="ed-note">通过 TLS 只读 IMAP（<code>imap.sjtu.edu.cn:993</code>）查询，不改变已读状态。若已启用客户端专用密码，请填写专用密码。</p>
        <div class="ed-grid">
          <input class="ed-input" id="in-mail-addr" type="email" placeholder="yourname@sjtu.edu.cn" autocomplete="username" spellcheck="false" />
          <div class="pass-wrap">
            <input class="ed-input" id="in-mail-pass" type="password" placeholder="邮箱密码" autocomplete="current-password" />
            <button type="button" class="pass-eye" data-toggle-pass="in-mail-pass" aria-label="显示或隐藏">${ICONS.eye}</button>
          </div>
        </div>
        ${msgHTML}
        <div class="ed-bar">
          ${connected ? '<button type="button" class="text-btn" data-ed-action="back-manage" data-id="mail">取消</button>' : "<span></span>"}
          <div class="ed-bar-right">
            <button type="submit" class="pill-btn primary" ${busy ? "disabled" : ""}>${busy ? "验证中…" : "验证并连接"}</button>
          </div>
        </div>
      </form>
    `;
  }

  function renderServices() {
    if (!state.meta) return;
    const services = state.meta.services || [];
    let connected = 0;

    const html = services
      .map((svc) => {
        const st = state.serviceStates[svc.id] || { state: state.loadingServices ? "checking" : "signed_out" };
        const isConn = st.state === "connected";
        if (isConn) connected++;
        const isOpen = state.openService === svc.id;
        const showErr = (st.state === "expired" || st.state === "unavailable") && st.message;
        const subText = showErr ? st.message : svc.tags;
        const subClass = showErr ? (st.state === "unavailable" ? "sub err" : "sub warn") : "sub";
        const btnLabel = isConn ? "管理" : "连接";

        return `
          <div class="row interactive svc-row ${isConn ? "connected" : ""} ${isOpen ? "open" : ""}" data-svc-row="${esc(svc.id)}">
            <span class="row-ic" aria-hidden="true">${ICONS[svc.id] || ""}</span>
            <div class="who">
              <div class="name">${esc(svc.name)}</div>
              <div class="${subClass}">${esc(subText)}</div>
            </div>
            ${statusIndicatorHTML(st)}
            <button type="button" class="pill-btn" data-toggle-svc="${esc(svc.id)}" aria-expanded="${isOpen}">
              <span>${btnLabel}</span>${ICONS.chev}
            </button>
          </div>
          ${isOpen ? renderServiceEditor(svc, st) : ""}
        `;
      })
      .join("");

    $("#services-list").innerHTML = html;
    $("#services-summary").textContent = state.loadingServices
      ? "正在检查连接状态…"
      : `${services.length} 项校园服务 · 已连接 ${connected}`;
  }

  function toggleServiceRow(id) {
    if (state.busyService) return;
    if (state.openService === id) {
      state.openService = null;
      state.openServiceMode = "auto";
    } else {
      state.openService = id;
      state.openServiceMode = "auto";
    }
    renderServices();
    focusOpenEditorInput();
  }

  function focusOpenEditorInput() {
    if (!state.openService) return;
    const editor = $(`.editor[data-editor="${state.openService}"]`);
    const inp = editor?.querySelector('input:not([type="checkbox"]), textarea');
    if (inp) setTimeout(() => inp.focus(), 20);
  }

  async function refreshServices() {
    if (!state.meta) return;
    state.loadingServices = true;
    $("#btn-refresh").classList.add("spin");
    for (const svc of state.meta.services) {
      state.serviceStates[svc.id] = { id: svc.id, state: "checking", message: "检查中" };
    }
    renderServices();

    try {
      const summary = await api.call("CheckAll");
      for (const item of summary.services || []) {
        state.serviceStates[item.id] = item;
      }
    } catch (err) {
      showStatus(errText(err), "err");
    } finally {
      state.loadingServices = false;
      $("#btn-refresh").classList.remove("spin");
      renderServices();
    }
  }

  /* ---- Agents View (Detected first, Undetected folded like Magpie) ---- */
  async function loadAgents() {
    $("#btn-refresh").classList.add("spin");
    try {
      const list = await api.call("ListAgents");
      state.agents = list || [];
      if (state.selectedAgents.size === 0) {
        state.agents.filter((a) => a.detected).forEach((a) => state.selectedAgents.add(a.name));
      }
      renderAgents();
    } catch (err) {
      showStatus(errText(err), "err");
    } finally {
      $("#btn-refresh").classList.remove("spin");
    }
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
      <label class="row interactive agent-row">
        <input type="checkbox" data-agent="${esc(agent.name)}" ${checked ? "checked" : ""} />
        <div class="who">
          <div class="name">${esc(agent.name)}</div>
          ${subHTML}
        </div>
        ${indHTML}
      </label>
    `;
  }

  function renderAgents() {
    const detected = state.agents.filter((a) => a.detected);
    const undetected = state.agents.filter((a) => !a.detected);

    $("#agents-summary").textContent = `已检测到 ${detected.length} 款客户端 · 共支持 ${state.agents.length} 款`;
    const selCount = state.selectedAgents.size;
    const importBtn = $("#btn-import-agents");
    importBtn.disabled = selCount === 0;
    importBtn.textContent = selCount > 0 ? `写入配置 (${selCount})` : "写入配置";

    let html = "";
    if (detected.length > 0) {
      html += detected.map(renderAgentRow).join("");
    } else if (undetected.length > 0 && !state.agentsFoldOpen) {
      html += '<div class="empty-row">未在本机检测到常见 AI 客户端目录，可展开下方列表手动勾选或复制 JSON。</div>';
    }

    if (undetected.length > 0) {
      html += `
        <button type="button" class="fold-btn" id="btn-fold-agents" aria-expanded="${state.agentsFoldOpen}">
          <span>${state.agentsFoldOpen ? "收起未检测到的客户端" : `显示其他 ${undetected.length} 款未检测到的客户端`}</span>
          ${ICONS.chevDown}
        </button>
        <div class="fold-wrap ${state.agentsFoldOpen ? "open" : ""}">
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
      const outcomes = await api.call("ImportAgents", names);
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

  /* ---- Directory View ---- */
  async function loadDirectory(query) {
    try {
      const items = await api.call("SearchDirectory", query || "");
      state.directoryItems = items || [];
      renderDirectory();
    } catch (err) {
      showStatus(errText(err), "err");
    }
  }

  function renderDirectory() {
    const list = $("#directory-list");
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
            <span class="dir-ext" aria-hidden="true">↗</span>
          </button>
        `
      )
      .join("");
  }

  /* ---- Doctor View ---- */
  async function loadDoctor() {
    $("#btn-refresh").classList.add("spin");
    try {
      state.doctorReport = await api.call("RunDoctor");
      renderDoctor();
    } catch (err) {
      showStatus(errText(err), "err");
    } finally {
      $("#btn-refresh").classList.remove("spin");
    }
  }

  function renderDoctor() {
    const checks = state.doctorReport?.checks || [];
    $("#doctor-checks").innerHTML = checks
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
      .join("");
  }

  /* ---- Service Action Handlers ---- */
  async function runTeachingLogin() {
    if (state.busyService) return;
    state.busyService = "teaching";
    state.serviceMsg.teaching = { tone: "info", text: "正在打开学校独立登录窗口…" };
    renderServices();
    try {
      const res = await api.call("LoginTeaching");
      state.serviceStates.teaching = res;
      delete state.serviceMsg.teaching;
      state.openService = null;
      state.openServiceMode = "auto";
      showStatus("教学信息服务网已连接", "ok");
    } catch (err) {
      state.serviceMsg.teaching = { tone: "err", text: errText(err) };
    } finally {
      state.busyService = null;
      renderServices();
    }
  }

  async function runTokenLogin(id) {
    if (state.busyService) return;
    const inp = $(`#in-token-${id}`);
    const token = inp?.value.trim() || "";
    if (!token) {
      state.serviceMsg[id] = { tone: "err", text: "请先粘贴访问令牌" };
      renderServices();
      $(`#in-token-${id}`)?.focus();
      return;
    }
    state.busyService = id;
    state.serviceMsg[id] = { tone: "info", text: "正在在线校验并加密保存…" };
    renderServices();
    try {
      const res = await api.call("LoginToken", id, token);
      state.serviceStates[id] = res;
      delete state.serviceMsg[id];
      state.openService = null;
      state.openServiceMode = "auto";
      showStatus(`${id === "canvas" ? "Canvas" : "选课社区"}已连接`, "ok");
    } catch (err) {
      state.serviceMsg[id] = { tone: "err", text: errText(err) };
    } finally {
      state.busyService = null;
      renderServices();
    }
  }

  async function runShuiyuanStart() {
    try {
      await api.call("StartShuiyuanAuth");
      state.shuiyuanStarted = true;
      state.serviceMsg.shuiyuan = { tone: "info", text: "已在浏览器打开水源授权页，请复制返回密文粘贴到下方。" };
      renderServices();
      $("#in-sy-cipher")?.focus();
    } catch (err) {
      state.serviceMsg.shuiyuan = { tone: "err", text: errText(err) };
      renderServices();
    }
  }

  async function runShuiyuanComplete() {
    if (state.busyService) return;
    const cipher = $("#in-sy-cipher")?.value.trim() || "";
    if (!cipher) {
      state.serviceMsg.shuiyuan = { tone: "err", text: "请先粘贴水源授权密文" };
      renderServices();
      $("#in-sy-cipher")?.focus();
      return;
    }
    state.busyService = "shuiyuan";
    state.serviceMsg.shuiyuan = { tone: "info", text: "正在解密并验证只读权限…" };
    renderServices();
    try {
      const res = await api.call("CompleteShuiyuanAuth", cipher);
      state.serviceStates.shuiyuan = res;
      state.shuiyuanStarted = false;
      delete state.serviceMsg.shuiyuan;
      state.openService = null;
      state.openServiceMode = "auto";
      showStatus("水源社区已连接", "ok");
    } catch (err) {
      state.serviceMsg.shuiyuan = { tone: "err", text: errText(err) };
    } finally {
      state.busyService = null;
      renderServices();
    }
  }

  async function runMailLogin() {
    if (state.busyService) return;
    const addr = $("#in-mail-addr")?.value.trim() || "";
    const pass = $("#in-mail-pass")?.value || "";
    if (!addr || !pass) {
      state.serviceMsg.mail = { tone: "err", text: "请输入完整的 @sjtu.edu.cn 邮箱地址和密码" };
      renderServices();
      return;
    }
    state.busyService = "mail";
    state.serviceMsg.mail = { tone: "info", text: "正在通过安全只读 IMAP 验证…" };
    renderServices();
    try {
      const res = await api.call("LoginMail", addr, pass);
      state.serviceStates.mail = res;
      delete state.serviceMsg.mail;
      state.openService = null;
      state.openServiceMode = "auto";
      showStatus("交大邮箱已连接", "ok");
    } catch (err) {
      state.serviceMsg.mail = { tone: "err", text: errText(err) };
    } finally {
      state.busyService = null;
      renderServices();
    }
  }

  async function runLogout(id, revoke) {
    if (state.busyService) return;
    state.busyService = id;
    state.serviceMsg[id] = { tone: "info", text: revoke ? "正在撤销远端授权并清除本地凭据…" : "正在清除本地凭据…" };
    renderServices();
    try {
      await api.call("Logout", id, revoke);
      state.serviceStates[id] = { id, state: "signed_out", message: "未连接" };
      delete state.serviceMsg[id];
      state.openService = null;
      state.openServiceMode = "auto";
      showStatus(revoke ? "已撤销水源远端授权并退出" : "已断开本地连接", "ok");
    } catch (err) {
      state.serviceMsg[id] = { tone: "err", text: errText(err) };
    } finally {
      state.busyService = null;
      renderServices();
    }
  }

  /* ---- Global Event Delegation ---- */
  function bindEvents() {
    $$("#nav button[data-tab]").forEach((btn) => {
      btn.addEventListener("click", () => switchTab(btn.dataset.tab));
    });
    window.addEventListener("resize", () => positionThumb(true));

    $("#btn-theme").addEventListener("click", toggleTheme);
    $("#btn-refresh").addEventListener("click", () => {
      if (state.activeTab === "services") void refreshServices();
      else if (state.activeTab === "agents") {
        state.importOutcomes = {};
        void loadAgents();
      } else if (state.activeTab === "directory") {
        void loadDirectory($("#directory-search").value);
      } else if (state.activeTab === "doctor") {
        void loadDoctor();
      }
    });

    $("#btn-jump-agents").addEventListener("click", () => switchTab("agents"));

    // Services list delegation
    const svcList = $("#services-list");
    svcList.addEventListener("click", (e) => {
      const openUrlBtn = e.target.closest("[data-open-url]");
      if (openUrlBtn) {
        void api.call("OpenExternal", openUrlBtn.dataset.openUrl).catch((err) => showStatus(errText(err), "err"));
        return;
      }

      const eyeBtn = e.target.closest("[data-toggle-pass]");
      if (eyeBtn) {
        const inp = $(`#${eyeBtn.dataset.togglePass}`);
        if (inp) inp.type = inp.type === "password" ? "text" : "password";
        return;
      }

      const copyEx = e.target.closest("[data-copy-ex]");
      if (copyEx) {
        const [sid, idx] = copyEx.dataset.copyEx.split(":");
        const svc = (state.meta?.services || []).find((s) => s.id === sid);
        const ex = svc?.examples?.[Number(idx)];
        if (ex) void copyText(ex.command, `已复制：${ex.label}`);
        return;
      }

      const syStart = e.target.closest("#btn-sy-start");
      if (syStart) {
        void runShuiyuanStart();
        return;
      }

      const edBtn = e.target.closest("[data-ed-action]");
      if (edBtn) {
        const { edAction, id } = edBtn.dataset;
        if (edAction === "reconnect") {
          state.openServiceMode = "connect";
          delete state.serviceMsg[id];
          renderServices();
          focusOpenEditorInput();
        } else if (edAction === "back-manage") {
          state.openServiceMode = "auto";
          delete state.serviceMsg[id];
          renderServices();
        } else if (edAction === "login-teaching") {
          void runTeachingLogin();
        } else if (edAction === "logout") {
          void runLogout(id, false);
        } else if (edAction === "revoke") {
          void runLogout(id, true);
        }
        return;
      }

      const row = e.target.closest("[data-svc-row]");
      if (row) {
        toggleServiceRow(row.dataset.svcRow);
      }
    });

    svcList.addEventListener("change", (e) => {
      if (e.target.id === "in-sy-tos") {
        state.shuiyuanAgreed = e.target.checked;
        const startBtn = $("#btn-sy-start");
        const submitBtn = $("#btn-sy-submit");
        if (startBtn) startBtn.disabled = !state.shuiyuanAgreed || state.busyService === "shuiyuan";
        if (submitBtn) submitBtn.disabled = !state.shuiyuanAgreed || !state.shuiyuanStarted || state.busyService === "shuiyuan";
      }
    });

    svcList.addEventListener("submit", (e) => {
      e.preventDefault();
      const form = e.target;
      if (form.dataset.tokenForm) void runTokenLogin(form.dataset.tokenForm);
      else if (form.hasAttribute("data-shuiyuan-form")) void runShuiyuanComplete();
      else if (form.hasAttribute("data-mail-form")) void runMailLogin();
    });

    // Agents list delegation
    $("#agents-list").addEventListener("click", (e) => {
      if (e.target.closest("#btn-fold-agents")) {
        state.agentsFoldOpen = !state.agentsFoldOpen;
        renderAgents();
      }
    });
    $("#agents-list").addEventListener("change", (e) => {
      const cb = e.target.closest('input[type="checkbox"][data-agent]');
      if (!cb) return;
      if (cb.checked) state.selectedAgents.add(cb.dataset.agent);
      else state.selectedAgents.delete(cb.dataset.agent);
      const n = state.selectedAgents.size;
      const btn = $("#btn-import-agents");
      btn.disabled = n === 0;
      btn.textContent = n > 0 ? `写入配置 (${n})` : "写入配置";
    });

    $("#btn-select-detected").addEventListener("click", () => {
      state.selectedAgents.clear();
      state.agents.filter((a) => a.detected).forEach((a) => state.selectedAgents.add(a.name));
      renderAgents();
    });
    $("#btn-import-agents").addEventListener("click", () => void importSelectedAgents());
    $("#btn-copy-snippet").addEventListener("click", () => {
      if (state.meta?.configSnippet) void copyText(state.meta.configSnippet, "已复制 JSON 配置");
    });

    // Directory
    const searchInput = $("#directory-search");
    const clearBtn = $("#btn-clear-search");
    searchInput.addEventListener("input", () => {
      clearBtn.hidden = !searchInput.value;
      void loadDirectory(searchInput.value);
    });
    clearBtn.addEventListener("click", () => {
      searchInput.value = "";
      clearBtn.hidden = true;
      void loadDirectory("");
      searchInput.focus();
    });
    $("#directory-list").addEventListener("click", (e) => {
      const row = e.target.closest("[data-open-url]");
      if (row) void api.call("OpenExternal", row.dataset.openUrl).catch((err) => showStatus(errText(err), "err"));
    });

    // Doctor
    $("#btn-run-doctor").addEventListener("click", () => void loadDoctor());
    $("#doctor-meta").addEventListener("click", (e) => {
      const btn = e.target.closest("[data-copy-el]");
      if (!btn) return;
      const target = $(`#${btn.dataset.copyEl}`);
      if (target?.textContent) void copyText(target.textContent, "已复制");
    });

    // Esc folds open service editor
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && state.openService && !state.busyService) {
        state.openService = null;
        state.openServiceMode = "auto";
        renderServices();
      }
    });

    api.on("sjtu:login-progress", (ev) => {
      if (ev?.message) {
        state.serviceMsg.teaching = { tone: "info", text: ev.message };
        if (state.openService === "teaching") {
          const box = $('.editor[data-editor="teaching"] .ed-msg');
          if (box) {
            box.textContent = ev.message;
            box.className = "ed-msg info";
          } else {
            renderServices();
          }
        }
      }
    });
  }

  async function init() {
    initTheme();
    bindEvents();
    try {
      const meta = await api.call("Meta");
      state.meta = meta;
      $("#app-version").textContent = meta.version;
      $("#config-snippet").textContent = meta.configSnippet || "";
      $("#meta-command").textContent = meta.command || "";
      $("#meta-mcp-cmd").textContent = `${meta.command || "sjtu-mcp"} ${(meta.args || ["mcp"]).join(" ")}`;
      $("#meta-data-home").textContent = meta.dataHome || "";

      switchTab(meta.initialTab || "services", true);
      void refreshServices();
      void loadAgents();
    } catch (err) {
      showStatus(errText(err), "err");
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => void init(), { once: true });
  } else {
    void init();
  }
})();
