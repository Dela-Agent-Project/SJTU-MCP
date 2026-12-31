// Campus services view: grouped list with inline expandable connect & manage editors.
import { api } from "../api.js";
import { state } from "../store.js";
import { $, esc, errText, copyText } from "../utils/dom.js";
import { ICONS } from "../utils/icons.js";
import { showStatus, statusIndicatorHTML } from "../components/status.js";
import { setRefreshing } from "../components/header.js";

let jumpToAgents = () => {};

export function mountServices({ onJumpAgents }) {
  jumpToAgents = onJumpAgents;
  const host = $("#view-services");
  host.innerHTML = `
    <div class="row-head">
      <span id="services-summary" class="head-note">正在检查连接状态…</span>
      <div class="head-actions">
        <button type="button" class="text-btn" id="btn-jump-agents">接入 AI 助手 ›</button>
      </div>
    </div>
    <div class="list" id="services-list" aria-live="polite"></div>
    <p class="after-note">凭据按服务独立加密保存在本机钥匙串，直连学校接口，不经第三方中转。</p>
  `;

  $("#btn-jump-agents", host).addEventListener("click", () => jumpToAgents());

  const list = $("#services-list", host);
  list.addEventListener("click", handleListClick);
  list.addEventListener("change", handleListChange);
  list.addEventListener("submit", handleListSubmit);

  api.onLoginProgress((ev) => {
    if (!ev?.message) return;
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
  });
}

export async function refreshServices() {
  if (!state.meta) return;
  state.loadingServices = true;
  setRefreshing(true);
  for (const svc of state.meta.services) {
    state.serviceStates[svc.id] = { id: svc.id, state: "checking", message: "检查中" };
  }
  renderServices();

  try {
    const summary = await api.checkAll();
    for (const item of summary.services || []) {
      state.serviceStates[item.id] = item;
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
        ${isOpen ? renderEditor(svc, st) : ""}
      `;
    })
    .join("");

  $("#services-list").innerHTML = html;
  $("#services-summary").textContent = state.loadingServices
    ? "正在检查连接状态…"
    : `${services.length} 项校园服务 · 已连接 ${connected}`;
}

export function closeOpenService() {
  if (!state.openService || state.busyService) return false;
  state.openService = null;
  state.openServiceMode = "auto";
  renderServices();
  return true;
}

function renderEditor(svc, st) {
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
  focusEditorInput();
}

function focusEditorInput() {
  if (!state.openService) return;
  const editor = $(`.editor[data-editor="${state.openService}"]`);
  const inp = editor?.querySelector('input:not([type="checkbox"]), textarea');
  if (inp) setTimeout(() => inp.focus(), 20);
}

function handleListClick(e) {
  const openUrlBtn = e.target.closest("[data-open-url]");
  if (openUrlBtn) {
    void api.openExternal(openUrlBtn.dataset.openUrl).catch((err) => showStatus(errText(err), "err"));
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

  if (e.target.closest("#btn-sy-start")) {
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
      focusEditorInput();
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
  if (row) toggleServiceRow(row.dataset.svcRow);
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

async function runTeachingLogin() {
  if (state.busyService) return;
  state.busyService = "teaching";
  state.serviceMsg.teaching = { tone: "info", text: "正在打开学校独立登录窗口…" };
  renderServices();
  try {
    const res = await api.loginTeaching();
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
  const token = $(`#in-token-${id}`)?.value.trim() || "";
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
    const res = await api.completeShuiyuanAuth(cipher);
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
    const res = await api.loginMail(addr, pass);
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
