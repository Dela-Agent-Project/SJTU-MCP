(() => {
  const api = {
    call: (method, ...args) => window.mygo.call(`API.${method}`, ...args),
    on: (event, fn) => window.mygo.on(event, fn),
  };

  const state = {
    meta: null,
    activeTab: "services",
    serviceStates: {},
    loadingServices: false,
    agents: [],
    selectedAgents: new Set(),
    importOutcomes: {},
    directoryItems: [],
    doctorReport: null,
    modalService: null,
    busy: false,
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

  function toast(message) {
    const region = $("#toast-region");
    const el = document.createElement("div");
    el.className = "toast";
    el.textContent = message;
    region.appendChild(el);
    setTimeout(() => el.remove(), 2600);
  }

  async function copyText(text, successMsg = "已复制到剪贴板") {
    try {
      await navigator.clipboard.writeText(text);
      toast(successMsg);
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
      toast(successMsg);
    }
  }

  function errorMessage(err) {
    if (!err) return "操作失败";
    if (typeof err === "string") return err;
    return err.message || String(err);
  }

  function switchTab(tab) {
    state.activeTab = tab;
    $$(".nav-item").forEach((btn) => {
      const active = btn.dataset.tab === tab;
      btn.classList.toggle("active", active);
      btn.setAttribute("aria-selected", String(active));
    });
    $$(".panel").forEach((panel) => {
      const active = panel.id === `panel-${tab}`;
      panel.classList.toggle("active", active);
      panel.hidden = !active;
    });
    if (tab === "agents" && state.agents.length === 0) {
      void loadAgents();
    }
    if (tab === "directory" && state.directoryItems.length === 0) {
      void loadDirectory($("#directory-search").value);
    }
    if (tab === "doctor" && !state.doctorReport) {
      void loadDoctor();
    }
  }

  function statusPillHTML(st) {
    if (!st || st.state === "checking") {
      return '<span class="pill pill-checking"><span class="pill-dot"></span>检查中…</span>';
    }
    switch (st.state) {
      case "connected":
        return '<span class="pill pill-ok"><span class="pill-dot"></span>已连接</span>';
      case "expired":
        return '<span class="pill pill-warn"><span class="pill-dot"></span>已过期</span>';
      case "unavailable":
        return '<span class="pill pill-danger"><span class="pill-dot"></span>暂不可用</span>';
      default:
        return '<span class="pill"><span class="pill-dot"></span>未连接</span>';
    }
  }

  function renderServices() {
    if (!state.meta) return;
    const list = $("#services-list");
    const services = state.meta.services || [];
    let connectedCount = 0;

    list.innerHTML = services
      .map((svc) => {
        const st = state.serviceStates[svc.id] || { state: state.loadingServices ? "checking" : "signed_out" };
        if (st.state === "connected") connectedCount++;
        const connected = st.state === "connected";
        const showDetail = (st.state === "expired" || st.state === "unavailable") && st.message;
        const connectLabel = connected ? "重新连接" : "连接";

        return `
          <article class="service-card" data-service="${esc(svc.id)}">
            <div class="service-main">
              <div class="service-top">
                <span class="service-name">${esc(svc.name)}</span>
                ${statusPillHTML(st)}
                <span class="service-tags">${esc(svc.tags)}</span>
              </div>
              <p class="service-summary">${esc(svc.summary)}</p>
              ${showDetail ? `<p class="service-note ${st.state === "unavailable" ? "danger" : ""}">${esc(st.message)}</p>` : ""}
            </div>
            <div class="service-actions">
              ${connected ? `<button class="btn btn-ghost btn-sm" type="button" data-action="manage" data-id="${esc(svc.id)}">详情 / 断开</button>` : ""}
              <button class="btn ${connected ? "btn-secondary" : "btn-primary"}" type="button" data-action="connect" data-id="${esc(svc.id)}">${connectLabel}</button>
            </div>
          </article>
        `;
      })
      .join("");

    $("#nav-connected-badge").textContent = `${connectedCount}/${services.length}`;
    const showHint = !state.loadingServices && connectedCount === 0;
    $("#onboarding-hint").classList.toggle("hidden", !showHint);
  }

  async function refreshServices() {
    if (!state.meta) return;
    state.loadingServices = true;
    const btn = $("#btn-refresh-services");
    btn.disabled = true;
    btn.textContent = "检查中…";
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
      toast(errorMessage(err));
    } finally {
      state.loadingServices = false;
      btn.disabled = false;
      btn.textContent = "刷新状态";
      renderServices();
    }
  }

  /* Modal Helpers */
  function openModal({ title, subtitle, bodyHTML, footerHTML }) {
    $("#modal-title").textContent = title;
    $("#modal-subtitle").textContent = subtitle || "";
    $("#modal-body").innerHTML = bodyHTML;
    $("#modal-footer").innerHTML = footerHTML;
    $("#modal-backdrop").classList.remove("hidden");
  }

  function closeModal(force = false) {
    if (state.busy && !force) return;
    state.modalService = null;
    $("#modal-backdrop").classList.add("hidden");
    $("#modal-body").innerHTML = "";
    $("#modal-footer").innerHTML = "";
  }

  function setModalStatus(text, tone = "info") {
    const box = $("#modal-status");
    if (!box) return;
    if (!text) {
      box.classList.add("hidden");
      box.textContent = "";
      return;
    }
    box.className = `form-status ${tone}`;
    box.textContent = text;
  }

  function serviceMetaById(id) {
    return (state.meta?.services || []).find((s) => s.id === id);
  }

  function openConnectModal(id) {
    const svc = serviceMetaById(id);
    if (!svc) return;
    state.modalService = id;

    if (id === "teaching") {
      openModal({
        title: `连接 ${svc.name}`,
        subtitle: "使用本机独立 WebView 完成 jAccount 登录，会话加密存于系统钥匙串",
        bodyHTML: `
          <div class="step-guide">
            <div class="step-item">
              <div class="step-rail"><span class="step-num">1</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">打开独立的学校登录窗口</div>
                <p class="step-desc">程序会弹出临时隔离窗口，只允许访问 <code>i.sjtu.edu.cn</code> 与 <code>jaccount.sjtu.edu.cn</code>，不读取你日常浏览器的 Cookie。</p>
              </div>
            </div>
            <div class="step-item">
              <div class="step-rail"><span class="step-num">2</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">完成 jAccount 认证</div>
                <p class="step-desc">登录成功跳回教学信息服务网后，窗口会自动验证课表权限、保存会话并立即清空临时窗口数据。</p>
              </div>
            </div>
          </div>
          <div id="modal-status" class="form-status hidden"></div>
        `,
        footerHTML: `
          <button class="btn btn-secondary" type="button" data-modal-cancel>取消</button>
          <button id="btn-start-teaching" class="btn btn-primary" type="button">打开交大登录窗口</button>
        `,
      });
      $("#btn-start-teaching").addEventListener("click", async () => {
        if (state.busy) return;
        state.busy = true;
        const btn = $("#btn-start-teaching");
        btn.disabled = true;
        btn.textContent = "等待完成登录…";
        setModalStatus("正在打开交大登录窗口…", "info");
        try {
          const res = await api.call("LoginTeaching");
          state.serviceStates.teaching = res;
          renderServices();
          closeModal(true);
          toast("教学信息服务网已连接");
        } catch (err) {
          setModalStatus(errorMessage(err), "error");
          btn.disabled = false;
          btn.textContent = "重新打开登录窗口";
        } finally {
          state.busy = false;
        }
      });
      return;
    }

    if (id === "canvas" || id === "jcourse") {
      const isCanvas = id === "canvas";
      const targetURL = isCanvas ? "https://oc.sjtu.edu.cn/profile/settings" : "https://course.sjtu.plus/api-key";
      const openBtnText = isCanvas ? "打开 Canvas 账号设置" : "打开选课社区 API Key 页面";
      const step2Text = isCanvas
        ? '在「已批准的集成」区域点击 <strong>+ 新访问令牌</strong>，用途填写 <code>sjtu-mcp</code>，生成后复制令牌。'
        : "登录后点击 <strong>新建 API Key</strong>，复制页面生成的完整密钥。";
      const labelText = isCanvas ? "Canvas 个人访问令牌" : "选课社区 API Key";

      openModal({
        title: `连接 ${svc.name}`,
        subtitle: "先在学校页面生成个人令牌，再粘贴到下方完成校验",
        bodyHTML: `
          <form id="token-form" class="step-guide">
            <div class="step-item">
              <div class="step-rail"><span class="step-num">1</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">前往生成页面</div>
                <p class="step-desc">点击下方按钮，在默认浏览器中打开个人设置页。</p>
                <button id="btn-open-token-url" class="btn btn-secondary btn-sm" type="button">${openBtnText} ↗</button>
              </div>
            </div>
            <div class="step-item">
              <div class="step-rail"><span class="step-num">2</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">新建并复制令牌</div>
                <p class="step-desc">${step2Text}</p>
              </div>
            </div>
            <div class="step-item">
              <div class="step-rail"><span class="step-num">3</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">粘贴并验证</div>
                <div class="field-group">
                  <label class="field-label" for="token-input">${labelText}</label>
                  <div class="password-wrap">
                    <input id="token-input" class="input" type="password" placeholder="粘贴刚才复制的令牌" autocomplete="off" spellcheck="false" />
                    <button id="btn-toggle-token" class="btn btn-secondary btn-sm" type="button">显示</button>
                  </div>
                </div>
              </div>
            </div>
          </form>
          <div id="modal-status" class="form-status hidden"></div>
        `,
        footerHTML: `
          <button class="btn btn-secondary" type="button" data-modal-cancel>取消</button>
          <button id="btn-submit-token" class="btn btn-primary" type="submit" form="token-form">验证并连接</button>
        `,
      });

      $("#btn-open-token-url").addEventListener("click", () => {
        void api.call("OpenExternal", targetURL).catch((err) => toast(errorMessage(err)));
      });
      $("#btn-toggle-token").addEventListener("click", () => {
        const inp = $("#token-input");
        const hidden = inp.type === "password";
        inp.type = hidden ? "text" : "password";
        $("#btn-toggle-token").textContent = hidden ? "隐藏" : "显示";
      });
      $("#token-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        if (state.busy) return;
        const token = $("#token-input").value.trim();
        if (!token) {
          setModalStatus("请先粘贴访问令牌。", "error");
          $("#token-input").focus();
          return;
        }
        state.busy = true;
        const btn = $("#btn-submit-token");
        btn.disabled = true;
        btn.textContent = "验证中…";
        setModalStatus("正在验证令牌并保存…", "info");
        try {
          const res = await api.call("LoginToken", id, token);
          state.serviceStates[id] = res;
          renderServices();
          closeModal(true);
          toast(`${svc.name}已连接`);
        } catch (err) {
          setModalStatus(errorMessage(err), "error");
          btn.disabled = false;
          btn.textContent = "验证并连接";
        } finally {
          state.busy = false;
        }
      });
      setTimeout(() => $("#token-input")?.focus(), 40);
      return;
    }

    if (id === "shuiyuan") {
      openModal({
        title: `连接 ${svc.name}`,
        subtitle: "仅申请只读权限；授权密钥通过一次性 RSA 密钥对在本地解密",
        bodyHTML: `
          <form id="shuiyuan-form" class="step-guide">
            <div class="step-item">
              <div class="step-rail"><span class="step-num">1</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">确认社区条款</div>
                <label class="checkbox-row">
                  <input id="shuiyuan-tos" type="checkbox" />
                  <span>我已阅读 <button id="btn-open-tos" class="link-btn" type="button">水源社区服务条款</button>，了解非官方客户端须遵守社区许可要求。</span>
                </label>
              </div>
            </div>
            <div class="step-item">
              <div class="step-rail"><span class="step-num">2</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">生成一次性授权页</div>
                <p class="step-desc">点击下方按钮打开浏览器授权页，在水源页面点击「授权」后，复制页面返回的密文。</p>
                <button id="btn-start-shuiyuan" class="btn btn-secondary btn-sm" type="button" disabled>打开水源社区授权页 ↗</button>
              </div>
            </div>
            <div class="step-item">
              <div class="step-rail"><span class="step-num">3</span><span class="step-line"></span></div>
              <div class="step-content">
                <div class="step-title">粘贴授权密文</div>
                <textarea id="shuiyuan-cipher" class="textarea" placeholder="把水源页面返回的完整授权密文粘贴到这里" spellcheck="false"></textarea>
              </div>
            </div>
          </form>
          <div id="modal-status" class="form-status hidden"></div>
        `,
        footerHTML: `
          <button class="btn btn-secondary" type="button" data-modal-cancel>取消</button>
          <button id="btn-submit-shuiyuan" class="btn btn-primary" type="submit" form="shuiyuan-form" disabled>验证并连接</button>
        `,
      });

      let authStarted = false;
      const syncShuiyuanButtons = () => {
        const agreed = $("#shuiyuan-tos").checked;
        $("#btn-start-shuiyuan").disabled = !agreed || state.busy;
        $("#btn-submit-shuiyuan").disabled = !agreed || !authStarted || state.busy;
      };
      $("#shuiyuan-tos").addEventListener("change", syncShuiyuanButtons);
      $("#btn-open-tos").addEventListener("click", () => {
        void api.call("OpenExternal", "https://shuiyuan.sjtu.edu.cn/tos").catch((err) => toast(errorMessage(err)));
      });
      $("#btn-start-shuiyuan").addEventListener("click", async () => {
        try {
          await api.call("StartShuiyuanAuth");
          authStarted = true;
          syncShuiyuanButtons();
          setModalStatus("已在浏览器中打开水源授权页。完成授权后，请复制返回的密文粘贴到第 3 步。", "info");
          $("#shuiyuan-cipher").focus();
        } catch (err) {
          setModalStatus(errorMessage(err), "error");
        }
      });
      $("#shuiyuan-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        if (state.busy) return;
        const cipher = $("#shuiyuan-cipher").value.trim();
        if (!cipher) {
          setModalStatus("请先粘贴水源授权页返回的密文。", "error");
          return;
        }
        state.busy = true;
        syncShuiyuanButtons();
        $("#btn-submit-shuiyuan").textContent = "验证中…";
        setModalStatus("正在解密并验证只读权限…", "info");
        try {
          const res = await api.call("CompleteShuiyuanAuth", cipher);
          state.serviceStates.shuiyuan = res;
          renderServices();
          closeModal(true);
          toast("水源社区已连接");
        } catch (err) {
          setModalStatus(errorMessage(err), "error");
          $("#btn-submit-shuiyuan").textContent = "验证并连接";
        } finally {
          state.busy = false;
          syncShuiyuanButtons();
        }
      });
      return;
    }

    if (id === "mail") {
      openModal({
        title: `连接 ${svc.name}`,
        subtitle: "通过加密只读 IMAP 连接 imap.sjtu.edu.cn:993，不改变邮件已读状态",
        bodyHTML: `
          <form id="mail-form" class="field-group" style="gap: 14px;">
            <div class="field-group">
              <label class="field-label" for="mail-address">交大邮箱地址</label>
              <input id="mail-address" class="input" type="email" placeholder="yourname@sjtu.edu.cn" autocomplete="username" spellcheck="false" />
            </div>
            <div class="field-group">
              <label class="field-label" for="mail-password">密码（若开启客户端专用密码，请填专用密码）</label>
              <div class="password-wrap">
                <input id="mail-password" class="input" type="password" placeholder="输入邮箱密码" autocomplete="current-password" />
                <button id="btn-toggle-mail-pass" class="btn btn-secondary btn-sm" type="button">显示</button>
              </div>
            </div>
          </form>
          <div id="modal-status" class="form-status hidden"></div>
        `,
        footerHTML: `
          <button class="btn btn-secondary" type="button" data-modal-cancel>取消</button>
          <button id="btn-submit-mail" class="btn btn-primary" type="submit" form="mail-form">验证并连接</button>
        `,
      });

      $("#btn-toggle-mail-pass").addEventListener("click", () => {
        const inp = $("#mail-password");
        const hidden = inp.type === "password";
        inp.type = hidden ? "text" : "password";
        $("#btn-toggle-mail-pass").textContent = hidden ? "隐藏" : "显示";
      });
      $("#mail-form").addEventListener("submit", async (e) => {
        e.preventDefault();
        if (state.busy) return;
        const addr = $("#mail-address").value.trim();
        const pass = $("#mail-password").value;
        if (!addr || !pass) {
          setModalStatus("请输入完整的 @sjtu.edu.cn 邮箱地址与密码。", "error");
          return;
        }
        state.busy = true;
        const btn = $("#btn-submit-mail");
        btn.disabled = true;
        btn.textContent = "验证中…";
        setModalStatus("正在通过安全 IMAP 验证邮箱登录…", "info");
        try {
          const res = await api.call("LoginMail", addr, pass);
          state.serviceStates.mail = res;
          renderServices();
          closeModal(true);
          toast("交大邮箱已连接");
        } catch (err) {
          setModalStatus(errorMessage(err), "error");
          btn.disabled = false;
          btn.textContent = "验证并连接";
        } finally {
          state.busy = false;
        }
      });
      setTimeout(() => $("#mail-address")?.focus(), 40);
    }
  }

  function openManageModal(id) {
    const svc = serviceMetaById(id);
    if (!svc) return;
    state.modalService = id;
    const examplesHTML = (svc.examples || [])
      .map(
        (ex, idx) => `
          <div class="example-row">
            <span class="example-label">${esc(ex.label)}</span>
            <span class="example-cmd">${esc(ex.command)}</span>
            <button class="btn btn-secondary btn-sm" type="button" data-copy-ex="${idx}">复制</button>
          </div>
        `
      )
      .join("");

    openModal({
      title: svc.name,
      subtitle: "常用命令行示例与本机凭据管理",
      bodyHTML: `
        <div class="field-group">
          <div class="field-label">命令行快速验证</div>
          <div class="example-list">${examplesHTML}</div>
        </div>
        <div id="modal-status" class="form-status hidden"></div>
      `,
      footerHTML: `
        ${
          id === "shuiyuan"
            ? '<button id="btn-revoke-shuiyuan" class="btn btn-danger-ghost" type="button">撤销远端授权并退出</button>'
            : ""
        }
        <button id="btn-disconnect" class="btn btn-danger-ghost" type="button">断开本地连接</button>
        <button class="btn btn-secondary" type="button" data-modal-cancel>关闭</button>
      `,
    });

    $$("[data-copy-ex]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const ex = svc.examples[Number(btn.dataset.copyEx)];
        if (ex) void copyText(ex.command, `已复制：${ex.label}`);
      });
    });

    const handleLogout = async (revoke) => {
      if (state.busy) return;
      state.busy = true;
      setModalStatus(revoke ? "正在撤销水源远端授权并清除本地凭据…" : "正在清除本地凭据…", "info");
      try {
        await api.call("Logout", id, revoke);
        state.serviceStates[id] = { id, state: "signed_out", message: "未连接" };
        renderServices();
        closeModal(true);
        toast(revoke ? "已撤销水源社区远端授权并退出" : `${svc.name}已断开连接`);
      } catch (err) {
        setModalStatus(errorMessage(err), "error");
      } finally {
        state.busy = false;
      }
    };

    $("#btn-disconnect").addEventListener("click", () => void handleLogout(false));
    $("#btn-revoke-shuiyuan")?.addEventListener("click", () => void handleLogout(true));
  }

  /* Agents Tab */
  async function loadAgents() {
    try {
      const list = await api.call("ListAgents");
      state.agents = list || [];
      if (state.selectedAgents.size === 0) {
        state.agents.filter((a) => a.detected).forEach((a) => state.selectedAgents.add(a.name));
      }
      renderAgents();
    } catch (err) {
      toast(errorMessage(err));
    }
  }

  function renderAgents() {
    const container = $("#agents-list");
    const detectedCount = state.agents.filter((a) => a.detected).length;
    $("#nav-agents-badge").textContent = detectedCount > 0 ? `${detectedCount}` : "";
    $("#btn-import-agents").disabled = state.selectedAgents.size === 0;

    container.innerHTML = state.agents
      .map((agent) => {
        const checked = state.selectedAgents.has(agent.name);
        const outcome = state.importOutcomes[agent.name];
        let badge = agent.detected
          ? '<span class="pill pill-ok">已检测</span>'
          : '<span class="pill">未检测到目录</span>';
        if (outcome) {
          badge = `<span class="pill ${outcome.ok ? "pill-ok" : "pill-warn"}">${esc(outcome.result)}</span>`;
        }
        return `
          <label class="agent-row">
            <input type="checkbox" data-agent="${esc(agent.name)}" ${checked ? "checked" : ""} />
            <div class="agent-info">
              <div class="agent-head">
                <span class="agent-name">${esc(agent.name)}</span>
              </div>
              <div class="agent-path" title="${esc(agent.file)}">${esc(agent.file)}</div>
              ${outcome?.notice ? `<div class="agent-notice">${esc(outcome.notice)}</div>` : ""}
            </div>
            <div class="agent-status">${badge}</div>
          </label>
        `;
      })
      .join("");

    container.querySelectorAll('input[type="checkbox"]').forEach((cb) => {
      cb.addEventListener("change", () => {
        const name = cb.dataset.agent;
        if (cb.checked) state.selectedAgents.add(name);
        else state.selectedAgents.delete(name);
        $("#btn-import-agents").disabled = state.selectedAgents.size === 0;
      });
    });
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
      toast(`已处理 ${outcomes.length} 个客户端（成功 ${okCount} 个）`);
    } catch (err) {
      toast(errorMessage(err));
    } finally {
      btn.textContent = "写入所选配置";
      btn.disabled = state.selectedAgents.size === 0;
    }
  }

  /* Directory Tab */
  async function loadDirectory(query) {
    try {
      const items = await api.call("SearchDirectory", query || "");
      state.directoryItems = items || [];
      renderDirectory();
    } catch (err) {
      toast(errorMessage(err));
    }
  }

  function renderDirectory() {
    const grid = $("#directory-grid");
    if (state.directoryItems.length === 0) {
      grid.innerHTML = '<div class="empty-state">未找到匹配的校园入口，清空关键词可查看全部。</div>';
      return;
    }
    grid.innerHTML = state.directoryItems
      .map(
        (item) => `
          <button class="directory-card" type="button" data-url="${esc(item.url)}">
            <span class="directory-name">
              <span>${esc(item.name)}</span>
              <span class="directory-arrow">↗</span>
            </span>
            <span class="directory-url">${esc(item.url)}</span>
          </button>
        `
      )
      .join("");

    grid.querySelectorAll(".directory-card").forEach((card) => {
      card.addEventListener("click", () => {
        void api.call("OpenExternal", card.dataset.url).catch((err) => toast(errorMessage(err)));
      });
    });
  }

  /* Doctor Tab */
  async function loadDoctor() {
    const btn = $("#btn-run-doctor");
    btn.disabled = true;
    btn.textContent = "检查中…";
    try {
      state.doctorReport = await api.call("RunDoctor");
      renderDoctor();
    } catch (err) {
      toast(errorMessage(err));
    } finally {
      btn.disabled = false;
      btn.textContent = "重新检查";
    }
  }

  function renderDoctor() {
    const list = $("#doctor-checks");
    const checks = state.doctorReport?.checks || [];
    list.innerHTML = checks
      .map(
        (c) => `
          <div class="doctor-item">
            <div>
              <div class="doctor-label">${esc(c.label)}</div>
              <div class="doctor-msg">${esc(c.message)}</div>
            </div>
            <span class="pill ${c.ok ? "pill-ok" : "pill-danger"}">
              <span class="pill-dot"></span>${c.ok ? "正常" : "异常"}
            </span>
          </div>
        `
      )
      .join("");
  }

  /* Event Wiring */
  function bindStaticEvents() {
    $$(".nav-item").forEach((btn) => {
      btn.addEventListener("click", () => switchTab(btn.dataset.tab));
    });

    $("#btn-refresh-services").addEventListener("click", () => void refreshServices());
    $("#btn-go-agents").addEventListener("click", () => switchTab("agents"));

    $("#services-list").addEventListener("click", (e) => {
      const btn = e.target.closest("button[data-action]");
      if (!btn) return;
      const { action, id } = btn.dataset;
      if (action === "connect") openConnectModal(id);
      else if (action === "manage") openManageModal(id);
    });

    $("#btn-refresh-agents").addEventListener("click", () => {
      state.importOutcomes = {};
      void loadAgents();
    });
    $("#btn-select-detected").addEventListener("click", () => {
      state.selectedAgents.clear();
      state.agents.filter((a) => a.detected).forEach((a) => state.selectedAgents.add(a.name));
      renderAgents();
    });
    $("#btn-import-agents").addEventListener("click", () => void importSelectedAgents());
    $("#btn-copy-snippet").addEventListener("click", () => {
      if (state.meta?.configSnippet) void copyText(state.meta.configSnippet, "已复制通用 MCP 配置");
    });

    const searchInput = $("#directory-search");
    const clearBtn = $("#btn-clear-search");
    searchInput.addEventListener("input", () => {
      const q = searchInput.value;
      clearBtn.classList.toggle("hidden", !q);
      void loadDirectory(q);
    });
    clearBtn.addEventListener("click", () => {
      searchInput.value = "";
      clearBtn.classList.add("hidden");
      void loadDirectory("");
      searchInput.focus();
    });

    $("#btn-run-doctor").addEventListener("click", () => void loadDoctor());

    $("#btn-modal-close").addEventListener("click", () => closeModal());
    $("#modal-backdrop").addEventListener("click", (e) => {
      if (e.target.id === "modal-backdrop" || e.target.closest("[data-modal-cancel]")) {
        closeModal();
      }
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && !$("#modal-backdrop").classList.contains("hidden")) {
        e.preventDefault();
        closeModal();
      }
    });

    api.on("sjtu:login-progress", (ev) => {
      if (state.modalService === "teaching" && ev?.message) {
        setModalStatus(ev.message, "info");
      }
    });
  }

  async function init() {
    bindStaticEvents();
    try {
      const meta = await api.call("Meta");
      state.meta = meta;
      $("#app-version").textContent = `v${meta.version}`;
      $("#config-snippet").textContent = meta.configSnippet || "";
      $("#meta-command").textContent = meta.command || "";
      $("#meta-mcp-cmd").textContent = `${meta.command || "sjtu-mcp"} ${(meta.args || ["mcp"]).join(" ")}`;
      $("#meta-data-home").textContent = meta.dataHome || "";

      switchTab(meta.initialTab || "services");
      void refreshServices();
      void loadAgents();
    } catch (err) {
      toast(errorMessage(err));
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => void init(), { once: true });
  } else {
    void init();
  }
})();
