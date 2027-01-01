import { createHash } from "node:crypto";
import { appendFileSync, readFileSync, writeFileSync } from "node:fs";
import { catalogName } from "./r2-retention.mjs";

// Project only public metadata. Future CLI output fields must not silently go online.
export function buildCatalog(version, { services, total }) {
  const ids = new Set();
  const names = new Set();
  const entries = services.map(({ id, name, group, tags, summary, tools }) => {
    if (typeof id !== "string" || !/^[a-z][a-z0-9_-]*$/.test(id) || ids.has(id) || !name || !group || !tools.length) {
      throw new Error(`Invalid catalog service: ${id}`);
    }
    ids.add(id);
    const items = tools.map(({ name, description, roles, noLogin }) => {
      if (!name || names.has(name) || !description) throw new Error(`Invalid catalog tool: ${name}`);
      names.add(name);
      return { name, description, roles, noLogin };
    });
    return { id, name, group, tags, summary, tools: items };
  });
  if (!total || names.size !== total) throw new Error("Incomplete tool catalog");
  const data = JSON.stringify({ version, services: entries, total }) + "\n";
  // The site checks this limit before reading the object into memory.
  const size = Buffer.byteLength(data);
  if (size > 2 * 1024 * 1024) throw new Error("Tool catalog exceeds the website limit of 2 MiB");
  return {
    data,
    info: {
      file: catalogName("v" + version),
      sha256: createHash("sha256").update(data).digest("hex"),
      size,
      services: ids.size,
      tools: names.size,
    },
  };
}

if (import.meta.main) {
  const manifest = JSON.parse(readFileSync("dist/latest.json", "utf8"));
  const { data, info } = buildCatalog(manifest.version, JSON.parse(readFileSync(0, "utf8")));
  manifest.catalog = info;
  const metadata = JSON.stringify(manifest, null, 2) + "\n";
  // Existing desktop versions read only the first 64 KiB of latest.json.
  if (Buffer.byteLength(metadata) > 64 * 1024) throw new Error("Release metadata exceeds desktop limit");
  writeFileSync("dist/" + info.file, data);
  appendFileSync("dist/SHA256SUMS.txt", `${info.sha256}  ${info.file}\n`);
  writeFileSync("dist/latest.json", metadata);
  console.log(`${info.file}: ${info.services} services, ${info.tools} tools`);
}
