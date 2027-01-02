(phase, arg = "") => {
  const unsupported = { status: "unsupported" }, waiting = { status: "waiting" };
  const url = new URL(location.href);
  if (window !== window.top || url.username || url.password || typeof arg !== "string") return unsupported;
  const path = url.origin + url.pathname;
  const portal = "https://my.sjtu.edu.cn/ui/task/";
  const clean = s => (s || "").replace(/\s+/g, " ").trim();
  const compact = s => s.replace(/\s/g, "");
  const text = el => (el.innerText ?? el.textContent).trim();
  const placeholder = /^(?:#|javascript:\s*(?:void\(0\))?;?)?$/i;
  const disabled = ':disabled,[disabled],[aria-disabled="true" i],.disabled,.is-disabled';

  // A disabled start button is visible while the applicant reads the notice.
  function visible(el, interactive = false) {
    if (!el?.isConnected || !el.getClientRects().length || el.closest('[hidden],[inert],[aria-hidden="true" i]') ||
        (interactive && el.closest(disabled))) return false;
    for (let p = el; p; p = p.parentElement) {
      const css = getComputedStyle(p);
      if (css.display === "none" || css.visibility !== "visible" || css.opacity === "0" ||
          css.contentVisibility === "hidden" || (interactive && css.pointerEvents === "none")) return false;
    }
    return true;
  }

  // A disabled or hidden label must not leave its wrapper as a click target.
  function exactEntries(selector, label) {
    const exact = [...document.querySelectorAll(selector)].filter(el => clean(el.textContent) === label);
    return exact.filter(el => !exact.some(child => child !== el && el.contains(child)) &&
      visible(el, true) && clean(text(el)) === label);
  }

  if (phase === "portal" || phase === "pending") {
    if (path !== portal || !document.body?.innerText.includes("待办事项")) return waiting;
    if (phase === "portal") return { status: "portal" };
    const attempted = Symbol.for("sjtu-mcp.jwb.pendingAttempt");
    if (document[attempted]) return waiting;
    const tabs = exactEntries("a,button,div,span,li,p,h3,h4", "待办事项");
    if (tabs.length !== 1 || tabs[0].closest("label,form,[form],[formaction],[download],[target]")) return waiting;
    const link = tabs[0].closest("a[href]");
    if (link && !placeholder.test(link.getAttribute("href").trim()) && link.href !== portal + "todo") return waiting;
    document[attempted] = true;
    tabs[0].click();
    return { status: "clicked" };
  }

  if (["category", "locate", "service"].includes(phase)) {
    if (url.href !== portal) return unsupported;
    const label = arg;
    const blocked = s => /保存|暂存|发起|启动|终止|提交|执行|同意|确认|审批|审核|送审|通过|拒绝|退回|撤回|撤销|转交|转办|签署|签批|签名|发送|删除|作废|取消|确定|继续|下一步|^办理$|开始办理|立即办理|办结|支付|下单|待办|待处理|已办|在办|抄送|订单|我的|^个人$|个人中心|个人菜单|个人设置|个人信息|个人资料|用户中心|账号|账户|密码|登录|登出|退出|注销|消息中心/.test(compact(s)) ||
      /\b(?:save|start|terminate|submit|execute|accept|agree|confirm|approve|reject|delete|cancel|logout|login|pay)\b/i.test(s);
    if (!label || clean(label) !== label || /[\x00-\x1f\x7f\u200b-\u200f\u202a-\u202e\u2066-\u2069]/.test(label) ||
        blocked(label)) return unsupported;
    const matches = exactEntries("a,button,div,span,li,p,h2,h3,h4,strong,em,label", label);
    if (!matches.length) return waiting;
    if (matches.length !== 1) return { status: "ambiguous" };
    const target = matches[0];
    if (target.closest("button,form,label,summary,table,dialog,header,footer,[role=button],[role=dialog]," +
        "[role=toolbar],[contenteditable],[onclick],[data-action],[data-href],[data-url],[download],[ping]")) return unsupported;
    const excluded = /\b(todo|pending|orders?|profile|user|account|personal|avatar|notifications?|actions?|toolbar|modal|dialog|btn|button)\b/i;
    for (let node = target; node && node !== document.body; node = node.parentElement) {
      const labelledBy = (node.getAttribute("aria-labelledby") || "").split(/\s+/)
        .map(id => document.getElementById(id)?.textContent).join(" ");
      const meta = [node.id, node.className, node.title, node.getAttribute("aria-label"), labelledBy].join(" ")
        .replace(/([a-z])([A-Z])/g, "$1 $2").replace(/_/g, " ");
      if (blocked(meta) || excluded.test(meta)) return unsupported;
      if ([...node.children].some(child => child.matches("h1,h2,h3,h4,h5,h6,[role=heading],.panel-title") &&
          blocked(child.textContent))) return unsupported;
      if (node.matches("a[href]")) {
        // A fragment placeholder can be used by a portal tab. Never follow a
        // task's /render link, action parameters or a redirect to another site.
        if (node.href === location.href + "#") continue;
        if (phase === "category" ||
            !/^https:\/\/form\.sjtu\.edu\.cn\/infoplus\/form\/[\w-]+\/start\/?$/.test(node.href)) return unsupported;
      }
    }
    if (phase === "locate") return { status: "found" };
    target.click();
    return { status: "clicked" };
  }

  if (phase === "notice" || phase === "begin") {
    const here = url.href;
    if (!/^https:\/\/form\.sjtu\.edu\.cn\/infoplus\/form\/[\w-]+\/start\/?(?:\?locale=[A-Za-z]{2,3}(?:[-_][A-Za-z]{2,8})?)?$/.test(here)) return unsupported;
    if (!document.body || !document.querySelector("#preview_start_button")) return waiting;
    const commitment = s => /承诺|签署|签字|签名|签章|同意|授权|本人声明|本人保证|确认无误/.test(compact(s));
    const sensitive = s => /(?:姓名|学号|工号|证件号码?|身份证号码?|联系电话|联系方式|手机号码?|邮箱|申请人|经办人|账号)[:：]|[\u200b-\u200f\u202a-\u202e\u2066-\u2069]/.test(compact(s));
    function inspectNotice() {
      const title = document.title;
      const starts = document.querySelectorAll("#preview_start_button");
      if (location.href !== here || !title.trim() || commitment(title) || sensitive(title) || starts.length !== 1) return;
      const start = starts[0];
      if (!start.matches("button,a,input[type=button]") || !visible(start) ||
          compact(start.tagName === "INPUT" ? start.value : text(start)) !== "开始办理" ||
          start.matches('[type="submit" i],[type="reset" i]') || start.form && start.type !== "button" ||
          start.hasAttribute("href") && start.href !== here + "#" ||
          start.closest("[onclick],[formaction],[download],[ping],[data-action],label,dialog,[role=dialog]") ||
          [start.title, start.getAttribute("aria-label")].some(s => s && compact(s) !== "开始办理")) return;

      // Only the InfoPlus notice table is public copy. Contact data and logos surround it.
      const view = start.closest("#renderForm .infoplus_view.preview_view");
      let scope = document.body, layout;
      if (view) {
        const tables = view.querySelectorAll("table.xdFormLayout");
        if (tables.length !== 1 || document.querySelectorAll("#renderForm .infoplus_view.preview_view").length !== 1 ||
            !start.closest(".preview_command_bar") || tables[0].contains(start)) return;
        layout = tables[0];
        scope = view;
        if ([...document.querySelectorAll('input:not([type=hidden]),select,textarea,button,[role=checkbox],[role=radio],[contenteditable]')]
            .some(el => el !== start && !view.contains(el) && visible(el))) return;
      }
      // Any input other than the acknowledgement makes this an unsupported page.
      const boxes = scope.querySelectorAll('input[type="checkbox"]');
      if (boxes.length > 1) return;
      const box = boxes[0];
      const label = box?.labels?.[0];
      if (layout && box && (!layout.contains(box) || !layout.contains(label))) return;
      const controls = scope.querySelectorAll("input:not([type=hidden]),button,textarea,select,label,a[href]," +
        "output,iframe,canvas,object,embed,[contenteditable],[role=button],[role=checkbox],[role=radio]," +
        "[role=textbox],[role=combobox],[role=link]");
      for (const control of controls) {
        if (control !== start && control !== box && control !== label) return;
      }
      if ([...(layout || scope).querySelectorAll("img,svg,video,audio")].some(el => visible(el))) return;
      let target;
      if (box) {
        if (box.labels.length !== 1 || !visible(label) || !/^我?已阅读并知晓$/.test(compact(text(label))) ||
            box.indeterminate || box.closest("[onclick],[data-action],:disabled,[aria-disabled=true]") ||
            label.closest("[onclick],[data-action]") ||
            [box.title, label.title, box.getAttribute("aria-label"), label.getAttribute("aria-label")]
              .some(s => s && !/^我?已阅读并知晓$/.test(compact(s)))) return;
        target = visible(box, true) ? box : label;
        if (!visible(target, true)) return;
      }

      // Additional visible text outside a single notice may be personal data.
      const nodes = [];
      const walk = document.createTreeWalker(layout || scope, NodeFilter.SHOW_TEXT);
      while (walk.nextNode()) {
        const node = walk.currentNode;
        const parent = node.parentElement;
        if (!node.data.trim() || parent.closest("script,style,noscript,template") ||
            start.contains(node) || label?.contains(node) || !visible(parent)) continue;
        nodes.push(node);
      }
      if (nodes[0]?.data.trim() === title) nodes.shift();
      if (!nodes.length) {
        if (box || !visible(start, true)) return;
        return { title, notice: title + "\n开始办理", start };
      }
      let section = nodes[0].parentElement;
      while (section && (!section.matches("td,div,p,article,section,blockquote,span") ||
          !section.contains(nodes.at(-1)))) section = section.parentElement;
      if (!section || section.contains(start) || section.closest("[data-field],[data-value]") ||
          !layout && box && (section.contains(box) || section.contains(label)) ||
          section.querySelector("script,style,img,svg,[hidden],[data-field],[data-value]") ||
          [...section.querySelectorAll("*")].some(el => el.textContent.trim() && !visible(el))) return;
      const notice = text(section);
      if (!/^(?:申报|申请|办理|填报|办事|填写|操作|阅读|用户|重要)?须知[：:。！]*[^：:。！]/.test(compact(notice)) ||
          commitment(notice) || sensitive(notice)) return;
      return { title, notice, start, box, target };
    }

    const page = inspectNotice();
    if (!page || page.box?.checked) return unsupported;
    const { title, notice, start, box, target } = page;
    if (phase === "notice") return { status: "notice", notice, title };
    if (arg !== notice) return unsupported;
    if (box) {
      target.click();
      const after = inspectNotice();
      if (!box.checked || !after || after.box !== box || after.start !== start ||
          after.notice !== notice || after.title !== title) return unsupported;
    }
    if (!visible(start, true)) return unsupported;
    start.click();
    return { status: "started" };
  }

  const review = arg;
  if (!/^https:\/\/form\.sjtu\.edu\.cn\/infoplus\/form\/[0-9]+\/render$/.test(review)) return unsupported;
  const steps = new Set(["填写申请", "填写表单", "申请人填写", "填写信息", "发起申请"]);
  const inactive = /已终止|已撤回|已办结|已完成|已作废|已取消|已归档|已提交/;
  const otherStep = /审批|审核|审查|签署|签字|签批|会签|复核|驳回|转办|抄送|只读/;

  if (phase === "lookup") {
    if (path !== portal + "todo") return waiting;
    // Pending titles may contain personal data. Compare the link and its
    // adjacent step cell in place without returning or following the link.
    const matches = [...document.querySelectorAll("table tr td a[href]")].filter(a =>
      !a.username && !a.password && a.origin + a.pathname === review && visible(a, true));
    if (matches.length !== 1) return waiting;
    const cell = matches[0].closest("td"), step = cell.nextElementSibling;
    if (!step?.matches("td") || !visible(step, true) || !steps.has(clean(step.innerText)) ||
        inactive.test(cell.parentElement.innerText)) return waiting;
    return { status: "found" };
  }

  const forms = document.querySelectorAll("#renderForm");
  const title = clean(document.title);
  if (path !== review || forms.length !== 1 ||
      !forms[0].matches('form,div[role="form"]') || !visible(forms[0], true) ||
      !title.split(/[\s|｜:：/·\-—_()（）【】\[\]]+/).some(s => steps.has(s)) ||
      otherStep.test(title) || inactive.test(title) || inactive.test(document.body.innerText)) return unsupported;
  if (phase === "guard") return { status: "ready" };

  // Store only counts, not page text. A stale toast or a fresh document
  // without a click in it cannot acknowledge the current save.
  const key = Symbol.for("sjtu-mcp.jwb.draftAttempt");
  function messages() {
    const body = document.body.innerText;
    return {
      ok: (body.match(/保存成功|已成功保存|草稿已保存|暂存成功/g) || []).length,
      error: (body.match(/保存失败|保存出错|未能保存|暂存失败|保存不成功|未保存成功|未成功保存/g) || []).length,
    };
  }
  if (phase === "receipt") {
    const before = window[key];
    if (!before || before.review !== review) return waiting;
    const now = messages();
    if (now.error > before.error) return { status: "save_error" };
    return now.ok > before.ok ? { status: "receipt" } : waiting;
  }
  if (phase !== "save" && phase !== "capability") return unsupported;
  if (window[key]) return { status: phase === "capability" ? "attempted" : "no_save" };
  const controls = [...document.querySelectorAll("a,button")].filter(el => {
    if (!visible(el, true) || el.matches("[formaction],[formmethod],[formtarget],[download],[target]") ||
        (el.tagName === "BUTTON" ? el.type !== "button" :
          !placeholder.test(clean(el.getAttribute("href"))))) return false;
    // A short "保存" label alone can also save a row, upload or subform.
    // Require the dedicated InfoPlus description and reject combined actions.
    const labels = [el.title, el.getAttribute("aria-label"), el.textContent].map(clean).filter(Boolean);
    const detail = s => s.includes("保存您当前填写的内容") && s.includes("待办");
    if (!labels.some(detail) || !labels.every(s => detail(s) || /^(?:保存|暂存)(?:草稿)?$/.test(s))) return false;
    const action = [...labels, el.id, el.name, el.value, el.getAttribute("onclick"), el.dataset.action].join(" ");
    return !otherStep.test(action) &&
      !/提交|发送|终止|签名|确认|同意|发布|撤销|撤回|删除|下一步|流转|上报|submit|approve|send|terminate|delete/i.test(action);
  });
  if (phase === "capability") return { status: controls.length === 1 ? "available" : controls.length ? "ambiguous" : "not_found" };
  if (controls.length !== 1) return { status: "no_save" };
  window[key] = { review, ...messages() };
  controls[0].click();
  return { status: "save_attempted" };
}
