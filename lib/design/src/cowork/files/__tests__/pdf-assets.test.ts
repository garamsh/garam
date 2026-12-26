// @vitest-environment node
import { createHash } from "node:crypto";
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
  arialPdf,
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

  it("holds nothing under the GPL", () => {
    for (const file of pdfAssets()) {
      // A font names its licence in UTF-16, every other byte a zero.
      const words = readFileSync(join(served, "pdfjs", file), "latin1")
        .replaceAll("\0", "")
        .replace(/\s+/g, " ");
      const gpl = /General Public Licen[sc]e|\bGPLv/i.test(words);
      expect(gpl, file).toBe(false);
    }
  });

  it("ships Liberation Sans 2.1.5 as released", () => {
    const released = {
      Regular:
        "76d04c18ea243f426b7de1f3ad208e927008f961dc5945e5aad352d0dfde8ee8",
      Bold: "788abee4c806d660e8aee46689dd8540cd4bb98da03dcc9d171ce3efd99a9173",
      Italic:
        "e5bae5c4cde31f22142753855f4f8fb86da6ff39955ed3c0a11248b0d16948b0",
      BoldItalic:
        "698da70fc191cc5f33ad4d6d3fe830fe4624b898ea2e3169955928b7c491f1ee",
    };
    expect(pdfAssets().filter((f) => /Liberation.*ttf$/.test(f))).toHaveLength(
      4,
    );
    for (const [style, sum] of Object.entries(released))
      expect(
        createHash("sha256")
          .update(
            readFileSync(
              join(served, `pdfjs/standard_fonts/LiberationSans-${style}.ttf`),
            ),
          )
          .digest("hex"),
      ).toBe(sum);
  });

  it("puts each licence beside what it covers", () => {
    const text = (file: string) =>
      readFileSync(join(served, "pdfjs", file), "utf8");
    expect(text("LICENSE")).toContain("Apache License");
    expect(text("cmaps/LICENSE")).toContain("Adobe");
    expect(text("standard_fonts/LICENSE_FOXIT")).toContain("PDFium");
    expect(text("standard_fonts/LICENSE_LIBERATION")).toContain(
      "SIL OPEN FONT LICENSE Version 1.1",
    );
    expect(text("wasm/LICENSE_OPENJPEG")).not.toBe("");
    expect(text("wasm/LICENSE_JBIG2")).not.toBe("");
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

  it("brings Helvetica and Arial under each of their names", async () => {
    const { fonts } = await drawn(arialPdf());
    expect(fonts.map((f) => f.missingFile)).toEqual(Array(5).fill(false));
  });

  it("decodes a JPEG 2000 picture without WebAssembly", async () => {
    const [picture] = (await drawn(jpxPdf())).pictures;
    expect(picture?.width).toBe(64);
    const [lost] = (await drawn(jpxPdf(), { wasmUrl: undefined })).pictures;
    expect(lost).toBeFalsy();
  });
});
