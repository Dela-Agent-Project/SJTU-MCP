// Run after the Go release job has produced dist/. Keep npm files out of dist/.
import { execFileSync, execSync } from "node:child_process";
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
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
  } else {
    execFileSync("tar", ["-xzf", file + ".tar.gz", "-C", dir, "sjtu-mcp"]);
    chmodSync(join(dir, "sjtu-mcp"), 0o755);
  }
}

const manifest = {
  name: "sjtu-mcp",
  version,
  description: "SJTU-MCP · 上海交通大学校园服务本地 MCP Server 与命令行工具（非官方）",
  license: "UNLICENSED",
  homepage: "https://sjtumcp.changyo.me",
  repository: { type: "git", url: "git+https://github.com/Dela-Agent-Project/SJTU-MCP.git" },
  bin: { "sjtu-mcp": "sjtu-mcp.cjs" },
  files: ["sjtu-mcp.cjs", "bin"],
};
writeFileSync(join(pkg, "package.json"), JSON.stringify(manifest, null, 2) + "\n");
copyFileSync("README.md", join(pkg, "README.md"));
copyFileSync("scripts/sjtu-mcp.cjs", join(pkg, "sjtu-mcp.cjs"));
chmodSync(join(pkg, "sjtu-mcp.cjs"), 0o755);
execSync("npm pack --pack-destination ..", { cwd: pkg, stdio: "inherit" });
