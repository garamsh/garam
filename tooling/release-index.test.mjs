// Checks tooling/release-index.mjs (ADR-0230): what it records for a
// package directory, that a re-run replaces a version, and that it
// refuses an empty directory, a stranger's package and an unsafe name,
// each beside an accepted control.
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, describe, it } from "node:test";

import { buildIndex } from "./release-index.mjs";

const root = mkdtempSync(join(tmpdir(), "release-index-"));
after(() => rmSync(root, { recursive: true, force: true }));

function dir(name, files) {
  const path = join(root, name);
  mkdirSync(path);
  for (const [file, body] of Object.entries(files))
    writeFileSync(join(path, file), body);
  return path;
}

const now = new Date("2026-12-12T01:02:03.456Z");
const dist = dir("dist", {
  "garam_0.1.0-rc.1_amd64.deb": "deb",
  "mvmd-0.1.0-rc.1.x86_64.rpm": "rpm",
  "garam-0.1.0-rc.1-x86_64.pkg.tar.zst": "arch",
  "garam_0.1.0-rc.1_amd64.deb.sig": "sig",
  "notes.txt": "ignored",
});

describe("buildIndex", () => {
  it("records each package with size, checksum and signature", () => {
    const { releases } = buildIndex({
      version: "0.1.0-rc.1",
      prerelease: true,
      dist,
      now,
    });
    assert.equal(releases.length, 1);
    assert.equal(releases[0].date, "2026-12-12T01:02:03Z");
    const byKind = Object.fromEntries(
      releases[0].files.map((f) => [f.kind, f]),
    );
    assert.equal(byKind.deb.size, 3);
    assert.equal(byKind.deb.signature, "garam_0.1.0-rc.1_amd64.deb.sig");
    assert.equal(byKind.rpm.product, "mvmd");
    assert.equal(byKind.rpm.signature, null);
    assert.equal(byKind.arch.product, "garam");
    assert.match(byKind.deb.sha256, /^[0-9a-f]{64}$/u);
  });

  it("puts a new version first and replaces a repeated one", () => {
    const one = buildIndex({
      version: "0.1.0-rc.1",
      prerelease: true,
      dist,
      now,
    });
    const two = buildIndex({
      version: "0.1.0",
      prerelease: false,
      dist,
      current: one,
      now,
    });
    assert.deepEqual(
      two.releases.map((r) => r.version),
      ["0.1.0", "0.1.0-rc.1"],
    );
    const again = buildIndex({
      version: "0.1.0",
      prerelease: false,
      dist,
      current: two,
      now,
    });
    assert.equal(again.releases.length, 2);
  });

  it("refuses a directory without a package", () => {
    const empty = dir("empty", { "notes.txt": "x" });
    assert.throws(
      () =>
        buildIndex({ version: "0.1.0", prerelease: false, dist: empty, now }),
      /no package/u,
    );
  });

  it("refuses another product's package", () => {
    const stranger = dir("stranger", { "other_1.deb": "x" });
    assert.throws(
      () =>
        buildIndex({
          version: "0.1.0",
          prerelease: false,
          dist: stranger,
          now,
        }),
      /neither a garam nor an mvmd/u,
    );
  });

  it("refuses a file name the page would not link", () => {
    const unsafe = dir("unsafe", { "garam_1;rm.deb": "x" });
    assert.throws(
      () =>
        buildIndex({ version: "0.1.0", prerelease: false, dist: unsafe, now }),
      /not one the download page accepts/u,
    );
  });
});
