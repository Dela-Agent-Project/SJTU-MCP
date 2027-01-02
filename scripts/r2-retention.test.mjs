import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import test from "node:test";
import { retention } from "./r2-retention.mjs";

const env = {
  TAG: "v1.3.10", R2_BUCKET: "app-locker-release", R2_PREFIX: "download/sjtumcp",
  CLOUDFLARE_ACCOUNT_ID: "a".repeat(32), CLOUDFLARE_API_TOKEN: "cf",
  GITHUB_REPOSITORY: "Dela-Agent-Project/SJTU-MCP", GH_TOKEN: "github",
};
const prefix = env.R2_PREFIX + "/";
const base = "https://sjtumcp.changyo.me/" + prefix;
const url = `https://api.cloudflare.com/client/v4/accounts/${env.CLOUDFLARE_ACCOUNT_ID}/r2/buckets/${env.R2_BUCKET}/objects`;
const targets = ["windows-amd64", "darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64"];
const old = "sjtu-mcp-v1.3.0-windows-amd64.exe";
const oldSetup = "sjtu-mcp-v1.3.0-windows-amd64-setup.exe";
const oldDmg = "sjtu-mcp-v1.3.9-darwin-arm64.dmg";
const setup = "sjtu-mcp-v1.3.10-windows-amd64-setup.exe";
const dmgArm = "sjtu-mcp-v1.3.10-darwin-arm64.dmg";
const dmgAmd = "sjtu-mcp-v1.3.10-darwin-amd64.dmg";
const previousPayload = "sjtu-mcp-v1.3.0-windows-amd64.update.tar.gz";
const catalog = "sjtu-mcp-v1.3.10-tools.json";
const oldCatalog = "sjtu-mcp-v1.3.9-tools.json";
const hash = body => createHash("sha256").update(body).digest("hex");

function fixture() {
  const latest = { tag: env.TAG, version: "1.3.10", assets: {} };
  const files = new Map([["latest.json", latest], ["SHA256SUMS.txt", "checksums"]]);
  const sha256 = hash("test");
  const asset = (name, body = "test") => ({
    name, state: "uploaded", size: Buffer.byteLength(body), digest: "sha256:" + hash(body),
  });
  const tools = JSON.stringify({
    version: latest.version, services: [{ id: "jwc", name: "教务处", tools: [{ name: "get_sjtu_class_times" }] }], total: 1,
  });
  const previous = tools.replace(latest.version, "1.3.9");
  latest.catalog = { file: catalog, sha256: hash(tools), size: Buffer.byteLength(tools), services: 1, tools: 1 };
  const releases = {
    "v1.3.0": { tag_name: "v1.3.0", assets: [asset(old), asset(oldSetup)] },
    "v1.3.9": { tag_name: "v1.3.9", assets: [asset(oldCatalog, previous), asset(oldDmg)] },
    [env.TAG]: { tag_name: env.TAG, assets: [asset(catalog, tools)] },
  };
  for (const target of targets) {
    const stem = `sjtu-mcp-${env.TAG}-${target}`;
    const file = stem + (target.startsWith("windows") ? ".exe" : ".tar.gz");
    const update = stem + ".update.tar.gz";
    latest.assets[target] = { file, url: base + file, sha256, size: 4 };
    releases[env.TAG].assets.push(asset(file));
    files.set(file, "test").set(update, "test");
    files.set(`update-${target}.json`, { version: latest.version, url: base + update, size: 4, signature2: "signed" });
  }
  for (const [key, file] of [
    ["windows-amd64-setup", setup],
    ["darwin-arm64-dmg", dmgArm],
    ["darwin-amd64-dmg", dmgAmd],
  ]) {
    latest.assets[key] = { file, url: base + file, sha256, size: 4 };
    releases[env.TAG].assets.push(asset(file));
    files.set(file, "test");
  }
  files.set(old, "test").set(previousPayload, "test").set(oldSetup, "test").set(oldDmg, "test");
  files.set(catalog, tools).set(oldCatalog, previous);
  const deleted = [];
  const fetch = async (raw, options) => {
    if (raw.startsWith(`https://api.github.com/repos/${env.GITHUB_REPOSITORY}/releases/tags/`)) {
      assert.equal(options.headers.Authorization, "Bearer github");
      return Response.json(releases[raw.split("/").pop()]);
    }
    assert.equal(options.headers.Authorization, "Bearer cf");
    if (options.method === "DELETE") {
      assert.equal(raw, url); // No prefix or any other query parameters on DELETE.
      const keys = JSON.parse(options.body);
      for (const key of keys) {
        deleted.push(key);
        files.delete(key.slice(prefix.length));
      }
      return Response.json({ success: true, result: keys.map(key => ({ key })) });
    }
    if (raw.startsWith(url + "?")) {
      const params = new URL(raw).searchParams;
      assert.equal(params.get("prefix"), prefix);
      const rows = [...files].map(([name, body]) => ({
        key: prefix + name, size: typeof body === "string" ? Buffer.byteLength(body) : 100,
      }));
      if (!params.has("cursor")) {
        return Response.json({ success: true, result: rows.slice(0, 10), result_info: { is_truncated: true, cursor: "next+" } });
      }
      assert.equal(params.get("cursor"), "next+");
      return Response.json({ success: true, result: rows.slice(10) });
    }
    assert.ok(raw.startsWith(url + "/" + prefix));
    const value = files.get(raw.slice(url.length + 1 + prefix.length));
    return typeof value === "string" ? new Response(value) : Response.json(value);
  };
  return { fetch, files, latest, releases, deleted };
}

test("preflight permits an upgrade or retry but rejects a downgrade or prerelease", async () => {
  const { fetch, deleted } = fixture();
  for (const TAG of ["v1.3.11", env.TAG]) await retention("preflight", { ...env, TAG }, fetch);
  for (const TAG of ["v1.3.9", "v1.3.11-beta.1"]) await assert.rejects(retention("preflight", { ...env, TAG }, fetch));
  await assert.rejects(retention("prune", { ...env, R2_PREFIX: "" }, fetch));
  assert.deepEqual(deleted, []);
});

test("preflight can upgrade from v1.3.0 without a catalog", async () => {
  const { fetch, files, latest, deleted } = fixture();
  latest.tag = "v1.3.0";
  latest.version = "1.3.0";
  delete latest.catalog;
  files.delete(catalog);
  files.delete(oldCatalog);
  for (const target of targets) files.get(`update-${target}.json`).version = latest.version;
  await retention("preflight", { ...env, TAG: "v1.3.1" }, fetch);
  assert.deepEqual(deleted, []);
});

test("only exact older packages are deleted, including across pages and retries", async () => {
  const { fetch, files, deleted } = fixture();
  const keep = [
    "sjtu-mcp-v1.3.11-windows-amd64.exe", "other.exe", old + ".bak", "other/" + old, "sjtu-mcp-v1.0.0-user.exe",
    "sjtu-mcp-v1.3.11-tools.json", oldCatalog + ".bak", "other/" + oldCatalog, "sjtu-mcp-v1.3.9-beta.1-tools.json",
  ];
  for (const key of keep) files.set(key, "extra");
  const expected = [prefix + old, prefix + previousPayload, prefix + oldSetup, prefix + oldDmg, prefix + oldCatalog];
  assert.deepEqual(await retention("preview", env, fetch), expected);
  assert.deepEqual(deleted, []);
  await retention("prune", env, fetch);
  assert.deepEqual(deleted, expected);
  assert.equal(files.size, 21 + keep.length);
  assert.ok(files.has(catalog));
  assert.deepEqual(await retention("prune", env, fetch), []);
});

test("invalid live pointers, missing files or an archive mismatch prevent every deletion", async () => {
  for (const corrupt of [
    f => { f.latest.version = "1.3.9"; },
    f => { f.files.get("update-linux-amd64.json").url = base + previousPayload; },
    f => { f.files.delete("sjtu-mcp-v1.3.10-darwin-arm64.update.tar.gz"); },
    f => { f.releases[env.TAG].draft = true; },
    f => { f.releases["v1.3.0"].assets = []; },
    f => { f.files.set(old, "fake"); },
    f => { f.files.set(oldSetup, "fake"); },
    f => { f.files.set(oldDmg, "fake"); },
    f => { f.files.delete(setup); },
    f => { f.files.delete(dmgArm); },
    f => { f.latest.assets["windows-amd64-setup"].url = base + old; },
    f => { f.latest.assets["darwin-arm64-dmg"].url = base + oldDmg; },
    f => { delete f.latest.catalog; },
    f => { f.latest.catalog.file = oldCatalog; },
    f => { f.latest.catalog.size++; },
    f => { f.latest.catalog.sha256 = hash("wrong"); },
    f => { f.latest.catalog.tools = 0; },
    f => { f.files.delete(catalog); },
    f => { f.releases[env.TAG].assets = f.releases[env.TAG].assets.filter(a => a.name !== catalog); },
    f => { f.releases["v1.3.9"].assets = []; },
    f => { f.files.set(catalog, f.files.get(catalog).replace("jwc", "bad")); },
    f => { f.files.set(oldCatalog, f.files.get(oldCatalog).replace("jwc", "bad")); },
  ]) {
    const f = fixture();
    corrupt(f);
    await assert.rejects(retention("prune", env, f.fetch));
    assert.deepEqual(f.deleted, []);
  }
});

test("a different project or a changed pointer stops the whole batch", async () => {
  const f = fixture();
  const outside = (raw, opts) => raw.includes("/objects?")
    ? Response.json({ success: true, result: [{ key: "download/other/" + old }] })
    : f.fetch(raw, opts);
  await assert.rejects(retention("prune", env, outside), /Unexpected R2 prefix/);
  const race = (raw, opts) => {
    if (raw.endsWith("/" + old)) f.files.get("update-linux-amd64.json").url = base + previousPayload;
    return f.fetch(raw, opts);
  };
  await assert.rejects(retention("prune", env, race), /Live manifests changed/);
  assert.deepEqual(f.deleted, []);
});

test("an HTTP 200 with partial deletion, or keys still present after deletion, fails cleanup", async () => {
  for (const success of [false, true]) {
    const f = fixture();
    const request = (raw, options) => options.method === "DELETE"
      ? Response.json({ success, result: success ? JSON.parse(options.body).map(key => ({ key })) : null })
      : f.fetch(raw, options);
    await assert.rejects(retention("prune", env, request), /Incomplete R2 deletion|R2 cleanup did not finish/);
  }
});

test("a retry verifies and removes the old catalog left by a partial deletion", async () => {
  const { fetch, files, deleted } = fixture();
  const partial = (raw, options) => {
    if (options.method !== "DELETE") return fetch(raw, options);
    const keys = JSON.parse(options.body).filter(key => key !== prefix + oldCatalog);
    return fetch(raw, { ...options, body: JSON.stringify(keys) });
  };
  await assert.rejects(retention("prune", env, partial), /Incomplete R2 deletion/);
  assert.ok(files.has(oldCatalog));
  assert.deepEqual(await retention("prune", env, fetch), [prefix + oldCatalog]);
  assert.equal(deleted.length, 5);
  assert.equal(files.size, 21);
  assert.ok(files.has(catalog));
});
