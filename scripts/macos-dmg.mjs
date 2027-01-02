// Build a compressed read-only macOS disk image with SJTU-MCP.app next to
// /Applications and a headless Finder .DS_Store layout (no AppleScript).
import { execFileSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { basename, join } from "node:path";

function encodeUTF16BE(text) {
  const buf = Buffer.alloc(text.length * 2);
  for (let i = 0; i < text.length; i++) {
    buf.writeUInt16BE(text.charCodeAt(i), i * 2);
  }
  return buf;
}

export function dsLong(name, code, value) {
  const buf = Buffer.alloc(4);
  buf.writeUInt32BE(value >>> 0, 0);
  return { name, code, kind: "long", value: buf };
}

export function dsBlob(name, code, value) {
  return { name, code, kind: "blob", value: Buffer.from(value) };
}

export function dsIconLocation(name, x, y) {
  const buf = Buffer.alloc(16);
  buf.writeUInt32BE(x >>> 0, 0);
  buf.writeUInt32BE(y >>> 0, 4);
  buf.fill(0xff, 8, 14);
  return dsBlob(name, "Iloc", buf);
}

// Single-leaf buddy-allocated .DS_Store matching dmgbuild / MyGo's dsstore.go.
export function encodeDSStore(records) {
  const sorted = [...records].sort((a, b) => {
    const la = a.name.toLowerCase();
    const lb = b.name.toLowerCase();
    if (la !== lb) return la < lb ? -1 : 1;
    return a.code < b.code ? -1 : a.code > b.code ? 1 : 0;
  });

  const chunks = [];
  const header = Buffer.alloc(8);
  header.writeUInt32BE(0, 0);
  header.writeUInt32BE(sorted.length, 4);
  chunks.push(header);

  for (const r of sorted) {
    if (r.code.length !== 4 || r.kind.length !== 4) {
      throw new Error(`Invalid .DS_Store record: ${r.code}/${r.kind}`);
    }
    const nameLen = Buffer.alloc(4);
    nameLen.writeUInt32BE(r.name.length, 0);
    chunks.push(nameLen, encodeUTF16BE(r.name), Buffer.from(r.code, "ascii"), Buffer.from(r.kind, "ascii"));
    if (r.kind === "blob") {
      const len = Buffer.alloc(4);
      len.writeUInt32BE(r.value.length, 0);
      chunks.push(len);
    }
    chunks.push(Buffer.from(r.value));
  }

  const node = Buffer.concat(chunks);
  const pageSize = 0x1000;
  if (node.length > pageSize) {
    throw new Error(`.DS_Store records need ${node.length} bytes, more than one page`);
  }

  const dsdbAddr = 0x20;
  const rootAddr = 0x800;
  const nodeAddr = 0x2000;
  const file = Buffer.alloc(4 + 0x4000);
  file[3] = 1;
  const mem = file.subarray(4);

  mem.write("Bud1", 0, "ascii");
  mem.writeUInt32BE(rootAddr, 4);
  mem.writeUInt32BE(0x800, 8);
  mem.writeUInt32BE(rootAddr, 12);
  Buffer.from([0, 0, 0x10, 0x0c, 0, 0, 0, 0x87, 0, 0, 0x20, 0x0b, 0, 0, 0, 0]).copy(mem, 16);

  mem.writeUInt32BE(2, dsdbAddr);
  mem.writeUInt32BE(0, dsdbAddr + 4);
  mem.writeUInt32BE(sorted.length, dsdbAddr + 8);
  mem.writeUInt32BE(1, dsdbAddr + 12);
  mem.writeUInt32BE(pageSize, dsdbAddr + 16);

  const root = mem.subarray(rootAddr);
  root.writeUInt32BE(3, 0);
  [rootAddr | 11, dsdbAddr | 5, nodeAddr | 13].forEach((addr, idx) => {
    root.writeUInt32BE(addr >>> 0, 8 + 4 * idx);
  });

  let p = 8 + 256 * 4;
  root.writeUInt32BE(1, p);
  root[p + 4] = 4;
  root.write("DSDB", p + 5, "ascii");
  root.writeUInt32BE(1, p + 9);
  p += 13;

  for (let width = 0; width < 32; width++) {
    if (width < 6 || width === 11 || width === 13 || width === 31) {
      p += 4;
      continue;
    }
    root.writeUInt32BE(1, p);
    root.writeUInt32BE((1 << width) >>> 0, p + 4);
    p += 8;
  }

  node.copy(mem, nodeAddr);
  return file;
}

function xmlToBinaryPlist(xml) {
  return execFileSync("/usr/bin/plutil", ["-convert", "binary1", "-o", "-", "-"], { input: xml });
}

function dmgDSStore(appName) {
  const bwsp = xmlToBinaryPlist(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>ContainerShowSidebar</key><false/>
  <key>PreviewPaneVisibility</key><false/>
  <key>ShowPathbar</key><false/>
  <key>ShowSidebar</key><false/>
  <key>ShowStatusBar</key><false/>
  <key>ShowTabView</key><false/>
  <key>ShowToolbar</key><false/>
  <key>SidebarWidth</key><integer>180</integer>
  <key>WindowBounds</key><string>{{200, 400}, {660, 400}}</string>
</dict></plist>`);

  const icvp = xmlToBinaryPlist(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>arrangeBy</key><string>none</string>
  <key>backgroundColorBlue</key><real>1.0</real>
  <key>backgroundColorGreen</key><real>1.0</real>
  <key>backgroundColorRed</key><real>1.0</real>
  <key>backgroundType</key><integer>0</integer>
  <key>gridOffsetX</key><real>0.0</real>
  <key>gridOffsetY</key><real>0.0</real>
  <key>gridSpacing</key><real>100.0</real>
  <key>iconSize</key><real>128.0</real>
  <key>labelOnBottom</key><true/>
  <key>scrollPositionX</key><real>0.0</real>
  <key>scrollPositionY</key><real>0.0</real>
  <key>showIconPreview</key><false/>
  <key>showItemInfo</key><false/>
  <key>textSize</key><real>16.0</real>
  <key>viewOptionsVersion</key><integer>1</integer>
</dict></plist>`);

  return encodeDSStore([
    dsLong(".", "vSrn", 1),
    dsBlob(".", "bwsp", bwsp),
    dsBlob(".", "icvp", icvp),
    { name: ".", code: "icvl", kind: "type", value: Buffer.from("icnv", "ascii") },
    dsIconLocation(appName, 180, 190),
    dsIconLocation("Applications", 480, 185),
  ]);
}

function sleepSeconds(seconds) {
  execFileSync("/bin/sleep", [String(seconds)]);
}

function runHdiutil(args, retryPattern = /Resource busy/) {
  let firstErr;
  for (let i = 0; i < 5; i++) {
    try {
      return execFileSync("hdiutil", args, { encoding: "utf8" });
    } catch (err) {
      firstErr ??= err;
      const msg = `${err.stdout ?? ""}\n${err.stderr ?? ""}\n${err.message}`;
      if (!retryPattern.test(msg) || i === 4) {
        throw firstErr === err ? err : new Error(`${err.message}\nfirst attempt: ${firstErr.message}`);
      }
      sleepSeconds(2 << i);
    }
  }
}

function createWritableDMG(volume, src, out) {
  const errors = [];
  for (const fs of ["HFS+", "APFS"]) {
    const args = ["create", "-ov", "-volname", volume, "-srcfolder", src, "-fs", fs];
    if (fs === "HFS+") args.push("-fsargs", "-c c=64,a=16,e=16");
    args.push("-format", "UDRW", out);
    try {
      runHdiutil(args);
      return;
    } catch (err) {
      errors.push(`${fs}: ${err.message}`);
      if (/Resource busy/.test(err.message)) break;
    }
  }
  throw new Error(`hdiutil create failed:\n${errors.join("\n")}`);
}

function attachWritableDMG(rw, mountPoint) {
  const out = runHdiutil(
    ["attach", "-readwrite", "-noverify", "-noautoopen", "-nobrowse", "-mountpoint", mountPoint, rw],
    /Resource busy|no mountable file systems/,
  );
  for (const line of out.split("\n")) {
    const dev = line.trim().split(/\s+/)[0];
    if (dev?.startsWith("/dev/disk")) return dev;
  }
  throw new Error(`hdiutil attach returned no device:\n${out}`);
}

function convertDMG(rw, output) {
  let hasDiskutilImage = false;
  try {
    execFileSync("diskutil", ["image", "create", "from", "-h"], { stdio: "ignore" });
    hasDiskutilImage = true;
  } catch {
    hasDiskutilImage = false;
  }
  if (hasDiskutilImage) {
    execFileSync("diskutil", ["image", "create", "from", "--format", "ULMO", rw, output], { stdio: "inherit" });
  } else {
    execFileSync("hdiutil", ["convert", rw, "-format", "ULMO", "-ov", "-o", output], { stdio: "inherit" });
  }
}

export function buildMacDMG(appPath, dmgPath, volume = "SJTU-MCP") {
  if (process.platform !== "darwin") {
    throw new Error("macOS DMG creation requires macOS");
  }
  const appName = basename(appPath);
  if (!appName.endsWith(".app") || !existsSync(appPath)) {
    throw new Error(`Expected an existing .app bundle: ${appPath}`);
  }
  const work = mkdtempSync("/tmp/sjtu-dmg-work-");
  const mountPoint = mkdtempSync("/tmp/sjtu-dmg-mnt-");
  let disk = null;
  try {
    const src = join(work, "src");
    mkdirSync(src, { mode: 0o755 });
    execFileSync("/usr/bin/ditto", ["--noclone", appPath, join(src, appName)]);
    symlinkSync("/Applications", join(src, "Applications"));
    writeFileSync(join(src, ".DS_Store"), dmgDSStore(appName), { mode: 0o644 });

    const icon = join(appPath, "Contents", "Resources", "icon.icns");
    const hasIcon = existsSync(icon);
    if (hasIcon) {
      copyFileSync(icon, join(src, ".VolumeIcon.icns"));
    }

    const rw = join(work, "rw.dmg");
    createWritableDMG(volume, src, rw);
    disk = attachWritableDMG(rw, mountPoint);
    if (hasIcon) {
      // Set Finder's kHasCustomIcon bit (0x0400 at byte offset 8 of FinderInfo).
      execFileSync("/usr/bin/xattr", [
        "-wx", "com.apple.FinderInfo",
        "0000000000000000040000000000000000000000000000000000000000000000",
        mountPoint,
      ]);
    }
    rmSync(join(mountPoint, ".fseventsd"), { recursive: true, force: true });
    rmSync(join(mountPoint, ".Trashes"), { recursive: true, force: true });
    runHdiutil(["detach", disk]);
    disk = null;

    rmSync(dmgPath, { force: true });
    convertDMG(rw, dmgPath);
  } finally {
    if (disk) {
      try {
        execFileSync("hdiutil", ["detach", "-force", disk], { stdio: "ignore" });
      } catch {}
    }
    rmSync(mountPoint, { recursive: true, force: true });
    rmSync(work, { recursive: true, force: true });
  }
}

if (import.meta.main) {
  const [, , appPath, dmgPath, volume] = process.argv;
  if (!appPath || !dmgPath) {
    throw new Error("Usage: node scripts/macos-dmg.mjs <app-bundle> <output.dmg> [volume-name]");
  }
  buildMacDMG(appPath, dmgPath, volume);
}
