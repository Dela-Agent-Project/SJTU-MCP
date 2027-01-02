import assert from "node:assert/strict";
import test from "node:test";
import { dsBlob, dsIconLocation, dsLong, encodeDSStore } from "./macos-dmg.mjs";

test("encodes a valid single-leaf Bud1 .DS_Store with sorted records", () => {
  const data = encodeDSStore([
    dsIconLocation("SJTU-MCP.app", 180, 190),
    dsIconLocation("Applications", 480, 185),
    dsLong(".", "vSrn", 1),
    dsBlob(".", "bwsp", Buffer.from("bplist00")),
  ]);

  assert.equal(data.length, 4 + 0x4000);
  assert.equal(data.readUInt32BE(0), 1);
  assert.equal(data.subarray(4, 8).toString("ascii"), "Bud1");
  // DSDB header at mem + 0x20: root node 2, 0 internal levels, 4 records, 1 node, 4096-byte page.
  assert.equal(data.readUInt32BE(4 + 0x20), 2);
  assert.equal(data.readUInt32BE(4 + 0x28), 4);
  assert.equal(data.readUInt32BE(4 + 0x2c), 1);
  assert.equal(data.readUInt32BE(4 + 0x30), 0x1000);

  // Leaf node at mem + 0x2000 starts with child=0, count=4, then sorted by lowercase name then code.
  const leaf = data.subarray(4 + 0x2000);
  assert.equal(leaf.readUInt32BE(0), 0);
  assert.equal(leaf.readUInt32BE(4), 4);
  // First record is "." / "bwsp" (before "." / "vSrn", "Applications", "SJTU-MCP.app").
  assert.equal(leaf.readUInt32BE(8), 1);
  assert.equal(leaf.readUInt16BE(12), ".".charCodeAt(0));
  assert.equal(leaf.subarray(14, 18).toString("ascii"), "bwsp");
  assert.equal(leaf.subarray(18, 22).toString("ascii"), "blob");
});

test("rejects malformed records and oversized leaf payloads", () => {
  assert.throws(() => encodeDSStore([{ name: ".", code: "bad", kind: "long", value: Buffer.alloc(4) }]), /Invalid/);
  assert.throws(() => encodeDSStore([dsBlob(".", "bwsp", Buffer.alloc(0x1000))]), /more than one page/);
});
