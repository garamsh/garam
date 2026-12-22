// The files pdf.js reads as a PDF asks for them (ADR-0387 decision 7):
// the CMaps a font without its letters is read by, the fourteen standard
// fonts, and the decoders of JPEG 2000 and JBIG2 pictures. An app serves
// them from its own origin under PDF_ASSETS, by copying them there as it
// is built. Plain JavaScript, so a build's configuration can import it.
import { cpSync, readdirSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";

export const PDF_ASSETS = "pdfjs";

const root = dirname(
  createRequire(import.meta.url).resolve("pdfjs-dist/package.json"),
);

// The decoders written in JavaScript, with their licences. The
// WebAssembly ones are not shipped, and neither is the script engine.
const DECODERS = [
  "openjpeg_nowasm_fallback.js",
  "LICENSE_OPENJPEG",
  "LICENSE_PDFJS_OPENJPEG",
  "jbig2_nowasm_fallback.js",
  "LICENSE_JBIG2",
  "LICENSE_PDFJS_JBIG2",
];

/** Every file served, as its path under PDF_ASSETS. */
export const pdfAssets = () => [
  ...["cmaps", "standard_fonts"].flatMap((dir) =>
    readdirSync(join(root, dir)).map((name) => `${dir}/${name}`),
  ),
  ...DECODERS.map((name) => `wasm/${name}`),
];

/** Where the file at one of those paths is read from. */
export const pdfAssetSource = (path) => join(root, path);

/** Copies them into `folder`, the root an app's pages are served from. */
export function copyPdfAssets(folder) {
  for (const path of pdfAssets())
    cpSync(pdfAssetSource(path), join(folder, PDF_ASSETS, path));
}
