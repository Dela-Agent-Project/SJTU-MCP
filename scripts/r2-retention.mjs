// This bucket is shared. Only exact, older, versioned SJTU-MCP files are
// candidates. Never pass a prefix (even an empty one) to R2's DELETE endpoint.
import { createHash } from "node:crypto";
import { isDeepStrictEqual } from "node:util";
import { targets } from "./mygo-updates.mjs";

const prefix = "download/sjtumcp/";
const base = "https://sjtumcp.changyo.me/" + prefix;
const stable = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;

function compare(a, b) {
  if (!stable.test(a) || !stable.test(b)) throw new Error("Expected stable version tags");
  const left = a.slice(1).split(".").map(BigInt);
  const right = b.slice(1).split(".").map(BigInt);
  for (let i = 0; i < 3; i++) {
    if (left[i] !== right[i]) return left[i] < right[i] ? -1 : 1;
  }
  return 0;
}

export function catalogName(tag) {
  return `sjtu-mcp-${tag}-tools.json`;
}

export function packages(tag) {
  const files = targets.map(target => {
    const name = `sjtu-mcp-${tag}-${target}`;
    return {
      target,
      installer: name + (target === "windows-amd64" ? ".exe" : ".tar.gz"),
      update: name + ".update.tar.gz",
    };
  });
  // Setup and macOS disk images are separate desktop downloads. Each platform
  // still uses its own updater feed and executable/bundle.
  files.push({ target: "windows-amd64-setup", installer: `sjtu-mcp-${tag}-windows-amd64-setup.exe` });
  files.push({ target: "darwin-arm64-dmg", installer: `sjtu-mcp-${tag}-darwin-arm64.dmg` });
  files.push({ target: "darwin-amd64-dmg", installer: `sjtu-mcp-${tag}-darwin-amd64.dmg` });
  return files;
}

export async function retention(mode, env, request = fetch) {
  const { TAG: tag, CLOUDFLARE_ACCOUNT_ID: account, CLOUDFLARE_API_TOKEN: token } = env;
  if (!["preflight", "preview", "prune"].includes(mode) || !stable.test(tag) ||
      env.R2_BUCKET !== "app-locker-release" || env.R2_PREFIX + "/" !== prefix ||
      !/^[a-f0-9]{32}$/.test(account) || !token) throw new Error("Invalid R2 release settings");

  const objects = `https://api.cloudflare.com/client/v4/accounts/${account}/r2/buckets/${env.R2_BUCKET}/objects`;
  async function send(url, credential, keys) {
    const headers = { Authorization: `Bearer ${credential}` };
    const options = { headers, redirect: "error", signal: AbortSignal.timeout(60000) };
    if (keys) {
      if (url !== objects || !keys.length) throw new Error("Unsafe DELETE request");
      headers["Content-Type"] = "application/json";
      options.method = "DELETE";
      options.body = JSON.stringify(keys);
    }
    const res = await request(url, options);
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${url}`);
    return res;
  }

  const file = name => send(`${objects}/${prefix}${name}`, token);
  async function live() {
    const latest = await (await file("latest.json")).json();
    const check = version => {
      const order = compare("v" + version, tag);
      if (order > 0 || (mode !== "preflight" && order !== 0)) {
        throw new Error(`Live v${version} does not permit ${mode} for ${tag}`);
      }
    };
    check(latest.version);
    if (latest.tag !== "v" + latest.version) throw new Error("Invalid latest.json tag");
    const feeds = await Promise.all(targets.map(async target => (await file(`update-${target}.json`)).json()));
    for (const feed of feeds) check(feed.version);
    return { latest, feeds };
  }

  async function list() {
    const files = new Map();
    const query = new URLSearchParams({ prefix, per_page: "1000" });
    while (true) {
      const page = await (await send(`${objects}?${query}`, token)).json();
      if (!page.success) throw new Error("R2 listing failed");
      for (const f of page.result) {
        if (!f.key.startsWith(prefix)) throw new Error("Unexpected R2 prefix");
        files.set(f.key.slice(prefix.length), f);
      }
      if (!page.result_info?.is_truncated) return files;
      const cursor = page.result_info.cursor;
      if (!cursor || cursor === query.get("cursor")) throw new Error("Invalid R2 cursor");
      query.set("cursor", cursor);
    }
  }

  const snapshot = await live();
  if (mode === "preflight") return;
  const { latest, feeds } = snapshot;
  const files = await list();
  const archive = new Map();
  async function githubAsset(version, name) {
    if (!archive.has(version)) {
      const url = `https://api.github.com/repos/${env.GITHUB_REPOSITORY}/releases/tags/${version}`;
      const release = await (await send(url, env.GH_TOKEN)).json();
      if (release.draft || release.prerelease || release.tag_name !== version) throw new Error(`Missing release ${version}`);
      archive.set(version, release.assets);
    }
    const asset = archive.get(version).find(a => a.name === name && a.state === "uploaded");
    if (!asset?.size || !/^sha256:[a-f0-9]{64}$/.test(asset.digest)) throw new Error(`Unarchived asset: ${name}`);
    return asset;
  }

  async function verifyArchive(version, name) {
    const gh = await githubAsset(version, name);
    if (files.get(name)?.size !== gh.size) throw new Error(`Missing or incomplete file: ${name}`);
    const body = await file(name);
    const hash = createHash("sha256").update(new Uint8Array(await body.arrayBuffer())).digest("hex");
    if ("sha256:" + hash !== gh.digest) throw new Error(`Archive mismatch: ${name}`);
    return gh;
  }

  const catalog = catalogName(tag);
  const summary = latest.catalog;
  if (summary?.file !== catalog || !Number.isSafeInteger(summary.services) || summary.services < 1 ||
      !Number.isSafeInteger(summary.tools) || summary.tools < 1) throw new Error("Invalid catalog summary");
  const archived = await verifyArchive(tag, catalog);
  if (summary.size !== archived.size || "sha256:" + summary.sha256 !== archived.digest) {
    throw new Error("Catalog summary does not match the archive");
  }

  const keep = ["SHA256SUMS.txt", "latest.json", catalog];
  for (const [i, { target, installer, update }] of packages(tag).entries()) {
    keep.push(installer);
    const asset = latest.assets[target];
    const gh = await githubAsset(tag, installer);
    if (asset.file !== installer || asset.url !== base + installer || asset.size !== gh.size ||
        gh.digest !== "sha256:" + asset.sha256 || files.get(installer)?.size !== gh.size) {
      throw new Error(`Incomplete live release: ${target}`);
    }
    if (update) {
      keep.push(update, `update-${target}.json`);
      if (feeds[i].url !== base + update || !feeds[i].signature2 || !feeds[i].size ||
          files.get(update)?.size !== feeds[i].size) throw new Error(`Incomplete update: ${target}`);
    }
  }
  if (keep.some(name => !files.get(name)?.size)) throw new Error("Missing current release file");

  const keys = [];
  for (const [name, entry] of files) {
    const version = /^sjtu-mcp-(v[\d.]+)-/.exec(name)?.[1];
    if (!stable.test(version) || compare(version, tag) >= 0) continue;
    const pair = packages(version).find(p => name === p.installer || name === p.update);
    if (!pair && name !== catalogName(version)) continue;
    if (name === pair?.update) {
      // MyGo payloads are derived files. Check the corresponding standalone
      // installer is archived on GitHub even if a previous cleanup was partial.
      await githubAsset(version, pair.installer);
    } else {
      await verifyArchive(version, name);
    }
    keys.push(entry.key);
  }

  console.log(`${mode}: ${keys.length} older packages, keeping ${tag}`);
  if (mode === "preview" || !keys.length) return keys;
  for (let i = 0; i < keys.length; i += 1000) {
    if (!isDeepStrictEqual(await live(), snapshot)) throw new Error("Live manifests changed during cleanup");
    const batch = keys.slice(i, i + 1000);
    const result = await (await send(objects, token, batch)).json();
    if (!result.success || result.result?.length !== batch.length) throw new Error("Incomplete R2 deletion");
  }
  const remaining = await list();
  if (keys.some(key => remaining.has(key.slice(prefix.length)))) throw new Error("R2 cleanup did not finish");
  if (keep.some(name => !isDeepStrictEqual(remaining.get(name), files.get(name)))) {
    throw new Error("Current release changed during cleanup");
  }
  return keys;
}

if (import.meta.main) await retention(process.argv[2], process.env);
