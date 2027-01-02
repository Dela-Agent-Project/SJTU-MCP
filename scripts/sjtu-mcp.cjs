#!/usr/bin/env node
// npm only selects the matching Go executable. Keep stdout clean for stdio MCP.
const { spawn } = require("node:child_process");
const { existsSync } = require("node:fs");
const { delimiter, join } = require("node:path");

const platform = `${process.platform}-${process.arch}`;
const file = process.platform === "win32" ? "sjtu-mcp.exe" : "sjtu-mcp";
const directory = join(__dirname, "bin", platform);
const binary = process.platform === "darwin"
  ? join(directory, "SJTU-MCP.app", "Contents", "MacOS", file)
  : join(directory, file);
if (!existsSync(binary)) {
  console.error(`SJTU-MCP 暂不支持当前平台 ${platform}。请查看 https://sjtumcp.changyo.me`);
  process.exit(1);
}

// npx puts this package's temporary shim first on PATH. The Go installer would
// otherwise report the shim as a conflicting installation.
const shimDir = join(__dirname, "..", ".bin");
if (process.env.PATH) {
  process.env.PATH = process.env.PATH.split(delimiter).filter(dir => dir !== shimDir).join(delimiter);
}

const child = spawn(binary, process.argv.slice(2), { stdio: "inherit" });
for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
  process.on(signal, () => child.kill(signal));
}
child.on("error", (err) => {
  console.error(err.message);
  process.exitCode = 1;
});
child.on("exit", (code, signal) => {
  process.exitCode = code ?? (signal === "SIGINT" ? 130 : 1);
});
