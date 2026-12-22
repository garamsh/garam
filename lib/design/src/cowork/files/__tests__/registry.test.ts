// @vitest-environment node
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

import { fileOf } from "../../../testing/files";
import { RENDERERS, rendererOf } from "../registry";

const drawnBy = async (name: string, type: string, size = 10) =>
  (await rendererOf(RENDERERS, fileOf({ name, type, size }))?.load())?.name;

describe("the renderer of a file", () => {
  it.each([
    ["a.png", "image/png", "Picture"],
    ["a.md", "text/markdown", "Markdown"],
    ["a.csv", "text/csv", "Csv"],
    ["a.go", "text/plain", "Code"],
    ["Makefile", "text/plain", "Code"],
    ["a.json", "application/json", "Code"],
    ["a.txt", "text/plain", "Text"],
    ["a.mp4", "video/mp4", "Video"],
    ["a.mp3", "audio/mpeg", "Sound"],
    ["a.pdf", "application/pdf", "Pdf"],
    ["a.html", "text/html", "Html"],
    ["a.svg", "image/svg+xml", "Html"],
  ])("draws %s of %s with %s", async (name, type, want) => {
    expect(await drawnBy(name, type)).toBe(want);
  });

  it.each([
    ["a.docx", "application/zip"],
    ["a.png", "application/octet-stream"],
  ])("draws nothing of %s of %s", async (name, type) => {
    expect(await drawnBy(name, type)).toBeUndefined();
  });

  it("draws no picture past its bound, and the start of a text past it", async () => {
    expect(await drawnBy("a.png", "image/png", 51 << 20)).toBeUndefined();
    expect(await drawnBy("a.txt", "text/plain", 51 << 20)).toBe("Text");
  });
});

// A renderer is fetched when a file it draws is on the screen: a plain
// import anywhere would put it in the first bundle.
describe("renderer code", () => {
  it("is imported by the registry's import() and by renderers alone", () => {
    const cowork = join(__dirname, "../..");
    const sources = readdirSync(cowork, { recursive: true, encoding: "utf8" })
      .filter((path) => /\.tsx?$/.test(path))
      .filter((path) => !/__tests__|files\/renderers\//.test(path));
    const importing = sources.filter((path) =>
      /(from|import)\s+"[^"]*renderers\//.test(
        readFileSync(join(cowork, path), "utf8"),
      ),
    );
    expect(sources).toContain("files/registry.ts");
    expect(importing).toEqual([]);
  });
});
