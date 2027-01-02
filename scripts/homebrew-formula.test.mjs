import assert from "node:assert/strict";
import test from "node:test";
import { renderFormula } from "./homebrew-formula.mjs";

function manifest(version = "1.4.0") {
  const tag = `v${version}`;
  const assets = Object.fromEntries(
    ["darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64"].map((target, index) => [
      target,
      {
        file: `sjtu-mcp-${tag}-${target}.tar.gz`,
        sha256: String(index + 1).repeat(64),
      },
    ])
  );
  return { version, tag, assets };
}

test("renders a formula preserving the signed macOS app bundle and Linux binary", () => {
  const formula = renderFormula(manifest());
  assert.match(formula, /class SjtuMcp < Formula/);
  assert.doesNotMatch(formula, /^\s*version\s/m);
  for (const target of ["darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64"]) {
    assert.ok(formula.includes(`releases/download/v1.4.0/sjtu-mcp-v1.4.0-${target}.tar.gz`));
  }
  for (const sha of ["1".repeat(64), "2".repeat(64), "3".repeat(64), "4".repeat(64)]) {
    assert.ok(formula.includes(`sha256 "${sha}"`));
  }
  assert.ok(formula.includes('libexec.install "SJTU-MCP.app"'));
  assert.ok(formula.includes('bin.install_symlink libexec/"SJTU-MCP.app/Contents/MacOS/sjtu-mcp"'));
  assert.ok(formula.includes('bin.install "sjtu-mcp"'));
  assert.ok(formula.includes('ENV["SJTU_MCP_HOME"] = (testpath/"sjtu-mcp-home").to_s'));
});

test("rejects incomplete or unsafe release metadata", () => {
  assert.throws(() => renderFormula(manifest(), "../evil"), /repository/);
  assert.throws(() => renderFormula(manifest("1.4.0-beta.1")), /stable/);
  assert.throws(() => renderFormula({ ...manifest(), tag: "v1.3.3" }), /tag/);
  const missing = manifest();
  delete missing.assets["linux-arm64"];
  assert.throws(() => renderFormula(missing), /linux-arm64/);
  const badHash = manifest();
  badHash.assets["darwin-arm64"].sha256 = "not-a-sha";
  assert.throws(() => renderFormula(badHash), /darwin-arm64/);
  const badFile = manifest();
  badFile.assets["darwin-amd64"].file = "other.tar.gz";
  assert.throws(() => renderFormula(badFile), /darwin-amd64/);
});
