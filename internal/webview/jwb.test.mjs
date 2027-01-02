// npm install --prefix bin/jwb-test --ignore-scripts jsdom@26.1.0
// node --test internal/webview/jwb.test.mjs
import assert from "node:assert/strict";
import { webcrypto } from "node:crypto";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";

const { JSDOM } = createRequire(new URL("../../bin/jwb-test/package.json", import.meta.url))("jsdom");
const portal = "https://my.sjtu.edu.cn/ui/task/";
const root = "https://form.sjtu.edu.cn/infoplus/form/";
const review = root + "123/render";
const workflow = readFileSync(new URL("jwb_portal.js", import.meta.url), "utf8");
const fields = readFileSync(new URL("jwb.js", import.meta.url), "utf8");

function page(t, html, url = review) {
  const { window } = new JSDOM(html, { url, runScripts: "outside-only" });
  t.after(() => window.close());
  const doc = window.document;
  Object.defineProperty(window, "crypto", { value: webcrypto });
  window.TextEncoder = TextEncoder;
  window.Element.prototype.getClientRects = () => [{}];
  window.Element.prototype.getBoundingClientRect = () => ({ width: 80, height: 24 });
  Object.defineProperty(window.HTMLElement.prototype, "innerText", { get() { return this.textContent; } });
  const clicks = [];
  doc.addEventListener("click", e => {
    clicks.push(e.target.id);
    if (e.target.matches("a,button")) e.preventDefault();
  }, true);
  const navigate = window.eval("(" + workflow + ")");
  const edit = window.eval("(" + fields + ")");
  const run = (op, pairs = [], overwrite = false, snapshot = "snapshot") => structuredClone(edit({
    op, snapshot, overwrite, values: pairs.map(([id, value]) => ({ id, value })),
  }));
  return { doc, clicks, run, step: (phase, arg) => structuredClone(navigate(phase, arg)) };
}

const form = (t, body) => page(t, '<title>模拟事项 - 填写申请</title><form id="renderForm">' + body + '</form>');

test("the portal distinguishes one service from commands, pending rows and duplicate entries", t => {
  const { doc, clicks, step } = page(t, "", portal);
  const label = "模拟申请";
  const item = '<div><span id="service">' + label + '</span></div>';
  for (const html of ['<a href="' + review + '">' + label + '</a>', '<button>' + label + '</button>',
    '<div onclick="submit()">' + label + '</div>', '<section><h3>待办事项</h3>' + item + '</section>']) {
    doc.body.innerHTML = html;
    assert.equal(step("service", label).status, "unsupported");
  }
  doc.body.innerHTML = item + item;
  assert.equal(step("service", label).status, "ambiguous");
  doc.body.innerHTML = item + '<div><span hidden>' + label + '</span></div><div id="pending">待办事项</div>';
  assert.equal(step("locate", label).status, "found");
  assert.deepEqual(clicks, []);
  assert.equal(step("service", label).status, "clicked");
  assert.equal(step("pending").status, "clicked");
  assert.equal(step("pending").status, "waiting");
  assert.deepEqual(clicks, ["service", "pending"]);
});

test("localized InfoPlus notices exclude contact data and are rechecked after acknowledgement", t => {
  const notice = "申报须知：务必核对。\n请阅读全部内容。";
  const html = '<title>模拟事项</title><form id="renderForm"><div class="infoplus_view preview_view">' +
    '<div><img alt="logo">联络信息</div><table class="xdFormLayout"><tr><td><div id="notice">' + notice + '</div>' +
    '<label><input type="checkbox" id="box">我已阅读并知晓</label></td></tr></table>' +
    '<div class="preview_command_bar"><a id="preview_start_button">开始办理</a></div></div></form>';
  const url = root + "Example/start?locale=zh_CN";
  for (const extra of ["本人承诺", "姓名：占位", "<img>", '<input type="radio">']) {
    const f = page(t, html.replace(notice, notice + extra), url);
    assert.deepEqual(f.step("notice"), { status: "unsupported" });
  }
  for (const changed of [false, true]) {
    const { doc, clicks, step } = page(t, html, url);
    assert.deepEqual(step("notice"), { status: "notice", title: "模拟事项", notice });
    assert.equal(step("begin", notice.split("\n")[0]).status, "unsupported");
    assert.deepEqual(clicks, []);
    if (changed) doc.querySelector("#box").onchange = () => { doc.querySelector("#notice").append("条款已变"); };
    assert.equal(step("begin", notice).status, changed ? "unsupported" : "started");
    assert.deepEqual(clicks, changed ? ["box"] : ["box", "preview_start_button"]);
  }
});

test("inspection separates read-only fields, omits private values and skips manual controls", t => {
  const { doc, run } = form(t, '<table><tr><th>private-caption*</th><td><input value="private-current"></td></tr></table>' +
    '<input name="fieldDoc" readonly value="private-number"><input type="password"><input type="hidden">' +
    '<label>签名<input aria-label="姓名"></label><input readonly name="fieldToken"><input autocomplete="one-time-code">');
  for (const el of [...doc.querySelectorAll("input")].slice(2)) {
    Object.defineProperty(el, "value", { get() { throw new Error("excluded value read"); } });
  }
  const result = run("inspect");
  assert.deepEqual(result.fields.map(f => [f.label, f.required, f.filled]), [["未标明字段", true, true]]);
  assert.deepEqual(result.observed, [{ id: "r1", label: "fieldDoc", kind: "text", filled: true }]);
  assert.doesNotMatch(JSON.stringify(result), /private/);
  assert.equal(run("fill", [["r1", "new"]], true).status, "invalid");
});

test("preview checks native dates and option labels, bad batches and unapproved overwrites write nothing", t => {
  const { doc, clicks, run } = form(t, '<input type="date" min="2030-01-01" required name="fieldDate">' +
    '<select name="fieldPlace"><option value=""></option><option value="private-code">东</option></select>' +
    '<textarea name="fieldNote">原值</textarea><button>提交</button>');
  const edits = [["f1", "2030-01-10"], ["f2", "东"], ["f3", "新值"]];
  run("inspect");
  assert.deepEqual(run("preview"), { status: "preview", invalid: [], missing: ["f1"] });
  assert.deepEqual(run("preview", [["f1", "2029-12-31"], ["f2", "private-code"]]),
    { status: "preview", invalid: ["f1", "f2"], missing: [] });
  assert.equal(run("fill", edits).status, "invalid");
  assert.equal(doc.querySelector("input").value, "");
  run("inspect");
  assert.equal(run("preview", edits, true).status, "preview");
  assert.equal(doc.querySelector("textarea").value, "原值");
  assert.equal(run("fill", edits, true).status, "filled");
  assert.equal(doc.querySelector("select").value, "private-code");
  assert.equal(run("fill", edits, true).status, "stale");
  assert.deepEqual(clicks, []);
});

test("focus and blur handlers can invalidate a batch before the next row is edited", t => {
  for (const event of ["focus", "blur"]) {
    const { doc, run } = form(t, '<input name="fieldCity"><input name="fieldCity"><input readonly name="fieldDoc">');
    const [first, second, locked] = doc.querySelectorAll("input");
    first.addEventListener(event, () => { locked.value = "auto"; });
    assert.deepEqual(run("inspect").fields.map(f => f.row), [1, 2]);
    const result = run("fill", [["f1", "甲"], ["f2", "乙"]]);
    assert.equal(result.status, "partial");
    assert.equal(result.changed, true);
    assert.deepEqual(result.failed, event === "focus" ? ["f1", "f2"] : ["f2"]);
    assert.equal(second.value, "");
    assert.equal(run("inspect").observed[0].filled, true);
    locked.value = "changed";
    assert.equal(run("save").status, "stale");
  }
});

test("draft checks retain earlier batches even after a fresh inspection", t => {
  const { doc, run } = form(t, '<input name="fieldA"><input name="fieldB">');
  for (const id of ["f1", "f2"]) {
    run("inspect");
    assert.equal(run("fill", [[id, "value"]]).status, "filled");
  }
  doc.querySelector("input").value = "changed by site";
  run("inspect");
  assert.equal(run("save").status, "stale");
});

async function digest(run, salt = "salt") {
  for (let i = 0; i < 100; i++) {
    const reply = run("digest", [], false, salt);
    if (reply.status === "digest") {
      assert.deepEqual(reply, { status: "digest", digest: reply.digest });
      assert.match(reply.digest, /^[0-9a-f]{64}$/);
      return reply.digest;
    }
    assert.deepEqual(reply, { status: "waiting" });
    await new Promise(resolve => setTimeout(resolve, 1));
  }
  assert.fail("digest did not finish");
}

test("readback compares ordered values including locked controls without consuming the snapshot", async t => {
  const html = '<input name="fieldCity" id="old" value="甲"><input name="fieldCity" value="乙">' +
    '<input name="fieldDetails" readonly value="locked">';
  const before = form(t, html);
  const after = form(t, html.replace('id="old"', 'id="new"'));
  before.run("inspect");
  const initial = await digest(before.run);
  assert.equal(await digest(after.run), initial);
  assert.notEqual(await digest(after.run, "other-salt"), initial);
  const [a, b, locked] = after.doc.querySelectorAll("input");
  a.before(b);
  assert.notEqual(await digest(after.run), initial);
  b.before(a);
  locked.value = "changed";
  assert.notEqual(await digest(after.run), initial);
  assert.equal(before.run("preview").status, "preview");
});

test("save requires a unique independent command and ignores an earlier receipt", t => {
  const save = '<button id="save" type="button" title="保存您当前填写的内容，以后可在待办中查看">保存</button>';
  const { doc, step, clicks } = form(t, save);
  const formEl = doc.querySelector("form");
  doc.title = "模拟事项 - 审批";
  assert.equal(step("save", review).status, "unsupported");
  doc.title = "模拟事项 - 填写申请";
  for (const html of [save + save, save.replace("保存<", "保存并提交<"), save.replace('type="button"', 'type="submit"')]) {
    formEl.innerHTML = html;
    assert.equal(step("save", review).status, "no_save");
  }
  formEl.innerHTML = save + "<p>保存成功</p>";
  assert.equal(step("capability", review).status, "available");
  assert.deepEqual(clicks, []);
  assert.equal(step("save", review).status, "save_attempted");
  assert.equal(step("receipt", review).status, "waiting");
  assert.equal(step("save", review).status, "no_save");
  formEl.append("保存失败");
  assert.equal(step("receipt", review).status, "save_error");
  assert.deepEqual(clicks, ["save"]);
});

test("pending lookup verifies the task and adjacent applicant step without exposing titles", t => {
  const { doc, step, clicks } = page(t, "", portal + "todo");
  const row = '<tr><td><a href="' + review + '">private</a></td><td>填写申请</td></tr>';
  for (const invalid of [row + row, row.replace("填写申请", "审批"), row.replace("123", "124")]) {
    doc.body.innerHTML = "<table>" + invalid + "</table>";
    assert.deepEqual(step("lookup", review), { status: "waiting" });
  }
  doc.body.innerHTML = "<table>" + row + "</table>";
  assert.deepEqual(step("lookup", review), { status: "found" });
  assert.deepEqual(clicks, []);
});
