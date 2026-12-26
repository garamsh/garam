// @vitest-environment node
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import {
  getDocument,
  GlobalWorkerOptions,
  OPS,
} from "pdfjs-dist/legacy/build/pdf.mjs";
import { describe, expect, it, vi } from "vitest";

import { hostileFontPdf, scriptedPdf } from "../../../testing/pdf";
import { OPEN } from "../renderers/pdf";

const require = createRequire(import.meta.url);
// The renderer names the worker as the bundler reads it; Node is told
// where it is.
GlobalWorkerOptions.workerSrc =
  require.resolve("pdfjs-dist/legacy/build/pdf.worker.mjs");

// What a page is drawn from, as far as it is read without a canvas.
async function read(data: Uint8Array) {
  const task = getDocument({ ...OPEN, data });
  const page = await (await task.promise).getPage(1);
  const drawn = await page.getOperatorList();
  const links = (await page.getAnnotations()).map((a) => a.url);
  const at = drawn.fnArray.indexOf(OPS.setFont);
  let matrix: unknown;
  if (at >= 0) {
    const [name] = drawn.argsArray[at] as [string];
    const font = await new Promise<{ fontMatrix: unknown }>((done) =>
      page.commonObjs.get(name, done),
    );
    matrix = font.fontMatrix;
  }
  await task.destroy();
  return { links, matrix };
}

describe("a hostile PDF", () => {
  it("runs no script as it is read, and offers no script link", async () => {
    const alert = vi.fn();
    vi.stubGlobal("alert", alert);
    expect((await read(scriptedPdf())).links).toEqual([
      undefined,
      "https://a.test/",
      "mailto:a@a.test",
    ]);
    // The sample's string is not in the matrix a glyph is drawn by.
    // pdf.js 4.1.392, which has the flaw, runs it from this same file.
    expect((await read(hostileFontPdf())).matrix).toEqual([
      0.001, 0, 0, 0.001, 0, 0,
    ]);
    expect(alert).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  // CVE-2024-4367 and its kin run a file's words through code built from
  // text. The library is checked to build none, so that a later version
  // that does is seen.
  it.each(["pdf", "pdf.worker"])(
    "finds no code built from text in %s",
    (name) => {
      const source = readFileSync(
        require.resolve(`pdfjs-dist/legacy/build/${name}.mjs`),
        "utf8",
      );
      expect(source.match(/\beval\s*\(|\bnew Function\b/g)).toBeNull();
    },
  );
});
