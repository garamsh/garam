import { expect, test } from "vitest";

import { orgColor } from "../org-color";

// The FNV-1a 32-bit values of these IDs, by the published test
// vectors: "" is 0x811c9dc5, "a" 0xe40c292c, "foobar" 0xbf9cf968.
test.each([
  ["", "bg-warn/40"],
  ["a", "bg-brand/34"],
  ["foobar", "bg-brand/34"],
  ["c", "bg-info/36"],
  ["d", "bg-ok/34"],
])("tints %j by its hash", (id, tint) => {
  expect(orgColor(id)).toBe(`${tint} text-foreground`);
});

// "é" is two UTF-8 bytes; hashed as the one code unit it is in the
// string, it would be tinted with --brand instead.
test("hashes an ID's UTF-8 bytes", () => {
  expect(orgColor("é")).toBe("bg-warn/40 text-foreground");
});
