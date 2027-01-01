import assert from "node:assert/strict";
import test from "node:test";
import { upload } from "./r2-upload.mjs";

test("upload at most three packages together, then feeds, checksums and latest", async () => {
  const calls = [];
  let active = 0, peak = 0;
  await upload("v1.3.0", "updates", async (dir, name, type, cache) => {
    peak = Math.max(peak, ++active);
    const archive = name.startsWith("sjtu-mcp-v1.3.0-");
    assert.equal(cache, archive ? "public, max-age=31536000, immutable" : "public, max-age=60");
    assert.equal(dir, name.startsWith("update-") || name.endsWith(".update.tar.gz") ? "updates" : "dist");
    if (archive) {
      assert.equal(type, name.endsWith(".exe") ? "application/octet-stream" : "application/gzip");
    } else {
      assert.equal(active, 1);
      assert.ok(calls.length >= 11);
    }
    await new Promise(resolve => setImmediate(resolve));
    calls.push(name);
    active--;
  });
  assert.equal(peak, 3);
  assert.equal(new Set(calls).size, 18);
  assert.equal(calls.filter(name => name.endsWith(".update.tar.gz")).length, 5);
  assert.equal(calls.filter(name => name.startsWith("update-")).length, 5);
  assert.deepEqual(calls.slice(-2), ["SHA256SUMS.txt", "latest.json"]);
});

test("a failed archive drains the batch and never advances a feed", async () => {
  const done = [];
  await assert.rejects(upload("v1.3.0", "updates", async (_, name) => {
    if (name.endsWith(".exe")) throw new Error("upload failed");
    await new Promise(resolve => setImmediate(resolve));
    done.push(name);
  }), /upload failed/);
  assert.equal(done.length, 2);
  assert.ok(done.every(name => name.endsWith(".tar.gz")));
});

test("feed or checksum failure leaves latest.json untouched", async () => {
  for (const fail of ["update-linux-arm64.json", "SHA256SUMS.txt"]) {
    const seen = [];
    await assert.rejects(upload("v1.3.0", "updates", async (_, name) => {
      seen.push(name);
      if (name === fail) throw new Error("upload failed");
    }), /upload failed/);
    assert.equal(seen.at(-1), fail);
    assert.ok(!seen.includes("latest.json"));
  }
});
