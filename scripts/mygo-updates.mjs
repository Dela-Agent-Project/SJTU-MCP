// Use the native MyGo installer on Windows. All channels use its exact
// executable. Signing stays separate so the compiler never sees the secret.
// See github.com/egoist/mygo v1.0.0-beta.19, cmd/mygo/updates.go and
// internal/update/update.go. The latter is not an importable Go package.
import { execFileSync } from "node:child_process";
import { createHash, createPrivateKey, createPublicKey, sign } from "node:crypto";
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const config = JSON.parse(readFileSync(new URL("../mygo.json", import.meta.url), "utf8"));
const app = config.identifier;
export const targets = ["windows-amd64", "darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64"];
const digest = (bytes) => createHash("sha256").update(bytes).digest();
const executable = (target) => target.startsWith("windows-") ? "sjtu-mcp.exe" : "sjtu-mcp";

export function buildArgs(version, target, base, publicKey) {
  if (!/^[A-Za-z0-9+/]{43}=$/.test(publicKey)) throw new Error("Invalid MyGo update public key");
  const ldflags = [
    "-s -w",
    ...(target === "windows-amd64" ? ["-H=windowsgui"] : []),
    `-X github.com/Dela-Agent-Project/sjtu-mcp/internal/core.Version=${version}`,
    ...Object.entries({
      production: "1",
      packageName: "SJTU-MCP",
      packageIdentifier: app,
      packageVersion: version,
      packageUpdateTarget: target,
      packageUpdateKey: publicKey,
      packageUpdateFeed: `${base}/update-${target}.json`,
    }).map(([k, v]) => `-X github.com/egoist/mygo.${k}=${v}`),
  ];
  return ["-trimpath", "-tags=mygo_updates", `-ldflags=${ldflags.join(" ")}`];
}

export function buildWindows(version, workspace) {
  const mygo = execFileSync("go", ["list", "-m", "-f", "{{.Version}}", "github.com/egoist/mygo"], { encoding: "utf8" }).trim();
  // MyGo builds a GUI executable. The console launcher lets interactive
  // shells wait for the command and receive its exit code.
  const env = {
    ...process.env,
    CGO_ENABLED: "0",
    NSISCONFDIR: resolve("scripts/windows"),
    MYGO_LDFLAGS: `-X github.com/Dela-Agent-Project/sjtu-mcp/internal/core.Version=${version}`,
  };
  delete env.MYGO_UPDATER_PRIVATE_KEY;
  const launcher = "internal/core/cli-launcher.exe";
  execFileSync("go", ["build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", launcher, "./scripts/windows"], {
    env: { ...env, GOOS: "windows", GOARCH: "amd64" }, stdio: "inherit",
  });
  try {
    execFileSync("go", ["run", `github.com/egoist/mygo/cmd/mygo@${mygo}`, "build",
      "-platform", "windows/amd64", "-version", version, "-o", resolve(workspace)], {
      env: { ...env, GOFLAGS: `${env.GOFLAGS || ""} -tags=sjtu_launcher` }, stdio: "inherit",
    });
  } finally {
    rmSync(launcher, { force: true });
  }
  return join(workspace, "windows-amd64", `sjtu-mcp-setup-${version}-amd64.exe`);
}

export function updateKey(text, publicKey) {
  // A MyGo key is base64(seed || public key). Check both halves against
  // the key pinned in the executable before signing any release.
  const raw = Buffer.from(text || "", "base64");
  if (raw.length !== 64 || raw.subarray(32).toString("base64") !== publicKey) {
    throw new Error("Missing or mismatched MYGO_UPDATER_PRIVATE_KEY");
  }
  const x = raw.subarray(32).toString("base64url");
  const d = raw.subarray(0, 32).toString("base64url");
  const key = createPrivateKey({ format: "jwk", key: { kty: "OKP", crv: "Ed25519", x, d } });
  if (createPublicKey(key).export({ format: "jwk" }).x !== x) throw new Error("Invalid MyGo key pair");
  return key;
}

export function packUpdate(binary, output, version, target, base, key) {
  const name = executable(target);
  const stage = mkdtempSync(join(tmpdir(), "sjtu-mcp-update-"));
  const file = `sjtu-mcp-v${version}-${target}.update.tar.gz`;
  const archive = join(output, file);
  try {
    const mac = target.startsWith("darwin-");
    const directory = mac ? join(stage, "SJTU-MCP.app/Contents/MacOS") : stage;
    mkdirSync(directory, { recursive: true });
    if (mac) {
      const plist = readFileSync("internal/core/Info.plist", "utf8").replaceAll("VERSION", version);
      writeFileSync(join(directory, "../Info.plist"), plist);
    }
    const path = join(directory, name);
    copyFileSync(binary, path);
    chmodSync(path, 0o755);
    // MyGo installs and rolls the receipt back alongside the executable.
    writeFileSync(path + ".version", `v${version} ${digest(readFileSync(path)).toString("hex")}`);
    const entries = mac ? ["SJTU-MCP.app"] : [name, name + ".version"];
    // Release jobs run on Linux. An upload retry must not change the hash
    // of an archive that has already been cached at its versioned URL.
    const reproducible = process.platform === "linux"
      ? ["--sort=name", "--mtime=@0", "--owner=0", "--group=0", "--numeric-owner"]
      : [];
    // MyGo requires exactly one top-level .app. macOS bsdtar otherwise
    // adds AppleDouble siblings (._SJTU-MCP.app) for extended attributes.
    execFileSync("tar", [...reproducible, "-czf", archive, "-C", stage, ...entries], {
      env: { ...process.env, COPYFILE_DISABLE: "1" },
    });
  } finally {
    rmSync(stage, { recursive: true, force: true });
  }
  const bytes = readFileSync(archive);
  const hash = digest(bytes);
  const statement = `mygo-update-file-2\napp ${app}\nkind archive\ntarget ${target}\nversion ${version}\nfrom \nsha256 ${hash.toString("hex")}\n`;
  const manifest = {
    version, date: new Date().toISOString(), url: `${base}/${file}`, size: bytes.length,
    signature: sign(null, hash, key).toString("base64"),
    signature2: sign(null, Buffer.from(statement), key).toString("base64"),
  };
  writeFileSync(join(output, `update-${target}.json`), JSON.stringify(manifest, null, 2) + "\n");
  return manifest;
}

if (import.meta.main) {
  const [, , step, workspace] = process.argv;
  const version = process.env.VERSION;
  const base = `${process.env.PUBLIC_BASE_URL}/${process.env.R2_PREFIX}`;
  if (!["build", "sign"].includes(step) || !workspace || !/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version) ||
      base !== config.updates.url) throw new Error("Invalid release settings");
  const publicKey = config.updates.publicKey;
  const key = step === "sign" ? updateKey(process.env.MYGO_UPDATER_PRIVATE_KEY, publicKey) : null;
  delete process.env.MYGO_UPDATER_PRIVATE_KEY;
  const updates = join(workspace, "updates");
  mkdirSync(key ? updates : "dist");
  for (const target of targets) {
    const [GOOS, GOARCH] = target.split("-");
    const stage = join(workspace, target);
    const name = executable(target);
    const binary = join(stage, name);
    if (key) {
      packUpdate(binary, updates, version, target, base, key);
      continue;
    }
    const asset = resolve("dist", `sjtu-mcp-v${version}-${target}`);
    if (GOOS === "windows") {
      const setup = buildWindows(version, workspace);
      copyFileSync(setup, asset + "-setup.exe");
      copyFileSync(binary, asset + ".exe");
    } else {
      mkdirSync(stage);
      execFileSync("go", ["build", ...buildArgs(version, target, base, publicKey), "-o", binary, "./cmd/sjtu-mcp"], {
        env: { ...process.env, GOOS, GOARCH, CGO_ENABLED: "0" }, stdio: "inherit",
      });
      execFileSync("tar", ["-czf", asset + ".tar.gz", "-C", stage, name]);
    }
  }
}
