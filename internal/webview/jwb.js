(req) => {
  const inspecting = req.op === "inspect", digesting = req.op === "digest";
  const unavailable = { status: digesting ? "unsupported" : inspecting ? "waiting" : "stale" };
  const form = document.querySelector("#renderForm");
  if (window !== window.top || !form || !req.snapshot || location.origin !== "https://form.sjtu.edu.cn" ||
      !/^\/infoplus\/form\/[0-9]+\/render$/.test(location.pathname)) return unavailable;

  const key = Symbol.for("sjtu-mcp.jwb.snapshot");
  const editsKey = Symbol.for("sjtu-mcp.jwb.edits");
  const types = new Set(["text", "textarea", "number", "email", "tel", "date", "time", "datetime-local", "select-one", "radio"]);
  const manual = /口令|密码|密钥|令牌|验证码|动态码|校验码|授权码|认证码|签名|签署|签字|承诺|声明|同意|已阅|阅读并|审批|审核|批准|驳回|password|passcode|token|secret|one-time-code|captcha|signature|consent|agree|declaration|approv|verification.?code|otp|cc-|csrf/i;
  const text = s => (s || "").replace(/\s+/g, " ").trim();
  const fieldName = el => [el.name, el.id].find(s => /^field[\w-]{1,64}$/.test(s));
  function visible(el, interactive = false) {
    if (el.closest('[hidden],[inert],[aria-hidden="true"]')) return false;
    for (let p = el; p; p = p.parentElement) {
      const css = getComputedStyle(p);
      if (css.display === "none" || css.visibility !== "visible" || css.opacity === "0" ||
          css.contentVisibility === "hidden" || (interactive && css.pointerEvents === "none")) return false;
    }
    return true;
  }
  function supported(el, locked) {
    if (!el.isConnected || !form.contains(el) || (el.form && !form.contains(el.form)) || !types.has(el.type) ||
        el.matches(":disabled,[readonly]") !== locked ||
        (!locked && el.closest('[aria-readonly="true"],[aria-disabled="true"]')) ||
        !el.getClientRects().length || !visible(el, !locked)) return false;
    const { width, height } = el.getBoundingClientRect();
    return width && height && !manual.test([el.id, el.name, el.autocomplete, el.placeholder, el.title, el.getAttribute("aria-label")].join(" "));
  }

  // Caption text can contain InfoPlus values mixed with static headings.
  function caption(node) {
    if (!node) return "";
    const parts = [];
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const parent = walker.currentNode.parentElement;
      if (parent.closest('input,select,textarea,button,output,script,style,[hidden],[aria-hidden="true"],.infoplus_control,[data-field],[contenteditable]')) continue;
      if (visible(parent)) parts.push(walker.currentNode.data);
    }
    return text(parts.join(""));
  }
  function labels(el) {
    const refs = text(el.getAttribute("aria-labelledby")).split(" ").filter(Boolean);
    return [text(el.getAttribute("aria-label")), ...Array.from(el.labels || [], caption),
      ...refs.map(ref => caption(document.getElementById(ref)))].filter(Boolean);
  }
  function headings(el) {
    const sibling = el.closest("td")?.previousElementSibling;
    const cell = sibling?.matches("td,th") ? caption(sibling) : "";
    const heading = cell && (sibling.matches("th,td.label,td.infoplus_label") || /[:：]\s*\*?$/.test(cell))
      ? cell : caption(sibling?.querySelector("label,.infoplus_label"));
    const groups = [];
    for (let p = el.parentElement; p; p = p.parentElement) {
      if (p.matches('fieldset,[role="group"],[role="radiogroup"]')) {
        groups.push(caption(p.querySelector(":scope > legend")), ...labels(p));
      }
    }
    const names = labels(el);
    if ([cell, heading, ...groups, ...names].some(s => manual.test(s))) return;
    return { heading, groups: groups.filter(Boolean), labels: names };
  }
  function describe(nodes, id) {
    const el = nodes[0], radio = el.type === "radio", dropdown = el.type === "select-one";
    if (!nodes.every(n => supported(n, false))) return;
    const context = nodes.map(headings);
    if (context.some(c => !c)) return;
    const first = context[0];
    // A neighbouring table cell may contain another person's information.
    const title = (radio ? first.groups[0] : first.labels[0]) || text(el.placeholder) ||
      fieldName(el) || (first.heading && "未标明字段");
    if (!title || title.length > 100 || manual.test(title)) return;
    let options, choices, selected;
    if (radio || dropdown) {
      choices = radio ? nodes : [...el.options].filter(o => o.value && !o.disabled &&
        !o.closest('optgroup:disabled,[hidden]') && getComputedStyle(o).display !== "none");
      options = choices.map((o, i) => radio ? context[i].labels[0] : text(o.label));
      if (!options.length || options.length > 500 || new Set(options).size !== options.length ||
          options.some(s => !s || s.length > 100 || manual.test(s))) return;
      selected = radio ? nodes.find(o => o.checked) : el.options[el.selectedIndex];
    }
    const required = nodes.some(n => n.required || n.getAttribute("aria-required") === "true") ||
      title.includes("*") || first.heading.includes("*");
    const filled = radio ? !!selected : el.value !== "" || el.validity.badInput;
    const field = { id, label: title, kind: dropdown ? "select" : el.type, required, filled, options };
    // Node identity and values stay in this document.
    const state = JSON.stringify([field, nodes.map(n => [n.id, n.name, n.value, n.checked,
      n.min, n.max, n.step, n.pattern, n.minLength, n.maxLength]), choices?.map(c => c.value)]);
    return { field, nodes, choices, selected, state };
  }
  function scan() {
    const controls = [...document.querySelectorAll("input,textarea,select")];
    const rows = [], seen = new Set(), repeats = new Map();
    for (const el of controls) {
      if (seen.has(el) || !types.has(el.type)) continue;
      let nodes = [el];
      if (el.type === "radio") {
        if (!el.name) continue;
        nodes = controls.filter(n => n.type === "radio" && n.form === el.form && n.name === el.name);
        nodes.forEach(n => seen.add(n));
      }
      const row = describe(nodes, "f" + (rows.length + 1));
      if (!row) continue;
      rows.push(row);
      const name = el.name || row.field.label;
      if (!repeats.has(name)) repeats.set(name, []);
      repeats.get(name).push(row.field);
    }
    for (const group of repeats.values()) {
      if (group.length > 1) group.forEach((field, i) => { field.row = i + 1; });
    }
    return rows;
  }

  // Locked controls participate in stale checks but never become fill targets.
  function observe() {
    const rows = [];
    for (const el of form.querySelectorAll("input,textarea,select")) {
      if (el.type === "radio" || !supported(el, true)) continue;
      if (!headings(el)) continue;
      const value = el.value;
      const label = [fieldName(el), text(el.placeholder)].find(s => s && s.length <= 100 &&
        !/\d{5,}|[@：:]|[\u200b-\u200f\u202a-\u202e\u2066-\u2069]/.test(s) &&
        (!value.trim() || !s.includes(value.trim()))) || "只读字段";
      const field = { id: "r" + (rows.length + 1), label, kind: el.type === "select-one" ? "select" : el.type,
        filled: value.trim() !== "" };
      const state = JSON.stringify([field, el.id, el.name, el.readOnly, el.disabled, value]);
      rows.push({ el, field, state });
    }
    return rows;
  }

  if (inspecting || digesting) {
    if (inspecting) delete window[key];
    const rows = scan(), observed = observe();
    if (!rows.length || rows.length > 500 || observed.length > 500) return unavailable;
    if (inspecting) {
      window[key] = { snapshot: req.snapshot, url: location.href, rows, observed };
      return { status: "ready", snapshot: req.snapshot,
        fields: rows.map(r => r.field), observed: observed.map(r => r.field) };
    }

    // Reopening a draft can assign new DOM IDs to the same controls.
    const digestKey = Symbol.for("sjtu-mcp.jwb.digest");
    const input = JSON.stringify([req.snapshot, rows.map(({ field, nodes, choices, selected }) => [
      field.label, field.row, field.kind, field.required,
      nodes.map(n => [n.value, n.type === "radio" ? n.checked : null]),
      choices ? field.options[choices.indexOf(selected)] : null,
    ]), observed.map(({ field, el }) => [field.label, field.kind, el.value])]);
    try {
      const job = window[digestKey];
      if (job?.salt === req.snapshot) {
        if (!job.done) return { status: "waiting" };
        delete window[digestKey];
        const digest = job.digest;
        if (typeof digest !== "string" || !/^[0-9a-f]{64}$/.test(digest) || !job.unchanged(input)) return unavailable;
        return { status: "digest", digest };
      }
      delete window[digestKey];
      if (!window.crypto?.subtle || !window.TextEncoder) return unavailable;
      const url = location.href;
      const pending = { salt: req.snapshot, unchanged: current => location.href === url && current === input };
      window[digestKey] = pending;
      // The synchronous WebView bridge polls for this one computation.
      window.crypto.subtle.digest("SHA-256", new window.TextEncoder().encode(input)).then(buffer => {
        pending.digest = Array.from(new Uint8Array(buffer), b => b.toString(16).padStart(2, "0")).join("");
        pending.done = true;
      }).catch(() => { pending.done = true; });
      return { status: "waiting" };
    } catch {
      delete window[digestKey];
      return unavailable;
    }
  }

  const saved = window[key];
  const preview = req.op === "preview", checking = req.op === "save";
  if ((!preview && !checking && req.op !== "fill") ||
      !saved || saved.snapshot !== req.snapshot || saved.url !== location.href) return unavailable;
  if (!preview) delete window[key];
  function unchanged(row, current) {
    return current?.state === row.state && current.selected === row.selected &&
      row.nodes.every((n, i) => current.nodes[i] === n) &&
      (!row.choices || row.choices.every((n, i) => current.choices[i] === n));
  }
  function sameObserved() {
    const live = observe();
    return live.length === saved.observed.length &&
      live.every((r, i) => r.el === saved.observed[i].el && r.state === saved.observed[i].state);
  }
  const current = scan();
  if (!sameObserved() || current.length !== saved.rows.length ||
      !saved.rows.every((r, i) => unchanged(r, current[i]))) return unavailable;

  const invalid = { status: "invalid" };
  const values = req.values ?? [];
  if (!Array.isArray(values) || values.length > 50 || (checking && values.length) ||
      (req.op === "fill" && !values.length)) return invalid;
  const plan = new Map();
  for (const entry of values) {
    const { id, value } = entry || {};
    const row = saved.rows.find(r => r.field.id === id);
    if (!row || plan.has(id) || typeof value !== "string" ||
        (row.field.filled && req.overwrite !== true)) return invalid;
    const option = row.choices?.[row.field.options.indexOf(value)];
    plan.set(id, { row, value, option });
  }
  // Reading validity has no side effects. checkValidity() and reportValidity()
  // would dispatch invalid events in the school page, even during preview.
  function validate(rows, proposals) {
    const invalid = [], missing = [];
    for (const { field, nodes, choices, selected } of rows) {
      const { id } = field, el = nodes[0], proposed = proposals?.get(id);
      if (!proposed && field.required && !field.filled) {
        missing.push(id);
        continue;
      }
      if (choices) {
        if (proposed ? !proposed.option : (field.filled && !choices.includes(selected)) || !el.validity.valid) invalid.push(id);
        continue;
      }
      const probe = proposed ? el.cloneNode(false) : el;
      const value = proposed?.value ?? el.value;
      if (proposed) probe.value = value;
      if ((proposed && (!value.trim() || value.includes("\0"))) || probe.value !== value ||
          !probe.validity.valid || (el.maxLength >= 0 && value.length > el.maxLength) ||
          (value && el.minLength > value.length)) invalid.push(id);
    }
    return { invalid, missing };
  }
  const check = validate(current, plan);
  if (preview) return { status: "preview", ...check };
  if (checking) {
    // A page can rewrite a value after blur, before the next inspection.
    // Verify every requested edit, including those from earlier batches.
    const edits = window[editsKey];
    if (!edits?.size) return unavailable;
    const live = new Map(current.map(r => [r.nodes[0], r]));
    for (const [el, edit] of edits) {
      const row = live.get(el);
      if (!row || row.field.kind !== edit.kind || row.field.label !== edit.label ||
          row.field.row !== edit.row || el.name !== edit.name || el.id !== edit.id ||
          (row.choices ? row.selected !== edit.option ||
            row.field.options[row.choices.indexOf(row.selected)] !== edit.value : el.value !== edit.value)) return unavailable;
    }
    return { status: "checked", ...check };
  }
  if (check.invalid.some(id => plan.has(id))) return invalid;

  const filled = [], failed = [];
  const attempted = new Set();
  const original = [...document.querySelectorAll("input,textarea,select")];
  const originalTitle = document.title;
  const edits = window[editsKey] ??= new Map();
  for (const [id, { row, value, option }] of plan) {
    // A change handler may reorder repeated rows while retaining the elements.
    const sameTarget = () => {
      const live = document.querySelectorAll("input,textarea,select");
      return document.title === originalTitle && document.querySelector("#renderForm") === form &&
        live.length === original.length && original.every((n, i) => live[i] === n) &&
        saved.url === location.href && unchanged(row, describe(row.nodes, id)) && sameObserved();
    };
    if (!sameTarget()) break;
    const radio = row.field.kind === "radio";
    const target = radio ? option : row.nodes[0];
    // Focus may replace the row or populate the target.
    target.focus({ preventScroll: true });
    if (document.activeElement !== target || !sameTarget()) break;
    attempted.add(id);
    const el = row.nodes[0];
    edits.set(el, { name: el.name, id: el.id, kind: row.field.kind, label: row.field.label,
      row: row.field.row, option, value });
    if (radio) target.checked = true;
    else if (option) target.selectedIndex = option.index;
    else target.value = value;
    target.dispatchEvent(new Event("input", { bubbles: true }));
    target.dispatchEvent(new Event("change", { bubbles: true }));
    if (target.isConnected) target.blur();
  }
  // Never attribute newly inserted controls to IDs from the old snapshot.
  const after = saved.url === location.href ? scan() : [];
  const byNode = new Map(after.map(r => [r.nodes[0], r]));
  const matched = [];
  let changed = after.length !== saved.rows.length || !sameObserved();
  for (const row of saved.rows) {
    const fresh = byNode.get(row.nodes[0]);
    if (!fresh || row.field.label !== fresh.field.label || row.field.kind !== fresh.field.kind ||
        row.nodes.length !== fresh.nodes.length || row.nodes.some((n, i) => fresh.nodes[i] !== n)) {
      changed = true;
      continue;
    }
    if (row.field.id !== fresh.field.id || row.field.row !== fresh.field.row ||
        row.field.required !== fresh.field.required ||
        JSON.stringify(row.field.options) !== JSON.stringify(fresh.field.options)) changed = true;
    fresh.field.id = row.field.id;
    matched.push(fresh);
  }
  const validIDs = new Set(matched.map(r => r.field.id));
  for (const [id, { row, value, option }] of plan) {
    const el = row.nodes[0];
    const ok = attempted.has(id) && validIDs.has(id) &&
      (option ? (row.field.kind === "radio" ? option.checked : el.options[el.selectedIndex] === option) : el.value === value);
    (ok ? filled : failed).push(id);
  }
  return { status: failed.length ? "partial" : "filled", filled, failed, changed, ...validate(matched) };
}
