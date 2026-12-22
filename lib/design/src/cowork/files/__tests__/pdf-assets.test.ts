// @vitest-environment node
import { existsSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  getDocument,
  GlobalWorkerOptions,
  OPS,
} from "pdfjs-dist/legacy/build/pdf.mjs";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import {
  copyPdfAssets,
  PDF_ASSETS,
  pdfAssets,
} from "../../../pdfjs-assets.mjs";
import {
  jpxPdf,
  koreanPdf,
  STANDARD_FONTS,
  standardPdf,
} from "../../../testing/pdf";
import { OPEN } from "../renderers/pdf";

GlobalWorkerOptions.workerSrc = createRequire(import.meta.url).resolve(
  "pdfjs-dist/legacy/build/pdf.worker.mjs",
);

// The files are read from a copy made as an app's build makes it, so what
// is not copied is not there to be found.
let served: string;
beforeAll(() => {
  served = mkdtempSync(join(tmpdir(), "pdfjs-"));
  copyPdfAssets(served);
});
afterAll(() => rmSync(served, { recursive: true, force: true }));

const open = (data: Uint8Array, without: object = {}) => {
  const here = (url: string) => join(served, url, "/");
  return getDocument({
    ...OPEN,
    cMapUrl: here(OPEN.cMapUrl),
    standardFontDataUrl: here(OPEN.standardFontDataUrl),
    wasmUrl: here(OPEN.wasmUrl),
    data,
    ...without,
  });
};

async function drawn(data: Uint8Array, without?: object) {
  const task = open(data, without);
  const page = await (await task.promise).getPage(1);
  const list = await page.getOperatorList();
  const text = (await page.getTextContent()).items
    .map((item) => ("str" in item ? item.str : ""))
    .join("");
  const named = (op: number) =>
    list.argsArray
      .filter((_, i) => list.fnArray[i] === op)
      .map((args) => (args as [string])[0]);
  const object = <T>(name: string) =>
    new Promise<T>((done) => page.commonObjs.get(name, done));
  const fonts = await Promise.all(
    named(OPS.setFont).map((name) => object<{ missingFile: boolean }>(name)),
  );
  const pictures = await Promise.all(
    named(OPS.paintImageXObject).map(
      (name) =>
        new Promise<{ width: number; data?: Uint8Array } | null>((done) =>
          page.objs.get(name, done),
        ),
    ),
  );
  await task.destroy();
  return { text, fonts, pictures };
}

describe("what pdf.js reads beside a PDF", () => {
  it("is the CMaps, standard fonts and JavaScript decoders alone", () => {
    const files = pdfAssets();
    expect(files).toContain("cmaps/UniKS-UTF16-H.bcmap");
    expect(files).toContain("standard_fonts/LiberationSans-Regular.ttf");
    expect(files.filter((f) => /\.wasm$|quickjs/.test(f))).toEqual([]);
    for (const file of files)
      expect(existsSync(join(served, "pdfjs", file))).toBe(true);
    for (const file of files.filter((f) => f.endsWith(".js")))
      expect(readFileSync(join(served, "pdfjs", file), "utf8")).not.toMatch(
        /\beval\s*\(|\bnew Function\b/,
      );
  });

  it("is asked for where an app serves it", () => {
    expect([OPEN.cMapUrl, OPEN.standardFontDataUrl, OPEN.wasmUrl]).toEqual(
      ["cmaps", "standard_fonts", "wasm"].map((d) => `/${PDF_ASSETS}/${d}/`),
    );
  });

  it("reads Korean that has no font in the file", async () => {
    expect((await drawn(koreanPdf("한글 문서"))).text).toBe("한글 문서");
    expect(
      (await drawn(koreanPdf("한글 문서"), { cMapUrl: undefined })).text,
    ).not.toContain("한글");
  });

  it("brings the standard fonts", async () => {
    const missing = async (without?: object) =>
      (await drawn(standardPdf(), without)).fonts.map((f) => f.missingFile);
    expect(await missing()).toEqual(STANDARD_FONTS.map(() => false));
    expect(await missing({ standardFontDataUrl: undefined })).toEqual(
      STANDARD_FONTS.map(() => true),
    );
  });

  it("decodes a JPEG 2000 picture without WebAssembly", async () => {
    const [picture] = (await drawn(jpxPdf())).pictures;
    expect(picture?.width).toBe(64);
    const [lost] = (await drawn(jpxPdf(), { wasmUrl: undefined })).pictures;
    expect(lost).toBeFalsy();
  });
});
