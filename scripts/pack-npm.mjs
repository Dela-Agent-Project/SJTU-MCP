// Run after the Go release job has produced dist/. Keep npm files out of dist/.
import { execFileSync, execSync } from "node:child_process";
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";

const [, , version, destination] = process.argv;
if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version) || !destination) {
  throw new Error("Usage: node scripts/pack-npm.mjs <version> <output-directory>");
}

const output = resolve(destination);
mkdirSync(output, { recursive: true });
const pkg = mkdtempSync(join(output, "package-"));
const platforms = {
  "windows-amd64": "win32-x64",
  "darwin-amd64": "darwin-x64",
  "darwin-arm64": "darwin-arm64",
  "linux-amd64": "linux-x64",
  "linux-arm64": "linux-arm64",
};

for (const [target, platform] of Object.entries(platforms)) {
  const dir = join(pkg, "bin", platform);
  mkdirSync(dir, { recursive: true });
  const file = resolve("dist", `sjtu-mcp-v${version}-${target}`);
  if (platform === "win32-x64") {
    copyFileSync(file + ".exe", join(dir, "sjtu-mcp.exe"));
  } else if (target.startsWith("darwin-")) {
    execFileSync("tar", ["-xzf", file + ".tar.gz", "-C", dir, "SJTU-MCP.app"]);
  } else {
    execFileSync("tar", ["-xzf", file + ".tar.gz", "-C", dir, "sjtu-mcp"]);
    chmodSync(join(dir, "sjtu-mcp"), 0o755);
  }
}

const repoSlug = "Dela-Agent-Project/SJTU-MCP";
const blobBase = `https://github.com/${repoSlug}/blob/v${version}/`;
const rawBase = `https://raw.githubusercontent.com/${repoSlug}/v${version}/`;
const isRelative = (url) => !/^(?:[a-z][a-z0-9+.-]*:|\/\/|#)/i.test(url);
const resolveAsset = (base, url) => `${base}${url.replace(/^\.\//, "")}`;
const rewriteReadme = (text) =>
  text
    .replace(/(!?\[[^\]]*\]\()([^)\s]+)(\))/g, (match, open, url, close) =>
      isRelative(url) ? `${open}${resolveAsset(open.startsWith("!") ? rawBase : blobBase, url)}${close}` : match
    )
    .replace(/(<img\b[^>]*?\bsrc=["'])([^"']+)(["'])/gi, (match, open, url, close) =>
      isRelative(url) ? `${open}${resolveAsset(rawBase, url)}${close}` : match
    );

const manifest = {
  name: "sjtu-mcp",
  version,
  description: "SJTU-MCP · 上海交通大学校园服务本地 MCP Server 与命令行工具（非官方）",
  license: "UNLICENSED",
  homepage: "https://sjtumcp.changyo.me",
  repository: { type: "git", url: `git+https://github.com/${repoSlug}.git` },
  bin: { "sjtu-mcp": "sjtu-mcp.cjs" },
  files: ["sjtu-mcp.cjs", "bin"],
};
writeFileSync(join(pkg, "package.json"), JSON.stringify(manifest, null, 2) + "\n");
writeFileSync(join(pkg, "README.md"), rewriteReadme(readFileSync("README.md", "utf8")));
copyFileSync("scripts/sjtu-mcp.cjs", join(pkg, "sjtu-mcp.cjs"));
chmodSync(join(pkg, "sjtu-mcp.cjs"), 0o755);
execSync("npm pack --pack-destination ..", { cwd: pkg, stdio: "inherit" });
