import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import test from "node:test";
import { retention } from "./r2-retention.mjs";

const env = {
  TAG: "v1.0.10", R2_BUCKET: "app-locker-release", R2_PREFIX: "download/sjtumcp",
  CLOUDFLARE_ACCOUNT_ID: "a".repeat(32), CLOUDFLARE_API_TOKEN: "cf",
  GITHUB_REPOSITORY: "Dela-Agent-Project/SJTU-MCP", GH_TOKEN: "github",
};
const prefix = env.R2_PREFIX + "/";
const base = "https://sjtumcp.changyo.me/" + prefix;
const url = `https://api.cloudflare.com/client/v4/accounts/${env.CLOUDFLARE_ACCOUNT_ID}/r2/buckets/${env.R2_BUCKET}/objects`;
const targets = ["windows-amd64", "darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64"];
const old = "sjtu-mcp-v1.0.9-windows-amd64.exe";
const oldSetup = "sjtu-mcp-v1.0.9-windows-amd64-setup.exe";
const setup = "sjtu-mcp-v1.0.10-windows-amd64-setup.exe";
const previousPayload = "sjtu-mcp-v1.0.9-windows-amd64.update.tar.gz";

function fixture() {
  const latest = { tag: env.TAG, version: "1.0.10", assets: {} };
  const files = new Map([["latest.json", latest], ["SHA256SUMS.txt", "checksums"]]);
  const sha256 = createHash("sha256").update("test").digest("hex");
  const asset = name => ({ name, state: "uploaded", size: 4, digest: "sha256:" + sha256 });
  const releases = {
    "v1.0.9": { tag_name: "v1.0.9", assets: [asset(old), asset(oldSetup)] },
    [env.TAG]: { tag_name: env.TAG, assets: [] },
  };
  for (const target of targets) {
    const stem = `sjtu-mcp-v1.0.10-${target}`;
    const file = stem + (target.startsWith("windows") ? ".exe" : ".tar.gz");
    const update = stem + ".update.tar.gz";
    latest.assets[target] = { file, url: base + file, sha256, size: 4 };
    releases[env.TAG].assets.push(asset(file));
    files.set(file, "test").set(update, "test");
    files.set(`update-${target}.json`, { version: latest.version, url: base + update, size: 4, signature2: "signed" });
  }
  latest.assets["windows-amd64-setup"] = { file: setup, url: base + setup, sha256, size: 4 };
  releases[env.TAG].assets.push(asset(setup));
  files.set(setup, "test").set(old, "test").set(previousPayload, "test").set(oldSetup, "test");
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
      const rows = [...files].map(([name, body]) => ({ key: prefix + name, size: body.length || 100 }));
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
  for (const TAG of ["v1.0.11", env.TAG]) await retention("preflight", { ...env, TAG }, fetch);
  for (const TAG of ["v1.0.9", "v1.0.11-beta.1"]) await assert.rejects(retention("preflight", { ...env, TAG }, fetch));
  await assert.rejects(retention("prune", { ...env, R2_PREFIX: "" }, fetch));
  assert.deepEqual(deleted, []);
});

test("only exact older packages are deleted, including across pages and retries", async () => {
  const { fetch, files, deleted } = fixture();
  const keep = ["sjtu-mcp-v1.0.11-windows-amd64.exe", "other.exe", old + ".bak", "other/" + old, "sjtu-mcp-v1.0.0-user.exe"];
  for (const key of keep) files.set(key, "extra");
  const expected = [prefix + old, prefix + previousPayload, prefix + oldSetup];
  assert.deepEqual(await retention("preview", env, fetch), expected);
  assert.deepEqual(deleted, []);
  await retention("prune", env, fetch);
  assert.deepEqual(deleted, expected);
  assert.equal(files.size, 18 + keep.length);
  assert.deepEqual(await retention("prune", env, fetch), []);
});

test("invalid live pointers, missing files or an archive mismatch prevent every deletion", async () => {
  for (const corrupt of [
    f => { f.latest.version = "1.0.9"; },
    f => { f.files.get("update-linux-amd64.json").url = base + previousPayload; },
    f => { f.files.delete("sjtu-mcp-v1.0.10-darwin-arm64.update.tar.gz"); },
    f => { f.releases[env.TAG].draft = true; },
    f => { f.releases["v1.0.9"].assets = []; },
    f => { f.files.set(old, "fake"); },
    f => { f.files.set(oldSetup, "fake"); },
    f => { f.files.delete(setup); },
    f => { f.latest.assets["windows-amd64-setup"].url = base + old; },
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
