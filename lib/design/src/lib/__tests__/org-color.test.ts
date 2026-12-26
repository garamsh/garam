import { expect, test } from "vitest";

import { orgColor } from "../org-color";

// The FNV-1a 32-bit values of these IDs, by the published test
// vectors: "" is 0x811c9dc5, "a" 0xe40c292c, "foobar" 0xbf9cf968.
test.each([
  ["", "bg-org-amber"],
  ["a", "bg-org-blue"],
  ["foobar", "bg-org-blue"],
  ["c", "bg-org-sky"],
  ["d", "bg-org-green"],
])("tints %j by its hash", (id, tint) => {
  expect(orgColor(id)).toBe(`${tint} text-org-foreground`);
});

// "é" is two UTF-8 bytes; hashed as the one code unit it is in the
// string, it would be tinted with the blue instead.
test("hashes an ID's UTF-8 bytes", () => {
  expect(orgColor("é")).toBe("bg-org-amber text-org-foreground");
});
