import { execFile } from "node:child_process";
import { join } from "node:path";
import { promisify } from "node:util";
import { catalogName, packages, retention } from "./r2-retention.mjs";

const run = promisify(execFile);
const immutable = "public, max-age=31536000, immutable";
const short = "public, max-age=60";
const json = "application/json; charset=utf-8";

async function put(dir, name, type, cache) {
  const key = `${process.env.R2_BUCKET}/${process.env.R2_PREFIX}/${name}`;
  console.log(`Uploading ${name}...`);
  await run("wrangler", ["r2", "object", "put", key, "--file", join(dir, name),
    "--content-type", type, "--cache-control", cache, "--remote"]);
}

export async function upload(tag, updates, send = put) {
  const files = packages(tag);
  const archives = files.flatMap(({ installer, update }) => {
    const contentType = installer.endsWith(".exe")
      ? "application/octet-stream"
      : installer.endsWith(".dmg")
        ? "application/x-apple-diskimage"
        : "application/gzip";
    const items = [["dist", installer, contentType]];
    if (update) items.push([updates, update, "application/gzip"]);
    return items;
  });
  archives.push(["dist", catalogName(tag), json]);

  // Exhaust each batch, including on error, before advancing to any manifest.
  for (let i = 0; i < archives.length; i += 3) {
    const batch = archives.slice(i, i + 3);
    const results = await Promise.allSettled(batch.map(([dir, name, type]) => send(dir, name, type, immutable)));
    const failed = results.find(result => result.status === "rejected");
    if (failed) throw failed.reason;
  }

  for (const { target, update } of files) {
    if (update) await send(updates, `update-${target}.json`, json, short);
  }
  await send("dist", "SHA256SUMS.txt", "text/plain; charset=utf-8", short);
  await send("dist", "latest.json", json, short);
}

if (import.meta.main) {
  await retention("preflight", process.env);
  await upload(process.env.TAG, join(process.env.RUNNER_TEMP, "updates"));
}
