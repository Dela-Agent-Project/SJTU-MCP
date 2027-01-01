import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { buildCatalog } from "./release-catalog.mjs";

test("the released CLI catalog matches every registered service and tool contract", t => {
  const dir = mkdtempSync(join(tmpdir(), "sjtu-catalog-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const listing = JSON.parse(execFileSync("go", ["run", "./cmd/sjtu-mcp", "tools", "--json"], {
    env: { ...process.env, SJTU_MCP_HOME: dir }, encoding: "utf8",
  }));
  const { data, info } = buildCatalog("1.4.0", listing);
  const published = JSON.parse(data);
  assert.equal(info.size, Buffer.byteLength(data));
  assert.equal(info.sha256, createHash("sha256").update(data).digest("hex"));
  assert.equal(info.file, "sjtu-mcp-v1.4.0-tools.json");
  assert.equal(published.version, "1.4.0");
  const dirName = "testdata/tools";
  const files = readdirSync(dirName).filter(f => f.endsWith(".json"));
  assert.equal(info.services, files.length);
  assert.equal(info.tools, listing.total);
  for (const { id, tools } of published.services) {
    const contract = JSON.parse(readFileSync(join(dirName, id + ".json"), "utf8"));
    assert.deepEqual(tools.map(t => t.name).sort(), contract.tools.map(t => t.name).sort());
  }
  const preview = published.services.find(s => s.id === "wj").tools.find(t => t.name === "preview_sjtu_questionnaire_draft");
  assert.equal(preview.noLogin, true);
});

test("only publish catalog fields and stop on partial or ambiguous CLI output", () => {
  const tool = { name: "read", description: "只读", roles: ["teacher"], private: "private" };
  const service = { id: "demo", group: "账号服务", name: "示例", private: "private", tools: [tool] };
  const listing = { services: [service], total: 1 };
  const { data } = buildCatalog("1.4.0", listing);
  assert.ok(!data.includes("private"));
  assert.deepEqual(JSON.parse(data).services[0].tools[0].roles, ["teacher"]);
  const oversized = { ...tool, description: "课".repeat(700000) };
  assert.throws(() => buildCatalog("1.4.0", { total: 1, services: [{ ...service, tools: [oversized] }] }), /2 MiB/);
  assert.throws(() => buildCatalog("1.4.0", { ...listing, total: 2 }), /Incomplete/);
  assert.throws(() => buildCatalog("1.4.0", { total: 0, services: [] }), /Incomplete/);
  assert.throws(() => buildCatalog("1.4.0", { total: 2, services: [service, service] }), /service/);
  assert.throws(() => buildCatalog("1.4.0", { total: 2, services: [{ ...service, tools: [tool, tool] }] }), /tool/);
});
