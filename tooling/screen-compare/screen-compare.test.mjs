// Runs the command on testdata's two pages: what passes, what fails and
// what is set aside.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, describe, it } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = (file) => fileURLToPath(new URL(file, import.meta.url));
const root = mkdtempSync(join(tmpdir(), "screen-compare-"));
after(() => rmSync(root, { recursive: true, force: true }));

const pair = (id, differs) => ({
  name: id,
  design: `#${id}`,
  screen: `#${id}`,
  ...(differs && { differs }),
});

function run(name, pairs, { flags = [], ...members } = {}) {
  const list = join(root, `${name}.json`);
  writeFileSync(
    list,
    JSON.stringify({
      design: here("testdata/design.html"),
      url: pathToFileURL(here("testdata/screen.html")).href,
      sizes: [{ width: 400, height: 420 }],
      themes: ["light"],
      steps: [{ click: { role: "button", name: "Open" } }],
      pairs,
      ...members,
    }),
  );
  const out = join(root, name);
  const done = spawnSync(
    process.execPath,
    [here("cli.mjs"), list, out, ...flags],
    { encoding: "utf8" },
  );
  return { status: done.status, stdout: done.stdout, out };
}

const rows = (text, id) =>
  text.split("\n").filter((line) => line.startsWith(`| ${id} |`));

describe("screen-compare", () => {
  it("passes a size 2px off and a see-through colour painting the same", () => {
    const { status, stdout, out } = run("near", [pair("near")]);

    assert.equal(status, 0, stdout);
    assert.match(stdout, /0 differences/);
    const png = readFileSync(join(out, "400x420-light.png"));
    // The picture holds both sides: its width, at byte 16 of a PNG.
    assert.equal(png.readUInt32BE(16), 816);
  });

  it("fails a size 3px off and another colour", () => {
    const { status, stdout } = run("far", [pair("far"), pair("colour")]);

    assert.equal(status, 1, stdout);
    assert.deepEqual(rows(stdout, "far"), [
      "| far | width | 100 | 103 | +3 | all |",
    ]);
    assert.deepEqual(rows(stdout, "colour"), [
      "| colour | color | #000000 | #cc0000 | differs | all |",
    ]);
  });

  it("fails a pair whose element is not there", () => {
    const { status, stdout } = run("alone", [pair("alone")]);

    assert.equal(status, 1, stdout);
    assert.deepEqual(rows(stdout, "alone"), [
      "| alone | element |  | no element matches | not found | all |",
    ]);
  });

  it("lists a difference made on purpose with its reason, and passes", () => {
    const { status, stdout } = run("purpose", [
      pair("purpose", { height: "touch target" }),
    ]);

    assert.equal(status, 0, stdout);
    assert.deepEqual(rows(stdout, "purpose"), [
      "| purpose | height | 40 | 50 | +10 | touch target | all |",
    ]);
  });

  it("sets a width aside where the two texts differ", () => {
    const { status, stdout } = run("words", [pair("words")]);

    assert.equal(status, 0, stdout);
    assert.match(stdout, /Text differs, so the width is not judged/);
    assert.deepEqual(rows(stdout, "words"), [
      '| words | width | 100 "short" | 160 "a longer text" | text differs | all |',
    ]);
  });

  it("takes the step for a design size that is off the scale", () => {
    // The screen's 14px passes the design's 13.5px by the scale, and
    // fails it without one.
    const members = {
      design: here("testdata/design-off-scale.html"),
      url: pathToFileURL(here("testdata/screen.html")).href,
      steps: [],
    };
    const bare = run("off", [pair("near")], members);
    const scaled = run("stepped", [pair("near")], {
      ...members,
      scale: here("scale.json"),
    });

    assert.deepEqual(rows(bare.stdout, "near"), [
      "| near | fontSize | 13.5 | 14 | +0.5 | all |",
    ]);
    assert.equal(scaled.status, 0, scaled.stdout);
  });

  it("names the pairs that clip or overlap with text at 200%", () => {
    const { status, stdout, out } = run(
      "large",
      [pair("near"), pair("tight")],
      {
        design: here("testdata/screen.html"),
        url: pathToFileURL(here("testdata/screen.html")).href,
        flags: ["--large-text"],
      },
    );

    assert.equal(status, 0, stdout);
    assert.deepEqual(rows(stdout, "tight"), ["| tight | clipped | all |"]);
    assert.deepEqual(rows(stdout, "near"), []);
    assert.ok(readFileSync(join(out, "400x420-light-text200.png")).length);
  });

  it("prints a design element's values", () => {
    const done = spawnSync(
      process.execPath,
      [here("cli.mjs"), "values", here("testdata/design.html"), "#near"],
      { encoding: "utf8" },
    );

    assert.equal(done.status, 0, done.stderr);
    assert.match(done.stdout, /^ {2}width: 100$/m);
    assert.match(done.stdout, /^ {2}backgroundColor: #808080$/m);
  });

  it("refuses a list it cannot read", () => {
    const { status } = run("broken", []);

    assert.equal(status, 2);
  });
});
