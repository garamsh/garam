import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";

const SRC = import.meta.dirname;

// WebKit, which the app is drawn by, does not position against a table row:
// a press area stretched from one covers the whole table. A table opens by
// rowPress instead.
it("stretches no press area from a table row", () => {
  const stretched = readdirSync(SRC, { recursive: true, encoding: "utf8" })
    .filter((file) => file.endsWith(".tsx") && !file.includes(".test."))
    .filter((file) => {
      const source = readFileSync(resolve(SRC, file), "utf8");
      return (
        /<(tr|TableRow)\b/.test(source) &&
        /\b(after|before):inset-0\b/.test(source)
      );
    });

  expect(stretched).toEqual([]);
});
