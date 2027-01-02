// Campus services view: grouped list with inline expandable connect & manage editors.
import { api } from "../api.js";
import { state } from "../store.js";
import { $, esc, errText, copyText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus, statusIndicatorHTML } from "../components/status.js";
import { setRefreshing } from "../components/header.js";

const teachingRoles = { student: "本科生", graduate: "研究生", teacher: "教师" };
const teachingRoleLabel = (tool) => tool.roles?.map(id => teachingRoles[id]).join("、") || "";

const jAccountAccess = {
  teaching: {
    student: "本人的本科课表、考试、成绩和排名，也可以指定研究生平台查课表和考试",
    graduate: "研究生应用管理平台的本人课表、空档和考试安排，也可导出课表。暂不支持研究生成绩和考试日历导出",
    teacher: "本人本科授课课表、未排课节次和学校授权的开课信息、教学大纲、培养方案等。经你确认后可导出课表日历。暂不支持班级成绩",
  },
  activity: "活动安排和本人的报名状态",
  wj: "本人问卷和选项统计，支持直接创建及发布问卷。请只接入可信客户端",
  share: "课程资料、赞踩、评论和本人的兑换状态，也能直接花积分兑换资料并下载到指定位置。请只接入可信客户端",
};

const tokenEditors = {
  canvas: {
    openURL: "https://oc.sjtu.edu.cn/profile/settings",
    linkText: "打开 Canvas 账号设置",
    hint: "在「已批准的集成」点击「+ 新访问令牌」生成后粘贴到下方。",
  },
  jcourse: {
    openURL: "https://course.sjtu.plus/api-key",
    linkText: "打开选课社区 API Key 页面",
    hint: "登录后点击「新建 API Key」，复制密钥粘贴到下方。",
  },
};

let jumpToAgents = () => {};
let pendingConfirm = null; // { id: string, action: "logout" | "revoke" } | null
let confirmTimer = null;
let teachingRoleDraft = null;

function clearConfirm() {
  if (confirmTimer) {
    clearTimeout(confirmTimer);
    confirmTimer = null;
  }
  pendingConfirm = null;
}

function armConfirm(id, action) {
  clearConfirm();
  pendingConfirm = { id, action };
  confirmTimer = setTimeout(() => {
    pendingConfirm = null;
    confirmTimer = null;
    if (state.openService === id) renderServices();
  }, 4000);
  renderServices();
}

export function mountServices({ onJumpAgents }) {
  jumpToAgents = onJumpAgents;
  const host = $("#view-services");
  host.innerHTML = `
    <div class="search-wrap">
      ${ICONS.search}
      <input id="tool-search" class="search-input" type="search" aria-label="搜索 MCP 工具" placeholder="搜工具名、分类或用途，如 Canvas 截止" autocomplete="off" spellcheck="false" maxlength="200" disabled />
      <span class="search-meta">
        <span class="dir-count" id="tool-count" role="status"></span>
        <kbd class="search-kbd" aria-hidden="true">/</kbd>
        <button type="button" class="search-clear" id="btn-clear-tools" hidden aria-label="清空工具搜索" title="清空工具搜索">${ICONS.close}</button>
      </span>
    </div>
    <div id="tool-search-results" hidden></div>
    <div id="services-browse">
      <div class="row-head">
        <span id="services-summary" class="head-note">正在检查连接状态…</span>
        <div class="head-actions">
          <button type="button" class="text-btn" id="btn-jump-agents" title="配置 AI 客户端接入"><span>接入 Agent</span>${ICONS.arrowRight}</button>
        </div>
      </div>
      <div class="list" id="services-list" aria-live="polite"></div>
      <p class="after-note">${ICONS.shield}<span>凭据按服务独立加密保存在本机，直连学校接口，不经第三方中转。</span></p>
      <div id="public-services-list"></div>
    </div>
  `;

  $("#btn-jump-agents", host).addEventListener("click", () => jumpToAgents());
  const search = $("#tool-search", host);
  search.addEventListener("input", () => {
    if (search.value.trim()) closeOpenService();
    renderToolSearch();
  });
  $("#btn-clear-tools", host).addEventListener("click", () => {
    search.value = "";
    renderToolSearch();
    search.focus();
  });
  $("#tool-search-results", host).addEventListener("click", handleListClick);
  host.addEventListener("keydown", (e) => {
    if (!e.isComposing && e.target.matches("[data-copy-tool]") && (e.key === "Enter" || e.key === " ")) {
      e.preventDefault();
      e.target.click();
    }
  });

  const list = $("#services-list", host);
  list.addEventListener("click", handleListClick);
  list.addEventListener("input", handleListInput);
  list.addEventListener("change", handleListChange);
  list.addEventListener("submit", handleListSubmit);
  $("#public-services-list", host).addEventListener("click", handleListClick);

  api.onLoginProgress((ev) => {
    if (!ev?.message || ev.service !== state.busyService) return;
    if (ev.image && ["canvas", "pan"].includes(ev.service)) {
      state.serviceMsg[ev.service] = { tone: "info", text: ev.message, image: ev.image };
      renderServices();
      return;
    }
    if (!Object.hasOwn(jAccountAccess, ev.service)) return;
    state.serviceMsg[ev.service] = { tone: "info", text: ev.message };
    if (state.openService === ev.service) {
      const box = $(`.editor[data-editor="${ev.service}"] .ed-msg`);
      if (box) {
        box.textContent = ev.message;
        box.className = "ed-msg info";
      } else {
        renderServices();
      }
    }
  });
}

export async function refreshServices() {
  if (!state.meta) return;
  state.loadingServices = true;
  setRefreshing(true);
  for (const svc of state.meta.services) {
    state.serviceStates[svc.id] = { id: svc.id, role: state.serviceStates[svc.id]?.role, state: "checking", message: "检查中" };
  }
  renderServices();

  try {
    const summary = await api.checkAll();
    for (const item of summary.services || []) {
      // A login or logout may have finished while the other services were still checking.
      if (state.serviceStates[item.id]?.state === "checking") state.serviceStates[item.id] = item;
    }
  } catch (err) {
    showStatus(errText(err), "err");
  } finally {
    state.loadingServices = false;
    setRefreshing(false);
    renderServices();
  }
}

export function renderServices() {
  if (!state.meta) return;
  if ($("#tool-search").disabled) {
    $("#tool-search").disabled = false;
    renderToolSearch();
  }
  const services = state.meta.services || [];
  let connected = 0;

  const renderRows = (items, isPublic) => items
    .map((svc) => {
      const st = state.serviceStates[svc.id] || { state: state.loadingServices ? "checking" : "signed_out" };
      const isConn = !isPublic && st.state === "connected";
      if (isConn) connected++;
      const isOpen = state.openService === svc.id;
      const teaching = svc.id === "teaching";
      const choosingRole = teaching && isOpen && (!isConn || state.openServiceMode === "connect");
      const role = teaching ? (choosingRole && teachingRoleDraft) || st.role || "student" : "";
      if (teaching && (choosingRole || st.role)) {
        const tags = {
          student: "本科课表 · 考试 · 成绩与学业 · 开课信息",
          graduate: "研究生课表 · 空档 · 课表日历 · 考试安排",
          teacher: "授课课表 · 开课信息 · 教学大纲与进度 · 培养方案",
        };
        svc = { ...svc, tags: tags[role], tools: svc.tools.filter(t => t.roles.includes(role)) };
      }
      const showErr = (st.state === "expired" || st.state === "unavailable") && st.message;
      const subText = showErr ? st.message : svc.tags;
      const subClass = showErr ? (st.state === "unavailable" ? "sub err" : "sub warn") : "sub";
      const btnLabel = isPublic ? "工具" : isConn ? "管理" : "连接";
      const btnClass = isPublic || isConn ? "pill-btn" : "pill-btn soft-primary";

      return `
        <div class="row interactive svc-row ${isConn ? "connected" : ""} ${isOpen ? "open" : ""}" data-svc-row="${esc(svc.id)}">
          <span class="row-ic" aria-hidden="true">${ICONS[svc.id] || ICONS.globe}</span>
          <div class="who">
            <div class="svc-title">
              <div class="name">${esc(svc.name)}${isConn && st.role && !choosingRole ? " · " + teachingRoles[st.role] : ""}</div>
              <span class="tool-count">${svc.tools.length} 个工具</span>
            </div>
            <div class="${subClass}">${esc(subText)}</div>
          </div>
          ${isPublic ? "" : statusIndicatorHTML(st)}
          <button type="button" class="${btnClass}" data-toggle-svc="${esc(svc.id)}" aria-expanded="${isOpen}">
            <span>${btnLabel}</span>${ICONS.chev}
          </button>
        </div>
        ${isOpen ? renderEditor(svc, st, isPublic, role) : ""}
      `;
    })
    .join("");

  $("#services-list").innerHTML = renderRows(services, false);
  const publicGroups = new Map();
  for (const svc of state.meta.publicServices || []) {
    if (!publicGroups.has(svc.group)) publicGroups.set(svc.group, []);
    publicGroups.get(svc.group).push(svc);
  }
  $("#public-services-list").innerHTML = [...publicGroups].map(([name, items]) => `
    <div class="section-head">
      <span class="label">${esc(name)}</span>
      <span class="section-meta">无需登录 · ${items.length}</span>
    </div>
    <div class="list">${renderRows(items, true)}</div>
  `).join("");
  $("#services-summary").textContent = state.loadingServices
    ? "正在检查连接状态…"
    : `账号服务 · 已连接 ${connected} / ${services.length}`;
}

export function closeOpenService() {
  if (!state.openService || state.busyService) return false;
  clearConfirm();
  state.openService = null;
  state.openServiceMode = "auto";
  renderServices();
  return true;
}

// Only search bundled metadata. Never inspect editors, login state or drafts.
function renderToolSearch() {
  if (!state.meta) return;
  const search = $("#tool-search");
  const normalize = (s) => s.normalize("NFKC").toLowerCase();
  const query = normalize(search.value).trim();
  const terms = query.split(/\s+/);
  const hits = $("#tool-search-results");
  const catalog = [...state.meta.publicServices, state.meta.directoryService, ...state.meta.services];
  $("#services-browse").hidden = !!query;
  $("#btn-clear-tools").hidden = !search.value;
  hits.hidden = !query;
  if (!query) {
    hits.replaceChildren();
    $("#tool-count").textContent = `${catalog.reduce((n, s) => n + s.tools.length, 0)} 项`;
    return;
  }
  let total = 0;
  const rows = [];
  for (const svc of catalog) {
    const label = `${svc.group} ${svc.id} ${svc.name} ${svc.id === "teaching" ? "教学信息服务网" : ""}`;
    const tools = svc.tools.filter((t) => {
      const text = normalize(`${label} ${t.name} ${t.description} ${teachingRoleLabel(t)}`);
      return terms.every((term) => text.includes(term));
    });
    if (!tools.length) continue;
    total += tools.length;
    const access = state.meta.services.includes(svc) ? "需登录" : "无需登录";
    rows.push(renderTools({ ...svc, tools }, `${svc.name} · ${access}`));
  }
  $("#tool-count").textContent = `${total} 项`;
  hits.innerHTML = total
    ? `<div class="head-note">点击工具名复制 · 搜索仅在本机进行</div>${rows.join("")}`
    : '<div class="list empty-row">未找到工具，试试“课表”或“图书馆”</div>';
}

function renderTools(svc, searchHeading, folded = false) {
  const list = `
      <dl class="tool-list" aria-label="${esc(svc.name)}的 MCP 工具">
        ${svc.tools
          .map(
            (tool) => `
          <dt><code role="button" tabindex="0" data-copy-tool="${esc(tool.name)}" title="点击复制工具名">${esc(tool.name)}</code></dt>
          <dd>${searchHeading && tool.roles ? teachingRoleLabel(tool) + " · " : ""}${esc(tool.description)}</dd>
        `
          )
          .join("")}
      </dl>`;
  if (folded) {
    return `<details class="ed-details">
      <summary>${ICONS.chev}<span>查看 ${svc.tools.length} 个工具 · 点击名称复制</span></summary>
      ${list}
    </details>`;
  }
  return `<div class="tool-panel">
    <div class="tool-list-head">${esc(searchHeading || "包含的 MCP 工具 · 点击名称复制")}</div>
    ${list}
  </div>`;
}

function renderEditor(svc, st, isPublic, role) {
  if (isPublic) {
    return `<div class="editor" data-editor="${esc(svc.id)}">${renderTools(svc)}</div>`;
  }
  const connected = st?.state === "connected";
  const mode = state.openServiceMode === "connect" ? "connect" : connected ? "manage" : "connect";
  const msg = state.serviceMsg[svc.id];
  const msgHTML = msg
    ? `<div class="ed-msg ${esc(msg.tone || "")}">${msg.tone === "err" ? ICONS.alert : ""}<span>${esc(msg.text)}</span>${msg.image ? `<img width="196" height="196" alt="jAccount 扫码登录" src="data:image/png;base64,${esc(msg.image)}" />` : ""}</div>`
    : "";
  const busy = state.busyService === svc.id;
  const tools = renderTools(svc, "", mode === "connect");
  const isWarn = svc.id === "share" || svc.id === "wj";
  const drafts = state.serviceDrafts;

  if (mode === "manage") {
    const isConfirming = pendingConfirm?.id === svc.id;
    const confirmAction = isConfirming ? pendingConfirm.action : "";
    const rightControls = isConfirming
      ? `
          <button type="button" class="text-btn" data-ed-action="cancel-confirm" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>取消</button>
          <button type="button" class="pill-btn danger-confirm" data-ed-action="confirm-${esc(confirmAction)}" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>${confirmAction === "revoke" ? "确认撤销" : "确认断开"}</button>
        `
      : `
          ${
            svc.id === "shuiyuan"
              ? `<button type="button" class="text-btn danger" data-ed-action="ask-revoke" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>撤销远端授权</button>`
              : ""
          }
          <button type="button" class="text-btn danger" data-ed-action="ask-logout" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>断开连接</button>
        `;

    return `
      <div class="editor" data-editor="${esc(svc.id)}">
        ${isWarn ? `<div class="ed-callout warn">${ICONS.alert}<div class="ed-callout-body">AI 助手可查询${jAccountAccess[svc.id]}。</div></div>` : ""}
        ${tools}
        ${msgHTML}
        <div class="ed-bar">
          <button type="button" class="text-btn" data-ed-action="reconnect" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>重新连接</button>
          <div class="ed-bar-right">
            ${rightControls}
          </div>
        </div>
      </div>
    `;
  }

  if (Object.hasOwn(jAccountAccess, svc.id)) {
    const instructions = svc.id === "share" ? "在传承交大页面点击「使用 jAccount 登录」。" : "在独立窗口完成 jAccount 登录。";
    const access = role ? jAccountAccess.teaching[role] : jAccountAccess[svc.id];
    const rolePicker = role ? `
      <div class="teaching-role">
        <span class="field-label">登录身份</span>
        <div class="choice-seg" role="group" aria-label="登录身份">
          ${Object.entries(teachingRoles).map(([id, name]) => `<button type="button" data-teaching-role="${id}" aria-pressed="${role === id}" class="${role === id ? "on" : ""}" ${busy ? "disabled" : ""}>${name}</button>`).join("")}
        </div>
      </div>` : "<span></span>";
    return `
      <div class="editor" data-editor="${esc(svc.id)}">
        <div class="ed-note ed-callout${isWarn ? " warn" : ""}">
          ${isWarn ? ICONS.alert : ICONS.shield}
          <div class="ed-callout-body">已接入的 AI 助手可查询${access}。查询结果可能发给模型服务商。</div>
        </div>
        <details class="ed-details">
          <summary>${ICONS.chev}<span>登录与本地凭据说明</span></summary>
          <div class="ed-details-body">${instructions}验证通过后，登录凭据会加密保存在本机，临时窗口数据会清空。${connected ? "新登录会替换当前连接。" : ""}</div>
        </details>
        ${msgHTML}
        <div class="ed-bar${role ? " teaching-login" : ""}">
          ${rolePicker}
          <div class="ed-bar-right">
            ${connected ? `<button type="button" class="text-btn" data-ed-action="back-manage" data-id="${esc(svc.id)}" ${busy ? "disabled" : ""}>返回</button>` : ""}
            <button type="button" class="pill-btn primary" data-ed-action="login-jaccount" data-id="${esc(svc.id)}" data-role="${esc(role)}" ${busy ? "disabled" : ""}>${busy ? "等待完成登录…" : "使用 jAccount 登录"}</button>
          </div>
        </div>
        ${tools}
      </div>
    `;
  }

  const qrButton = `<button type="button" class="pill-btn primary" data-ed-action="login-jaccount" data-id="${esc(svc.id)}" data-role="qr" ${busy ? "disabled" : ""}>${busy ? "正在连接…" : "扫码连接"}</button>`;
  if (svc.id === "pan") {
    return `<div class="editor" data-editor="pan">
      <div class="ed-row"><span class="ed-note">用交我办扫码。已接入的助手可以访问个人云盘文件。上传和新建目录须在本机确认。</span>${qrButton}</div>
      ${msgHTML}${tools}
    </div>`;
  }

  if (Object.hasOwn(tokenEditors, svc.id)) {
    const { openURL, linkText, hint } = tokenEditors[svc.id];
    const draftVal = drafts[svc.id] || "";

    return `
      <form class="editor" data-editor="${esc(svc.id)}" data-token-form="${esc(svc.id)}">
        ${svc.id === "canvas" ? `<div class="ed-row"><span class="ed-note">扫码会新签发个人长期令牌。断开连接仅清除本机凭据，撤销请到 Canvas 账号设置。</span>${qrButton}</div>` : ""}
        <div class="ed-row">
          <span class="ed-note">${hint}</span>
          <button type="button" class="pill-btn external" data-open-url="${esc(openURL)}" title="在默认浏览器${linkText}">${ICONS.externalArrow}<span>${linkText}</span></button>
        </div>
        <div class="ed-row">
          <div class="pass-wrap">
            <input class="ed-input" id="in-token-${esc(svc.id)}" type="password" value="${esc(draftVal)}" placeholder="粘贴访问令牌" autocomplete="off" spellcheck="false" />
            <button type="button" class="pass-eye" data-toggle-pass="in-token-${esc(svc.id)}" aria-label="显示或隐藏令牌" title="显示或隐藏令牌" aria-pressed="false">${ICONS.eye}</button>
          </div>
          <button type="submit" class="pill-btn primary" ${busy ? "disabled" : ""}>${busy ? "验证中…" : "验证并连接"}</button>
          ${connected ? `<button type="button" class="text-btn" data-ed-action="back-manage" data-id="${esc(svc.id)}">取消</button>` : ""}
        </div>
        ${msgHTML}
        ${tools}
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
          <button type="button" class="pill-btn external" data-open-url="https://shuiyuan.sjtu.edu.cn/tos" title="在默认浏览器查看水源服务条款">${ICONS.externalArrow}<span>查看条款</span></button>
        </div>
        <div class="ed-row">
          <button type="button" class="pill-btn external" id="btn-sy-start" ${!state.shuiyuanAgreed || busy ? "disabled" : ""} title="在默认浏览器打开水源授权页">${ICONS.externalArrow}<span>打开水源授权页</span></button>
          <span class="ed-note">点击「授权」后，复制页面返回的密文粘贴到下方。</span>
        </div>
        <textarea class="ed-textarea" id="in-sy-cipher" placeholder="粘贴水源授权页返回的密文" spellcheck="false">${esc(drafts.shuiyuan || "")}</textarea>
        ${msgHTML}
        <div class="ed-bar">
          ${connected ? '<button type="button" class="text-btn" data-ed-action="back-manage" data-id="shuiyuan">取消</button>' : "<span></span>"}
          <div class="ed-bar-right">
            <button type="submit" class="pill-btn primary" id="btn-sy-submit" ${!state.shuiyuanAgreed || !state.shuiyuanStarted || busy ? "disabled" : ""}>${busy ? "验证中…" : "验证并连接"}</button>
          </div>
        </div>
        ${tools}
      </form>
    `;
  }

  return `
    <form class="editor" data-editor="mail" data-mail-form>
      <div class="ed-note ed-callout">
        ${ICONS.shield}
        <div class="ed-callout-body">通过 TLS 只读 IMAP 查询，不改变邮件已读状态，凭据仅加密存于本机。</div>
      </div>
      <details class="ed-details">
        <summary>${ICONS.chev}<span>服务器与客户端专用密码说明</span></summary>
        <div class="ed-details-body">直连 <code>imap.sjtu.edu.cn:993</code>。若邮箱已启用客户端专用密码，请在下方密码栏填写专用密码。</div>
      </details>
      <div class="ed-grid">
        <input class="ed-input" id="in-mail-addr" type="email" value="${esc(drafts.mailAddr || "")}" placeholder="yourname@sjtu.edu.cn" autocomplete="username" spellcheck="false" />
        <div class="pass-wrap">
          <input class="ed-input" id="in-mail-pass" type="password" value="${esc(drafts.mailPass || "")}" placeholder="邮箱密码或客户端专用密码" autocomplete="current-password" />
          <button type="button" class="pass-eye" data-toggle-pass="in-mail-pass" aria-label="显示或隐藏密码" title="显示或隐藏密码" aria-pressed="false">${ICONS.eye}</button>
        </div>
      </div>
      ${msgHTML}
      <div class="ed-bar">
        ${connected ? '<button type="button" class="text-btn" data-ed-action="back-manage" data-id="mail">取消</button>' : "<span></span>"}
        <div class="ed-bar-right">
          <button type="submit" class="pill-btn primary" ${busy ? "disabled" : ""}>${busy ? "验证中…" : "验证并连接"}</button>
        </div>
      </div>
      ${tools}
    </form>
  `;
}

function toggleServiceRow(id) {
  if (state.busyService) return;
  clearConfirm();
  teachingRoleDraft = null;
  if (state.openService === id) {
    state.openService = null;
    state.openServiceMode = "auto";
  } else {
    state.openService = id;
    state.openServiceMode = "auto";
  }
  renderServices();
  revealEditor();
}

function revealEditor() {
  const view = $("#view-services");
  const editor = $(".editor", view);
  if (!editor) return;
  const row = $(".svc-row.open", view);
  const bounds = view.getBoundingClientRect();
  const top = row.getBoundingClientRect().top;
  const bottom = editor.getBoundingClientRect().bottom;
  if (top < bounds.top || bottom > bounds.bottom) {
    if (bottom - top > bounds.height) {
      row.scrollIntoView({ block: "start", behavior: "smooth" });
    } else {
      view.scrollBy({ top: top < bounds.top ? top - bounds.top : bottom - bounds.bottom, behavior: "smooth" });
    }
  }
  const inp = editor.querySelector('input:not([type="checkbox"]), textarea');
  if (inp) setTimeout(() => inp.focus(), 20);
}

function handleListClick(e) {
  const roleButton = e.target.closest("[data-teaching-role]");
  if (roleButton && !state.busyService) {
    teachingRoleDraft = roleButton.dataset.teachingRole;
    delete state.serviceMsg.teaching;
    renderServices();
    $(`[data-teaching-role="${teachingRoleDraft}"]`)?.focus({ preventScroll: true });
    return;
  }
  const copyTool = e.target.closest("[data-copy-tool]");
  if (copyTool) {
    const name = copyTool.dataset.copyTool;
    if (name) void copyText(name, `已复制 ${name}`);
    return;
  }

  const openUrlBtn = e.target.closest("[data-open-url]");
  if (openUrlBtn) {
    void api.openExternal(openUrlBtn.dataset.openUrl).catch((err) => showStatus(errText(err), "err"));
    return;
  }

  const eyeBtn = e.target.closest("[data-toggle-pass]");
  if (eyeBtn) {
    const inp = $(`#${eyeBtn.dataset.togglePass}`);
    if (inp) {
      const show = inp.type === "password";
      inp.type = show ? "text" : "password";
      eyeBtn.setAttribute("aria-pressed", String(show));
    }
    return;
  }

  if (e.target.closest("#btn-sy-start")) {
    void runShuiyuanStart();
    return;
  }

  const edBtn = e.target.closest("[data-ed-action]");
  if (edBtn) {
    const { edAction, id } = edBtn.dataset;
    if (edAction === "reconnect") {
      clearConfirm();
      teachingRoleDraft = null;
      state.openServiceMode = "connect";
      delete state.serviceMsg[id];
      renderServices();
      revealEditor();
    } else if (edAction === "back-manage") {
      clearConfirm();
      state.openServiceMode = "auto";
      delete state.serviceMsg[id];
      renderServices();
      revealEditor();
    } else if (edAction === "login-jaccount") {
      void runJAccountLogin(id, edBtn.dataset.role);
    } else if (edAction === "ask-logout") {
      armConfirm(id, "logout");
    } else if (edAction === "ask-revoke") {
      armConfirm(id, "revoke");
    } else if (edAction === "cancel-confirm") {
      clearConfirm();
      renderServices();
    } else if (edAction === "confirm-logout") {
      clearConfirm();
      void runLogout(id, false);
    } else if (edAction === "confirm-revoke") {
      clearConfirm();
      void runLogout(id, true);
    }
    return;
  }

  const row = e.target.closest("[data-svc-row]");
  if (row) toggleServiceRow(row.dataset.svcRow);
}

function handleListInput(e) {
  const { id, value } = e.target;
  if (id.startsWith("in-token-") && Object.hasOwn(tokenEditors, id.slice(9))) state.serviceDrafts[id.slice(9)] = value;
  else if (id === "in-sy-cipher") state.serviceDrafts.shuiyuan = value;
  else if (id === "in-mail-addr") state.serviceDrafts.mailAddr = value;
  else if (id === "in-mail-pass") state.serviceDrafts.mailPass = value;
}

function handleListChange(e) {
  if (e.target.id === "in-sy-tos") {
    state.shuiyuanAgreed = e.target.checked;
    const startBtn = $("#btn-sy-start");
    const submitBtn = $("#btn-sy-submit");
    if (startBtn) startBtn.disabled = !state.shuiyuanAgreed || state.busyService === "shuiyuan";
    if (submitBtn) submitBtn.disabled = !state.shuiyuanAgreed || !state.shuiyuanStarted || state.busyService === "shuiyuan";
  }
}

function handleListSubmit(e) {
  e.preventDefault();
  const form = e.target;
  if (form.dataset.tokenForm) void runTokenLogin(form.dataset.tokenForm);
  else if (form.hasAttribute("data-shuiyuan-form")) void runShuiyuanComplete();
  else if (form.hasAttribute("data-mail-form")) void runMailLogin();
}

async function runJAccountLogin(id, role) {
  const qr = role === "qr" && ["canvas", "pan"].includes(id);
  if (state.busyService || (!qr && !Object.hasOwn(jAccountAccess, id))) return;
  state.busyService = id;
  state.serviceMsg[id] = { tone: "info", text: qr ? "正在获取二维码…" : "正在打开独立登录窗口…" };
  renderServices();
  try {
    const res = await api.loginJAccount(id, role);
    state.serviceStates[id] = res;
    teachingRoleDraft = null;
    delete state.serviceMsg[id];
    state.openService = null;
    state.openServiceMode = "auto";
    const identity = res.role ? `（${teachingRoles[res.role]}）` : "";
    showStatus(`${state.meta.services.find((s) => s.id === id)?.name || id}已连接${identity}`, "ok");
  } catch (err) {
    state.serviceMsg[id] = { tone: "err", text: errText(err) };
  } finally {
    state.busyService = null;
    renderServices();
  }
}

async function runTokenLogin(id) {
  if (state.busyService) return;
  const raw = $(`#in-token-${id}`)?.value ?? state.serviceDrafts[id] ?? "";
  state.serviceDrafts[id] = raw;
  const token = raw.trim();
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
    const res = await api.loginToken(id, token);
    state.serviceStates[id] = res;
    state.serviceDrafts[id] = "";
    delete state.serviceMsg[id];
    state.openService = null;
    state.openServiceMode = "auto";
    showStatus(`${state.meta.services.find((s) => s.id === id)?.name || id}已连接`, "ok");
  } catch (err) {
    state.serviceMsg[id] = { tone: "err", text: errText(err) };
  } finally {
    state.busyService = null;
    renderServices();
  }
}

async function runShuiyuanStart() {
  try {
    await api.startShuiyuanAuth();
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
  const raw = $("#in-sy-cipher")?.value ?? state.serviceDrafts.shuiyuan ?? "";
  state.serviceDrafts.shuiyuan = raw;
  const cipher = raw.trim();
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
    const res = await api.completeShuiyuanAuth(cipher);
    state.serviceStates.shuiyuan = res;
    state.serviceDrafts.shuiyuan = "";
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
  const rawAddr = $("#in-mail-addr")?.value ?? state.serviceDrafts.mailAddr ?? "";
  const pass = $("#in-mail-pass")?.value ?? state.serviceDrafts.mailPass ?? "";
  state.serviceDrafts.mailAddr = rawAddr;
  state.serviceDrafts.mailPass = pass;
  const addr = rawAddr.trim();
  if (!addr || !pass) {
    state.serviceMsg.mail = { tone: "err", text: "请输入完整的 @sjtu.edu.cn 邮箱地址和密码" };
    renderServices();
    return;
  }
  state.busyService = "mail";
  state.serviceMsg.mail = { tone: "info", text: "正在通过安全只读 IMAP 验证…" };
  renderServices();
  try {
    const res = await api.loginMail(addr, pass);
    state.serviceStates.mail = res;
    state.serviceDrafts.mailAddr = "";
    state.serviceDrafts.mailPass = "";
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
    await api.logout(id, revoke);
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
