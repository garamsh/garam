import { describe, expect, it } from "vitest";

import { formatOfName, readImports, titleOfName } from "@/lib/document-files";

const file = (name: string, content: string) =>
  new File([content], name, { type: "text/plain" });

describe("the files a person brings in as documents", () => {
  it("reads the format from the extension, whatever its case", () => {
    expect(formatOfName("notes.md")).toBe("md");
    expect(formatOfName("notes.MARKDOWN")).toBe("md");
    expect(formatOfName("page.htm")).toBe("html");
    expect(formatOfName("a.txt")).toBe("txt");
    expect(formatOfName("sketch.canvas")).toBe("canvas");
    expect(formatOfName("photo.png")).toBeUndefined();
    expect(formatOfName("README")).toBeUndefined();
  });

  it("titles a document by its file's name without the extension", () => {
    expect(titleOfName("Release notes.md")).toBe("Release notes");
    expect(titleOfName("a.b.txt")).toBe("a.b");
    expect(titleOfName(`${"x".repeat(300)}.md`)).toHaveLength(200);
  });

  it("reads what it can and names what it leaves out", async () => {
    const { documents, left } = await readImports([
      file("one.md", "# one\n"),
      file("two.png", "x"),
      file("big.txt", "x".repeat(131073)),
    ]);

    expect(documents).toEqual([
      { title: "one", format: "md", content: "# one\n" },
    ]);
    expect(left).toEqual(["two.png", "big.txt"]);
  });
});
