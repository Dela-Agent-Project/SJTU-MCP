// Exercise the published file format with MyGo itself, without access to a
// production signing key, a real installation or the public download site.
import assert from "node:assert/strict";
import { execFile, execFileSync } from "node:child_process";
import { createHash, generateKeyPairSync } from "node:crypto";
import { chmodSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, readlinkSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { promisify } from "node:util";
import { buildMacDMG } from "./macos-dmg.mjs";
import { archiveMacBundle, macBundle, packageMacDownload, prepareMacBundle, buildArgs, packUpdate, updateKey } from "./mygo-updates.mjs";

const run = promisify(execFile);
const home = mkdtempSync(join(tmpdir(), "sjtu-mcp-updates-"));
const target = execFileSync("go", ["env", "GOOS", "GOARCH"], { encoding: "utf8" }).trim().split(/\s+/).join("-");
const suffix = process.platform === "win32" ? ".exe" : "";
const download = join(home, "SJTU MCP v1.0.0" + suffix);
const installed = join(home, "bin", "sjtu-mcp" + suffix);
const next = join(home, "release" + suffix);
const env = { ...process.env, CGO_ENABLED: "0", SJTU_MCP_HOME: home, SJTU_MCP_LIVE_WEBVIEW: "0" };
const { d, x } = generateKeyPairSync("ed25519").privateKey.export({ format: "jwk" });
const publicKey = Buffer.from(x, "base64url").toString("base64");
const raw = Buffer.concat([Buffer.from(d, "base64url"), Buffer.from(x, "base64url")]).toString("base64");
const key = updateKey(raw, publicKey);
assert.throws(() => updateKey(raw, "different key"));

let scenario, manifest, archive;
let downloads = 0;
const server = createServer((req, res) => {
  if (req.url === `/update-${target}.json`) {
    const version = scenario === "old" ? "0.9.0" : scenario === "wrong-version" ? "1.0.2" : manifest.version;
    res.end(JSON.stringify({ ...manifest, version }));
  } else if (req.url === new URL(manifest.url).pathname) {
    downloads++;
    const body = Buffer.from(archive);
    if (scenario === "tampered") body[0] ^= 1;
    res.end(scenario === "truncated" ? body.subarray(0, 1000) : body);
  } else {
    res.writeHead(404).end();
  }
});

try {
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const base = `http://127.0.0.1:${server.address().port}`;
  execFileSync("go", ["test", "-c", ...buildArgs("1.0.0", target, base, publicKey), "-o", download, "./internal/gui"], { env, stdio: "inherit" });
  execFileSync("go", ["build", ...buildArgs("1.0.1", target, base, publicKey), "-o", next, "./cmd/sjtu-mcp"], { env, stdio: "inherit" });
  let input = next;
  let newProgram = next;
  if (process.platform === "darwin") {
    const bundle = prepareMacBundle(next, home, "1.0.1");
    newProgram = join(bundle, "Contents/MacOS/sjtu-mcp");
    execFileSync("codesign", ["--force", "--sign", "-", "--options", "runtime", bundle]);
    execFileSync("xattr", ["-w", "org.sjtumcp.test", "fixture", bundle]);
    input = join(home, "signed.tar.gz");
    archiveMacBundle(home, input);
  }
  manifest = packUpdate(input, home, "1.0.1", target, base, key);
  const archivePath = join(home, basename(manifest.url));
  archive = readFileSync(archivePath);
  if (process.platform === "darwin") {
    const files = execFileSync("tar", ["-tzf", archivePath], {
      encoding: "utf8", env: { ...env, COPYFILE_DISABLE: "1" },
    }).trim().split("\n");
    assert.ok(files.includes("SJTU-MCP.app/Contents/MacOS/sjtu-mcp"));
    assert.ok(files.includes("SJTU-MCP.app/Contents/Resources/icon.icns"));
    assert.ok(files.every(f => f.startsWith("SJTU-MCP.app/") && !f.includes("/._")), "unexpected AppleDouble or extra root");
  }
  const exercise = async (step, root = home) => {
    scenario = step;
    const cmd = step === "download" ? download : join(root, "bin", basename(installed));
    try {
      await run(cmd, ["-test.run=^TestMyGoUpdate$", "-test.v"], {
        env: { ...env, SJTU_MCP_HOME: root, SJTU_MCP_UPDATE_TEST: step, SJTU_MCP_LIVE_WEBVIEW: step === "window" ? "1" : "0" },
        timeout: 30000, windowsHide: true,
      });
    } catch (err) {
      console.error(err.stdout, err.stderr);
      throw err;
    }
    console.log(`${target} MyGo ${step} passed`);
  };
  // Start with the old plain file layout even on macOS.
  mkdirSync(join(home, "bin"));
  writeFileSync(installed, "legacy");
  writeFileSync(installed + ".version", "v0.9.0 " + createHash("sha256").update("legacy").digest("hex"));
  await exercise("download");
  const neighbour = join(home, "bin", "keep.txt");
  writeFileSync(neighbour, "leave alone");
  for (const step of ["old", "tampered", "truncated", "wrong-version", "success"]) await exercise(step);
  assert.equal(downloads, 4);
  // On macOS MyGo's helper installs the staged .app only after the test exits.
  const hash = createHash("sha256").update(readFileSync(newProgram)).digest("hex");
  const receipt = `v1.0.1 ${hash}`;
  function updated() {
    try {
      if (process.platform === "darwin") {
        return createHash("sha256").update(readFileSync(realpathSync(installed))).digest("hex") === hash;
      }
      return readFileSync(realpathSync(installed) + ".version", "utf8") === receipt;
    } catch (err) {
      // The helper can move the old .app between resolving the symlink
      // and opening the receipt. Only a missing path is safe to retry.
      if (err.code === "ENOENT") return false;
      throw err;
    }
  }
  for (let i = 0; i < 100 && !updated(); i++) await delay(100);
  assert.ok(updated(), "installed app or receipt did not match the update");
  if (process.platform === "darwin") {
    const verify = app => execFileSync("codesign", ["--verify", "--strict", app]);
    verify(join(home, "bin", macBundle));
    const manual = join(home, "manual");
    const unpacked = join(home, "unpacked");
    mkdirSync(unpacked);
    const asset = join(home, "download.tar.gz");
    packageMacDownload(input, join(home, "repack"), asset);
    execFileSync("tar", ["-xzf", asset, "-C", unpacked]);
    verify(join(unpacked, macBundle));
    const command = join(unpacked, "sjtu-mcp");
    await run(command, ["--version"], { env: { ...env, SJTU_MCP_HOME: manual } });
    verify(join(manual, "bin", macBundle));
    const upgraded = join(home, "upgrade");
    await exercise("download", upgraded);
    await run(command, ["--version"], { env: { ...env, SJTU_MCP_HOME: upgraded } });
    verify(join(upgraded, "bin", macBundle));
    const relPaths = [
      macBundle,
      join(macBundle, "Contents"),
      join(macBundle, "Contents/MacOS"),
      join(macBundle, "Contents/MacOS/sjtu-mcp"),
    ];
    for (const rel of relPaths) chmodSync(join(unpacked, rel), 0o775);
    const groupWritable = join(home, "group-writable");
    await run(command, ["--version"], { env: { ...env, SJTU_MCP_HOME: groupWritable } });
    verify(join(groupWritable, "bin", macBundle));
    for (const rel of relPaths) {
      const mode = lstatSync(join(groupWritable, "bin", rel)).mode;
      assert.equal(mode & 0o022, 0, `${rel} remained group/other writable (${mode.toString(8)})`);
    }

    // Exercise DMG creation and verify the mounted image keeps the signed bundle, icon and /Applications link.
    const dmgPath = join(home, "sjtu-mcp-test.dmg");
    buildMacDMG(join(unpacked, macBundle), dmgPath, "SJTU-MCP");
    const dmgMount = mkdtempSync("/tmp/sjtu-dmg-verify-");
    let dmgDisk = null;
    try {
      const out = execFileSync("hdiutil", ["attach", "-readonly", "-noverify", "-noautoopen", "-nobrowse", "-mountpoint", dmgMount, dmgPath], { encoding: "utf8" });
      dmgDisk = out.split("\n").map(line => line.trim().split(/\s+/)[0]).find(dev => dev?.startsWith("/dev/disk"));
      assert.ok(dmgDisk, "failed to attach test DMG");
      verify(join(dmgMount, macBundle));
      assert.ok(existsSync(join(dmgMount, macBundle, "Contents/Resources/icon.icns")), "missing icon.icns in DMG bundle");
      assert.equal(readlinkSync(join(dmgMount, "Applications")), "/Applications");
      assert.ok(existsSync(join(dmgMount, ".DS_Store")), "missing .DS_Store in DMG");
      assert.ok(existsSync(join(dmgMount, ".VolumeIcon.icns")), "missing .VolumeIcon.icns in DMG");
    } finally {
      if (dmgDisk) {
        try { execFileSync("hdiutil", ["detach", "-force", dmgDisk], { stdio: "ignore" }); } catch {}
      }
      rmSync(dmgMount, { recursive: true, force: true });
    }
  }
  const { stdout } = await run(installed, ["--version"], { env, windowsHide: true });
  assert.equal(stdout.trim(), "1.0.1");
  await exercise("download"); // Old launcher must keep the newer installation.
  assert.ok(updated());
  assert.equal(readFileSync(neighbour, "utf8"), "leave alone");
  const config = await run(installed, ["config", "--json"], { env, windowsHide: true });
  assert.equal(JSON.parse(config.stdout).mcpServers.sjtu.command, installed);
  if (process.platform === "win32") {
    const desktop = join(home, "desktop");
    await exercise("download", desktop);
    await exercise("window", desktop);
    assert.equal(downloads, 5);
    const result = await run(join(desktop, "bin", basename(installed)), ["--version"], { env: { ...env, SJTU_MCP_HOME: desktop }, windowsHide: true });
    assert.equal(result.stdout.trim(), "1.0.1");
  }
  console.log(`${target} updated CLI and Agent path verified`);
} finally {
  server.close();
  rmSync(home, { recursive: true, force: true, maxRetries: 5 });
}
